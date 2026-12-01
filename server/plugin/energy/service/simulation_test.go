package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

func TestValidateSimulationRange(t *testing.T) {
	today := time.Now()
	validEnd := today.Format("2006-01-02")
	validStart := today.AddDate(0, -2, 0).Format("2006-01-02")

	if _, err := ParseSimulationRange(validStart, validEnd); err != nil {
		t.Fatalf("合法区间不应报错: %v", err)
	}
	cases := []struct {
		name         string
		start, end   string
		wantErr      bool
	}{
		{"开始晚于结束", validEnd, validStart, true},
		{"结束在未来", validStart, today.AddDate(0, 0, 1).Format("2006-01-02"), true},
		{"格式错误", "2026/01/01", validEnd, true},
		{"超过24个月", today.AddDate(-2, -1, 0).Format("2006-01-02"), validEnd, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseSimulationRange(c.start, c.end)
			if c.wantErr && err == nil {
				t.Fatalf("期望报错，实际通过")
			}
			if !c.wantErr && err != nil {
				t.Fatalf("不应报错: %v", err)
			}
		})
	}
}

func TestSimulationPeriods(t *testing.T) {
	start := time.Date(2025, 12, 15, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 2, 10, 0, 0, 0, 0, time.Local)
	r := &SimulationRange{Start: start, End: end}
	r.Days = int(end.Sub(start).Hours()/24) + 1
	ps := simulationPeriods(r)
	if len(ps) != 3 {
		t.Fatalf("跨 3 个自然月应切 3 段，实际 %d", len(ps))
	}
	if !ps[0].Start.Equal(start) || !ps[len(ps)-1].End.Equal(end) {
		t.Fatalf("首尾裁剪不正确: %+v ~ %+v", ps[0], ps[len(ps)-1])
	}
	for _, p := range ps {
		if p.Start.After(p.End) {
			t.Fatalf("片段起止倒置: %+v", p)
		}
	}
}

func setupSimulationDB(t *testing.T) {
	t.Helper()
	db := setupImportDB(t)
	if err := db.AutoMigrate(
		&model.Material{}, &model.MaterialSupplier{}, &model.Supplier{}, &model.Customer{},
		&model.Warehouse{}, &model.Location{}, &model.Bom{}, &model.BomLine{},
		&model.Route{}, &model.RouteStep{}, &model.Team{}, &model.Unit{},
		&model.Stock{}, &model.StockLog{}, &model.Weighbridge{},
		&model.PurOrder{}, &model.PurOrderLine{},
		&model.PurReceiptNotice{}, &model.PurReceiptNoticeLine{},
		&model.PurInbound{}, &model.PurInboundLine{},
		&model.PurReturn{}, &model.PurReturnLine{},
		&model.SalOrder{}, &model.SalOrderLine{},
		&model.SalDeliveryNotice{}, &model.SalDeliveryNoticeLine{},
		&model.SalOutbound{}, &model.SalOutboundLine{},
		&model.SalReturn{}, &model.SalReturnLine{},
		&model.MfgFeeding{}, &model.MfgFeedingLine{},
		&model.MfgInbound{}, &model.MfgInboundLine{},
		&model.MfgRequisition{}, &model.MfgRequisitionLine{},
		&model.MfgReturn{}, &model.MfgReturnLine{},
		&model.MfgByproduct{}, &model.BatchCost{},
		&model.QaInspectionLine{}, &model.QaSample{},
	); err != nil {
		t.Fatalf("建模拟数据表失败: %v", err)
	}
}

func TestGenerateSimulationEndToEnd(t *testing.T) {
	setupSimulationDB(t)

	end := time.Now().AddDate(0, 0, -10)
	start := end.AddDate(0, 0, -45)
	res, err := GenerateSimulationRange(start, end, 20261101, true)
	if err != nil {
		t.Fatalf("生成模拟数据失败: %v", err)
	}
	if res.SkippedBatches > 0 {
		t.Logf("跳过批次: %d, 警告: %v", res.SkippedBatches, res.Warnings)
	}

	want := map[string]string{
		"plans": "生产计划", "workOrders": "生产工单", "requisitions": "领料单",
		"feedings": "投料单", "reports": "工单报工", "mfgInbounds": "生产入库单",
		"byproducts": "联副产品", "qaIncoming": "来料检验", "qaFinal": "成品检验",
		"qaDetails": "检验明细", "energyRows": "能源日用量", "pvRows": "光伏日数据",
		"devStatusLogs": "设备状态流水", "repairs": "设备维修", "batchCosts": "批次成本",
	}
	got := map[string]int64{}
	for _, c := range res.Counts {
		got[c.Key] = c.Count
		t.Logf("%-8s %-10s %d", c.Group, c.Label, c.Count)
	}
	for key, label := range want {
		if got[key] == 0 {
			t.Errorf("%s（%s）没有生成数据", label, key)
		}
	}

	startStr := start.Format("2006-01-02")
	endStr := end.Format("2006-01-02")
	var outOfRange int64
	db := global.GVA_DB
	db.Model(&model.EnergyDaily{}).
		Where("stat_date < ? OR stat_date > ?", startStr, endStr).
		Count(&outOfRange)
	if outOfRange != 0 {
		t.Errorf("能源数据有 %d 行超出区间", outOfRange)
	}
	db.Model(&model.MfgWorkOrder{}).
		Where("start_date < ? OR start_date > ?", startStr, endStr).
		Count(&outOfRange)
	if outOfRange != 0 {
		t.Errorf("工单有 %d 行超出区间", outOfRange)
	}

	var neg int64
	db.Model(&model.Stock{}).Where("qty < 0").Count(&neg)
	if neg != 0 {
		t.Errorf("库存出现 %d 行负数", neg)
	}

	var mismatch int64
	db.Raw(`SELECT COUNT(*) FROM mfg_work_order w
		WHERE w.deleted_at IS NULL AND ABS(w.done_qty - (
			SELECT COALESCE(SUM(r.good_qty + r.bad_qty), 0)
			FROM mfg_report r WHERE r.work_order_id = w.id AND r.deleted_at IS NULL
		)) > 0.01`).Scan(&mismatch)
	if mismatch != 0 {
		type row struct {
			ID      uint
			Code    string
			Done    float64
			Report  float64
			Status  string
		}
		var rows []row
		db.Raw(`SELECT w.id, w.code, w.done_qty AS done, w.status,
			COALESCE((SELECT SUM(r.good_qty+r.bad_qty) FROM mfg_report r WHERE r.work_order_id=w.id),0) AS report
			FROM mfg_work_order w WHERE w.deleted_at IS NULL`).Scan(&rows)
		for _, r := range rows {
			if r.Done != r.Report {
				t.Logf("不一致: %+v", r)
			}
		}
		t.Errorf("工单完成量与报工合计不一致: %d 行", mismatch)
	}
}

func TestGenerateSimulationDeterministicAndPreservesMasters(t *testing.T) {
	setupSimulationDB(t)
	end := time.Now().AddDate(0, 0, -20)
	start := end.AddDate(0, 0, -35)

	if _, err := GenerateSimulationRange(start, end, 20261101, false); err != nil {
		t.Fatalf("第一次生成失败: %v", err)
	}
	var matBefore, devBefore int64
	global.GVA_DB.Model(&model.Material{}).Count(&matBefore)
	global.GVA_DB.Model(&model.Device{}).Count(&devBefore)

	probe := start.AddDate(0, 0, 5).Format("2006-01-02")
	var first model.EnergyDaily
	if err := global.GVA_DB.Where("stat_date = ? AND energy_type = ? AND area_id = 0", probe, model.EnergyElectricity).
		First(&first).Error; err != nil {
		t.Fatalf("第一次没有能源数据: %v", err)
	}

	if _, err := GenerateSimulationRange(start, end, 20261101, false); err != nil {
		t.Fatalf("第二次生成失败: %v", err)
	}
	var second model.EnergyDaily
	if err := global.GVA_DB.Where("stat_date = ? AND energy_type = ? AND area_id = 0", probe, model.EnergyElectricity).
		First(&second).Error; err != nil {
		t.Fatalf("第二次没有能源数据: %v", err)
	}
	if first.UsageAmount != second.UsageAmount {
		t.Errorf("同 seed 重跑能源用量应一致：%v vs %v", first.UsageAmount, second.UsageAmount)
	}
	var matAfter, devAfter int64
	global.GVA_DB.Model(&model.Material{}).Count(&matAfter)
	global.GVA_DB.Model(&model.Device{}).Count(&devAfter)
	if matAfter < matBefore {
		t.Errorf("重新生成不应减少物料主数据：%d -> %d", matBefore, matAfter)
	}
	if devAfter < devBefore {
		t.Errorf("重新生成不应减少设备台账：%d -> %d", devBefore, devAfter)
	}
}
