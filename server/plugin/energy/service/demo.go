package service

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 演示数据生成。
//
// 甲方模板只给了 10 天数据，做不出同比环比，大屏和报表一半是空的。
// 这里按真实工厂的用能规律造 24 个月：
//   - 周末产量下降 → 用能 ×0.75
//   - 夏季（6-9 月）空调/制冷 → ×1.15，冬季（12-2 月）采暖 → ×1.10
//   - 光伏发电跟随日照季节曲线，自用最多占用电量 60%，余量上网
//   - 故意留几天超阈值，让提醒中心有东西可看
//
// 随机数固定种子，重复执行结果一致；按「日期 + 能源」upsert，可反复跑。

// DemoResult 生成结果
type DemoResult struct {
	Months     int      `json:"months"`
	Days       int      `json:"days"`
	EnergyRows int      `json:"energyRows"`
	PvRows     int      `json:"pvRows"`
	PeakDays   []string `json:"peakDays"`
	PvCapacity float64  `json:"pvCapacity"`
}

// 每月每 kW 装机的日发电量（kWh/kW·天），大致对应华东地区日照
var demoIrradiance = [13]float64{0, 1.1, 1.5, 2.4, 3.0, 3.6, 3.8, 3.9, 3.7, 3.1, 2.4, 1.6, 1.2}

// GenerateDemoData 生成最近 months 个月的演示数据（含当月至今）。
func GenerateDemoData(months int) (*DemoResult, error) {
	if months < 1 || months > 36 {
		return nil, fmt.Errorf("months 取值范围为 1-36")
	}

	today := time.Now()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	start := today.AddDate(0, -(months - 1), 0)
	start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.Local)

	totalDays := int(today.Sub(start).Hours()/24) + 1
	res := &DemoResult{Months: months, Days: totalDays, PeakDays: []string{}}

	// 光伏装机：只算发电类设备，箱变不重复计
	if err := global.GVA_DB.Model(&model.PvDevice{}).
		Where("device_type IN ?", []string{"逆变器", "组件"}).
		Select("COALESCE(SUM(capacity), 0)").Row().Scan(&res.PvCapacity); err != nil {
		return nil, err
	}
	if res.PvCapacity <= 0 {
		// 一台都没有就造一个，否则绿电占比永远是 0，大屏上那块是空的
		var areaID uint
		var firstArea model.Area
		if err := global.GVA_DB.Order("id asc").First(&firstArea).Error; err == nil {
			areaID = firstArea.ID
		}
		pv := model.PvDevice{
			Code: "PV-DEMO", Name: "厂区光伏（演示）", DeviceType: "逆变器",
			Capacity: 800, AreaID: areaID, Remark: "演示数据自动创建",
		}
		if err := global.GVA_DB.Create(&pv).Error; err != nil {
			return nil, err
		}
		res.PvCapacity = 800
	}

	// 演示要能直接看：没有部门/区域 → 排名和 3D 是空的；没有价格 → 费用全是 0
	if err := seedDemoEnterprise(); err != nil {
		return nil, err
	}
	if err := seedDemoOrg(); err != nil {
		return nil, err
	}
	if err := seedDemoPrices(); err != nil {
		return nil, err
	}
	if err := seedDemoAlarms(); err != nil {
		return nil, err
	}

	rnd := rand.New(rand.NewSource(20250101))

	// 故意超阈值的日子：按窗口比例取 3 个点，保证窗口长短都有峰值。
	// 原来写死「第 11/44/79 天」——月初生成 3 个月数据时总天数只有 62 天，
	// 第 79 天根本不存在，第三个峰值永远造不出来，提醒也就只触发两次。
	peakOffsets := map[int]float64{}
	for i, frac := range []float64{0.15, 0.50, 0.85} {
		idx := int(float64(totalDays) * frac)
		if idx >= totalDays {
			idx = totalDays - 1
		}
		peakOffsets[idx] = 6200 + float64(i)*300
	}

	energyRows := make([]model.EnergyDaily, 0, totalDays*4)
	pvRows := make([]model.PvDaily, 0, totalDays)

	for i := 0; i < totalDays; i++ {
		d := start.AddDate(0, 0, i)
		date := d.Format("2006-01-02")
		season := 1.0
		switch month := int(d.Month()); {
		case month >= 6 && month <= 9:
			season = 1.15
		case month == 12 || month <= 2:
			season = 1.10
		}
		weekend := 1.0
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			weekend = 0.75
		}
		noise := func() float64 { return 1 + (rnd.Float64()-0.5)*0.16 }

		electricity := 5000 * season * weekend * noise()
		if v, ok := peakOffsets[i]; ok {
			electricity = v
			res.PeakDays = append(res.PeakDays, date)
		}

		energyRows = append(energyRows,
			model.EnergyDaily{StatDate: date, EnergyType: model.EnergyElectricity, UsageAmount: roundN(electricity, 1)},
			model.EnergyDaily{StatDate: date, EnergyType: model.EnergyWater, UsageAmount: roundN(85*season*weekend*noise(), 1)},
			model.EnergyDaily{StatDate: date, EnergyType: model.EnergyGas, UsageAmount: roundN(180*season*weekend*noise(), 1)},
			model.EnergyDaily{StatDate: date, EnergyType: model.EnergyBiomass, UsageAmount: roundN(2.5*weekend*noise(), 2)},
		)

		if res.PvCapacity > 0 {
			gen := res.PvCapacity * demoIrradiance[int(d.Month())] * (1 + (rnd.Float64()-0.5)*0.2)
			gen = roundN(gen, 1)
			self := roundN(gen*0.6, 1)
			if self > electricity*0.6 {
				self = roundN(electricity*0.6, 1)
			}
			pvRows = append(pvRows, model.PvDaily{
				StatDate: date, PvDeviceID: 0,
				Generation: gen, SelfUse: self, ExportAmount: roundN(gen-self, 1),
			})
		}
	}

	saved, err := SaveUsageBatch(energyRows)
	if err != nil {
		return nil, fmt.Errorf("写入用量失败: %w", err)
	}
	res.EnergyRows = saved

	if len(pvRows) > 0 {
		pvSaved, e := SavePvDailyBatch(pvRows)
		if e != nil {
			return nil, fmt.Errorf("写入光伏失败: %w", e)
		}
		res.PvRows = pvSaved
	}

	// 顺手补一套年度 KPI 目标，否则大屏的进度条永远显示「未设置」
	if err := seedDemoTargets(today.Year()); err != nil {
		return nil, err
	}
	// 生产 / 质量 / 设备三块业务数据（否则 BI 和首页那三个分区是空的）
	if err := seedDemoMfg(start, months, rnd); err != nil {
		return nil, fmt.Errorf("生成生产演示数据失败: %w", err)
	}
	if err := seedDemoQa(start, months, rnd); err != nil {
		return nil, fmt.Errorf("生成质量演示数据失败: %w", err)
	}
	if err := seedDemoDev(start, months, rnd); err != nil {
		return nil, fmt.Errorf("生成设备演示数据失败: %w", err)
	}

	// 把工单挂到设备和部门上。
	// 不这么做的话：报工→设备状态校验、报工工时兜底、部门维度产量分析全是空转，
	// 「流程串联」只是页面上的两个按钮而已。
	if err := backfillDemoOrderLinks(); err != nil {
		return nil, fmt.Errorf("回填工单设备失败: %w", err)
	}

	// 最后一步：把总表读数校成与设备功率模型自洽。
	// 必须放在 seedDemoDev 之后，因为要读状态流水和报工工时才能算准设备能耗。
	if err := reconcileDemoElectricity(start, totalDays, peakOffsets, rnd); err != nil {
		return nil, fmt.Errorf("校准演示电量失败: %w", err)
	}
	return res, nil
}

// reconcileDemoElectricity 让总表读数与设备功率模型自洽。
//
// 早期版本把日用电写死成 5000 kWh，而厂区装了 560kW 设备、4 万 m² 建筑，
// 物理模型算出来是 7572 kWh/天——两者差 51%，校准系数 K 永远落在 bad。
// 演示数据本来就是在造一个「真值」，那就该从物理模型造，
// 再叠加季节/周末/随机波动，这样 K 落在 0.95~1.10，置信度才是 green。
func reconcileDemoElectricity(start time.Time, days int, peaks map[int]float64, rnd *rand.Rand) error {
	end := start.AddDate(0, 0, days-1).Format("2006-01-02")
	if _, err := RecalcDeviceEnergy(start.Format("2006-01-02"), end); err != nil {
		return err
	}

	// 每日设备模型能耗
	var devRows []struct {
		D string
		A float64
	}
	if err := global.GVA_DB.Model(&model.DeviceEnergy{}).
		Select("stat_date AS d, SUM(amount) AS a").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?",
			model.EnergyElectricity, start.Format("2006-01-02"), end).
		Group("stat_date").Scan(&devRows).Error; err != nil {
		return err
	}
	devByDay := make(map[string]float64, len(devRows))
	for _, r := range devRows {
		devByDay[r.D] = r.A
	}

	// 区域基础负荷（每天固定）
	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return err
	}
	var baseDaily float64
	for _, a := range areas {
		density := a.LoadDensity
		if density <= 0 {
			density = model.DefaultLoadDensity(a.AreaType)
		}
		baseDaily += a.AreaM2 * density / 1000 * baseLoadHours
	}

	// 按天重写总表电量。
	// 先把每天的基准算出来，再统一处理峰值日：
	// 峰值日如果落在周末，设备运行时长本来就低，单看当天 ×1.7 可能仍低于
	// 工作日的全期均值，提醒演示就会显得“峰值不明显”。这里按非峰值日均值
	// 兜一个下限，保证 3 个峰值日无论落在星期几都显著高于全期平均。
	values := make([]float64, days)
	dates := make([]string, days)
	var nonPeakSum float64
	var nonPeakN int
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i)
		date := d.Format("2006-01-02")
		dates[i] = date

		season := 1.0
		switch month := int(d.Month()); {
		case month >= 6 && month <= 9:
			season = 1.06
		case month == 12 || month <= 2:
			season = 1.04
		}
		weekend := 1.0
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			weekend = 0.88
		}

		v := (devByDay[date] + baseDaily) * season * weekend * (1 + (rnd.Float64()-0.5)*0.12)
		if _, ok := peaks[i]; !ok {
			nonPeakSum += v
			nonPeakN++
		}
		values[i] = v
	}
	var nonPeakAvg float64
	if nonPeakN > 0 {
		nonPeakAvg = nonPeakSum / float64(nonPeakN)
	}
	for i := range values {
		if _, ok := peaks[i]; ok {
			// 峰值日至少是非峰值日均值的 1.5 倍；同时保留 1.7 倍当天基准
			if floor := nonPeakAvg * 1.5; values[i] < floor {
				values[i] = floor
			}
		}
		if err := global.GVA_DB.Model(&model.EnergyDaily{}).
			Where("stat_date = ? AND energy_type = ?", dates[i], model.EnergyElectricity).
			Update("usage_amount", roundN(values[i], 1)).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedDemoTargets 按演示数据量级给一版年度目标（已存在则不覆盖）
func seedDemoTargets(year int) error {
	var cnt int64
	if err := global.GVA_DB.Model(&model.KpiTarget{}).Where("year = ?", year).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	targets := []model.KpiTarget{
		{Year: year, Month: 0, TargetType: "总能耗", TargetValue: 2400, Unit: "tce"},
		{Year: year, Month: 0, TargetType: "用电量", TargetValue: 1900000, Unit: "kWh"},
		{Year: year, Month: 0, TargetType: "用水量", TargetValue: 32000, Unit: "吨"},
	}
	return global.GVA_DB.Create(&targets).Error
}

// seedDemoOrg 没有部门/区域时补一套演示组织（对齐甲方模板里的结构，看着眼熟）。
func seedDemoOrg() error {
	var deptCnt int64
	if err := global.GVA_DB.Model(&model.Department{}).Count(&deptCnt).Error; err != nil {
		return err
	}
	if deptCnt == 0 {
		depts := []model.Department{
			{Code: "DEPT001", Name: "生产部", ShortCode: "PROD", LeaderName: "王经理", Sort: 1},
			{Code: "DEPT002", Name: "行政部", ShortCode: "ADMIN", LeaderName: "刘主任", Sort: 2},
			{Code: "DEPT003", Name: "物流部", ShortCode: "LOG", LeaderName: "孙经理", Sort: 3},
			{Code: "DEPT004", Name: "设备部", ShortCode: "EQUIP", LeaderName: "吴经理", Sort: 4},
		}
		if err := global.GVA_DB.Create(&depts).Error; err != nil {
			return err
		}
	}
	var areaCnt int64
	if err := global.GVA_DB.Model(&model.Area{}).Count(&areaCnt).Error; err != nil {
		return err
	}
	if areaCnt > 0 {
		return nil
	}
	var depts []model.Department
	if err := global.GVA_DB.Order("sort asc").Find(&depts).Error; err != nil {
		return err
	}
	byName := map[string]uint{}
	for _, d := range depts {
		byName[d.Name] = d.ID
	}
	areas := []model.Area{
		{Code: "AREA001", Name: "A号厂房", DeptID: byName["生产部"], AreaM2: 15000, AreaType: "生产车间", Floors: 1},
		{Code: "AREA002", Name: "B号厂房", DeptID: byName["生产部"], AreaM2: 12000, AreaType: "生产车间", Floors: 2},
		{Code: "AREA003", Name: "办公楼", DeptID: byName["行政部"], AreaM2: 5000, AreaType: "办公", Floors: 5},
		{Code: "AREA004", Name: "A仓库", DeptID: byName["物流部"], AreaM2: 6000, AreaType: "仓储", Floors: 1},
		{Code: "AREA005", Name: "动力站", DeptID: byName["设备部"], AreaM2: 3000, AreaType: "动力", Floors: 1},
		{Code: "AREA006", Name: "实验楼", DeptID: byName["设备部"], AreaM2: 4000, AreaType: "实验", Floors: 3},
	}
	return global.GVA_DB.Create(&areas).Error
}

// seedDemoPrices 没有价格方案时补一套，否则「费用」相关指标全是 0。
func seedDemoPrices() error {
	var cnt int64
	if err := global.GVA_DB.Model(&model.EnergyPrice{}).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	prices := []model.EnergyPrice{
		{Code: "PRICE001", Name: "用电价格方案", EnergyType: model.EnergyElectricity, PriceType: "复费率", Price: 0, Unit: "元/kWh", EffectiveDate: "1970-01-01"},
		{Code: "PRICE002", Name: "用水价格方案", EnergyType: model.EnergyWater, PriceType: "单一费率", Price: 4.5, Unit: "元/吨", EffectiveDate: "1970-01-01"},
		{Code: "PRICE003", Name: "天然气价格方案", EnergyType: model.EnergyGas, PriceType: "单一费率", Price: 3.8, Unit: "元/m³", EffectiveDate: "1970-01-01"},
		{Code: "PRICE004", Name: "生物质价格方案", EnergyType: model.EnergyBiomass, PriceType: "单一费率", Price: 600, Unit: "元/吨", EffectiveDate: "1970-01-01"},
	}
	if err := global.GVA_DB.Create(&prices).Error; err != nil {
		return err
	}
	// 电的分时时段沿用甲方模板
	periods := []model.PricePeriod{
		{PeriodType: "尖峰", StartTime: "11:00", EndTime: "12:00", Price: 0.85},
		{PeriodType: "尖峰", StartTime: "17:00", EndTime: "18:00", Price: 0.85},
		{PeriodType: "高峰", StartTime: "08:00", EndTime: "11:00", Price: 0.72},
		{PeriodType: "高峰", StartTime: "12:00", EndTime: "17:00", Price: 0.72},
		{PeriodType: "高峰", StartTime: "18:00", EndTime: "21:00", Price: 0.72},
		{PeriodType: "平段", StartTime: "07:00", EndTime: "08:00", Price: 0.55},
		{PeriodType: "平段", StartTime: "21:00", EndTime: "23:00", Price: 0.55},
		{PeriodType: "谷段", StartTime: "23:00", EndTime: "07:00", Price: 0.32},
	}
	for i := range periods {
		periods[i].PriceID = prices[0].ID
	}
	return global.GVA_DB.Create(&periods).Error
}

// seedDemoAlarms 没有提醒规则时补一套（对齐甲方模板的阈值）。
// 设备异常类故意保留但停用 —— 它们当前没有数据源，用来演示「未接入数据源」的占位状态。
func seedDemoAlarms() error {
	var cnt int64
	if err := global.GVA_DB.Model(&model.AlarmRule{}).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	on, off := true, false
	rules := []model.AlarmRule{
		{Name: "用电超标-日用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
			StatCycle: "日", ThresholdType: "上限", ThresholdValue: 5000, Unit: "kWh", Level: "重要", Enabled: &on},
		{Name: "用电超标-月用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyElectricity,
			StatCycle: "月", ThresholdType: "上限", ThresholdValue: 150000, Unit: "kWh", Level: "重要", Enabled: &on},
		{Name: "用水超标-日用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyWater,
			StatCycle: "日", ThresholdType: "上限", ThresholdValue: 100, Unit: "吨", Level: "一般", Enabled: &on},
		{Name: "用水超标-月用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyWater,
			StatCycle: "月", ThresholdType: "上限", ThresholdValue: 3000, Unit: "吨", Level: "一般", Enabled: &on},
		{Name: "用气超标-日用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyGas,
			StatCycle: "日", ThresholdType: "上限", ThresholdValue: 200, Unit: "m³", Level: "一般", Enabled: &on},
		{Name: "用气超标-月用量上限", RuleType: model.AlarmUsage, EnergyType: model.EnergyGas,
			StatCycle: "月", ThresholdType: "上限", ThresholdValue: 6000, Unit: "m³", Level: "一般", Enabled: &on},
		{Name: "功率因数过低", RuleType: model.AlarmDevice, StatCycle: "日",
			ThresholdType: "下限", ThresholdValue: 0.85, Unit: "-", Level: "主要", Enabled: &off,
			Remark: "设备异常类暂无数据源"},
		{Name: "电压异常-上限", RuleType: model.AlarmDevice, StatCycle: "日",
			ThresholdType: "上限", ThresholdValue: 242, Unit: "V", Level: "重要", Enabled: &off,
			Remark: "设备异常类暂无数据源"},
		{Name: "电压异常-下限", RuleType: model.AlarmDevice, StatCycle: "日",
			ThresholdType: "下限", ThresholdValue: 198, Unit: "V", Level: "重要", Enabled: &off,
			Remark: "设备异常类暂无数据源"},
		{Name: "电流过载", RuleType: model.AlarmDevice, StatCycle: "日",
			ThresholdType: "上限", ThresholdValue: 100, Unit: "A", Level: "紧急", Enabled: &off,
			Remark: "设备异常类暂无数据源"},
	}
	return global.GVA_DB.Create(&rules).Error
}

// seedDemoEnterprise 没有企业档案时补一条。
// 不补的话「单位面积能耗」「人均能耗」两个 KPI 没有分母，大屏上永远是 0。
func seedDemoEnterprise() error {
	var cnt int64
	if err := global.GVA_DB.Model(&model.Enterprise{}).Count(&cnt).Error; err != nil {
		return err
	}
	if cnt > 0 {
		return nil
	}
	e := model.Enterprise{
		Name: "演示制造有限公司", Industry: "制造业-电气机械", Scale: "中型",
		EmployeeCount: 320, ContactName: "林凯", ContactTitle: "能源管理专员",
		ContactPhone: "13800138001", ContactEmail: "linkai@example.com",
		VoltageLevel: 10, TransformerCount: 4, InstalledCapacity: 3200, RunningCapacity: 2500,
		TotalArea: 30000, WorkshopArea: 27000, OfficeArea: 5000, StorageArea: 11000,
	}
	return global.GVA_DB.Create(&e).Error
}

// backfillDemoOrderLinks 给演示工单补上设备与部门，并让计划也带上部门。
// 必须在 seedDemoDev 之后调用：设备是那一步才建出来的。
func backfillDemoOrderLinks() error {
	var devs []model.Device
	if err := global.GVA_DB.Where("device_type = ?", "生产设备").
		Order("id asc").Find(&devs).Error; err != nil {
		return err
	}
	if len(devs) == 0 {
		return nil
	}
	// 设备没直接挂部门时，从所属区域反查
	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return err
	}
	areaDept := make(map[uint]uint, len(areas))
	for _, a := range areas {
		areaDept[a.ID] = a.DeptID
	}
	devDept := make(map[uint]uint, len(devs))
	for _, d := range devs {
		if d.DeptID > 0 {
			devDept[d.ID] = d.DeptID
		} else {
			devDept[d.ID] = areaDept[d.AreaID]
		}
	}

	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Order("id asc").Find(&orders).Error; err != nil {
		return err
	}
	for i, o := range orders {
		dev := devs[i%len(devs)]
		dept := devDept[dev.ID]
		if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).Where("id = ?", o.ID).
			Updates(map[string]any{"device_id": dev.ID, "dept_id": dept}).Error; err != nil {
			return err
		}
		if o.PlanID > 0 {
			if err := global.GVA_DB.Model(&model.MfgPlan{}).
				Where("id = ? AND (dept_id IS NULL OR dept_id = 0)", o.PlanID).
				Update("dept_id", dept).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
