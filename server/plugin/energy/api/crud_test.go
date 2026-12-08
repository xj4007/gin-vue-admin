package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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

// 主数据更新接口的固定契约：ID 走 query（?ID=），请求体里不带 ID
// （前端 web/src/plugin/energy/api/crud.js 的 makeCrudApi.update 会把 ID 摘出来）。
// 编辑已有记录必须能保存成功——唯一性校验要排除记录自身；
// 只有真的和另一条记录撞了唯一键（同 年+月+目标类型 / 同 能源类型+生效日期）才允许报「已存在」。

func setupMasterCrudAPI(t *testing.T) (*gorm.DB, *gin.Engine) {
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
	require.NoError(t, db.AutoMigrate(&model.KpiTarget{}, &model.Factor{}))

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 42}})
	})
	for _, r := range append(kpiTargetRoutes(), factorRoutes()...) {
		router.Handle(r.Method, "/energy/"+r.Path, r.Handler)
	}
	return db, router
}

type masterCrudResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

func callMasterCrud(t *testing.T, router *gin.Engine, method, path string, body any) masterCrudResp {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp masterCrudResp
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp), w.Body.String())
	return resp
}

// 线上缺陷回归：编辑 2026 年 11 月的用电量目标，点确定必报「2026 年 11 月的用电量目标已存在」。
// 根因是更新接口只把 ID 放在 query 上，prepare 里的唯一性校验读模型 ID 读到 0，把记录自己算成重复。
func TestKpiTargetEditSucceedsWithoutBodyID(t *testing.T) {
	db, router := setupMasterCrudAPI(t)

	nov := model.KpiTarget{Year: 2026, Month: 11, TargetType: "用电量", TargetValue: 1000000, Unit: "kWh"}
	require.NoError(t, db.Create(&nov).Error)

	resp := callMasterCrud(t, router, http.MethodPut,
		fmt.Sprintf("/energy/kpiTarget/update?ID=%d", nov.ID),
		map[string]any{"year": 2026, "month": 11, "targetType": "用电量", "targetValue": 1110000, "unit": "kWh"})
	require.Zero(t, resp.Code, "编辑自身不应被判成重复：%s", resp.Msg)

	var got model.KpiTarget
	require.NoError(t, db.First(&got, nov.ID).Error)
	require.Equal(t, 1110000.0, got.TargetValue, "表单里的新值要落库")
}

// 唯一性校验不能被「写回 ID」弱化：把一条记录改成与另一条完全相同的键，仍必须拒绝。
func TestKpiTargetEditRejectsRealDuplicate(t *testing.T) {
	db, router := setupMasterCrudAPI(t)

	oct := model.KpiTarget{Year: 2026, Month: 10, TargetType: "用电量", TargetValue: 1000000}
	nov := model.KpiTarget{Year: 2026, Month: 11, TargetType: "用电量", TargetValue: 1000000}
	require.NoError(t, db.Create(&oct).Error)
	require.NoError(t, db.Create(&nov).Error)

	resp := callMasterCrud(t, router, http.MethodPut,
		fmt.Sprintf("/energy/kpiTarget/update?ID=%d", oct.ID),
		map[string]any{"year": 2026, "month": 11, "targetType": "用电量", "targetValue": 900000})
	require.Equal(t, 7, resp.Code)
	require.Contains(t, resp.Msg, "已存在")

	var got model.KpiTarget
	require.NoError(t, db.First(&got, oct.ID).Error)
	require.Equal(t, 10, got.Month, "校验失败时不应写库")
	require.Equal(t, 1000000.0, got.TargetValue)
}

// 请求体里塞一个别人的 ID 也不能绕过查重：编辑对象以 URL 上的 ID 为准。
func TestKpiTargetUpdateIgnoresBodyID(t *testing.T) {
	db, router := setupMasterCrudAPI(t)

	oct := model.KpiTarget{Year: 2026, Month: 10, TargetType: "用电量", TargetValue: 1000000}
	nov := model.KpiTarget{Year: 2026, Month: 11, TargetType: "用电量", TargetValue: 1000000}
	require.NoError(t, db.Create(&oct).Error)
	require.NoError(t, db.Create(&nov).Error)

	// 改 10 月这条，但 body 里写 11 月那条的 ID：按 URL 仍是改 10 月，
	// 与 11 月撞唯一键，必须拒绝（不能因为 body 的 ID 把自己排除掉就放行）。
	resp := callMasterCrud(t, router, http.MethodPut,
		fmt.Sprintf("/energy/kpiTarget/update?ID=%d", oct.ID),
		map[string]any{"ID": nov.ID, "year": 2026, "month": 11, "targetType": "用电量", "targetValue": 900000})
	require.Equal(t, 7, resp.Code)
	require.Contains(t, resp.Msg, "已存在")
}

// 新建时的查重不受影响：库里已有同年同月同类型，新增必须拒绝。
func TestKpiTargetCreateRejectsDuplicate(t *testing.T) {
	db, router := setupMasterCrudAPI(t)

	require.NoError(t, db.Create(&model.KpiTarget{Year: 2026, Month: 11, TargetType: "用电量", TargetValue: 1000000}).Error)

	resp := callMasterCrud(t, router, http.MethodPost, "/energy/kpiTarget/create",
		map[string]any{"year": 2026, "month": 11, "targetType": "用电量", "targetValue": 1200000})
	require.Equal(t, 7, resp.Code)
	require.Contains(t, resp.Msg, "已存在")
}

// 同一类缺陷也在折算系数（排放因子）模块：同 能源类型+生效日期 的记录编辑保存必须放行。
func TestFactorEditSucceedsWithoutBodyID(t *testing.T) {
	db, router := setupMasterCrudAPI(t)

	f := model.Factor{EnergyType: "电", EffectiveDate: "1970-01-01", CoalFactor: 0.1229, CoalUnit: "kgce/kWh"}
	require.NoError(t, db.Create(&f).Error)

	resp := callMasterCrud(t, router, http.MethodPut,
		fmt.Sprintf("/energy/factor/update?ID=%d", f.ID),
		map[string]any{"energyType": "电", "effectiveDate": "1970-01-01", "coalFactor": 0.1300, "coalUnit": "kgce/kWh"})
	require.Zero(t, resp.Code, "编辑自身不应被判成重复：%s", resp.Msg)

	var got model.Factor
	require.NoError(t, db.First(&got, f.ID).Error)
	require.Equal(t, 0.13, got.CoalFactor)
}
