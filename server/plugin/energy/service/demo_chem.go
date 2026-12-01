package service

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 化工演示数据。
//
// 数据全部按甲方截图里的真实物料和供应商来造：
//   - 物料编码 LQ010801 精制硅油 / LQ010803 硅油C / LQ030101 三甲A / 2010100001 高沸a
//   - 供应商 湖北兴瑞 / 浙江嘉科 / 开化合成 / 鲁西 / 东岳 / 内蒙古恒星
//   - 仓库 原料仓 / 成品仓，仓位是罐（高沸物罐I、硅油成品罐A）
//
// 生成顺序必须严格：主数据 → 配方工艺 → 采购入库 → 生产投料 → 生产入库 → 销售出库 → 成本核算
// 因为每一步都依赖上一步的库存。库存通过 ApplyStock 走正规过账，
// 所以演示数据里的「库存 = 进 - 出」是真的能对上的，不是凑出来的。

// ChemDemoResult 生成结果
type ChemDemoResult struct {
	Months     int `json:"months"`
	Materials  int `json:"materials"`
	Suppliers  int `json:"suppliers"`
	Customers  int `json:"customers"`
	Boms       int `json:"boms"`
	Routes     int `json:"routes"`
	PurOrders  int `json:"purOrders"`
	MfgOrders  int `json:"mfgOrders"`
	SalOrders  int `json:"salOrders"`
	Feedings   int `json:"feedings"`
	Inbounds   int `json:"inbounds"`
	Outbounds  int `json:"outbounds"`
	StockRows  int `json:"stockRows"`
	BatchCosts int `json:"batchCosts"`
	CoaCount   int `json:"coaCount"`
}

// 演示用主数据表，清空顺序按依赖反序
var chemClearOrder = []any{
	&model.BatchCost{},
	&model.MfgByproduct{},
	&model.MfgInboundLine{}, &model.MfgInbound{},
	&model.MfgFeedingLine{}, &model.MfgFeeding{},
	&model.SalReturnLine{}, &model.SalReturn{},
	&model.SalOutboundLine{}, &model.SalOutbound{},
	&model.SalDeliveryNoticeLine{}, &model.SalDeliveryNotice{},
	&model.SalOrderLine{}, &model.SalOrder{},
	&model.PurReturnLine{}, &model.PurReturn{},
	&model.PurInboundLine{}, &model.PurInbound{},
	&model.PurReceiptNoticeLine{}, &model.PurReceiptNotice{},
	&model.PurOrderLine{}, &model.PurOrder{},
	&model.StockLog{}, &model.Stock{},
	&model.Weighbridge{},
	&model.RouteStep{}, &model.Route{},
	&model.BomLine{}, &model.Bom{},
	&model.MaterialSupplier{},
	&model.Material{},
	&model.Customer{}, &model.Supplier{},
	&model.Location{}, &model.Warehouse{},
	// 旧的离散制造数据也一起清掉，避免两套数据混在一起看不懂
	&model.MfgReport{}, &model.MfgWorkOrder{}, &model.MfgPlan{}, &model.MfgProduct{},
	&model.QaInspectionDetail{}, &model.QaInspection{}, &model.QaItem{},
}

// GenerateChemDemo 生成化工演示数据。confirm 必须为 true，否则拒绝执行。
func GenerateChemDemo(months int, confirm bool) (*ChemDemoResult, error) {
	if !confirm {
		return nil, fmt.Errorf("演示数据会覆盖全部采购/生产/销售/库存数据，请带 confirm=yes 再次调用")
	}
	if months < 1 || months > 24 {
		return nil, fmt.Errorf("months 取值范围 1-24")
	}

	rnd := rand.New(rand.NewSource(20261101))
	res := &ChemDemoResult{Months: months}

	// ---- 1. 清空 ----
	for _, m := range chemClearOrder {
		if err := hardDelete(m); err != nil {
			return nil, fmt.Errorf("清理 %T 失败: %w", m, err)
		}
	}

	today := time.Now()
	startMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, -(months - 1), 0)

	// ---- 2. 基础主数据 ----
	if err := seedChemMaster(res, rnd); err != nil {
		return nil, err
	}
	// ---- 2.5 班组 + 计量单位 ----
	if err := seedChemTeamUnit(); err != nil {
		return nil, fmt.Errorf("生成班组/计量单位失败: %w", err)
	}

	// ---- 3. 配方 + 工艺 ----
	if err := seedChemBomRoute(res); err != nil {
		return nil, err
	}

	// 查回 ID 映射，后面所有单据都要用
	matID := map[string]uint{}
	var mats []model.Material
	if err := global.GVA_DB.Find(&mats).Error; err != nil {
		return nil, err
	}
	for _, m := range mats {
		matID[m.Code] = m.ID
	}
	supID := map[string]uint{}
	var sups []model.Supplier
	if err := global.GVA_DB.Find(&sups).Error; err != nil {
		return nil, err
	}
	for _, s := range sups {
		supID[s.Code] = s.ID
	}
	cusID := map[string]uint{}
	var cuss []model.Customer
	if err := global.GVA_DB.Find(&cuss).Error; err != nil {
		return nil, err
	}
	for _, c := range cuss {
		cusID[c.Code] = c.ID
	}
	locID := map[string]uint{}
	var locs []model.Location
	if err := global.GVA_DB.Find(&locs).Error; err != nil {
		return nil, err
	}
	for _, l := range locs {
		locID[l.Name] = l.ID
	}
	whID := map[string]uint{}
	var whs []model.Warehouse
	if err := global.GVA_DB.Find(&whs).Error; err != nil {
		return nil, err
	}
	for _, w := range whs {
		whID[w.Name] = w.ID
	}

	// ---- 4. 期初库存：原料先进一批，保证第一个月有料可投 ----
	if err := seedChemOpeningStock(matID, supID, whID, locID, startMonth, rnd, res); err != nil {
		return nil, err
	}

	// ---- 5. 逐月跑业务 ----
	for m := 0; m < months; m++ {
		monthStart := startMonth.AddDate(0, m, 0)
		monthEnd := monthStart.AddDate(0, 1, -1)
		// 最后一个月只做到今天
		if monthEnd.After(today) {
			monthEnd = today
		}
		if monthStart.After(today) {
			break
		}

		if err := runChemMonth(m, m == months-1, monthStart, monthEnd, matID, supID, cusID, whID, locID, rnd, res); err != nil {
			return nil, fmt.Errorf("第 %d 月生成失败: %w", m+1, err)
		}
	}

	// ---- 6. 能源数据：按区域生成，与生产同期 ----
	if err := seedChemEnergy(startMonth, months, rnd); err != nil {
		return nil, fmt.Errorf("生成能源数据失败: %w", err)
	}

	// ---- 7. 质量数据：检验项 / 来料检验 / 中控 / 完工检验 / COA / 留样 ----
	if err := seedChemQuality(rnd, res); err != nil {
		return nil, fmt.Errorf("生成质量数据失败: %w", err)
	}

	// ---- 8. 成本核算：能源数据和质量数据都就绪之后再算 ----
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Where("status IN ?", []string{model.MfgOrderFinished, model.MfgOrderRunning}).
		Order("id desc").Limit(20).Find(&orders).Error; err == nil {
		for _, o := range orders {
			if _, e := SaveBatchCost(o.ID); e == nil {
				res.BatchCosts++
			}
		}
	}

	// 单据数量以库里实际行为准。
	// 生成过程中自增会被「库存不足跳过」那几条路径搞错，
	// 直接数一遍最诚实。
	res.PurOrders = countRows(&model.PurOrder{})
	res.MfgOrders = countRows(&model.MfgWorkOrder{})
	res.SalOrders = countRows(&model.SalOrder{})
	res.Feedings = countRows(&model.MfgFeeding{})
	res.Inbounds = countRows(&model.MfgInbound{})
	res.Outbounds = countRows(&model.SalOutbound{})
	res.StockRows = countRowsWhere(&model.Stock{}, "qty > 0")

	return res, nil
}

// ---- 主数据 ----

func seedChemMaster(res *ChemDemoResult, rnd *rand.Rand) error {
	// 供应商：截图里真实出现的
	suppliers := []model.Supplier{
		{Code: "GYS001", Name: "湖北兴瑞硅材料有限公司", ShortName: "兴瑞", Contact: "王经理", Phone: "0717-6231001", Address: "湖北省宜昌市猇亭区", Status: "启用"},
		{Code: "GYS002", Name: "浙江嘉科硅材料有限公司", ShortName: "浙江嘉科", Contact: "李经理", Phone: "0573-8812002", Address: "浙江省嘉兴市", Status: "启用"},
		{Code: "GYS003", Name: "开化合成材料有限公司", ShortName: "开化合成", Contact: "张经理", Phone: "0570-6013003", Address: "浙江省衢州市开化县", Status: "启用"},
		{Code: "GYS004", Name: "鲁西化工集团股份有限公司", ShortName: "鲁西", Contact: "赵经理", Phone: "0635-7124004", Address: "山东省聊城市", Status: "启用"},
		{Code: "GYS005", Name: "东岳集团有限公司", ShortName: "东岳", Contact: "孙经理", Phone: "0533-8515005", Address: "山东省淄博市", Status: "启用"},
		{Code: "GYS006", Name: "内蒙古恒星化学有限公司", ShortName: "内蒙古恒星", Contact: "周经理", Phone: "0472-3326006", Address: "内蒙古包头市", Status: "启用"},
	}
	for i := range suppliers {
		suppliers[i].ID = 0
	}
	if err := global.GVA_DB.Create(&suppliers).Error; err != nil {
		return err
	}
	res.Suppliers = len(suppliers)

	customers := []model.Customer{
		{Code: "KH001", Name: "浙江新安化工集团股份有限公司", ShortName: "新安化工", Contact: "陈经理", Phone: "0571-63971001", Address: "浙江省建德市", Status: "启用"},
		{Code: "KH002", Name: "江苏宏达新材料股份有限公司", ShortName: "江苏宏达", Contact: "刘经理", Phone: "0513-88361002", Address: "江苏省南通市", Status: "启用"},
		{Code: "KH003", Name: "广东新展化工新材料有限公司", ShortName: "广东新展", Contact: "黄经理", Phone: "0769-81191003", Address: "广东省东莞市", Status: "启用"},
		{Code: "KH004", Name: "山东东岳有机硅材料股份有限公司", ShortName: "东岳有机硅", Contact: "马经理", Phone: "0533-85151004", Address: "山东省淄博市", Status: "启用"},
	}
	for i := range customers {
		customers[i].ID = 0
	}
	if err := global.GVA_DB.Create(&customers).Error; err != nil {
		return err
	}
	res.Customers = len(customers)

	warehouses := []model.Warehouse{
		{Code: "WH01", Name: "原料仓", Type: "原料仓"},
		{Code: "WH02", Name: "成品仓", Type: "成品仓"},
		{Code: "WH03", Name: "辅料仓", Type: "辅料仓"},
	}
	for i := range warehouses {
		warehouses[i].ID = 0
	}
	if err := global.GVA_DB.Create(&warehouses).Error; err != nil {
		return err
	}

	// 仓位：甲方的仓位是罐
	rawWH := warehouses[0].ID
	finWH := warehouses[1].ID
	locations := []model.Location{
		{Code: "LOC01", Name: "高沸物罐I", WarehouseID: rawWH, Type: "罐区", CapacityM3: 200},
		{Code: "LOC02", Name: "高沸物罐II", WarehouseID: rawWH, Type: "罐区", CapacityM3: 200},
		{Code: "LOC03", Name: "低沸物罐I", WarehouseID: rawWH, Type: "罐区", CapacityM3: 150},
		{Code: "LOC04", Name: "三甲储罐", WarehouseID: rawWH, Type: "罐区", CapacityM3: 100},
		{Code: "LOC05", Name: "硅油成品罐A", WarehouseID: finWH, Type: "罐区", CapacityM3: 300},
		{Code: "LOC06", Name: "硅油成品罐B", WarehouseID: finWH, Type: "罐区", CapacityM3: 300},
		{Code: "LOC07", Name: "成品堆场", WarehouseID: finWH, Type: "堆场", CapacityM3: 500},
	}
	for i := range locations {
		locations[i].ID = 0
	}
	if err := global.GVA_DB.Create(&locations).Error; err != nil {
		return err
	}

	// 物料：两套编码体系都保留（甲方原文如此）
	materials := []model.Material{
		// 外购原料（副产物）——编码 201 开头
		{Code: "2010100001", Name: "高沸a", Category: "原料", Spec: "兴瑞高沸物", Unit: "吨", AuxAttr: "浅黄色透明液体，无机碱杂质,四甲基氯硅烷", Purity: 92.5, SafetyStock: 30, Status: "启用"},
		{Code: "2010100013", Name: "高沸C", Category: "原料", Spec: "内蒙古恒星高沸物", Unit: "吨", AuxAttr: "深黄色粘稠液体", SafetyStock: 15, Status: "启用"},
		{Code: "2010300001", Name: "低沸a", Category: "原料", Spec: "兴瑞低沸物", Unit: "吨", AuxAttr: "无色透明液体，含氯硅烷", SafetyStock: 20, Status: "启用"},
		{Code: "2010300006", Name: "低沸k", Category: "原料", Spec: "浙江嘉科低沸物", Unit: "吨", AuxAttr: "浅黄色液体", SafetyStock: 15, Status: "启用"},
		{Code: "2010300008", Name: "低沸D", Category: "原料", Spec: "东岳分离单体", Unit: "吨", AuxAttr: "浅黄色透明液体", SafetyStock: 15, Status: "启用"},
		{Code: "2010300013", Name: "低沸Z", Category: "原料", Spec: "开化合成低沸物", Unit: "吨", AuxAttr: "浅黄色液体", SafetyStock: 10, Status: "启用"},
		{Code: "2010300017", Name: "低沸L", Category: "原料", Spec: "鲁西低沸物", Unit: "吨", AuxAttr: "浅黄色液体", SafetyStock: 10, Status: "启用"},
		{Code: "2011000002", Name: "高沸FDW", Category: "原料", Spec: "东岳高沸釜残", Unit: "吨", AuxAttr: "深棕色粘稠液体", SafetyStock: 10, Status: "启用"},
		// 副产物（自产/外购通用）——编码 LQ03 开头
		{Code: "LQ030101", Name: "三甲A", Category: "副产品", Spec: "三甲基氯硅烷", Unit: "吨", AuxAttr: "无色透明液体无机械杂质,//98.83", Purity: 98.83, SafetyStock: 5, Status: "启用"},
		{Code: "LQ030104", Name: "杂质氯硅烷", Category: "副产品", Spec: "混合氯硅烷", Unit: "吨", AuxAttr: "浅黄色透明液体，无机碱杂质", SafetyStock: 3, Status: "启用"},
		{Code: "LQ030105", Name: "共沸", Category: "副产品", Spec: "共沸物", Unit: "吨", AuxAttr: "无色透明液体", SafetyStock: 3, Status: "启用"},
		{Code: "LQ050201", Name: "高沸ZZL", Category: "原料", Spec: "隆桥采购兴瑞", Unit: "吨", AuxAttr: "深黄色液体", SafetyStock: 8, Status: "启用"},
		// 成品——编码 LQ01 开头
		{Code: "LQ010801", Name: "精制硅油", Category: "成品", Spec: "精制硅油", Unit: "吨", AuxAttr: "浅黄色透明油状液体，无明显可见机械杂质", Purity: 99.2, Ph: 7.1, SafetyStock: 10, Status: "启用"},
		{Code: "LQ010803", Name: "硅油C", Category: "成品", Spec: "硅油低分子", Unit: "吨", AuxAttr: "浅黄色、粘度中等、密度0.97", Purity: 98.5, SafetyStock: 8, Status: "启用"},
		{Code: "LQ010804", Name: "硅油D", Category: "成品", Spec: "高粘度硅油", Unit: "吨", AuxAttr: "无色透明油状液体", Purity: 98.8, SafetyStock: 8, Status: "启用"},
		{Code: "LQ010805", Name: "生胶", Category: "成品", Spec: "硅橡胶生胶", Unit: "吨", AuxAttr: "无色透明胶状", SafetyStock: 5, Status: "启用"},
		{Code: "LQ010806", Name: "六甲基二硅氧烷", Category: "成品", Spec: "六甲", Unit: "吨", AuxAttr: "无色透明液体", Purity: 99.0, SafetyStock: 5, Status: "启用"},
		{Code: "LQ010807", Name: "低含氢高沸硅油", Category: "成品", Spec: "含氢硅油", Unit: "吨", AuxAttr: "浅黄色透明液体", SafetyStock: 3, Status: "启用"},
		{Code: "LQ010808", Name: "功能性硅烷", Category: "成品", Spec: "硅烷偶联剂", Unit: "吨", AuxAttr: "无色透明液体", SafetyStock: 3, Status: "启用"},
	}
	for i := range materials {
		materials[i].ID = 0
		if w, ok := map[string]uint{"原料": rawWH, "成品": finWH}[materials[i].Category]; ok {
			materials[i].DefaultWarehouse = w
		}
		materials[i].BatchManaged = true
		// 单位编码：化工物料基本都按重量计，默认吨（对应 mdm_unit.code = TON）
		if materials[i].UnitCode == "" {
			materials[i].UnitCode = "TON"
		}
	}
	if err := global.GVA_DB.Create(&materials).Error; err != nil {
		return err
	}
	res.Materials = len(materials)

	// 化工设备台账。
	// 旧演示数据里是「定子绕线机/翅片生产线」这类离散制造设备，
	// 化工场景应该是反应釜、精馏塔、储罐、泵。
	// 这些设备同时承担两个作用：能源模型的功率来源 + 生产订单的主设备。
	if err := seedChemDevices(areaNameToID(), rnd); err != nil {
		return err
	}
	return nil
}

// areaNameToID 区域名 → ID，设备按区域归属
func areaNameToID() map[string]uint {
	var areas []model.Area
	global.GVA_DB.Select("id", "name").Find(&areas)
	out := map[string]uint{}
	for _, a := range areas {
		out[a.Name] = a.ID
	}
	return out
}

// seedChemDevices 建化工设备台账。
// 功率按有机硅装置常见规格估值，负载系数和日运行小时决定能耗模型算出来的量。
func seedChemDevices(areaID map[string]uint, rnd *rand.Rand) error {
	type spec struct {
		code, name, class, typ string
		area                   string
		power, load, duty      float64
		status                 string
	}
	specs := []spec{
		{"RF-001", "裂解反应釜 #1", "反应釜", "生产设备", "A号厂房", 250, 0.75, 20, "运行"},
		{"RF-002", "裂解反应釜 #2", "反应釜", "生产设备", "A号厂房", 250, 0.75, 20, "运行"},
		{"RF-003", "聚合反应釜 #1", "反应釜", "生产设备", "B号厂房", 180, 0.70, 18, "运行"},
		{"CT-001", "精馏塔 #1", "精馏塔", "生产设备", "A号厂房", 120, 0.80, 22, "运行"},
		{"CT-002", "精馏塔 #2", "精馏塔", "生产设备", "B号厂房", 120, 0.80, 22, "待机"},
		{"TK-001", "高沸物储罐区", "储罐", "动力设备", "动力站", 15, 0.30, 24, "运行"},
		{"TK-002", "硅油成品罐区", "储罐", "动力设备", "动力站", 15, 0.30, 24, "运行"},
		{"HE-001", "一号换热器组", "换热器", "动力设备", "动力站", 60, 0.65, 24, "运行"},
		{"PM-001", "真空泵组", "泵", "动力设备", "动力站", 45, 0.70, 20, "运行"},
		{"PM-002", "输送泵组", "泵", "动力设备", "A号厂房", 30, 0.60, 16, "运行"},
		{"CM-001", "空压机", "压缩机", "动力设备", "动力站", 75, 0.70, 24, "运行"},
		{"HV-001", "厂区中央空调", "其他", "暖通设备", "办公楼", 120, 0.60, 10, "运行"},
	}

	devs := make([]model.Device, 0, len(specs))
	for _, sp := range specs {
		devs = append(devs, model.Device{
			Code: sp.code, Name: sp.name,
			DeviceClass: sp.class, DeviceType: sp.typ,
			AreaID:     areaID[sp.area],
			RatedPower: sp.power, LoadFactor: sp.load, DutyHours: sp.duty,
			EnergyType: model.EnergyElectricity, Status: sp.status,
			Vendor:         []string{"南通华鼎", "无锡化工装备", "杭州制氧", "阿特拉斯"}[rnd.Intn(4)],
			Model:          fmt.Sprintf("M-%d", 1000+rnd.Intn(9000)),
			SerialNo:       fmt.Sprintf("SN%d", 20260000+rnd.Intn(9999)),
			CommissionDate: "2024-06-01",
			Location:       sp.area, MaintainCycle: 90,
			Remark: "化工演示设备",
		})
	}
	// 设备表整体重建。演示生成器拥有这张表：
	// 只删已知前缀会在重跑时撞键（上一轮建的 RF-001 还在），所以直接全清。
	// 硬删除是因为 code 是唯一索引，软删的行还占着键。
	if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(&model.Device{}).Error; err != nil {
		return err
	}
	return global.GVA_DB.Create(&devs).Error
}

// ---- 配方与工艺 ----

func seedChemBomRoute(res *ChemDemoResult) error {
	type recipe struct {
		product  string // 产出物料编码
		bomCode  string
		bomName  string
		outQty   float64
		raws     map[string]float64 // 原料编码 → 每 unit 产出用量
		lossRate float64
		steps    []string
	}
	// 配比按有机硅常识估值：高沸物裂解精馏得精制硅油，收率约 0.85
	recipes := []recipe{
		{
			product: "LQ010801", bomCode: "BOM-LQ010801", bomName: "精制硅油配方", outQty: 1,
			raws:     map[string]float64{"2010100001": 1.15, "2010300001": 0.12},
			lossRate: 0.02,
			steps:    []string{"投料", "预热", "裂解", "精馏", "冷却", "出料"},
		},
		{
			product: "LQ010803", bomCode: "BOM-LQ010803", bomName: "硅油C配方", outQty: 1,
			raws:     map[string]float64{"2010100001": 1.05, "LQ050201": 0.25},
			lossRate: 0.025,
			steps:    []string{"投料", "聚合", "脱低沸", "冷却", "出料"},
		},
		{
			product: "LQ010804", bomCode: "BOM-LQ010804", bomName: "硅油D配方", outQty: 1,
			raws:     map[string]float64{"2011000002": 1.2, "2010100013": 0.3},
			lossRate: 0.03,
			steps:    []string{"投料", "高温裂解", "精馏", "调粘度", "出料"},
		},
		{
			product: "LQ010806", bomCode: "BOM-LQ010806", bomName: "六甲基二硅氧烷配方", outQty: 1,
			raws:     map[string]float64{"LQ030101": 0.95, "2010300013": 0.18},
			lossRate: 0.015,
			steps:    []string{"投料", "水解", "分层", "精馏", "出料"},
		},
	}

	codeToID := map[string]uint{}
	var mats []model.Material
	if err := global.GVA_DB.Find(&mats).Error; err != nil {
		return err
	}
	for _, m := range mats {
		codeToID[m.Code] = m.ID
	}

	for _, r := range recipes {
		productID, ok := codeToID[r.product]
		if !ok {
			continue
		}
		bom := model.Bom{
			Code: r.bomCode, Name: r.bomName, MaterialID: productID,
			Version: "V1", OutputQty: r.outQty, Unit: "吨", Status: "启用",
		}
		if err := global.GVA_DB.Create(&bom).Error; err != nil {
			return err
		}
		seq := 1
		lines := make([]model.BomLine, 0, len(r.raws))
		for code, qty := range r.raws {
			mid, exist := codeToID[code]
			if !exist {
				continue
			}
			lines = append(lines, model.BomLine{
				BomID: bom.ID, MaterialID: mid, Qty: qty,
				Unit: "吨", LossRate: r.lossRate, Seq: seq,
			})
			seq++
		}
		if len(lines) > 0 {
			if err := global.GVA_DB.Create(&lines).Error; err != nil {
				return err
			}
		}
		res.Boms++

		rt := model.Route{
			Code: "RT-" + r.product, Name: r.bomName + "工艺",
			MaterialID: productID, Version: "V1", Status: "启用",
		}
		if err := global.GVA_DB.Create(&rt).Error; err != nil {
			return err
		}
		steps := make([]model.RouteStep, 0, len(r.steps))
		for i, name := range r.steps {
			steps = append(steps, model.RouteStep{
				RouteID: rt.ID, Seq: i + 1, StepName: name,
				DeviceClass: "反应釜", StdHours: model.RouteParameter(fmt.Sprint(2 + i)),
				Temperature: model.RouteParameter(fmt.Sprint(120 + i*15)),
				Pressure:    model.RouteParameter(fmt.Sprintf("%.4f", 0.1+float64(i)*0.05)),
			})
		}
		if err := global.GVA_DB.Create(&steps).Error; err != nil {
			return err
		}
		res.Routes++
	}
	return nil
}

// ---- 期初库存 ----

func seedChemOpeningStock(matID, supID, whID, locID map[string]uint, at time.Time, rnd *rand.Rand, res *ChemDemoResult) error {
	type opening struct {
		code   string
		loc    string
		qty    float64
		price  float64
		suffix string
	}
	list := []opening{
		{"2010100001", "高沸物罐I", 600, 2800, "A"},
		{"2010300001", "低沸物罐I", 260, 2200, "A"},
		{"2010300006", "低沸物罐I", 180, 2250, "B"},
		{"2011000002", "高沸物罐II", 200, 3100, "A"},
		{"LQ030101", "三甲储罐", 150, 4200, "A"},
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		code, err := NextDocCode(tx, "pur_inbound", "CGRK")
		if err != nil {
			return err
		}
		head := model.PurInbound{
			DocFields:   model.DocFields{Code: code, Status: model.DocAudited},
			SupplierID:  supID["GYS001"],
			InboundType: "期初库存",
			InboundDate: at.AddDate(0, 0, -1).Format("2006-01-02"),
			Remark:      "演示数据：期初库存",
		}
		if err := tx.Create(&head).Error; err != nil {
			return err
		}
		var total float64
		for _, o := range list {
			mid, ok1 := matID[o.code]
			lid, ok2 := locID[o.loc]
			if !ok1 || !ok2 {
				continue
			}
			wid := whID["原料仓"]
			batch := fmt.Sprintf("LQ00%d%s%03d-%s", 1, at.AddDate(0, 0, -1).Format("0601"), rnd.Intn(900)+100, o.suffix)
			line := model.PurInboundLine{
				InboundID: head.ID, MaterialID: mid, Qty: o.qty, WeighQty: o.qty,
				Unit: "吨", BatchNo: batch, WarehouseID: wid, LocationID: lid,
				Price: o.price, Amount: roundN(o.qty*o.price, 2),
			}
			if err := tx.Create(&line).Error; err != nil {
				return err
			}
			if err := ApplyStock(tx, stockMove{
				MaterialID: mid, WarehouseID: wid, LocationID: lid,
				BatchNo: batch, Qty: o.qty, Unit: "吨",
				Direction: model.StockIn, BizType: model.StockBizInit,
				SourceType: "purInbound", SourceID: head.ID, SourceCode: code,
				Operator: "系统初始化", Price: o.price,
			}); err != nil {
				return err
			}
			total += o.qty
		}
		return tx.Model(&model.PurInbound{}).Where("id = ?", head.ID).
			Update("total_qty", roundN(total, 4)).Error
	})
}

// ---- 逐月业务流转 ----

// chemBatchSeq 批号流水，跨月递增保证唯一
type chemBatchSeq struct{ n int }

func (s *chemBatchSeq) next(at time.Time, suffix string) string {
	s.n++
	// 格式参考甲方的 LQ0012607013-B：企业前缀 + 线号 + 年月 + 流水 + 班次
	return fmt.Sprintf("LQ%03d%s%03d-%s", 1, at.Format("0601"), s.n, suffix)
}

// runChemMonth 跑一个月：采购入库 → 生产投料 → 生产入库 → 销售出库。
//
// 顺序不能变：料要先买进来才能投，投完才能产出成品，产出了才能卖。
var batchSeq = &chemBatchSeq{}

// isLast 标记最后一个月。最后一个月会留一张「待生产」的工单，
// 否则演示数据里所有工单都是已领料/已完成，工单的
// 【启动】【领料】【报工】【送检】【入库】按钮全是隐藏的，没法演示流程。
func runChemMonth(m int, isLast bool, monthStart, monthEnd time.Time, matID, supID, cusID, whID, locID map[string]uint,
	rnd *rand.Rand, res *ChemDemoResult) error {

	day := func(offset int) string {
		d := monthStart.AddDate(0, 0, offset)
		if d.After(monthEnd) {
			d = monthEnd
		}
		return d.Format("2006-01-02")
	}

	// ---- 1. 采购：先把本月要用的原料买进来 ----
	rawPlan := map[string]struct {
		qty   float64
		price float64
		sup   string
		loc   string
	}{
		"2010100001": {380 + float64(rnd.Intn(120)), 2800, "GYS001", "高沸物罐I"},
		"2010300001": {140 + float64(rnd.Intn(60)), 2200, "GYS001", "低沸物罐I"},
		"2010100013": {120 + float64(rnd.Intn(60)), 2650, "GYS006", "高沸物罐II"},
		"2011000002": {100 + float64(rnd.Intn(50)), 3100, "GYS005", "高沸物罐II"},
		"LQ030101":   {70 + float64(rnd.Intn(35)), 4200, "GYS002", "三甲储罐"},
		"2010300013": {85 + float64(rnd.Intn(40)), 2150, "GYS003", "低沸物罐I"},
	}

	// 每月的原料不一定全买，随机挑 4~6 种
	codes := make([]string, 0, len(rawPlan))
	for c := range rawPlan {
		codes = append(codes, c)
	}
	// map 遍历无序，用 rnd 洗一下保证每月的组合不同
	for i := len(codes) - 1; i > 0; i-- {
		j := rnd.Intn(i + 1)
		codes[i], codes[j] = codes[j], codes[i]
	}
	buyN := 4
	if buyN > len(codes) {
		buyN = len(codes)
	}

	for i := 0; i < buyN; i++ {
		c := codes[i]
		p := rawPlan[c]
		mid, ok := matID[c]
		if !ok {
			continue
		}
		if err := mkPurchase(mid, supID[p.sup], whID["原料仓"], locID[p.loc],
			p.qty, p.price, day(i*2), batchSeq, rnd); err != nil {
			return err
		}
	}

	// ---- 2. 生产：3~4 批 ----
	// 产量按有机硅装置的常见规模定：一釜 60~120 吨。
	// 原来 8~35 吨/批配 250kW 反应釜，算出来吨耗电 1.1 万 kWh，
	// 比工业硅冶炼还高，一看就假。
	products := []struct {
		code  string
		qty   []float64
		shift []string
	}{
		{"LQ010801", []float64{90, 110, 130}, []string{"A", "B"}},
		{"LQ010803", []float64{60, 80, 100}, []string{"A", "B"}},
		{"LQ010804", []float64{50, 70, 90}, []string{"A", "B"}},
		{"LQ010806", []float64{40, 55, 70}, []string{"A", "B"}},
	}

	batchN := 3 + rnd.Intn(2)
	for i := 0; i < batchN; i++ {
		p := products[rnd.Intn(len(products))]
		mid, ok := matID[p.code]
		if !ok {
			continue
		}
		qty := p.qty[rnd.Intn(len(p.qty))]
		shift := p.shift[rnd.Intn(len(p.shift))]
		feedDate := day(10 + i*4)

		// 最后一张只建工单，不投料不入库 → 停在「待生产 / 未领料」，
		// 演示时可以完整走一遍 启动→领料→报工→送检→入库
		if isLast && i == batchN-1 {
			if err := mkPendingOrder(mid, qty, shift, feedDate, rnd); err != nil {
				return err
			}
			continue
		}
		if err := mkProduction(mid, qty, shift, feedDate, whID, locID, rnd, res); err != nil {
			return err
		}
	}

	// ---- 3. 销售：3~5 单 ----
	salProducts := []string{"LQ010801", "LQ010803", "LQ010804", "LQ010806"}
	customers := []string{"KH001", "KH002", "KH003", "KH004"}
	salN := 3 + rnd.Intn(3)
	for i := 0; i < salN; i++ {
		c := salProducts[rnd.Intn(len(salProducts))]
		mid, ok := matID[c]
		if !ok {
			continue
		}
		// 卖的量不能超过现有库存，否则出库会失败
		avail, _ := StockQty(global.GVA_DB, mid)
		if avail < 3 {
			continue
		}
		// 一车通常 20~35 吨
		qty := 20 + float64(rnd.Intn(16))
		if qty > avail*0.7 {
			qty = roundN(avail*0.7, 2)
		}
		if qty < 5 {
			continue
		}
		price := map[string]float64{
			"LQ010801": 9800, "LQ010803": 8600, "LQ010804": 11500, "LQ010806": 15800,
		}[c]
		if err := mkSale(mid, cusID[customers[rnd.Intn(len(customers))]],
			whID["成品仓"], qty, price, day(18+i*3), rnd); err != nil {
			return err
		}
	}
	return nil
}

// mkPurchase 生成一条完整的采购链：订单 → 收料通知 → 入库（全部已审核）
func mkPurchase(materialID, supplierID, warehouseID, locationID uint,
	qty, price float64, dateStr string, seq *chemBatchSeq, rnd *rand.Rand) error {

	at, _ := parseDate(dateStr)
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 采购订单
		oc, err := NextDocCodeAt(tx, "pur_order", "CGDD", at)
		if err != nil {
			return err
		}
		order := model.PurOrder{
			DocFields:  model.DocFields{Code: oc, Status: model.DocAudited},
			SupplierID: supplierID, OrderDate: dateStr, Buyer: "采购员",
			ContractNo:  fmt.Sprintf("1240-XS-%s%03d", dateStr[2:4]+dateStr[5:7], rnd.Intn(900)+100),
			DeliveryWay: "自提", TotalQty: qty,
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.PurOrderLine{
			OrderID: order.ID, MaterialID: materialID, Qty: qty, Unit: "吨",
			Price: price, Amount: roundN(qty*price, 2), ArrivedQty: qty,
		}).Error; err != nil {
			return err
		}

		// 收料通知单
		nc, err := NextDocCodeAt(tx, "pur_receipt_notice", "SLTZ", at)
		if err != nil {
			return err
		}
		notice := model.PurReceiptNotice{
			DocFields:  model.DocFields{Code: nc, Status: model.DocAudited},
			SupplierID: supplierID, OrderID: order.ID, NoticeDate: dateStr,
			ContractNo: order.ContractNo, Logistics: "宜昌三泰物流有限公司",
		}
		if err := tx.Create(&notice).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.PurReceiptNoticeLine{
			NoticeID: notice.ID, MaterialID: materialID, Qty: qty, Unit: "吨",
		}).Error; err != nil {
			return err
		}

		// 入库单（这一步产生库存）
		ic, err := NextDocCodeAt(tx, "pur_inbound", "CGRK", at)
		if err != nil {
			return err
		}
		batch := seq.next(at, "A")
		inbound := model.PurInbound{
			DocFields:  model.DocFields{Code: ic, Status: model.DocAudited},
			SupplierID: supplierID, NoticeID: notice.ID, OrderID: order.ID,
			InboundType: "标准采购入库", InboundDate: dateStr,
			ContractNo: order.ContractNo, DeliveryWay: "自提",
			Logistics: "宜昌三泰物流有限公司", TotalQty: qty,
		}
		if err := tx.Create(&inbound).Error; err != nil {
			return err
		}
		// 磅差：实收和过磅略有差异，演示磅差管理
		weigh := roundN(qty*(1+float64(rnd.Intn(21)-10)/2000), 4)
		if err := tx.Create(&model.PurInboundLine{
			InboundID: inbound.ID, MaterialID: materialID, Qty: qty, WeighQty: weigh,
			Unit: "吨", BatchNo: batch, WarehouseID: warehouseID, LocationID: locationID,
			Price: price, Amount: roundN(qty*price, 2),
			AuxAttr: "浅黄色透明液体，无机碱杂质",
		}).Error; err != nil {
			return err
		}

		// 磅单
		gross := qty*1000 + 15000
		if err := tx.Create(&model.Weighbridge{
			WeighDate: dateStr, SupplierID: supplierID, MaterialID: materialID,
			VehicleNo:   fmt.Sprintf("鄂E%05d", rnd.Intn(90000)+10000),
			GrossWeight: roundN(gross, 2), TareWeight: 15000,
			NetWeight: roundN(qty*1000, 2), Received: qty,
			Diff: roundN(weigh-qty, 4), Operator: "过磅员", InboundID: inbound.ID,
		}).Error; err != nil {
			return err
		}

		return ApplyStock(tx, stockMove{
			MaterialID: materialID, WarehouseID: warehouseID, LocationID: locationID,
			BatchNo: batch, Qty: qty, Unit: "吨",
			Direction: model.StockIn, BizType: model.StockBizPurIn,
			SourceType: "purInbound", SourceID: inbound.ID, SourceCode: ic,
			Operator: "仓管员", Price: price, AuxAttr: "浅黄色透明液体",
		})
	})
}

// mkProduction 生成一条完整的生产链：生产订单 → 投料单 → 生产入库单
func mkProduction(productID uint, qty float64, shift, dateStr string,
	whID, locID map[string]uint, rnd *rand.Rand, res *ChemDemoResult) error {

	// 配方决定要投哪些料，先算出来再检查库存
	bom, err := FindDefaultBom(productID)
	if err != nil {
		return nil // 没有配方就跳过这批，不阻断整个生成
	}
	var bomLines []model.BomLine
	if err := global.GVA_DB.Where("bom_id = ?", bom.ID).Find(&bomLines).Error; err != nil {
		return err
	}
	if len(bomLines) == 0 {
		return nil
	}

	// 库存不够就先跳过：演示数据宁可少一批，也不要出负数库存
	ratio := qty / bom.OutputQty
	for _, l := range bomLines {
		need := l.Qty * ratio * (1 + l.LossRate)
		if err := CheckStockEnough(global.GVA_DB, l.MaterialID, need); err != nil {
			return nil
		}
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		batch := batchSeq.next(time.Now(), shift)

		// 生产订单（复用 mfg_work_order，带批次/配方/工艺）
		var route model.Route
		_ = tx.Where("material_id = ? AND status = ?", productID, "启用").First(&route).Error
		oc := fmt.Sprintf("GD-%s-%d", dateStr[:7], rnd.Intn(900)+100)
		// 随机挑一台反应釜：现场是几台釜轮着用，固定挑第一台看不出排产
		var reacs []model.Device
		tx.Select("id", "area_id").Where("device_class = ?", "反应釜").Find(&reacs)
		var dev model.Device
		if len(reacs) > 0 {
			dev = reacs[rnd.Intn(len(reacs))]
		}
		// 部门从设备所属区域反查：设备挂在区域上，区域挂在部门上
		var deptID uint
		if dev.AreaID > 0 {
			var area model.Area
			if tx.Select("dept_id").First(&area, dev.AreaID).Error == nil {
				deptID = area.DeptID
			}
		}
		// 班组从主数据选：shift 是 "A"/"B"，映射到甲/乙班
		shiftName := map[string]string{"A": "甲班", "B": "乙班"}[shift]
		if shiftName == "" {
			shiftName = "甲班"
		}
		var tm model.Team
		tx.Where("shift = ?", shiftName).Order("id asc").First(&tm)

		order := model.MfgWorkOrder{
			Code: oc, ProductID: productID, PlanQty: qty, DoneQty: qty,
			DeviceID: dev.ID, DeptID: deptID,
			Team: tm.Name, TeamID: tm.ID,
			StartDate: dateStr, DueDate: dateStr,
			Status: model.MfgOrderFinished,
			// 演示数据每张工单都投了料，领料状态直接给已领料
			FeedStatus: model.FeedAll,
			BatchNo:    batch, BomID: bom.ID, RouteID: route.ID,
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		// 投料单
		fc, err := NextDocCode(tx, "mfg_feeding", "TL")
		if err != nil {
			return err
		}
		feed := model.MfgFeeding{
			DocFields: model.DocFields{Code: fc, Status: model.DocAudited},
			OrderID:   order.ID, BatchNo: batch, DeviceID: dev.ID,
			FeedDate: dateStr, Operator: shift + "班操作工", OutputQty: qty,
		}
		if err := tx.Create(&feed).Error; err != nil {
			return err
		}

		var feedTotal float64
		for _, l := range bomLines {
			theory := roundN(l.Qty*ratio*(1+l.LossRate), 4)
			// 实际投料略偏离理论值，制造真实的偏差
			actual := roundN(theory*(1+float64(rnd.Intn(31)-15)/500), 4)
			feedTotal += actual

			// 从多个批次取料：罐区里同一物料常常分几批存着，
			// 只按「单批次够不够」判断会漏掉「总量够但每批都不够」的情况。
			var stocks []model.Stock
			if e := tx.Where("material_id = ? AND qty > 0", l.MaterialID).
				Order("qty desc").Find(&stocks).Error; e != nil {
				return e
			}
			var avail float64
			for _, st := range stocks {
				avail += st.Qty
			}
			if avail+1e-9 < actual {
				return fmt.Errorf("投料时库存不足（物料 %d 需要 %.4f，只有 %.4f）", l.MaterialID, actual, avail)
			}

			remain := actual
			for _, st := range stocks {
				if remain <= 1e-9 {
					break
				}
				take := st.Qty
				if take > remain {
					take = remain
				}
				take = roundN(take, 4)
				if take <= 0 {
					continue
				}
				if err := tx.Create(&model.MfgFeedingLine{
					FeedingID: feed.ID, MaterialID: l.MaterialID,
					TheoryQty: theory, ActualQty: take, Unit: l.Unit,
					WarehouseID: st.WarehouseID, LocationID: st.LocationID, BatchNo: st.BatchNo,
				}).Error; err != nil {
					return err
				}
				if err := ApplyStock(tx, stockMove{
					MaterialID: l.MaterialID, WarehouseID: st.WarehouseID, LocationID: st.LocationID,
					BatchNo: st.BatchNo, Qty: take, Unit: l.Unit,
					Direction: model.StockOut, BizType: model.StockBizFeeding,
					SourceType: "mfgFeeding", SourceID: feed.ID, SourceCode: fc,
					Operator: shift + "班操作工",
				}); err != nil {
					return err
				}
				remain = roundN(remain-take, 4)
			}
		}

		// 生产入库单
		ic, err := NextDocCode(tx, "mfg_inbound", "SCRK")
		if err != nil {
			return err
		}
		// 实际产出比计划少 6%~15%。注意这里的 0.85~0.94 是「产出/计划产出」，
		// 不是收率——收率 = 合格产出 / 投料总量，配方 1.27 吨料出 1 吨货，
		// 所以收率上限就是 0.79，算出 0.6~0.8 是对的。
		outQty := roundN(qty*(0.85+float64(rnd.Intn(91))/1000), 4)
		inbound := model.MfgInbound{
			DocFields: model.DocFields{Code: ic, Status: model.DocAudited},
			OrderID:   order.ID, FeedingID: feed.ID, InboundDate: dateStr,
			Keeper: "成品库管员", TotalQty: outQty,
		}
		if err := tx.Create(&inbound).Error; err != nil {
			return err
		}

		var finLoc uint
		if l, ok := locID["硅油成品罐A"]; ok {
			finLoc = l
		} else if l, ok := locID["硅油成品罐B"]; ok {
			finLoc = l
		} else if l, ok := locID["成品堆场"]; ok {
			finLoc = l
		}
		if err := tx.Create(&model.MfgInboundLine{
			InboundID: inbound.ID, MaterialID: productID, Qty: outQty, Unit: "吨",
			BatchNo: batch, WarehouseID: whID["成品仓"], LocationID: finLoc,
			AuxAttr: "浅黄色透明油状液体，无明显可见机械杂质",
		}).Error; err != nil {
			return err
		}
		if err := ApplyStock(tx, stockMove{
			MaterialID: productID, WarehouseID: whID["成品仓"], LocationID: finLoc,
			BatchNo: batch, Qty: outQty, Unit: "吨",
			Direction: model.StockIn, BizType: model.StockBizMfgIn,
			SourceType: "mfgInbound", SourceID: inbound.ID, SourceCode: ic,
			Operator: "成品库管员", AuxAttr: "浅黄色透明油状液体",
		}); err != nil {
			return err
		}

		// 回写收率
		yield := 0.0
		if feedTotal > 0 {
			yield = roundN(outQty/feedTotal, 4)
		}
		return tx.Model(&model.MfgWorkOrder{}).Where("id = ?", order.ID).Updates(map[string]any{
			"output_qty": outQty,
			"yield_rate": yield,
		}).Error
	})
}

// mkSale 生成一条完整的销售链：订单 → 发货通知 → 出库（全部已审核）
func mkSale(materialID, customerID, warehouseID uint, qty, price float64,
	dateStr string, rnd *rand.Rand) error {

	at, _ := parseDate(dateStr)
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 按批次拆开出库：一次发的货可能来自几个罐
		var stocks []model.Stock
		if err := tx.Where("material_id = ? AND warehouse_id = ? AND qty > 0", materialID, warehouseID).
			Order("qty desc").Find(&stocks).Error; err != nil {
			return err
		}
		var avail float64
		for _, s := range stocks {
			avail += s.Qty
		}
		if avail+1e-9 < qty {
			return nil // 库存不够就整单跳过，不阻断演示数据生成
		}

		oc, err := NextDocCodeAt(tx, "sal_order", "XSDD", at)
		if err != nil {
			return err
		}
		order := model.SalOrder{
			DocFields:  model.DocFields{Code: oc, Status: model.DocAudited},
			CustomerID: customerID, OrderDate: dateStr, Salesman: "业务员",
			ContractNo:  fmt.Sprintf("XS-%s%03d", dateStr[2:4]+dateStr[5:7], rnd.Intn(900)+100),
			DeliveryWay: "物流代运", TotalQty: qty, TotalAmount: roundN(qty*price, 2),
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.SalOrderLine{
			OrderID: order.ID, MaterialID: materialID, Qty: qty, Unit: "吨",
			Price: price, Amount: roundN(qty*price, 2), ShippedQty: qty,
		}).Error; err != nil {
			return err
		}

		nc, err := NextDocCodeAt(tx, "sal_delivery_notice", "FHTZ", at)
		if err != nil {
			return err
		}
		notice := model.SalDeliveryNotice{
			DocFields:  model.DocFields{Code: nc, Status: model.DocAudited},
			CustomerID: customerID, OrderID: order.ID, NoticeDate: dateStr,
			DeliverDate: dateStr, Logistics: "德邦物流",
		}
		if err := tx.Create(&notice).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.SalDeliveryNoticeLine{
			NoticeID: notice.ID, MaterialID: materialID, Qty: qty, Unit: "吨",
		}).Error; err != nil {
			return err
		}

		bc, err := NextDocCodeAt(tx, "sal_outbound", "XSCK", at)
		if err != nil {
			return err
		}
		out := model.SalOutbound{
			DocFields:  model.DocFields{Code: bc, Status: model.DocAudited},
			CustomerID: customerID, NoticeID: notice.ID, OrderID: order.ID,
			OutDate: dateStr, Keeper: "成品库管员",
			VehicleNo: fmt.Sprintf("鄂E%05d", rnd.Intn(90000)+10000),
			Logistics: "德邦物流", TotalQty: qty,
		}
		if err := tx.Create(&out).Error; err != nil {
			return err
		}
		// 按批次依次扣减：一个订单可能发自几个罐
		remain := qty
		for _, b := range stocks {
			if remain <= 1e-9 {
				break
			}
			take := b.Qty
			if take > remain {
				take = remain
			}
			take = roundN(take, 4)
			if take <= 0 {
				continue
			}
			if err := tx.Create(&model.SalOutboundLine{
				OutboundID: out.ID, MaterialID: materialID, Qty: take, Unit: "吨",
				BatchNo: b.BatchNo, WarehouseID: warehouseID, LocationID: b.LocationID,
				Price: price, Amount: roundN(take*price, 2),
			}).Error; err != nil {
				return err
			}
			if err := ApplyStock(tx, stockMove{
				MaterialID: materialID, WarehouseID: warehouseID, LocationID: b.LocationID,
				BatchNo: b.BatchNo, Qty: take, Unit: "吨",
				Direction: model.StockOut, BizType: model.StockBizSalOut,
				SourceType: "salOutbound", SourceID: out.ID, SourceCode: bc,
				Operator: "成品库管员",
			}); err != nil {
				return err
			}
			remain = roundN(remain-take, 4)
		}
		return nil
	})
}

// countRows 数一张表的行数（不含软删除）
func countRows(m any) int {
	var n int64
	global.GVA_DB.Model(m).Count(&n)
	return int(n)
}

// countRowsWhere 带条件的计数
func countRowsWhere(m any, cond string, args ...any) int {
	var n int64
	global.GVA_DB.Model(m).Where(cond, args...).Count(&n)
	return int(n)
}

// ---- 质量数据（P23 化工口径）----

// seedChemQuality 生成检验项 / 检验单 / 明细 / 留样。
//
// 三个阶段的检验单都要有，否则界面上看不出化工和离散制造的区别：
//
//	来料：每张采购入库单对应一张
//	中控：每批生产一张（在反应过程中取样）
//	完工：每批生产入库对应一张，合格的出具 COA
func seedChemQuality(rnd *rand.Rand, res *ChemDemoResult) error {
	// ① 检验项：成品通用 4 项 + 原料通用 2 项
	type itemSpec struct {
		code, name, stage, itemType, unit, method string
		target, lower, upper                      float64
		hasLimit                                  bool
	}
	specs := []itemSpec{
		// 成品检验项
		{"QI-PURITY", "纯度", "成品", "数值", "%", "色谱分析", 99.0, 98.0, 100, true},
		{"QI-PH", "pH值", "成品", "数值", "", "测量", 7.0, 6.0, 8.0, true},
		{"QI-MOIST", "水分", "成品", "数值", "%", "滴定", 0.05, 0, 0.2, true},
		{"QI-APPEAR", "外观", "成品", "外观", "", "目检", 0, 0, 0, false},
		// 中控项目
		{"QI-IP-VISC", "粘度", "过程", "数值", "mPa·s", "测量", 500, 400, 650, true},
		{"QI-IP-TEMP", "反应温度", "过程", "数值", "℃", "测量", 140, 130, 155, true},
		// 来料项目
		{"QI-RM-PURITY", "来料纯度", "来料", "数值", "%", "色谱分析", 92.0, 88.0, 100, true},
		{"QI-RM-APPEAR", "来料外观", "来料", "外观", "", "目检", 0, 0, 0, false},
	}
	var items []model.QaItem
	for _, sp := range specs {
		hasLimit := sp.hasLimit
		items = append(items, model.QaItem{
			Code: sp.code, Name: sp.name, Stage: sp.stage, ItemType: sp.itemType,
			Unit: sp.unit, Target: sp.target,
			LowerLimit: sp.lower, UpperLimit: sp.upper,
			HasLimit: &hasLimit, Method: sp.method,
		})
	}
	if err := global.GVA_DB.Create(&items).Error; err != nil {
		return err
	}
	itemByCode := map[string]model.QaItem{}
	for _, it := range items {
		itemByCode[it.Code] = it
	}

	// ② 来料检验：给每张采购入库单造一张
	var inbounds []model.PurInbound
	if err := global.GVA_DB.Where("status = ?", model.DocAudited).
		Order("id asc").Find(&inbounds).Error; err != nil {
		return err
	}
	seq := 0
	for _, inb := range inbounds {
		var line model.PurInboundLine
		if err := global.GVA_DB.Where("inbound_id = ?", inb.ID).First(&line).Error; err != nil {
			continue
		}
		var sup model.Supplier
		_ = global.GVA_DB.First(&sup, inb.SupplierID).Error

		seq++
		insp := model.QaInspection{
			Code:        fmt.Sprintf("JY-RM-%04d", seq),
			Stage:       model.QaStageIncoming,
			MaterialID:  line.MaterialID,
			BatchNo:     line.BatchNo,
			Supplier:    sup.Name,
			InspectDate: inb.InboundDate,
			InspectQty:  line.Qty,
			SampleQty:   roundN(line.Qty*0.05, 2),
			Result:      model.QaResultPass,
			Inspector:   "化验员甲",
		}
		insp.QualifiedQty = insp.SampleQty
		// 1/12 的概率判不合格，让质量数据不至于全是合格
		if rnd.Intn(12) == 0 {
			insp.Result = model.QaResultFail
			insp.QualifiedQty = roundN(insp.SampleQty*0.8, 2)
		}
		if err := global.GVA_DB.Create(&insp).Error; err != nil {
			return err
		}
		if err := makeQaDetails(insp.ID, []string{"QI-RM-PURITY", "QI-RM-APPEAR"},
			itemByCode, insp.Result == model.QaResultPass, rnd); err != nil {
			return err
		}
	}

	// ③ 中控 + 完工检验：给每个生产订单造
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Order("id asc").Find(&orders).Error; err != nil {
		return err
	}
	for _, o := range orders {
		// 中控：反应过程取样
		seq++
		ip := model.QaInspection{
			Code:         fmt.Sprintf("JY-IP-%04d", seq),
			Stage:        model.QaStageInprocess,
			MaterialID:   o.ProductID,
			BatchNo:      o.BatchNo,
			WorkOrderID:  o.ID,
			InspectDate:  o.StartDate,
			InspectQty:   1,
			SampleQty:    1,
			QualifiedQty: 1,
			Result:       model.QaResultPass,
			Inspector:    "中控员乙",
		}
		if rnd.Intn(10) == 0 {
			ip.Result = model.QaResultFail
			ip.QualifiedQty = 0
			ip.Remark = "粘度偏高，已调整工艺"
		}
		if err := global.GVA_DB.Create(&ip).Error; err != nil {
			return err
		}
		if err := makeQaDetails(ip.ID, []string{"QI-IP-VISC", "QI-IP-TEMP"},
			itemByCode, ip.Result == model.QaResultPass, rnd); err != nil {
			return err
		}

		// 完工：成品入库后检
		var inb model.MfgInbound
		if err := global.GVA_DB.Where("order_id = ?", o.ID).First(&inb).Error; err != nil {
			continue
		}
		var line model.MfgInboundLine
		if err := global.GVA_DB.Where("inbound_id = ?", inb.ID).First(&line).Error; err != nil {
			continue
		}

		seq++
		fin := model.QaInspection{
			Code:        fmt.Sprintf("JY-FG-%04d", seq),
			Stage:       model.QaStageFinal,
			MaterialID:  line.MaterialID,
			BatchNo:     line.BatchNo,
			WorkOrderID: o.ID,
			InspectDate: inb.InboundDate,
			InspectQty:  line.Qty,
			SampleQty:   math.Max(1, math.Ceil(math.Sqrt(line.Qty))),
			Result:      model.QaResultPass,
			Inspector:   "化验员丙",
		}
		fin.QualifiedQty = fin.SampleQty
		if rnd.Intn(14) == 0 {
			fin.Result = model.QaResultFail
			fin.QualifiedQty = roundN(fin.SampleQty*0.7, 2)
			fin.Remark = "纯度偏低，待返工"
		}
		if err := global.GVA_DB.Create(&fin).Error; err != nil {
			return err
		}
		if err := makeQaDetails(fin.ID, []string{"QI-PURITY", "QI-PH", "QI-MOIST", "QI-APPEAR"},
			itemByCode, fin.Result == model.QaResultPass, rnd); err != nil {
			return err
		}

		// 合格的出具 COA + 留样
		if fin.Result == model.QaResultPass {
			if _, e := ConfirmCoa(fin.ID); e == nil {
				res.CoaCount++
			}
			// 留样：保 365 天
			sd := inb.InboundDate
			due := shiftDays(sd, 365*3) // 化工一般留 3 年
			_ = global.GVA_DB.Create(&model.QaSample{
				SampleNo:     fmt.Sprintf("LY-%s", line.BatchNo),
				InspectionID: fin.ID,
				MaterialID:   line.MaterialID,
				BatchNo:      line.BatchNo,
				SampleDate:   sd,
				DueDate:      due,
				Qty:          0.5,
				Unit:         "kg",
				Location:     fmt.Sprintf("留样柜A-第%d层", rnd.Intn(4)+1),
				Status:       "在库",
			}).Error
		}
	}
	return nil
}

// makeQaDetails 给检验单录明细。pass=false 时故意造不合格值。
func makeQaDetails(inspectionID uint, codes []string, itemByCode map[string]model.QaItem,
	pass bool, rnd *rand.Rand) error {

	details := make([]model.QaInspectionDetail, 0, len(codes))
	for _, code := range codes {
		it, ok := itemByCode[code]
		if !ok {
			continue
		}
		d := model.QaInspectionDetail{InspectionID: inspectionID, ItemID: it.ID}

		if it.ItemType == model.QaItemText {
			// 外观类：录文字
			if pass {
				d.MeasuredText = "无色透明液体，无机械杂质"
			} else {
				d.MeasuredText = "浅黄色浑浊，有悬浮物"
			}
			d.Judge = model.QaResultPass
			if !pass {
				d.Judge = model.QaResultFail
			}
		} else {
			// 数值类：在规格范围内随机取值；不合格时故意越界
			lo, hi := it.LowerLimit, it.UpperLimit
			if pass {
				span := hi - lo
				d.Measured = roundN(lo+span*0.15+span*0.7*rnd.Float64(), 4)
				d.Judge = model.QaResultPass
			} else {
				// 低于下限 3%~10%
				d.Measured = roundN(lo*0.93-rnd.Float64()*lo*0.05, 4)
				d.Judge = model.QaResultFail
			}
			// 没上下限的项落在标准值附近
			if hi <= lo {
				d.Measured = roundN(it.Target, 4)
				d.Judge = model.QaResultPass
			}
		}
		details = append(details, d)
	}
	if len(details) == 0 {
		return nil
	}
	return global.GVA_DB.Create(&details).Error
}

// ---- 能源数据：按区域生成，和化工生产同期 ----

// seedChemEnergy 为化工演示期生成能源用量。
//
// 关键点：按【区域】录电量（area_id > 0），这样 energyAreaBreakdown
// 会走「分表实测」而不是「模型估算」——这是 P14 设计里的 L2 层，
// 之前一直没数据，3D/BI 里的能耗数字全是 0 或估算值。
//
// 每日各区域电量 = Σ(该区域设备 功率×班制×负载) + 区域基础负荷(面积×功率密度×12h)
// 全厂总表 = Σ各区 × 校准系数(0.97~1.05)，模拟线损和未装表的负荷。
func seedChemEnergy(startMonth time.Time, months int, rnd *rand.Rand) error {
	today := time.Now()

	// 清掉旧能源数据：化工场景不该保留旧演示的日期段
	if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(&model.EnergyDaily{}).Error; err != nil {
		return err
	}
	if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(&model.DeviceEnergy{}).Error; err != nil {
		return err
	}

	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return err
	}
	var devs []model.Device
	if err := global.GVA_DB.Find(&devs).Error; err != nil {
		return err
	}

	// 每区设备日耗与基础负荷
	devKwhByArea := map[uint]float64{}
	for _, d := range devs {
		if d.RatedPower <= 0 || d.AreaID == 0 {
			continue
		}
		load := d.LoadFactor
		if load <= 0 {
			load = 0.75
		}
		duty := d.DutyHours
		if duty <= 0 {
			duty = 8
		}
		devKwhByArea[d.AreaID] += d.RatedPower * duty * load
	}
	baseKwhByArea := map[uint]float64{}
	for _, a := range areas {
		density := a.LoadDensity
		if density <= 0 {
			density = model.DefaultLoadDensity(a.AreaType)
		}
		baseKwhByArea[a.ID] = a.AreaM2 * density / 1000 * 12
	}

	rows := make([]model.EnergyDaily, 0, months*31*len(areas)*2)
	for m := 0; m < months; m++ {
		ms := startMonth.AddDate(0, m, 0)
		days := 31
		if next := ms.AddDate(0, 1, 0); next.Month() != ms.Month() {
			days = next.AddDate(0, 0, -1).Day()
		} else {
			days = ms.AddDate(0, 1, -1).Day()
		}
		for d := 1; d <= days; d++ {
			day := time.Date(ms.Year(), ms.Month(), d, 0, 0, 0, 0, time.Local)
			if day.After(today) {
				continue
			}
			date := day.Format("2006-01-02")

			// 季节与周末波动
			season := 1.0
			switch month := int(day.Month()); {
			case month >= 6 && month <= 9:
				season = 1.08
			case month == 12 || month <= 2:
				season = 1.05
			}
			weekend := 1.0
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				weekend = 0.82
			}
			noise := func() float64 { return 1 + (rnd.Float64()-0.5)*0.10 }

			var plantTotal float64
			for _, a := range areas {
				kwh := (devKwhByArea[a.ID] + baseKwhByArea[a.ID]) * season * weekend * noise()
				if kwh <= 0 {
					continue
				}
				rows = append(rows, model.EnergyDaily{
					StatDate: date, EnergyType: model.EnergyElectricity,
					UsageAmount: roundN(kwh, 1), Unit: "kWh",
					AreaID: a.ID, DeptID: a.DeptID,
					DataSource: model.SourceManual,
					Remark:     "化工演示：区域分表",
				})
				plantTotal += kwh
			}

			// 全厂总表（含线损与未装表负荷）
			if plantTotal > 0 {
				rows = append(rows, model.EnergyDaily{
					StatDate: date, EnergyType: model.EnergyElectricity,
					UsageAmount: roundN(plantTotal*(0.97+rnd.Float64()*0.08), 1), Unit: "kWh",
					DataSource: model.SourceManual,
					Remark:     "化工演示：全厂总表",
				})
			}

			// 水/蒸汽/天然气只录全厂总量（化工这几种通常单一总表）
			rows = append(rows,
				model.EnergyDaily{
					StatDate: date, EnergyType: model.EnergyWater,
					UsageAmount: roundN(420*season*weekend*noise(), 1), Unit: "吨",
					DataSource: model.SourceManual, Remark: "化工演示：全厂水表",
				},
				model.EnergyDaily{
					StatDate: date, EnergyType: model.EnergySteam,
					UsageAmount: roundN(180*season*weekend*noise(), 1), Unit: "吨",
					DataSource: model.SourceManual, Remark: "化工演示：蒸汽总表",
				},
				model.EnergyDaily{
					StatDate: date, EnergyType: model.EnergyGas,
					UsageAmount: roundN(260*season*weekend*noise(), 1), Unit: "m³",
					DataSource: model.SourceManual, Remark: "化工演示：天然气总表",
				},
			)
		}
	}

	if _, err := SaveUsageBatch(rows); err != nil {
		return err
	}

	// 设备日能耗按新的设备台账重算一遍
	_, err := RecalcDeviceEnergy(startMonth.Format("2006-01-02"), today.Format("2006-01-02"))
	return err
}

// ---- 班组与计量单位 ----

// seedChemTeamUnit 造班组和计量单位。
//
// 计量单位按金蝶口径：单位组 + 基本单位 + 换算率。
// 换算率定义：1 个本单位 = N 个基本单位（吨 = 1000，克 = 0.001）。
func seedChemTeamUnit() error {
	// 硬删重建：code 有唯一索引，软删的行占着键
	if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(&model.Team{}).Error; err != nil {
		return err
	}
	if err := global.GVA_DB.Unscoped().Where("1 = 1").Delete(&model.Unit{}).Error; err != nil {
		return err
	}

	// 班组：按化工车间和班次配
	var depts []model.Department
	global.GVA_DB.Order("id asc").Find(&depts)
	deptID := func(i int) uint {
		if len(depts) == 0 {
			return 0
		}
		return depts[i%len(depts)].ID
	}

	teams := []model.Team{
		{Code: "BZ-01", Name: "硅油车间甲班", DeptID: deptID(0), Shift: "甲班", Leader: "王建国", MemberCount: 12, Status: "启用"},
		{Code: "BZ-02", Name: "硅油车间乙班", DeptID: deptID(0), Shift: "乙班", Leader: "李卫东", MemberCount: 11, Status: "启用"},
		{Code: "BZ-03", Name: "硅油车间丙班", DeptID: deptID(0), Shift: "丙班", Leader: "张海涛", MemberCount: 10, Status: "启用"},
		{Code: "BZ-04", Name: "联合车间甲班", DeptID: deptID(1), Shift: "甲班", Leader: "刘志强", MemberCount: 9, Status: "启用"},
		{Code: "BZ-05", Name: "联合车间乙班", DeptID: deptID(1), Shift: "乙班", Leader: "陈明文", MemberCount: 9, Status: "启用"},
		{Code: "BZ-06", Name: "动力站运行班", DeptID: deptID(2), Shift: "常白班", Leader: "赵国庆", MemberCount: 6, Status: "启用"},
	}
	for i := range teams {
		teams[i].ID = 0
	}
	if err := global.GVA_DB.Create(&teams).Error; err != nil {
		return err
	}

	// 计量单位：三组，覆盖化工常见单位
	units := []model.Unit{
		// 重量组：基本单位「千克」
		{Code: "KG", Name: "千克", GroupCode: "WEIGHT", GroupName: "重量组", IsBase: true, Rate: 1, Precision: 2, Status: "启用"},
		{Code: "TON", Name: "吨", GroupCode: "WEIGHT", GroupName: "重量组", IsBase: false, Rate: 1000, Precision: 4, Status: "启用"},
		{Code: "G", Name: "克", GroupCode: "WEIGHT", GroupName: "重量组", IsBase: false, Rate: 0.001, Precision: 2, Status: "启用"},
		{Code: "MG", Name: "毫克", GroupCode: "WEIGHT", GroupName: "重量组", IsBase: false, Rate: 0.000001, Precision: 2, Status: "启用"},
		// 体积组：基本单位「升」
		{Code: "L", Name: "升", GroupCode: "VOLUME", GroupName: "体积组", IsBase: true, Rate: 1, Precision: 2, Status: "启用"},
		{Code: "M3", Name: "立方米", GroupCode: "VOLUME", GroupName: "体积组", IsBase: false, Rate: 1000, Precision: 4, Status: "启用"},
		{Code: "ML", Name: "毫升", GroupCode: "VOLUME", GroupName: "体积组", IsBase: false, Rate: 0.001, Precision: 2, Status: "启用"},
		// 数量组：基本单位「个」
		{Code: "PCS", Name: "个", GroupCode: "QUANTITY", GroupName: "数量组", IsBase: true, Rate: 1, Precision: 0, Status: "启用"},
		{Code: "BOX", Name: "箱", GroupCode: "QUANTITY", GroupName: "数量组", IsBase: false, Rate: 12, Precision: 2, Status: "启用"},
		{Code: "BAG", Name: "袋", GroupCode: "QUANTITY", GroupName: "数量组", IsBase: false, Rate: 25, Precision: 2, Status: "启用"},
		// 能量组：基本单位「千瓦时」
		{Code: "KWH", Name: "千瓦时", GroupCode: "ENERGY", GroupName: "能量组", IsBase: true, Rate: 1, Precision: 2, Status: "启用"},
		{Code: "MWH", Name: "兆瓦时", GroupCode: "ENERGY", GroupName: "能量组", IsBase: false, Rate: 1000, Precision: 4, Status: "启用"},
	}
	for i := range units {
		units[i].ID = 0
	}
	return global.GVA_DB.Create(&units).Error
}

// mkPendingOrder 只建一张「待生产」工单，不投料、不入库。
// 用途：给演示留一张能从头走流程的工单。
func mkPendingOrder(productID uint, qty float64, shift, dateStr string, rnd *rand.Rand) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var bom model.Bom
		if err := tx.Where("material_id = ? AND status = ?", productID, "启用").
			Order("id desc").First(&bom).Error; err != nil {
			return nil // 没配方就不造这张演示单，不阻断整体生成
		}
		var route model.Route
		_ = tx.Where("material_id = ? AND status = ?", productID, "启用").
			Order("id desc").First(&route).Error

		shiftName := map[string]string{"A": "甲班", "B": "乙班"}[shift]
		if shiftName == "" {
			shiftName = "甲班"
		}
		var tm model.Team
		tx.Where("shift = ?", shiftName).Order("id asc").First(&tm)

		var dev model.Device
		tx.Select("id", "area_id").Where("device_class = ?", "反应釜").
			Order("id asc").First(&dev)

		batchNo, err := NextBatchNo(tx, 0, tm.Shift, time.Now())
		if err != nil {
			return err
		}

		o := model.MfgWorkOrder{
			Code:      fmt.Sprintf("GD-%s-%d", dateStr[:7], rnd.Intn(900)+100),
			ProductID: productID, PlanQty: qty, DoneQty: 0,
			DeviceID: dev.ID, DeptID: 0,
			Team: tm.Name, TeamID: tm.ID,
			BatchNo:    batchNo,
			FeedStatus: model.FeedNone,
			StartDate:  dateStr, DueDate: dateStr,
			Status:  model.MfgOrderPending,
			BomID:   bom.ID,
			RouteID: route.ID,
			Remark:  "演示用：待生产的工单，可完整走一遍生产流程",
		}
		return tx.Create(&o).Error
	})
}
