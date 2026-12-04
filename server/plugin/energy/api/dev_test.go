package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 维保计划/维保记录/设备维修三个列表按「设备类型」筛选。
// 设备类型是设备台账的字段，接口用 device_id IN (设备台账子查询) 过滤。

// devListRoutes 建一个只挂设备域列表接口的测试路由
func devListRoutes(t *testing.T) (*gorm.DB, *gin.Engine) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
		require.NoError(t, sqlDB.Close())
	})
	require.NoError(t, db.AutoMigrate(
		&model.Device{}, &model.Area{},
		&model.DevMaintainPlan{}, &model.DevMaintainRecord{}, &model.DevRepairOrder{},
	))

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 42}})
	})
	for _, r := range devRoutes() {
		if strings.HasSuffix(r.Path, "/list") {
			router.Handle(r.Method, "/energy/"+r.Path, r.Handler)
		}
	}
	return db, router
}

// devListRows 请求一个列表接口，返回 total 和按接口返回顺序的 ID
func devListRows(t *testing.T, router *gin.Engine, path string, params url.Values) (int64, []uint) {
	t.Helper()
	target := "/energy/" + path
	if len(params) > 0 {
		target += "?" + params.Encode()
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var body struct {
		Code int `json:"code"`
		Data struct {
			List []struct {
				ID uint `json:"ID"`
			} `json:"list"`
			Total int64 `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Zero(t, body.Code, w.Body.String())

	ids := make([]uint, 0, len(body.Data.List))
	for _, row := range body.Data.List {
		ids = append(ids, row.ID)
	}
	return body.Data.Total, ids
}

func TestDevListFilterByDeviceType(t *testing.T) {
	db, router := devListRoutes(t)

	prodDev := model.Device{Code: "EQ-P", Name: "生产设备A", DeviceType: "生产设备", Status: model.DevStatusRunning}
	powerDev := model.Device{Code: "EQ-D", Name: "动力设备A", DeviceType: "动力设备", Status: model.DevStatusRunning}
	// 台账里设备类型留空的设备：不应被任何设备类型筛出来
	blankDev := model.Device{Code: "EQ-N", Name: "未维护类型设备", Status: model.DevStatusRunning}
	require.NoError(t, db.Create(&prodDev).Error)
	require.NoError(t, db.Create(&powerDev).Error)
	require.NoError(t, db.Create(&blankDev).Error)

	plans := []model.DevMaintainPlan{
		{Code: "WB-P", Name: "生产设备月度保养", DeviceID: prodDev.ID, CycleDays: 30},
		{Code: "WB-D", Name: "动力设备季度保养", DeviceID: powerDev.ID, CycleDays: 90},
		{Code: "WB-N", Name: "未维护类型设备保养", DeviceID: blankDev.ID, CycleDays: 60},
	}
	require.NoError(t, db.Create(&plans).Error)

	records := []model.DevMaintainRecord{
		{PlanID: plans[0].ID, DeviceID: prodDev.ID, ExecuteDate: "2026-11-01", Result: "正常"},
		{PlanID: plans[1].ID, DeviceID: powerDev.ID, ExecuteDate: "2026-11-02", Result: "正常"},
		{PlanID: plans[2].ID, DeviceID: blankDev.ID, ExecuteDate: "2026-11-03", Result: "正常"},
	}
	require.NoError(t, db.Create(&records).Error)

	repairs := []model.DevRepairOrder{
		{Code: "WX-P", DeviceID: prodDev.ID, ReportAt: "2026-11-01 09:00", Status: model.RepairPending},
		{Code: "WX-D", DeviceID: powerDev.ID, ReportAt: "2026-11-02 09:00", Status: model.RepairPending},
		{Code: "WX-N", DeviceID: blankDev.ID, ReportAt: "2026-11-03 09:00", Status: model.RepairPending},
	}
	require.NoError(t, db.Create(&repairs).Error)

	cases := []struct {
		path string
		// 生产设备 / 动力设备 各自应该只命中一条，且是这条记录
		wantProd  uint
		wantPower uint
	}{
		{path: "devMaintainPlan/list", wantProd: plans[0].ID, wantPower: plans[1].ID},
		{path: "devMaintainRecord/list", wantProd: records[0].ID, wantPower: records[1].ID},
		{path: "devRepair/list", wantProd: repairs[0].ID, wantPower: repairs[1].ID},
	}

	for _, c := range cases {
		// 不带筛选：三条都在
		total, _ := devListRows(t, router, c.path, nil)
		require.Equal(t, int64(3), total, "%s 不带筛选应返回全部", c.path)

		// 按设备类型筛选：只命中该类型的设备
		total, ids := devListRows(t, router, c.path, url.Values{"deviceType": {"生产设备"}})
		require.Equal(t, int64(1), total, "%s 按生产设备筛选数量不对", c.path)
		require.Equal(t, []uint{c.wantProd}, ids, "%s 按生产设备筛选内容不对", c.path)

		total, ids = devListRows(t, router, c.path, url.Values{"deviceType": {"动力设备"}})
		require.Equal(t, int64(1), total, "%s 按动力设备筛选数量不对", c.path)
		require.Equal(t, []uint{c.wantPower}, ids, "%s 按动力设备筛选内容不对", c.path)

		// 台账里没有该类型的设备：返 0 而不是报错
		total, ids = devListRows(t, router, c.path, url.Values{"deviceType": {"光伏设备"}})
		require.Zero(t, total, "%s 无匹配设备类型时应为 0", c.path)
		require.Empty(t, ids, "%s 无匹配设备类型时列表应为空", c.path)

		// 设备类型和设备组合：两个条件都要生效
		total, _ = devListRows(t, router, c.path, url.Values{
			"deviceType": {"动力设备"},
			"deviceId":   {strconv.FormatUint(uint64(powerDev.ID), 10)},
		})
		require.Equal(t, int64(1), total, "%s 设备类型与设备匹配时应命中", c.path)

		total, _ = devListRows(t, router, c.path, url.Values{
			"deviceType": {"动力设备"},
			"deviceId":   {strconv.FormatUint(uint64(prodDev.ID), 10)},
		})
		require.Zero(t, total, "%s 设备与设备类型矛盾时应为 0", c.path)
	}
}
