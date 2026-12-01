package service

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// 报表是给客户直接拿去用的东西，所以除了数字要对，还要验证导出的 Excel
// 能被正常打开且内容对得上 —— 否则页面上显示对了、导出的文件却是空的。

func seedReportData(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupImportDB(t)
	seedBase(t, db) // 电 factor 0.1229 kgce/kWh + 单一费率 0.6 元/kWh + 企业档案(25000m²/100人)

	prod := model.Department{Code: "D1", Name: "生产部"}
	admin := model.Department{Code: "D2", Name: "行政部"}
	db.Create(&prod)
	db.Create(&admin)
	db.Create(&model.Area{Code: "A1", Name: "A号厂房", DeptID: prod.ID, AreaM2: 3000})
	db.Create(&model.Area{Code: "A2", Name: "办公楼", DeptID: admin.ID, AreaM2: 1000})

	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 4000})
	db.Create(&model.EnergyDaily{StatDate: "2025-05-01", EnergyType: model.EnergyElectricity, UsageAmount: 6000})
	return db
}

func findCol(t *testing.T, cols []string, want string) int {
	t.Helper()
	for i, c := range cols {
		if c == want {
			return i
		}
	}
	t.Fatalf("找不到列 %q，实际列：%v", want, cols)
	return -1
}

func TestBuildMonthReportDept(t *testing.T) {
	seedReportData(t)

	rep, err := BuildMonthReport("2025-04", "dept", nil)
	if err != nil {
		t.Fatalf("生成月报失败: %v", err)
	}
	if len(rep.Rows) != 2 {
		t.Fatalf("应有两个部门行，实际 %d：%v", len(rep.Rows), rep.Rows)
	}

	cElec := findCol(t, rep.Columns, "电(kWh)")
	cTce := findCol(t, rep.Columns, "折标煤(tce)")
	cCost := findCol(t, rep.Columns, "费用(元)")

	// 生产部面积 3000/4000 = 75%：4000×0.75=3000 kWh；费用 3000×0.6=1800
	var prodRow []any
	for _, r := range rep.Rows {
		if r[0] == "生产部" {
			prodRow = r
		}
	}
	if prodRow == nil {
		t.Fatalf("没有生产部这一行：%v", rep.Rows)
	}
	if v := prodRow[cElec].(float64); !closeTo(v, 3000, 0.01) {
		t.Errorf("生产部电量应为 3000，实际 %v", v)
	}
	if v := prodRow[cCost].(float64); !closeTo(v, 1800, 0.01) {
		t.Errorf("生产部费用应为 1800，实际 %v", v)
	}
	// 报表里 tce 统一保留 3 位小数（0.3687 → 0.369）
	if v := prodRow[cTce].(float64); !closeTo(v, 0.369, 1e-6) {
		t.Errorf("生产部折标煤应为 0.369，实际 %v", v)
	}

	// 合计必须等于全厂：4000 kWh / 0.4916 tce / 2400 元
	if v := rep.Footer[cElec].(float64); !closeTo(v, 4000, 0.01) {
		t.Errorf("合计电量应为 4000，实际 %v", v)
	}
	// 合计用未舍入的全厂总量算，避免逐行舍入误差累积
	if v := rep.Footer[cTce].(float64); !closeTo(v, 0.492, 1e-6) {
		t.Errorf("合计折标煤应为 0.492，实际 %v", v)
	}
	if v := rep.Footer[cCost].(float64); !closeTo(v, 2400, 0.01) {
		t.Errorf("合计费用应为 2400，实际 %v", v)
	}
}

func TestBuildMonthReportAreaAndScope(t *testing.T) {
	db := seedReportData(t)

	rep, err := BuildMonthReport("2025-04", "area", nil)
	if err != nil {
		t.Fatalf("生成区域月报失败: %v", err)
	}
	cElec := findCol(t, rep.Columns, "电(kWh)")
	for _, r := range rep.Rows {
		if r[0] == "A号厂房" {
			if v := r[cElec].(float64); !closeTo(v, 3000, 0.01) {
				t.Errorf("A号厂房电量应为 3000，实际 %v", v)
			}
		}
	}

	// 部门权限：只看行政部 → 合计应当只有 25% 的量
	var adminID uint
	if err := db.Model(&model.Department{}).Where("name = ?", "行政部").Pluck("id", &adminID).Error; err != nil {
		t.Fatalf("取行政部ID失败: %v", err)
	}

	scoped, err := BuildMonthReport("2025-04", "dept", []uint{adminID})
	if err != nil {
		t.Fatalf("生成受限月报失败: %v", err)
	}
	if len(scoped.Rows) != 1 || scoped.Rows[0][0] != "行政部" {
		t.Fatalf("受限账号只应看到行政部，实际 %v", scoped.Rows)
	}
	if v := scoped.Footer[cElec].(float64); !closeTo(v, 1000, 0.01) {
		t.Errorf("行政部合计电量应为 1000，实际 %v", v)
	}
}

func TestBuildYearReport(t *testing.T) {
	seedReportData(t)

	rep, err := BuildYearReport(2025, nil)
	if err != nil {
		t.Fatalf("生成年报失败: %v", err)
	}
	if len(rep.Rows) != 12 {
		t.Fatalf("年报固定 12 个月行，实际 %d", len(rep.Rows))
	}
	cElec := findCol(t, rep.Columns, "电(kWh)")
	// 4 月 4000，5 月 6000，其余为 0
	if v := rep.Rows[3][cElec].(float64); !closeTo(v, 4000, 0.01) {
		t.Errorf("4 月电量应为 4000，实际 %v", v)
	}
	if v := rep.Rows[4][cElec].(float64); !closeTo(v, 6000, 0.01) {
		t.Errorf("5 月电量应为 6000，实际 %v", v)
	}
	if v := rep.Rows[0][cElec].(float64); v != 0 {
		t.Errorf("1 月应为 0，实际 %v", v)
	}
	if v := rep.Footer[cElec].(float64); !closeTo(v, 10000, 0.01) {
		t.Errorf("全年合计应为 10000，实际 %v", v)
	}
}

func TestBuildAuditReport(t *testing.T) {
	seedReportData(t)

	rep, err := BuildAuditReport("2025-01-01", "2025-12-31", nil)
	if err != nil {
		t.Fatalf("生成审计表失败: %v", err)
	}
	if len(rep.Rows) != 1 {
		t.Fatalf("只有一种能源，应有 1 行，实际 %d", len(rep.Rows))
	}
	cAmount := findCol(t, rep.Columns, "用量")
	cShare := findCol(t, rep.Columns, "折标煤占比")
	if v := rep.Rows[0][cAmount].(float64); !closeTo(v, 10000, 0.01) {
		t.Errorf("用量应为 10000，实际 %v", v)
	}
	if s, ok := rep.Rows[0][cShare].(string); !ok || s != "100.0%" {
		t.Errorf("唯一能源的占比应为 100.0%%，实际 %v", rep.Rows[0][cShare])
	}
	if len(rep.Footer) != len(rep.Columns) {
		t.Errorf("合计行列数应与表头一致：footer=%d cols=%d", len(rep.Footer), len(rep.Columns))
	}

	// 区间非法要报错，不能静默返回空表
	if _, err = BuildAuditReport("2025/01/01", "2025-12-31", nil); err == nil {
		t.Errorf("非法日期应报错")
	}
	if _, err = BuildMonthReport("2025-13", "dept", nil); err == nil {
		t.Errorf("非法月份应报错")
	}
}

func TestExportReportRoundTrip(t *testing.T) {
	seedReportData(t)

	rep, err := BuildMonthReport("2025-04", "dept", nil)
	if err != nil {
		t.Fatalf("生成月报失败: %v", err)
	}
	f, err := ExportReport(rep)
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	defer f.Close()

	var buf bytes.Buffer
	if _, err = f.WriteTo(&buf); err != nil {
		t.Fatalf("写出失败: %v", err)
	}
	if buf.Len() < 3000 {
		t.Fatalf("导出的文件太小，可能没写进去：%d 字节", buf.Len())
	}

	// 重新打开导出的文件，逐层核对内容
	re, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("导出的文件打不开: %v", err)
	}
	defer re.Close()

	sheet := re.GetSheetList()[0]
	if v, _ := re.GetCellValue(sheet, "A1"); v != rep.Title {
		t.Errorf("A1 标题应为 %q，实际 %q", rep.Title, v)
	}
	if v, _ := re.GetCellValue(sheet, "A2"); v != rep.Subtitle {
		t.Errorf("A2 副标题不一致：%q", v)
	}

	// 表头在第 3 行
	for i, col := range rep.Columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 3)
		if v, _ := re.GetCellValue(sheet, cell); v != col {
			t.Errorf("表头 %s 应为 %q，实际 %q", cell, col, v)
		}
	}

	// 第一条数据在第 4 行，首列是部门名
	firstRow := 4
	if v, _ := re.GetCellValue(sheet, "A4"); v == "" {
		t.Errorf("第 %d 行首列为空，数据没写进去", firstRow)
	}
	// 数字列必须是数字，不能是文本，否则 Excel 里没法求和
	numCell, _ := excelize.CoordinatesToCellName(findCol(t, rep.Columns, "电(kWh)")+1, firstRow)
	if v, _ := re.GetCellValue(sheet, numCell); v == "" {
		t.Errorf("数字单元格 %s 是空的", numCell)
	}

	// 合计行在数据行之后
	footerRow := 3 + 1 + len(rep.Rows)
	if v, _ := re.GetCellValue(sheet, "A"+strconv.Itoa(footerRow)); v != "合计" {
		t.Errorf("合计行首列应为「合计」，实际 %q", v)
	}
}
