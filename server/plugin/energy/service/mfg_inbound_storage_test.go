package service

import (
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 生产入库单的仓库/仓位由库管手填，不引用物料主数据的默认仓库。
// 审核时必须把手填名称落到主数据 ID 再写库存，否则会出现
// 「单据上写 B 罐、库存却进了物料默认的 A 罐」。
//
// 这里覆盖四条关键口径：
//   1. 保存时不再用物料默认仓库/仓位补 ID；
//   2. 手填名称已存在 → 过账到对应仓库/仓位；
//   3. 手填名称不存在 → 自动补档后过账，不能因为没建档就审核不了；
//   4. 名称属于别的仓库 → 明确报错，不能悄悄串仓。

func setupInboundStorageDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupImportDB(t)
	if err := db.AutoMigrate(
		&model.Warehouse{}, &model.Location{}, &model.Stock{}, &model.StockLog{},
	); err != nil {
		t.Fatalf("建仓储表失败: %v", err)
	}
	return db
}

// seedInboundStorage 造一套最小的仓库/仓位主数据，并给成品物料配一个
// 「不同的」默认仓库，用来证明生产入库不再引用它。
func seedInboundStorage(t *testing.T, db *gorm.DB) (model.Material, model.Warehouse, model.Location, model.Location) {
	t.Helper()
	wh := model.Warehouse{Code: "WH02", Name: "成品仓", Type: "成品仓"}
	if err := db.Create(&wh).Error; err != nil {
		t.Fatalf("造仓库失败: %v", err)
	}
	locA := model.Location{Code: "LOC05", Name: "硅油成品罐A", WarehouseID: wh.ID, Type: model.LocationTank}
	locB := model.Location{Code: "LOC06", Name: "硅油成品罐B", WarehouseID: wh.ID, Type: model.LocationTank}
	if err := db.Create(&locA).Error; err != nil {
		t.Fatalf("造仓位A失败: %v", err)
	}
	if err := db.Create(&locB).Error; err != nil {
		t.Fatalf("造仓位B失败: %v", err)
	}
	// 物料默认仓库故意指向「原料仓」，避免测试因为默认值和填写的值恰好相同而假通过
	rawWh := model.Warehouse{Code: "WH01", Name: "原料仓", Type: "原料仓"}
	if err := db.Create(&rawWh).Error; err != nil {
		t.Fatalf("造原料仓失败: %v", err)
	}
	mat := model.Material{
		Code: "T-FG-1", Name: "测试成品", Category: "成品", Unit: "吨",
		DefaultWarehouse: rawWh.ID,
	}
	if err := db.Create(&mat).Error; err != nil {
		t.Fatalf("造成品物料失败: %v", err)
	}
	return mat, wh, locA, locB
}

func newInbound(t *testing.T, db *gorm.DB, line *model.MfgInboundLine) *model.MfgInbound {
	t.Helper()
	head := &model.MfgInbound{
		DocFields:   model.DocFields{Code: "SCRK-TEST-1", Status: model.DocPending},
		InboundDate: "2026-12-03",
		TotalQty:    line.Qty,
	}
	if err := db.Create(head).Error; err != nil {
		t.Fatalf("造入库单失败: %v", err)
	}
	line.InboundID = head.ID
	if err := db.Create(line).Error; err != nil {
		t.Fatalf("造入库明细失败: %v", err)
	}
	return head
}

func TestPrepareMfgInboundUsesTypedStorage(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, _, _, _ := seedInboundStorage(t, db)

	head := &model.MfgInbound{InboundDate: "2026-12-03"}
	lines := []model.MfgInboundLine{{
		MaterialID: mat.ID, Qty: 1, Unit: "吨", BatchNo: "B-1",
		WarehouseName: " 成品仓 ", LocationName: " 硅油成品罐B ",
	}}
	if err := PrepareMfgInbound(nil, head, &lines); err != nil {
		t.Fatalf("手填仓库/仓位不应报错: %v", err)
	}
	if lines[0].WarehouseName != "成品仓" || lines[0].LocationName != "硅油成品罐B" {
		t.Fatalf("名称应去掉首尾空格，实际 %q / %q", lines[0].WarehouseName, lines[0].LocationName)
	}
	if lines[0].WarehouseID != 0 || lines[0].LocationID != 0 {
		t.Fatalf("保存时不应引用物料默认仓库/仓位，实际 warehouseId=%d locationId=%d",
			lines[0].WarehouseID, lines[0].LocationID)
	}
}

func TestPrepareMfgInboundRequiresStorageName(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, _, _, _ := seedInboundStorage(t, db)

	cases := []struct {
		name string
		line model.MfgInboundLine
		want string
	}{
		{"仓库为空", model.MfgInboundLine{MaterialID: mat.ID, Qty: 1, BatchNo: "B-1", LocationName: "硅油成品罐B"}, "请填写仓库"},
		{"仓位为空", model.MfgInboundLine{MaterialID: mat.ID, Qty: 1, BatchNo: "B-1", WarehouseName: "成品仓"}, "请填写仓位"},
	}
	for _, c := range cases {
		lines := []model.MfgInboundLine{c.line}
		err := PrepareMfgInbound(nil, &model.MfgInbound{InboundDate: "2026-12-03"}, &lines)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：应为 %q，实际 %v", c.name, c.want, err)
		}
	}
}

func TestPostMfgInboundPostsToTypedLocation(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, wh, _, locB := seedInboundStorage(t, db)
	head := newInbound(t, db, &model.MfgInboundLine{
		MaterialID: mat.ID, Qty: 2, Unit: "吨", BatchNo: "B-POST-1",
		WarehouseName: "成品仓", LocationName: "硅油成品罐B",
	})

	if err := PostMfgInbound(db, head, "tester"); err != nil {
		t.Fatalf("审核失败: %v", err)
	}

	var line model.MfgInboundLine
	if err := db.Where("inbound_id = ?", head.ID).First(&line).Error; err != nil {
		t.Fatalf("读明细失败: %v", err)
	}
	if line.WarehouseID != wh.ID || line.LocationID != locB.ID {
		t.Fatalf("明细应落到手填的仓库/仓位，实际 warehouseId=%d locationId=%d（期望 %d/%d）",
			line.WarehouseID, line.LocationID, wh.ID, locB.ID)
	}

	var st model.Stock
	if err := db.Where("material_id = ? AND batch_no = ?", mat.ID, "B-POST-1").First(&st).Error; err != nil {
		t.Fatalf("未生成库存: %v", err)
	}
	if st.WarehouseID != wh.ID || st.LocationID != locB.ID {
		t.Fatalf("库存应落在手填仓位，实际 %d/%d", st.WarehouseID, st.LocationID)
	}
	if st.Qty != 2 {
		t.Fatalf("库存数量应为 2，实际 %v", st.Qty)
	}
}

func TestPostMfgInboundCreatesMissingMaster(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, _, _, _ := seedInboundStorage(t, db)
	head := newInbound(t, db, &model.MfgInboundLine{
		MaterialID: mat.ID, Qty: 1, Unit: "吨", BatchNo: "B-AUTO-1",
		WarehouseName: "临时成品库", LocationName: "临时成品罐",
	})

	if err := PostMfgInbound(db, head, "tester"); err != nil {
		t.Fatalf("手填主数据不存在的仓库/仓位时应自动补档，实际报错: %v", err)
	}

	var wh model.Warehouse
	if err := db.Where("name = ?", "临时成品库").First(&wh).Error; err != nil {
		t.Fatalf("应自动创建仓库: %v", err)
	}
	var loc model.Location
	if err := db.Where("warehouse_id = ? AND name = ?", wh.ID, "临时成品罐").First(&loc).Error; err != nil {
		t.Fatalf("应自动创建仓位: %v", err)
	}
	if loc.Type != model.LocationTank {
		t.Errorf("带「罐」的仓位应识别为罐区，实际 %q", loc.Type)
	}
	if !strings.Contains(wh.Remark, "生产入库单手填") {
		t.Errorf("自动创建的仓库应带来源备注，实际 %q", wh.Remark)
	}

	var st model.Stock
	if err := db.Where("batch_no = ?", "B-AUTO-1").First(&st).Error; err != nil {
		t.Fatalf("未生成库存: %v", err)
	}
	if st.WarehouseID != wh.ID || st.LocationID != loc.ID {
		t.Fatalf("库存应落在自动补档的仓位，实际 %d/%d", st.WarehouseID, st.LocationID)
	}
}

func TestPostMfgInboundRejectsLocationInOtherWarehouse(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, _, _, _ := seedInboundStorage(t, db)
	// 同名仓位挂在原料仓下，单据却填了成品仓：必须报错，不能串仓
	var rawWh model.Warehouse
	if err := db.Where("name = ?", "原料仓").First(&rawWh).Error; err != nil {
		t.Fatalf("读原料仓失败: %v", err)
	}
	if err := db.Create(&model.Location{
		Code: "LOC01", Name: "高沸物罐I", WarehouseID: rawWh.ID, Type: model.LocationTank,
	}).Error; err != nil {
		t.Fatalf("造原料仓位失败: %v", err)
	}
	head := newInbound(t, db, &model.MfgInboundLine{
		MaterialID: mat.ID, Qty: 1, Unit: "吨", BatchNo: "B-WRONG-1",
		WarehouseName: "成品仓", LocationName: "高沸物罐I",
	})

	err := PostMfgInbound(db, head, "tester")
	if err == nil || !strings.Contains(err.Error(), "已属于仓库") {
		t.Fatalf("仓位属于别的仓库时应报错，实际 %v", err)
	}
	var n int64
	if e := db.Model(&model.Stock{}).Where("batch_no = ?", "B-WRONG-1").Count(&n).Error; e != nil {
		t.Fatalf("统计库存失败: %v", e)
	}
	if n != 0 {
		t.Fatalf("报错时不应写库存，实际 %d 条", n)
	}
}

func TestResolveInboundStorageKeepsLegacyIDs(t *testing.T) {
	db := setupInboundStorageDB(t)
	mat, wh, locA, _ := seedInboundStorage(t, db)
	// 历史单据只有 ID 没有名称：审核时按 ID 反查名称，库存目标不变
	line := &model.MfgInboundLine{
		MaterialID: mat.ID, Qty: 1, Unit: "吨", BatchNo: "B-LEGACY-1",
		WarehouseID: wh.ID, LocationID: locA.ID,
	}
	head := newInbound(t, db, line)

	if err := PostMfgInbound(db, head, "tester"); err != nil {
		t.Fatalf("老单据审核失败: %v", err)
	}
	var got model.MfgInboundLine
	if err := db.First(&got, line.ID).Error; err != nil {
		t.Fatalf("读明细失败: %v", err)
	}
	if got.WarehouseName != "成品仓" || got.LocationName != "硅油成品罐A" {
		t.Fatalf("应按 ID 补齐名称，实际 %q / %q", got.WarehouseName, got.LocationName)
	}
	if got.WarehouseID != wh.ID || got.LocationID != locA.ID {
		t.Fatalf("老单据库存目标不应改变，实际 %d/%d", got.WarehouseID, got.LocationID)
	}
}
