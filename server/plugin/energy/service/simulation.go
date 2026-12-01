package service

import (
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 模拟数据编排。
//
// 只在超管菜单里使用：按用户选的时间范围，把整套业务流程数据清空重建。
// 生成器本身不碰用户/角色/菜单/字典/参数，也不删除主数据；主数据缺失时才补。
//
// 设计取舍：
//   - 同步执行：24 个月的数据量在本地实测几十秒，前端给 10 分钟超时即可，
//     不引入后台任务/任务表，少一套状态机。
//   - 固定种子：同 seed 重跑得到同一套分布，演示时数字不会每次变。
//   - 全量重建业务流水：库存/成本/报警要能整段对上，只清区间内数据反而会留下
//     期初库存和旧单据的勾稽断点。

const (
	simulationDefaultSeed = 20261101
	simulationMaxDays     = 731 // 约 24 个月
)

// ErrSimulationRunning 已有生成任务在执行。
var ErrSimulationRunning = errors.New("已有模拟数据生成任务在执行，请稍后再试")

// SimulationParams 模拟参数。
type SimulationParams struct {
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Seed      int64  `json:"seed"`
	ScanAlarm bool   `json:"scanAlarm"`
	Confirm   bool   `json:"confirm"`
}

// SimulationRange 校验后的时间区间（闭区间，按本地时区）。
type SimulationRange struct {
	Start time.Time
	End   time.Time
	Days  int
}

// SimulationMasterStatus 主数据就绪情况。
type SimulationMasterStatus struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int64  `json:"count"`
	Ready bool   `json:"ready"`
}

// SimulationExisting 现有业务数据规模。
type SimulationExisting struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Group   string `json:"group"`
	Count   int64  `json:"count"`
	MinDate string `json:"minDate"`
	MaxDate string `json:"maxDate"`
}

// SimulationPreview 生成前预览。
type SimulationPreview struct {
	StartDate string                   `json:"startDate"`
	EndDate   string                   `json:"endDate"`
	Days      int                      `json:"days"`
	Months    int                      `json:"months"`
	Seed      int64                    `json:"seed"`
	Masters   []SimulationMasterStatus `json:"masters"`
	Existing  []SimulationExisting     `json:"existing"`
	Warnings  []string                 `json:"warnings"`
}

// SimulationCount 生成后的数量统计。
type SimulationCount struct {
	Group string `json:"group"`
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int64  `json:"count"`
}

// SimulationResult 生成结果。
type SimulationResult struct {
	StartDate      string            `json:"startDate"`
	EndDate        string            `json:"endDate"`
	Seed           int64             `json:"seed"`
	DurationMS     int64             `json:"durationMs"`
	Counts         []SimulationCount `json:"counts"`
	Warnings       []string          `json:"warnings"`
	SkippedBatches int               `json:"skippedBatches"`
}

var simulationMu sync.Mutex

// ParseSimulationRange 校验并解析时间区间。
// 空值给默认区间（最近 6 个自然月）；结束日期不允许晚于今天；最长 24 个月。
func ParseSimulationRange(startDate, endDate string) (*SimulationRange, error) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if endDate == "" {
		endDate = today.Format("2006-01-02")
	}
	if startDate == "" {
		startDate = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.Local).
			AddDate(0, -5, 0).Format("2006-01-02")
	}
	start, err := time.ParseInLocation("2006-01-02", startDate, time.Local)
	if err != nil {
		return nil, fmt.Errorf("开始日期格式应为 YYYY-MM-DD")
	}
	end, err := time.ParseInLocation("2006-01-02", endDate, time.Local)
	if err != nil {
		return nil, fmt.Errorf("结束日期格式应为 YYYY-MM-DD")
	}
	if start.After(end) {
		return nil, fmt.Errorf("开始日期不能晚于结束日期")
	}
	if end.After(today) {
		return nil, fmt.Errorf("结束日期不能晚于今天（%s）", today.Format("2006-01-02"))
	}
	days := int(end.Sub(start).Hours()/24) + 1
	if days > simulationMaxDays {
		return nil, fmt.Errorf("时间范围最多 24 个月（当前 %d 天）", days)
	}
	return &SimulationRange{Start: start, End: end, Days: days}, nil
}

// SimulationMonths 区间覆盖的自然月数，用于界面展示。
func SimulationMonths(r *SimulationRange) int {
	m := (r.End.Year()-r.Start.Year())*12 + int(r.End.Month()-r.Start.Month()) + 1
	if m < 1 {
		m = 1
	}
	return m
}

func simulationSeed(seed int64) int64 {
	if seed == 0 {
		return simulationDefaultSeed
	}
	if seed < 0 {
		seed = -seed
	}
	return seed
}

// simulationCountSpec 预览/结果共用的一张表的统计口径。
type simulationCountSpec struct {
	Group  string
	Key    string
	Label  string
	Model  any
	Date   string
	Where  string
	Args   []any
	NoDate bool
}

func simulationCountSpecs() []simulationCountSpec {
	return []simulationCountSpec{
		{Group: "采购", Key: "purOrders", Label: "采购订单", Model: &model.PurOrder{}, Date: "order_date"},
		{Group: "采购", Key: "purInbounds", Label: "采购入库单", Model: &model.PurInbound{}, Date: "inbound_date"},
		{Group: "采购", Key: "purReturns", Label: "采购退货单", Model: &model.PurReturn{}, Date: "return_date"},

		{Group: "生产", Key: "plans", Label: "生产计划", Model: &model.MfgPlan{}, Date: "start_date"},
		{Group: "生产", Key: "workOrders", Label: "生产工单", Model: &model.MfgWorkOrder{}, Date: "start_date"},
		{Group: "生产", Key: "requisitions", Label: "领料单", Model: &model.MfgRequisition{}, Date: "req_date"},
		{Group: "生产", Key: "feedings", Label: "投料单", Model: &model.MfgFeeding{}, Date: "feed_date"},
		{Group: "生产", Key: "mfgReturns", Label: "退料单", Model: &model.MfgReturn{}, Date: "return_date"},
		{Group: "生产", Key: "reports", Label: "工单报工", Model: &model.MfgReport{}, Date: "report_date"},
		{Group: "生产", Key: "mfgInbounds", Label: "生产入库单", Model: &model.MfgInbound{}, Date: "inbound_date"},
		{Group: "生产", Key: "byproducts", Label: "联副产品", Model: &model.MfgByproduct{}, NoDate: true},

		{Group: "质量", Key: "qaIncoming", Label: "来料检验", Model: &model.QaInspection{}, Date: "inspect_date", Where: "stage = ?", Args: []any{model.QaStageIncoming}},
		{Group: "质量", Key: "qaInprocess", Label: "过程检验", Model: &model.QaInspection{}, Date: "inspect_date", Where: "stage = ?", Args: []any{model.QaStageInprocess}},
		{Group: "质量", Key: "qaFinal", Label: "成品检验", Model: &model.QaInspection{}, Date: "inspect_date", Where: "stage = ?", Args: []any{model.QaStageFinal}},
		{Group: "质量", Key: "qaDetails", Label: "检验明细", Model: &model.QaInspectionDetail{}, NoDate: true},
		{Group: "质量", Key: "qaSamples", Label: "留样记录", Model: &model.QaSample{}, Date: "sample_date"},

		{Group: "销售", Key: "salOrders", Label: "销售订单", Model: &model.SalOrder{}, Date: "order_date"},
		{Group: "销售", Key: "salOutbounds", Label: "销售出库单", Model: &model.SalOutbound{}, Date: "out_date"},
		{Group: "销售", Key: "salReturns", Label: "销售退货单", Model: &model.SalReturn{}, Date: "return_date"},

		{Group: "仓储", Key: "stocks", Label: "库存台账", Model: &model.Stock{}, Where: "qty > 0", NoDate: true},
		{Group: "仓储", Key: "stockLogs", Label: "库存流水", Model: &model.StockLog{}, NoDate: true},
		{Group: "仓储", Key: "weighbridges", Label: "过磅记录", Model: &model.Weighbridge{}, Date: "weigh_date"},

		{Group: "成本", Key: "batchCosts", Label: "批次成本", Model: &model.BatchCost{}, Date: "calc_date"},

		{Group: "能源", Key: "energyRows", Label: "能源日用量", Model: &model.EnergyDaily{}, Date: "stat_date"},
		{Group: "能源", Key: "deviceEnergy", Label: "设备日能耗", Model: &model.DeviceEnergy{}, Date: "stat_date"},
		{Group: "能源", Key: "pvRows", Label: "光伏日数据", Model: &model.PvDaily{}, Date: "stat_date"},
		{Group: "能源", Key: "alarms", Label: "报警记录", Model: &model.AlarmRecord{}, Date: "DATE(triggered_at)"},

		{Group: "设备", Key: "devStatusLogs", Label: "设备状态流水", Model: &model.DevStatusLog{}, Date: "changed_at"},
		{Group: "设备", Key: "maintainPlans", Label: "维保计划", Model: &model.DevMaintainPlan{}, Date: "last_date"},
		{Group: "设备", Key: "maintainRecords", Label: "维保记录", Model: &model.DevMaintainRecord{}, Date: "execute_date"},
		{Group: "设备", Key: "repairs", Label: "设备维修", Model: &model.DevRepairOrder{}, Date: "report_at"},
		{Group: "设备", Key: "predictRules", Label: "预测性维护规则", Model: &model.DevPredictRule{}, NoDate: true},
	}
}

func collectSimulationCounts() ([]SimulationExisting, int64, error) {
	specs := simulationCountSpecs()
	out := make([]SimulationExisting, 0, len(specs))
	var total int64
	for _, sp := range specs {
		db := global.GVA_DB.Model(sp.Model)
		if sp.Where != "" {
			db = db.Where(sp.Where, sp.Args...)
		}
		var n int64
		if err := db.Count(&n).Error; err != nil {
			return nil, 0, err
		}
		item := SimulationExisting{Group: sp.Group, Key: sp.Key, Label: sp.Label, Count: n}
		if n > 0 && !sp.NoDate && sp.Date != "" {
			var row struct {
				MinDate string
				MaxDate string
			}
			q := global.GVA_DB.Model(sp.Model)
			if sp.Where != "" {
				q = q.Where(sp.Where, sp.Args...)
			}
			if err := q.Select("MIN(" + sp.Date + ") AS min_date, MAX(" + sp.Date + ") AS max_date").
				Scan(&row).Error; err != nil {
				return nil, 0, err
			}
			item.MinDate = row.MinDate
			item.MaxDate = row.MaxDate
		}
		out = append(out, item)
		total += n
	}
	return out, total, nil
}

// SimulationPreviewData 生成前预检。
func SimulationPreviewData(startDate, endDate string, seed int64) (*SimulationPreview, error) {
	r, err := ParseSimulationRange(startDate, endDate)
	if err != nil {
		return nil, err
	}
	seed = simulationSeed(seed)
	existing, total, err := collectSimulationCounts()
	if err != nil {
		return nil, err
	}

	masterSpecs := []struct {
		Key      string
		Label    string
		Model    any
		Required bool
	}{
		{"materials", "物料主数据", &model.Material{}, true},
		{"boms", "配方", &model.Bom{}, true},
		{"routes", "工艺路线", &model.Route{}, true},
		{"teams", "班组", &model.Team{}, true},
		{"units", "计量单位", &model.Unit{}, true},
		{"devices", "设备台账", &model.Device{}, true},
		{"areas", "区域", &model.Area{}, true},
		{"suppliers", "供应商", &model.Supplier{}, true},
		{"warehouses", "仓库", &model.Warehouse{}, true},
		{"locations", "仓位", &model.Location{}, true},
		{"meters", "计量仪表", &model.Meter{}, false},
		{"pvDevices", "光伏设备", &model.PvDevice{}, false},
		{"prices", "能源价格", &model.EnergyPrice{}, false},
		{"factors", "折标煤因子", &model.Factor{}, false},
		{"qaItems", "检验项", &model.QaItem{}, false},
		{"alarmRules", "报警规则", &model.AlarmRule{}, false},
	}
	masters := make([]SimulationMasterStatus, 0, len(masterSpecs))
	var missing []string
	for _, sp := range masterSpecs {
		var n int64
		if err := global.GVA_DB.Model(sp.Model).Count(&n).Error; err != nil {
			return nil, err
		}
		masters = append(masters, SimulationMasterStatus{
			Key: sp.Key, Label: sp.Label, Count: n, Ready: n > 0,
		})
		if sp.Required && n == 0 {
			missing = append(missing, sp.Label)
		}
	}

	warnings := make([]string, 0, 4)
	if total > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"检测到已有 %d 条业务数据；生成前会清空全部业务单据与流水（不删除主数据、用户、角色、菜单）", total))
	}
	if len(missing) > 0 {
		warnings = append(warnings, "以下主数据为空，生成时会自动补齐："+joinChinese(missing))
	}
	if n := countModel(&model.Factor{}); n == 0 {
		warnings = append(warnings,
			"折标煤因子为空，能耗折标煤/费用可能为 0；建议先检查「能耗折算」配置")
	}
	return &SimulationPreview{
		StartDate: r.Start.Format("2006-01-02"),
		EndDate:   r.End.Format("2006-01-02"),
		Days:      r.Days,
		Months:    SimulationMonths(r),
		Seed:      seed,
		Masters:   masters,
		Existing:  existing,
		Warnings:  warnings,
	}, nil
}

func countModel(m any) int64 {
	var n int64
	global.GVA_DB.Model(m).Count(&n)
	return n
}

func joinChinese(items []string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for i := 1; i < len(items); i++ {
		out += "、" + items[i]
	}
	return out
}

// GenerateSimulation 生成指定区间的全流程模拟数据。
//
// 注意：会清空业务单据/流水，主数据只在缺失时补齐。
func GenerateSimulation(p SimulationParams) (*SimulationResult, error) {
	if !p.Confirm {
		return nil, fmt.Errorf("请确认会清空现有业务数据")
	}
	r, err := ParseSimulationRange(p.StartDate, p.EndDate)
	if err != nil {
		return nil, err
	}
	seed := simulationSeed(p.Seed)

	if !simulationMu.TryLock() {
		return nil, ErrSimulationRunning
	}
	defer simulationMu.Unlock()

	started := time.Now()
	res, err := generateSimulationData(r, seed, p.ScanAlarm)
	if err != nil {
		return nil, err
	}
	res.DurationMS = time.Since(started).Milliseconds()
	return res, nil
}

// GenerateSimulationRange 供旧接口/测试直接按区间调用（不做互斥，调用方保证）。
func GenerateSimulationRange(start, end time.Time, seed int64, scanAlarm bool) (*SimulationResult, error) {
	r := &SimulationRange{
		Start: time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local),
		End:   time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.Local),
	}
	r.Days = int(r.End.Sub(r.Start).Hours()/24) + 1
	if r.Days < 1 || r.Days > simulationMaxDays {
		return nil, fmt.Errorf("时间范围最多 24 个月")
	}
	return generateSimulationData(r, simulationSeed(seed), scanAlarm)
}

// clearSimulationBusinessData 清空全部业务单据/流水，保留主数据与系统数据。
func clearSimulationBusinessData() error {
	if err := hardDelete(
		&model.BatchCost{},
		&model.MfgByproduct{},
		&model.MfgInboundLine{}, &model.MfgInbound{},
		&model.MfgReport{},
		&model.MfgReturnLine{}, &model.MfgReturn{},
		&model.MfgRequisitionLine{}, &model.MfgRequisition{},
		&model.MfgFeedingLine{}, &model.MfgFeeding{},
		&model.SalReturnLine{}, &model.SalReturn{},
		&model.SalOutboundLine{}, &model.SalOutbound{},
		&model.SalDeliveryNoticeLine{}, &model.SalDeliveryNotice{},
		&model.SalOrderLine{}, &model.SalOrder{},
		&model.PurReturnLine{}, &model.PurReturn{},
		&model.PurInboundLine{}, &model.PurInbound{},
		&model.PurReceiptNoticeLine{}, &model.PurReceiptNotice{},
		&model.PurOrderLine{}, &model.PurOrder{},
		&model.StockLog{}, &model.Stock{}, &model.Weighbridge{},
		&model.QaSample{},
		&model.QaInspectionLine{}, &model.QaInspectionDetail{}, &model.QaInspection{},
		&model.MfgWorkOrder{}, &model.MfgPlan{},
		&model.EnergyDaily{}, &model.DeviceEnergy{}, &model.PvDaily{},
		&model.AlarmRecord{},
		&model.DevStatusLog{},
		&model.DevMaintainRecord{}, &model.DevMaintainPlan{},
		&model.DevRepairOrder{},
	); err != nil {
		return fmt.Errorf("清理业务数据失败：%w", err)
	}
	return nil
}

// ensureSimulationMasters 补齐生成所必需的主数据；已有数据绝不删除。
func ensureSimulationMasters(r *SimulationRange, rnd *rand.Rand) ([]string, error) {
	warnings := make([]string, 0, 4)

	if countModel(&model.Enterprise{}) == 0 {
		if err := seedDemoEnterprise(); err != nil {
			return warnings, fmt.Errorf("补齐企业档案失败：%w", err)
		}
	}
	if countModel(&model.Department{}) == 0 || countModel(&model.Area{}) == 0 {
		if err := seedDemoOrg(); err != nil {
			return warnings, fmt.Errorf("补齐部门/区域失败：%w", err)
		}
	}
	materialN := countModel(&model.Material{})
	supplierN := countModel(&model.Supplier{})
	warehouseN := countModel(&model.Warehouse{})
	locationN := countModel(&model.Location{})
	if materialN == 0 {
		// 只有“整套主数据都为空”才走 seedChemMaster；否则它会用固定 code 再插一遍，
		// 和已有供应商/仓库撞唯一索引。半套主数据让用户先补齐，避免生成到一半失败。
		if supplierN+warehouseN+locationN > 0 {
			return warnings, fmt.Errorf("物料为空但供应商/仓库/仓位已有数据，请先补齐物料主数据")
		}
		if err := seedChemMaster(&ChemDemoResult{}, rnd); err != nil {
			return warnings, fmt.Errorf("补齐化工主数据失败：%w", err)
		}
	} else if supplierN == 0 || warehouseN == 0 || locationN == 0 {
		return warnings, fmt.Errorf("物料已存在但供应商/仓库/仓位不完整，请先在主数据中补齐")
	}
	bomN := countModel(&model.Bom{})
	routeN := countModel(&model.Route{})
	if bomN == 0 && routeN == 0 {
		if err := seedChemBomRoute(&ChemDemoResult{}); err != nil {
			return warnings, fmt.Errorf("补齐配方/工艺失败：%w", err)
		}
	} else if bomN == 0 || routeN == 0 {
		return warnings, fmt.Errorf("配方/工艺只缺一边，请先在「配方管理」「工艺路线」补齐")
	}
	teamN := countModel(&model.Team{})
	unitN := countModel(&model.Unit{})
	if teamN == 0 && unitN == 0 {
		if err := seedChemTeamUnit(); err != nil {
			return warnings, fmt.Errorf("补齐班组/计量单位失败：%w", err)
		}
	} else if teamN == 0 || unitN == 0 {
		return warnings, fmt.Errorf("班组/计量单位只缺一边，请先在主数据中补齐")
	}
	if countModel(&model.Device{}) == 0 {
		if err := seedChemDevices(areaNameToID(), rnd); err != nil {
			return warnings, fmt.Errorf("补齐设备台账失败：%w", err)
		}
	}
	if countModel(&model.Meter{}) == 0 {
		if err := seedSimulationMeters(); err != nil {
			return warnings, fmt.Errorf("补齐计量仪表失败：%w", err)
		}
	}
	if countModel(&model.PvDevice{}) == 0 {
		if err := seedSimulationPv(); err != nil {
			return warnings, fmt.Errorf("补齐光伏设备失败：%w", err)
		}
	}
	if countModel(&model.EnergyPrice{}) == 0 {
		if err := seedDemoPrices(); err != nil {
			return warnings, fmt.Errorf("补齐能源价格失败：%w", err)
		}
	}
	if countModel(&model.Factor{}) == 0 {
		if err := seedSimulationFactors(); err != nil {
			return warnings, fmt.Errorf("补齐折标煤因子失败：%w", err)
		}
	}
	if countModel(&model.AlarmRule{}) == 0 {
		if err := seedDemoAlarms(); err != nil {
			return warnings, fmt.Errorf("补齐报警规则失败：%w", err)
		}
	}
	// KPI 目标按年度补齐；seedDemoTargets 只在当年没有目标时插入。
	for y := r.Start.Year(); y <= r.End.Year(); y++ {
		if err := seedDemoTargets(y); err != nil {
			return warnings, fmt.Errorf("补齐 %d 年 KPI 目标失败：%w", y, err)
		}
	}
	if countModel(&model.Factor{}) == 0 {
		warnings = append(warnings, "折标煤因子为空，能耗折标煤/费用可能为 0")
	}
	return warnings, nil
}

func seedSimulationMeters() error {
	var area model.Area
	global.GVA_DB.Order("id asc").First(&area)
	areaID := area.ID
	meters := []model.Meter{
		{Code: "DB-ELEC", Name: "1#总电表", MeterType: "电表", EnergyType: model.EnergyElectricity, AreaID: areaID, InstallLocation: "动力站配电房"},
		{Code: "SB-WATER", Name: "1#总水表", MeterType: "水表", EnergyType: model.EnergyWater, AreaID: areaID, InstallLocation: "动力站水泵房"},
		{Code: "QB-STEAM", Name: "1#蒸汽表", MeterType: "气表", EnergyType: model.EnergySteam, AreaID: areaID, InstallLocation: "动力站蒸汽管廊"},
		{Code: "QB-GAS", Name: "1#天然气表", MeterType: "气表", EnergyType: model.EnergyGas, AreaID: areaID, InstallLocation: "动力站调压站"},
	}
	return global.GVA_DB.Create(&meters).Error
}

func seedSimulationPv() error {
	var area model.Area
	global.GVA_DB.Order("id asc").First(&area)
	return global.GVA_DB.Create(&model.PvDevice{
		Code: "PV-DEMO", Name: "厂区光伏（模拟）", DeviceType: "逆变器",
		Capacity: 800, AreaID: area.ID, Remark: "模拟数据自动创建",
	}).Error
}

func seedSimulationFactors() error {
	const d = "1970-01-01"
	factors := []model.Factor{
		{EnergyType: model.EnergyElectricity, CO2Factor: 0.5706, CO2Unit: "kgCO₂/kWh", CoalFactor: 0.1229, CoalUnit: "kgce/kWh", Scope: model.ScopeTwo, Source: "国家发改委", EffectiveDate: d},
		{EnergyType: model.EnergyWater, CO2Factor: 0.180, CO2Unit: "kgCO₂/吨", CoalFactor: 0.2571, CoalUnit: "kgce/吨", Scope: model.ScopeThree, Source: "行业平均值", EffectiveDate: d},
		{EnergyType: model.EnergyGas, CO2Factor: 2.162, CO2Unit: "kgCO₂/m³", CoalFactor: 1.3300, CoalUnit: "kgce/m³", Scope: model.ScopeOne, Source: "IPCC", EffectiveDate: d},
		{EnergyType: model.EnergySteam, CO2Factor: 0.150, CO2Unit: "kgCO₂/kg", CoalFactor: 0.0985, CoalUnit: "kgce/kg", Scope: model.ScopeTwo, Source: "行业平均值", EffectiveDate: d},
	}
	return global.GVA_DB.Create(&factors).Error
}

// simulationMonths 将区间切成自然月片段（首尾裁剪）。
func simulationPeriods(r *SimulationRange) []SimulationRange {
	out := make([]SimulationRange, 0, 24)
	cur := time.Date(r.Start.Year(), r.Start.Month(), 1, 0, 0, 0, 0, time.Local)
	for !cur.After(r.End) {
		ms := cur
		me := cur.AddDate(0, 1, -1)
		if ms.Before(r.Start) {
			ms = r.Start
		}
		if me.After(r.End) {
			me = r.End
		}
		if !ms.After(me) {
			out = append(out, SimulationRange{
				Start: ms, End: me,
				Days:  int(me.Sub(ms).Hours()/24) + 1,
			})
		}
		cur = cur.AddDate(0, 1, 0)
	}
	return out
}

func simClampDate(at, start, end time.Time) time.Time {
	if at.Before(start) {
		return start
	}
	if at.After(end) {
		return end
	}
	return at
}

func simHours(duty float64) float64 {
	if duty <= 0 {
		duty = 8
	}
	if duty > 24 {
		duty = 24
	}
	return duty
}

func simMax(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func simulationFloatOr(v, fallback float64) float64 {
	if v <= 0 {
		return fallback
	}
	return v
}

