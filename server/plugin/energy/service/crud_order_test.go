package service

import (
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupCrudOrderDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err = db.AutoMigrate(&model.MfgReport{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	global.GVA_DB = db
	return db
}

// 业务单据列表必须按业务日期倒序：录入顺序（id）排序会把早先补录的旧单据顶到最前。
func TestCrudListOrderedByBusinessDate(t *testing.T) {
	db := setupCrudOrderDB(t)
	rows := []model.MfgReport{
		{WorkOrderID: 1, ReportDate: "2026-09-01", GoodQty: 1}, // id 1：最早的单据，先录
		{WorkOrderID: 1, ReportDate: "2026-11-19", GoodQty: 2}, // id 2
		{WorkOrderID: 1, ReportDate: "2026-11-19", GoodQty: 3}, // id 3：同一天，后录的排前
		{WorkOrderID: 1, ReportDate: "2026-10-10", GoodQty: 4}, // id 4：补录的旧单据
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数据失败: %v", err)
	}

	list, total, err := CrudListOrdered[model.MfgReport](1, 10, nil, nil, "report_date desc, id desc")
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if total != 4 || len(list) != 4 {
		t.Fatalf("期望 4 条，实际 total=%d len=%d", total, len(list))
	}
	wantDates := []string{"2026-11-19", "2026-11-19", "2026-10-10", "2026-09-01"}
	wantGood := []float64{3, 2, 4, 1} // 同一天按 id 倒序，再按日期倒序
	for i := range list {
		if list[i].ReportDate != wantDates[i] || list[i].GoodQty != wantGood[i] {
			t.Fatalf("第 %d 条排序不对：date=%s good=%v，期望 date=%s good=%v",
				i, list[i].ReportDate, list[i].GoodQty, wantDates[i], wantGood[i])
		}
	}
}

// 不传排序时保持原有 id 倒序，避免影响主数据列表。
func TestCrudListDefaultKeepsIDDesc(t *testing.T) {
	db := setupCrudOrderDB(t)
	rows := []model.MfgReport{
		{WorkOrderID: 1, ReportDate: "2026-11-19", GoodQty: 1},
		{WorkOrderID: 1, ReportDate: "2026-09-01", GoodQty: 2},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatalf("造数据失败: %v", err)
	}

	list, _, err := CrudList[model.MfgReport](1, 10, nil, nil)
	if err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	if len(list) != 2 || list[0].GoodQty != 2 || list[1].GoodQty != 1 {
		t.Fatalf("默认排序应保持 id 倒序，实际 %+v", list)
	}
}
