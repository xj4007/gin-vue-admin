package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func setupMasterExcelAPI(t *testing.T) (*gorm.DB, *gin.Engine) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	previousDB, previousLog := global.GVA_DB, global.GVA_LOG
	global.GVA_DB, global.GVA_LOG = db, zap.NewNop()
	t.Cleanup(func() {
		global.GVA_DB, global.GVA_LOG = previousDB, previousLog
		_ = sqlDB.Close()
	})
	if err := db.AutoMigrate(&model.Material{}, &model.Unit{}, &model.Device{}, &model.Department{}, &model.UserDept{}, &model.Area{}); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: 42}})
	})
	for _, r := range MasterRoutes {
		if strings.HasPrefix(r.Path, "material/") || strings.HasPrefix(r.Path, "device/") {
			router.Handle(r.Method, "/energy/"+r.Path, r.Handler)
		}
	}
	return db, router
}

func excelGET(t *testing.T, router *gin.Engine, path string) *excelize.File {
	t.Helper()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/energy/"+path, nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != masterXLSXContentType {
		t.Fatalf("GET %s: %d %s", path, w.Code, w.Body)
	}
	f, err := excelize.OpenReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func excelRows(t *testing.T, f *excelize.File) [][]string {
	t.Helper()
	rows, err := f.GetRows(f.GetSheetName(0))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func excelSetRow(t *testing.T, f *excelize.File, line int, row []any) {
	t.Helper()
	if err := f.SetSheetRow(f.GetSheetName(0), fmt.Sprintf("A%d", line), &row); err != nil {
		t.Fatal(err)
	}
}

func excelPOST(t *testing.T, router *gin.Engine, path string, f *excelize.File) (int, string, service.MasterExcelResult) {
	t.Helper()
	var buf bytes.Buffer
	mp := multipart.NewWriter(&buf)
	part, err := mp.CreateFormFile("file", "fixture.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteTo(part); err != nil {
		t.Fatal(err)
	}
	if err := mp.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/energy/"+path+"/import", &buf)
	r.Header.Set("Content-Type", mp.FormDataContentType())
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	var res struct {
		Code int
		Msg  string
		Data service.MasterExcelResult
	}
	if w.Code != http.StatusOK {
		t.Fatalf("POST %s: %d %s", path, w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res.Code, res.Msg, res.Data
}

func execMasterExcelFixture(t *testing.T, db *gorm.DB, values ...any) {
	t.Helper()
	for _, value := range values {
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func TestMaterialMasterExcel(t *testing.T) {
	db, router := setupMasterExcelAPI(t)
	execMasterExcelFixture(t, db, &model.Unit{Code: "TON", Name: "吨"},
		&model.Material{Code: "EXCLUDED", Name: "其他角色", MaterialRole: model.MatRoleParent, Category: model.MatCategoryRaw, Status: "启用"})
	headers := []string{"物料编码", "物料名称", "物料角色", "类别", "规格型号", "单位", "纯度%", "pH", "水分%", "安全库存", "辅助属性", "状态"}
	f := excelGET(t, router, "material/importTemplate")
	if rows := excelRows(t, f); len(rows) != 1 || !slices.Equal(rows[0], headers) {
		t.Fatalf("unexpected template rows: %v", rows)
	}
	if code, msg, _ := excelPOST(t, router, "material", f); code == 0 || !strings.Contains(msg, "没有可导入") {
		t.Fatalf("blank template was not rejected: %d %s", code, msg)
	}
	row := []any{"0001", "物料甲", "子项", "原料", "S-1", "TON", "99.5%", 7.25, 0.25, 12.125, "化验描述", "启用"}
	excelSetRow(t, f, 2, row)
	excelSetRow(t, f, 4, []any{"BAD", "", "子项", "未知类别", "", "未知单位", "abc"})
	excelSetRow(t, f, 5, row)
	code, msg, result := excelPOST(t, router, "material", f)
	if code == 0 || result.Imported != 0 || result.Total != 3 || len(result.Issues) != 2 ||
		result.Issues[0].Row != 4 || result.Issues[1].Row != 5 ||
		!strings.Contains(result.Issues[0].Message, "物料名称不能为空") ||
		!strings.Contains(result.Issues[0].Message, "纯度%须填写数字") ||
		!strings.Contains(result.Issues[0].Message, "未知单位") ||
		!strings.Contains(result.Issues[1].Message, "与第 2 行重复") {
		t.Fatalf("unexpected validation: %d %s %+v", code, msg, result)
	}
	var count int64
	if err := db.Model(&model.Material{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("failed import changed data: %d, %v", count, err)
	}
	clean := excelGET(t, router, "material/importTemplate")
	excelSetRow(t, clean, 2, row)
	row2 := slices.Clone(row)
	row2[0], row2[1], row2[5] = "0002", "物料乙", "吨"
	excelSetRow(t, clean, 3, row2)
	if code, msg, result := excelPOST(t, router, "material", clean); code != 0 || result.Imported != 2 {
		t.Fatalf("valid import: %d %s %+v", code, msg, result)
	}
	var item model.Material
	if err := db.Where("code = ?", "0001").First(&item).Error; err != nil || item.UnitCode != "TON" || item.Unit != "吨" || item.Purity != 99.5 {
		t.Fatalf("wrong material values: %+v %v", item, err)
	}
	if code, msg, result := excelPOST(t, router, "material", clean); code == 0 || len(result.Issues) != 2 || !strings.Contains(result.Issues[0].Message, "已存在") {
		t.Fatalf("existing codes were not rejected: %d %s %+v", code, msg, result)
	}
	out := excelRows(t, excelGET(t, router, "material/export?materialRole=%E5%AD%90%E9%A1%B9&pageSize=1&page=2"))
	if len(out) != 3 || !slices.Equal(out[0], headers) || out[1][0] != "0002" || out[2][0] != "0001" || out[2][5] != "吨" {
		t.Fatalf("export does not match filters or headers: %v", out)
	}
}

func TestDeviceMasterExcel(t *testing.T) {
	db, router := setupMasterExcelAPI(t)
	dept := model.Department{Code: "D-A", Name: "生产部"}
	other := model.Department{Code: "D-B", Name: "仓储部"}
	execMasterExcelFixture(t, db, &dept, &other)
	area := model.Area{Code: "A-1", Name: "一号车间", DeptID: dept.ID}
	execMasterExcelFixture(t, db, &area, &model.UserDept{UserID: 42, DeptID: dept.ID},
		&model.Device{Code: "PUMP-HIDDEN", Name: "其他部门设备", DeviceClass: "泵", Status: "待机", DeptID: other.ID},
		&model.Device{Code: "PUMP-OFF", Name: "停用设备", DeviceClass: "泵", Status: "停用", DeptID: dept.ID})
	headers := []string{"设备编号", "设备名称", "设备分类", "设备类型", "状态", "厂商", "型号", "所属部门", "所属区域", "额定功率(kW)", "能耗类型", "负载系数", "日运行(h)", "备注"}
	f := excelGET(t, router, "device/importTemplate")
	if rows := excelRows(t, f); len(rows) != 1 || !slices.Equal(rows[0], headers) {
		t.Fatalf("unexpected template rows: %v", rows)
	}
	row := []any{"PUMP-1", "进料泵", "泵", "生产设备", "待机", "厂商甲", "P-1", "生产部", "A-1", 15.25, "电", 0, 0, "备注"}
	excelSetRow(t, f, 2, row)
	excelSetRow(t, f, 3, []any{"WRONG", "设备乙", "泵", "生产设备", "自定义状态", "", "", "D-B", "无此区域", 10, "电", 1.5, 25})
	code, msg, result := excelPOST(t, router, "device", f)
	if code == 0 || result.Imported != 0 || len(result.Issues) != 1 || result.Issues[0].Row != 3 ||
		!strings.Contains(result.Issues[0].Message, "所属部门超出数据权限") ||
		!strings.Contains(result.Issues[0].Message, "负载系数") ||
		!strings.Contains(result.Issues[0].Message, "无此区域") {
		t.Fatalf("unexpected device validation: %d %s %+v", code, msg, result)
	}
	var count int64
	if err := db.Model(&model.Device{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("failed import changed data: %d, %v", count, err)
	}
	clean := excelGET(t, router, "device/importTemplate")
	excelSetRow(t, clean, 2, row)
	if code, msg, result := excelPOST(t, router, "device", clean); code != 0 || result.Imported != 1 {
		t.Fatalf("valid import: %d %s %+v", code, msg, result)
	}
	var item model.Device
	if err := db.Where("code = ?", "PUMP-1").First(&item).Error; err != nil || item.DeptID != dept.ID || item.AreaID != area.ID || item.LoadFactor != 0 || item.DutyHours != 0 {
		t.Fatalf("wrong device values: %+v %v", item, err)
	}
	out := excelRows(t, excelGET(t, router, "device/export?keyword=PUMP&deviceClass=%E6%B3%B5&status=%E5%BE%85%E6%9C%BA"))
	if len(out) != 2 || !slices.Equal(out[0], headers) || out[1][0] != "PUMP-1" || out[1][7] != "生产部" || out[1][8] != "一号车间" {
		t.Fatalf("scoped export does not match filters or headers: %v", out)
	}
}
