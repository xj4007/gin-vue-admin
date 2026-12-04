package service

import (
	"math"
	"strconv"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 计划达成率的分子和分母必须是同一批工单。
// 线上曾出现 265%：分母是「区间内开工工单的计划量」，分子却是「区间内全部入库产出」，
// 上个月开工、这个月才入库的产出也被算了进去。
// 现在区间内完工的工单也并入同一批：它们的计划和产出一起算，不会只算产出不算计划。
func TestProductionAchieveRateUsesSameOrderCohort(t *testing.T) {
	setupSimulationDB(t)
	db := global.GVA_DB
	mat := seedAchieveMaterial(t, db)

	active := seedAchieveOrder(t, db, "WO-ACH-IN", mat.ID, 100, "2026-11-01", model.MfgOrderRunning)
	before := seedAchieveOrder(t, db, "WO-ACH-OUT", mat.ID, 100, "2026-10-01", model.MfgOrderFinished)
	seedAchieveInbound(t, db, active.ID, mat.ID, "2026-11-05", 40)  // 本月开工、仍在产
	seedAchieveInbound(t, db, before.ID, mat.ID, "2026-11-10", 100) // 上月开工、本月完工

	stats, err := GetProductionStats("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("取生产统计失败: %v", err)
	}

	// 两张工单都在同一批：在产 1 张 + 本月完工 1 张
	if stats.PlanQty != 200 {
		t.Errorf("计划量应为在产 + 本月完工工单的合计 200，实际 %v", stats.PlanQty)
	}
	if stats.OutputQty != 140 {
		t.Errorf("区间合格产出期望 140，实际 %v", stats.OutputQty)
	}
	if stats.AchieveQty != 140 {
		t.Errorf("达成产出期望 140，实际 %v", stats.AchieveQty)
	}
	if math.Abs(stats.AchieveRate-0.7) > 1e-9 {
		t.Errorf("达成率期望 0.7，实际 %v", stats.AchieveRate)
	}
	if stats.OrderTotal != 2 || stats.OrderRunning != 1 || stats.OrderFinished != 1 {
		t.Errorf("工单计数不对: total=%d running=%d finished=%d",
			stats.OrderTotal, stats.OrderRunning, stats.OrderFinished)
	}
}

// 区间外完工的旧工单不能算进来，否则分子会掺入旧产出、分母却没有它的计划。
// 平均收率必须按「区间内已完工工单」这一批算：
// 上月开工、本月完工的工单，分子分母都用该工单的全生命周期数据；
// 本月新开工、仍在产的工单不参与，否则会把不同批次的产出/投料错配成 154.9%。
func TestProductionAvgYieldUsesCompletedOrderCohort(t *testing.T) {
	setupSimulationDB(t)
	db := global.GVA_DB
	mat := seedAchieveMaterial(t, db)

	done := seedAchieveOrder(t, db, "WO-YIELD-DONE", mat.ID, 100, "2026-09-01", model.MfgOrderFinished)
	seedAchieveFeed(t, db, done.ID, mat.ID, "2026-11-01", 100)
	seedAchieveInbound(t, db, done.ID, mat.ID, "2026-11-10", 40)
	if err := db.Model(&model.MfgWorkOrder{}).Where("id = ?", done.ID).Update("output_qty", 40).Error; err != nil {
		t.Fatalf("回写工单产出失败: %v", err)
	}

	running := seedAchieveOrder(t, db, "WO-YIELD-RUN", mat.ID, 100, "2026-11-01", model.MfgOrderRunning)
	seedAchieveFeed(t, db, running.ID, mat.ID, "2026-11-02", 50)
	seedAchieveInbound(t, db, running.ID, mat.ID, "2026-11-20", 30)

	stats, err := GetProductionStats("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("取生产统计失败: %v", err)
	}
	if stats.OrderFinished != 1 {
		t.Fatalf("已完工批次期望 1，实际 %d", stats.OrderFinished)
	}
	// 只算已完工的 done 工单：40 / 100 = 0.4；不能把在产 running 的 30/50 混进来
	if math.Abs(stats.AvgYield-0.4) > 1e-9 {
		t.Errorf("平均收率期望 0.4，实际 %v（区间产出 %v / 区间投料 %v）",
			stats.AvgYield, stats.OutputQty, stats.FeedQty)
	}
}

func TestProductionAchieveRateExcludesCompletedOrderOutsideRange(t *testing.T) {
	setupSimulationDB(t)
	db := global.GVA_DB
	mat := seedAchieveMaterial(t, db)

	active := seedAchieveOrder(t, db, "WO-ACH-IN", mat.ID, 100, "2026-11-01", model.MfgOrderRunning)
	before := seedAchieveOrder(t, db, "WO-ACH-OUT", mat.ID, 100, "2026-10-01", model.MfgOrderFinished)
	seedAchieveInbound(t, db, active.ID, mat.ID, "2026-11-05", 40)
	seedAchieveInbound(t, db, before.ID, mat.ID, "2026-10-20", 200) // 上月就完工，不在本区间

	stats, err := GetProductionStats("2026-11-01", "2026-11-30")
	if err != nil {
		t.Fatalf("取生产统计失败: %v", err)
	}
	if stats.PlanQty != 100 || stats.AchieveQty != 40 {
		t.Errorf("旧工单不应计入: plan=%v achieve=%v", stats.PlanQty, stats.AchieveQty)
	}
	if math.Abs(stats.AchieveRate-0.4) > 1e-9 {
		t.Errorf("达成率期望 0.4，实际 %v", stats.AchieveRate)
	}
	if stats.OrderTotal != 1 || stats.OrderFinished != 0 {
		t.Errorf("工单计数不对: total=%d finished=%d", stats.OrderTotal, stats.OrderFinished)
	}
}

// 月初滚动区间会把「上月开工、现在仍在产」的工单甩出区间，
// 达成率突然变 0，和首页「在产 X 张」对不上。当前区间要把在产工单并进来。
func TestProductionStatsIncludesActiveOrdersStartedBeforeRange(t *testing.T) {
	setupSimulationDB(t)
	db := global.GVA_DB
	mat := seedAchieveMaterial(t, db)

	active := seedAchieveOrder(t, db, "WO-ACH-ACTIVE", mat.ID, 100, "2026-11-01", model.MfgOrderRunning)
	done := seedAchieveOrder(t, db, "WO-ACH-DONE", mat.ID, 100, "2026-11-01", model.MfgOrderFinished)
	seedAchieveInbound(t, db, active.ID, mat.ID, "2026-11-05", 40)
	seedAchieveInbound(t, db, done.ID, mat.ID, "2026-11-10", 100)

	// 12/1 当天：区间 12/1~12/1，11/1 开工的在产工单应被并入；已完成工单不并入
	stats, err := getProductionStats("2026-12-01", "2026-12-01", "2026-12-01")
	if err != nil {
		t.Fatalf("取生产统计失败: %v", err)
	}
	if stats.PlanQty != 100 {
		t.Errorf("在产工单应计入计划量，期望 100，实际 %v", stats.PlanQty)
	}
	if stats.AchieveQty != 40 {
		t.Errorf("在产工单的入库产出应计入达成率，期望 40，实际 %v", stats.AchieveQty)
	}
	if stats.OrderTotal != 1 || stats.OrderRunning != 1 || stats.OrderFinished != 0 {
		t.Errorf("工单计数不对: total=%d running=%d finished=%d", stats.OrderTotal, stats.OrderRunning, stats.OrderFinished)
	}
	// 12/1 当天没有入库，区间产出仍应为 0
	if stats.OutputQty != 0 {
		t.Errorf("区间合格产出期望 0，实际 %v", stats.OutputQty)
	}
}

// 查历史区间时不能把「现在」的在产状态套进去，否则历史报表会被当前工单污染。
func TestProductionStatsHistoricalRangeExcludesCurrentActiveOrders(t *testing.T) {
	setupSimulationDB(t)
	db := global.GVA_DB
	mat := seedAchieveMaterial(t, db)

	active := seedAchieveOrder(t, db, "WO-ACH-ACTIVE", mat.ID, 100, "2026-11-01", model.MfgOrderRunning)
	seedAchieveInbound(t, db, active.ID, mat.ID, "2026-11-05", 40)

	// today 已经走到 12/2，12/1 的查询属于历史区间：只按开工日/完工日圈定
	stats, err := getProductionStats("2026-12-01", "2026-12-01", "2026-12-02")
	if err != nil {
		t.Fatalf("取生产统计失败: %v", err)
	}
	if stats.PlanQty != 0 || stats.AchieveQty != 0 || stats.OrderTotal != 0 {
		t.Errorf("历史区间不应并入当前在产工单: plan=%v achieve=%v total=%d",
			stats.PlanQty, stats.AchieveQty, stats.OrderTotal)
	}
}

func seedAchieveMaterial(t *testing.T, db *gorm.DB) model.Material {
	t.Helper()
	mat := model.Material{
		Code: "M-ACHIEVE", Name: "达成率测试产品", Category: "成品", Unit: "吨", Status: "启用",
	}
	if err := db.Create(&mat).Error; err != nil {
		t.Fatalf("造物料失败: %v", err)
	}
	return mat
}

func seedAchieveOrder(t *testing.T, db *gorm.DB, code string, productID uint, planQty float64, startDate, status string) model.MfgWorkOrder {
	t.Helper()
	wo := model.MfgWorkOrder{
		Code: code, ProductID: productID, PlanQty: planQty,
		StartDate: startDate, Status: status,
	}
	if err := db.Create(&wo).Error; err != nil {
		t.Fatalf("造工单失败: %v", err)
	}
	return wo
}

func seedAchieveFeed(t *testing.T, db *gorm.DB, orderID, materialID uint, date string, qty float64) {
	t.Helper()
	h := model.MfgFeeding{
		DocFields: model.DocFields{Code: "TL-" + date + "-" + strconv.FormatUint(uint64(orderID), 10), Status: model.DocAudited},
		OrderID:   orderID,
		FeedDate:  date,
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatalf("造投料单失败: %v", err)
	}
	if err := db.Create(&model.MfgFeedingLine{
		FeedingID: h.ID, MaterialID: materialID, ActualQty: qty, Unit: "吨",
	}).Error; err != nil {
		t.Fatalf("造投料明细失败: %v", err)
	}
}

func seedAchieveInbound(t *testing.T, db *gorm.DB, orderID, materialID uint, date string, qty float64) {
	t.Helper()
	suffix := strconv.FormatUint(uint64(orderID), 10)
	h := model.MfgInbound{
		DocFields:   model.DocFields{Code: "RK-" + date + "-" + suffix, Status: model.DocAudited},
		OrderID:     orderID,
		InboundDate: date,
		TotalQty:    qty,
	}
	if err := db.Create(&h).Error; err != nil {
		t.Fatalf("造入库单失败: %v", err)
	}
	if err := db.Create(&model.MfgInboundLine{
		InboundID: h.ID, MaterialID: materialID, Qty: qty, Unit: "吨", BatchNo: "B-" + suffix,
	}).Error; err != nil {
		t.Fatalf("造入库明细失败: %v", err)
	}
}
