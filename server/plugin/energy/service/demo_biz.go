package service

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 全业务演示数据：生产 / 质量 / 设备。
//
// 这三块是「先清空再重建」而不是「空才建」——演示数据要保证好看（合格率、
// 运开率都在正常区间），历史测试残留会让数字很难看。
// 该入口已经用 confirm=yes 做了破坏性操作保护。

// seedDemoMfg 生产：产品 → 计划 → 工单 → 报工
func seedDemoMfg(start time.Time, months int, rnd *rand.Rand) error {
	names := []string{"压缩机壳体", "冷凝器翅片", "定子铁芯", "电磁阀组件", "注塑外壳", "包装纸箱"}
	// 用 Unscoped 硬删除：软删除会留下带 deleted_at 的行，
	// 而 code 是唯一索引，重建时就会撞键。
	if err := hardDelete(&model.MfgReport{}, &model.MfgWorkOrder{}, &model.MfgPlan{}, &model.MfgProduct{}); err != nil {
		return err
	}
	products := make([]model.MfgProduct, 0, len(names))
	for i, n := range names {
		products = append(products, model.MfgProduct{
			Code: fmt.Sprintf("P-%04d", 1001+i), Name: n,
			Spec:     fmt.Sprintf("规格-%d", i+1),
			Unit:     "台",
			Category: model.MfgCategoryProduct,
			StdHours: roundN(0.3+float64(i)*0.15, 2),
		})
	}
	if err := global.GVA_DB.Create(&products).Error; err != nil {
		return err
	}

	for m := 0; m < months; m++ {
		monthStart := start.AddDate(0, m, 0)
		monthEnd := monthStart.AddDate(0, 1, -1)
		if monthStart.After(time.Now()) {
			break
		}
		// 每个月 1 个计划，覆盖当月的 2 张工单
		planQty := float64(1200 + rnd.Intn(800))
		plan := model.MfgPlan{
			Code:      fmt.Sprintf("JH-%s", monthStart.Format("200601")),
			ProductID: products[m%len(products)].ID,
			PlanQty:   planQty,
			StartDate: monthStart.Format("2006-01-02"),
			EndDate:   monthEnd.Format("2006-01-02"),
			Status:    model.MfgPlanDone,
		}
		if err := global.GVA_DB.Create(&plan).Error; err != nil {
			return err
		}

		for k := 0; k < 2; k++ {
			woDate := monthStart.AddDate(0, 0, k*10)
			if woDate.After(time.Now()) {
				break
			}
			qty := roundN(planQty/2, 0)
			wo := model.MfgWorkOrder{
				Code:      fmt.Sprintf("GD-%s-%d", monthStart.Format("200601"), k+1),
				PlanID:    plan.ID,
				ProductID: products[(m+k)%len(products)].ID,
				PlanQty:   qty,
				Team:      []string{"甲班", "乙班"}[k],
				StartDate: woDate.Format("2006-01-02"),
				DueDate:   woDate.AddDate(0, 0, 20).Format("2006-01-02"),
				Status:    model.MfgOrderPending,
			}
			if err := global.GVA_DB.Create(&wo).Error; err != nil {
				return err
			}
			// 3 次报工把工单做完（最后一个月只做一部分，留「生产中」给首页看）
			parts := 3
			per := roundN(qty/float64(parts), 0)
			lastMonth := m == months-1
			reported := 0.0
			for p := 0; p < parts; p++ {
				// 最后一个月少报一份，让工单停在「生产中」，首页才有在产工单可看
				if lastMonth && p == parts-1 {
					break
				}
				good := per
				bad := float64(rnd.Intn(4))
				// 夹紧到计划数量内：正式接口也有这条约束，演示数据不能破例
				if reported+good+bad > qty {
					good = qty - reported - bad
					if good < 0 {
						good, bad = 0, qty-reported
					}
				}
				reported += good + bad
				repDate := woDate.AddDate(0, 0, p*7)
				if repDate.After(time.Now()) {
					break
				}
				rep := model.MfgReport{
					WorkOrderID: wo.ID,
					ReportDate:  repDate.Format("2006-01-02"),
					GoodQty:     good,
					BadQty:      bad,
					Hours:       roundN(good*0.3, 1),
					Operator:    []string{"张三", "李四", "王五"}[rnd.Intn(3)],
				}
				if err := global.GVA_DB.Create(&rep).Error; err != nil {
					return err
				}
			}
			// 按报工明细回写工单进度与状态（复用正式逻辑，保证口径一致）
			if err := refreshOrderProgress(global.GVA_DB, wo.ID, ""); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedDemoQa 质量：检验项 → 检验单 → 明细（实测值大多在规格内，合格率好看）
func seedDemoQa(start time.Time, months int, rnd *rand.Rand) error {
	if err := hardDelete(&model.QaInspectionDetail{}, &model.QaInspection{}, &model.QaItem{}); err != nil {
		return err
	}
	var products []model.MfgProduct
	if err := global.GVA_DB.Order("id asc").Limit(2).Find(&products).Error; err != nil {
		return err
	}
	if len(products) == 0 {
		return nil
	}

	items := []model.QaItem{
		{Code: "QI-001", Name: "轴径", ProductID: products[0].ID, Stage: model.QaStageFinal, Unit: "mm", Target: 10, LowerLimit: 9.7, UpperLimit: 10.3, Method: "测量"},
		{Code: "QI-002", Name: "长度", ProductID: products[0].ID, Stage: model.QaStageFinal, Unit: "mm", Target: 50, LowerLimit: 49.5, UpperLimit: 50.5, Method: "测量"},
		{Code: "QI-003", Name: "来料厚度", ProductID: products[1].ID, Stage: model.QaStageIncoming, Unit: "mm", Target: 2, LowerLimit: 1.9, UpperLimit: 2.1, Method: "测量"},
	}
	yes := true
	for i := range items {
		items[i].HasLimit = &yes
	}
	if err := global.GVA_DB.Create(&items).Error; err != nil {
		return err
	}

	for m := 0; m < months; m++ {
		monthStart := start.AddDate(0, m, 0)
		if monthStart.After(time.Now()) {
			break
		}
		for _, stage := range []string{model.QaStageIncoming, model.QaStageFinal} {
			d := monthStart.AddDate(0, 0, 5+rnd.Intn(15))
			if d.After(time.Now()) {
				d = time.Now()
			}
			sample := 20.0
			qualified := sample // 默认全合格
			if rnd.Intn(20) == 0 {
				qualified = sample - 1 // 约 5% 的批次抽到不良品
			}
			inspect := model.QaInspection{
				Code:         fmt.Sprintf("JY-%s-%s", d.Format("200601"), map[bool]string{true: "I", false: "F"}[stage == model.QaStageIncoming]),
				Stage:        stage,
				ProductID:    products[0].ID,
				BatchNo:      fmt.Sprintf("B%s", d.Format("20060102")),
				InspectDate:  d.Format("2006-01-02"),
				InspectQty:   200,
				SampleQty:    sample,
				QualifiedQty: qualified,
				Inspector:    "李检",
			}
			if stage == model.QaStageIncoming {
				inspect.Supplier = []string{"华鑫金属", "恒达电子", "永昌塑胶"}[rnd.Intn(3)]
				inspect.ProductID = products[1].ID
			}
			inspect.Result = model.QaResultPass
			if qualified < sample {
				inspect.Result = model.QaResultFail
			}
			if err := global.GVA_DB.Create(&inspect).Error; err != nil {
				return err
			}

			// 每个检验单录 5 个实测值：约 1 个偶然偏出规格，SPC 才有话可说
			item := items[0]
			if stage == model.QaStageIncoming {
				item = items[2]
			}
			for v := 0; v < 5; v++ {
				center := (item.LowerLimit + item.UpperLimit) / 2
				half := (item.UpperLimit - item.LowerLimit) / 2
				measured := center + (rnd.Float64()-0.5)*half*1.4
				detail := model.QaInspectionDetail{
					InspectionID: inspect.ID, ItemID: item.ID, Measured: roundN(measured, 3),
				}
				if measured > item.UpperLimit || measured < item.LowerLimit {
					detail.Judge = model.QaResultFail
				} else {
					detail.Judge = model.QaResultPass
				}
				if err := global.GVA_DB.Create(&detail).Error; err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// seedDemoDev 设备：台账 → 状态流水 → 维保计划/记录 → 维修单
func seedDemoDev(start time.Time, months int, rnd *rand.Rand) error {
	if err := hardDelete(&model.DevStatusLog{}, &model.DevMaintainRecord{}, &model.DevMaintainPlan{}, &model.DevRepairOrder{}); err != nil {
		return err
	}

	specs := []struct {
		code, name, typ, vendor, model, status string
		power                                  float64
	}{
		{"EQ-001", "定子绕线机", "生产设备", "西门子", "S7-1200", model.DevStatusRunning, 45},
		{"EQ-002", "翅片生产线", "生产设备", "松下", "FP-XH", model.DevStatusRunning, 80},
		{"EQ-003", "钣金冲床", "生产设备", "扬力", "J23-80", model.DevStatusRunning, 55},
		{"EQ-004", "冷媒加注机", "生产设备", "爱发科", "AC-200", model.DevStatusIdle, 35},
		{"EQ-005", "真空检漏机", "检测设备", "英福康", "UL-1000", model.DevStatusRunning, 25},
		{"EQ-006", "空压机", "动力设备", "阿特拉斯", "GA-75", model.DevStatusRunning, 75},
		{"EQ-007", "中央空调", "暖通设备", "格力", "GMV-500", model.DevStatusRepair, 120},
		{"EQ-008", "照明系统", "照明设备", "-", "-", model.DevStatusRunning, 25},
	}
	var areas []model.Area
	if err := global.GVA_DB.Order("id asc").Limit(3).Find(&areas).Error; err != nil {
		return err
	}
	areaID := func(i int) uint {
		if len(areas) == 0 {
			return 0
		}
		return areas[i%len(areas)].ID
	}

	devices := make([]model.Device, 0, len(specs))
	for i, s := range specs {
		devices = append(devices, model.Device{
			Code: s.code, Name: s.name, DeviceType: s.typ,
			AreaID: areaID(i), RatedPower: s.power, Status: s.status,
			Vendor: s.vendor, Model: s.model,
			SerialNo:       fmt.Sprintf("SN%04d", 20250001+i),
			CommissionDate: start.AddDate(0, -6, 0).Format("2006-01-02"),
			Location:       fmt.Sprintf("%s车间", []string{"A", "B", "C"}[i%3]),
			MaintainCycle:  30,
		})
	}
	// 先清掉旧的演示设备。必须 Unscoped 硬删除：软删除的行还在，
	// 而 code 是唯一索引，重跑演示就会撞键。
	if err := global.GVA_DB.Unscoped().Where("code LIKE ?", "EQ-%").Delete(&model.Device{}).Error; err != nil {
		return err
	}
	if err := global.GVA_DB.Create(&devices).Error; err != nil {
		return err
	}

	// 状态流水：按真实的每日开停循环生成。
	//
	// 早期版本是「每 2 天随机切一次状态、多数时间保持运行」，等价于设备 24 小时不停机，
	// 结果是功率模型算出的能耗是总表的 1.7 倍、校准系数掉到 0.57 一直报「数据异常」。
	// 现场设备每天开机、下班待机，就按这个来造。
	now := time.Now()
	weekday := func(d time.Time) bool {
		wd := d.Weekday()
		return wd != time.Saturday && wd != time.Sunday
	}
	var plan [][2]string // [开机时间, 停机时间]
	for _, dev := range devices {
		// 按设备类型给不同班制，动力/照明比生产设备开得久
		switch dev.DeviceType {
		case "动力设备":
			plan = [][2]string{{"07:00", "21:00"}}
		case "暖通设备":
			plan = [][2]string{{"08:00", "19:00"}}
		case "照明设备":
			plan = [][2]string{{"07:00", "20:00"}}
		default:
			plan = [][2]string{{"08:00", "18:00"}}
		}
		runStart, runEnd := plan[0][0], plan[0][1]

		// 窗口起点前的初始状态：让运开率从窗口第一天就能算
		startAt := now.AddDate(0, 0, -31)
		if err := global.GVA_DB.Create(&model.DevStatusLog{
			DeviceID: dev.ID, FromStatus: "", ToStatus: model.DevStatusIdle,
			ChangedAt: startAt.Format("2006-01-02") + " " + runEnd + ":00",
			Operator:  "系统初始化",
		}).Error; err != nil {
			return err
		}

		// 最近 30 天：工作日按班制开停，周末停产
		for d := 1; d <= 30; d++ {
			day := now.AddDate(0, 0, -31+d)
			if !weekday(day) {
				continue
			}
			if err := global.GVA_DB.Create(&model.DevStatusLog{
				DeviceID: dev.ID, FromStatus: model.DevStatusIdle, ToStatus: model.DevStatusRunning,
				ChangedAt: day.Format("2006-01-02") + " " + runStart + ":00",
				Operator:  []string{"王师傅", "李师傅"}[rnd.Intn(2)],
			}).Error; err != nil {
				return err
			}
			if err := global.GVA_DB.Create(&model.DevStatusLog{
				DeviceID: dev.ID, FromStatus: model.DevStatusRunning, ToStatus: model.DevStatusIdle,
				ChangedAt: day.Format("2006-01-02") + " " + runEnd + ":00",
				Operator:  []string{"王师傅", "李师傅"}[rnd.Intn(2)],
			}).Error; err != nil {
				return err
			}
		}

		// 少量故障记录，让故障时长和维修单对得上
		if rnd.Intn(3) == 0 {
			fd := now.AddDate(0, 0, -(3 + rnd.Intn(20)))
			if err := global.GVA_DB.Create(&model.DevStatusLog{
				DeviceID: dev.ID, FromStatus: model.DevStatusRunning, ToStatus: model.DevStatusFault,
				ChangedAt: fd.Format("2006-01-02") + " 10:00:00",
				Operator:  "张三", Remark: "运行中提醒",
			}).Error; err != nil {
				return err
			}
			if err := global.GVA_DB.Create(&model.DevStatusLog{
				DeviceID: dev.ID, FromStatus: model.DevStatusFault, ToStatus: model.DevStatusRunning,
				ChangedAt: fd.Format("2006-01-02") + " 14:00:00",
				Operator:  "李师傅", Remark: "修复后恢复",
			}).Error; err != nil {
				return err
			}
		}

		// 结尾恢复到设备当前状态
		if err := global.GVA_DB.Create(&model.DevStatusLog{
			DeviceID: dev.ID, FromStatus: "", ToStatus: dev.Status,
			ChangedAt: now.AddDate(0, 0, -1).Format("2006-01-02") + " 09:00:00",
			Operator:  "系统初始化",
		}).Error; err != nil {
			return err
		}
	}

	// 维保计划 + 记录
	for i := 0; i < 4 && i < len(devices); i++ {
		last := now.AddDate(0, 0, -(30 + rnd.Intn(90)))
		plan := model.DevMaintainPlan{
			Code:      fmt.Sprintf("WB-%04d", 1001+i),
			Name:      fmt.Sprintf("%s 月度保养", devices[i].Name),
			DeviceID:  devices[i].ID,
			CycleDays: 30 + i*30,
			LastDate:  last.Format("2006-01-02"),
			NextDate:  nextMaintainDate(last.Format("2006-01-02"), 30+i*30),
			Owner:     "王师傅",
			Content:   "润滑、紧固、清洁、精度校验",
			Status:    model.MaintPending,
		}
		if err := global.GVA_DB.Create(&plan).Error; err != nil {
			return err
		}
		if err := global.GVA_DB.Create(&model.DevMaintainRecord{
			PlanID: plan.ID, DeviceID: devices[i].ID,
			ExecuteDate: last.Format("2006-01-02"), Executor: "王师傅",
			Result: "正常", Cost: float64Ptr(float64(300 + rnd.Intn(900))),
			Content: "按计划完成保养",
		}).Error; err != nil {
			return err
		}
	}

	// 维修单：近 3 个月
	faults := []string{"主轴异响", "液压漏油", "传感器失效", "皮带打滑", "控制板异常", "轴承过热"}
	for i := 0; i < 8; i++ {
		dev := devices[rnd.Intn(len(devices))]
		day := now.AddDate(0, -rnd.Intn(3), -rnd.Intn(28))
		down := 60 + rnd.Intn(300)
		order := model.DevRepairOrder{
			Code:       fmt.Sprintf("WX-%04d", 2001+i),
			DeviceID:   dev.ID,
			ReportAt:   day.Format("2006-01-02") + " 09:00",
			Reporter:   "张三",
			FaultType:  []string{"机械故障", "电气故障", "液压故障"}[rnd.Intn(3)],
			FaultDesc:  faults[rnd.Intn(len(faults))],
			FaultCause: "长期运行部件磨损",
			Solution:   "更换备件并重新调试",
			Repairer:   "李师傅",
			Status:     model.RepairFixed,
			Cost:       float64(500 + rnd.Intn(4000)),
		}
		order.FixedAt = day.Add(time.Duration(down) * time.Minute).Format("2006-01-02 15:04")
		order.DownMinutes = down
		if err := global.GVA_DB.Create(&order).Error; err != nil {
			return err
		}
	}
	return nil
}

// hardDelete 清空指定表的全部行（含已软删除的行）。
// 演示数据要反复重建，软删除残留会撞唯一索引，所以这里用 Unscoped 物理删除。
func hardDelete(models ...any) error {
	for _, m := range models {
		if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(m).Error; err != nil {
			return fmt.Errorf("清空演示数据失败(%T): %w", m, err)
		}
	}
	return nil
}
