package service

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 化工全流程模拟数据。
//
// 与旧 GenerateChemDemo 的区别：
//   - 日期区间由用户指定，不再锚定“今天”；
//   - 主数据只补不删；
//   - 补齐生产计划/领料/报工/退料/联副产品，来料检验物料行；
//   - 补光伏日数据、设备状态流水/维保/维修/预测规则；
//   - 单据号/批号/报警时间按业务日期生成。
//
// 旧的 GenerateChemDemo 保留原入口，内部复用本文件的生成逻辑。

type simRefs struct {
	material  map[string]uint
	supplier  map[string]uint
	customer  map[string]uint
	warehouse map[string]uint
	location  map[string]uint
}

func loadSimRefs() (*simRefs, error) {
	refs := &simRefs{
		material:  map[string]uint{},
		supplier:  map[string]uint{},
		customer:  map[string]uint{},
		warehouse: map[string]uint{},
		location:  map[string]uint{},
	}
	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code").Find(&mats).Error; err != nil {
		return nil, err
	}
	for _, m := range mats {
		refs.material[m.Code] = m.ID
	}
	var sups []model.Supplier
	if err := global.GVA_DB.Select("id", "code").Find(&sups).Error; err != nil {
		return nil, err
	}
	for _, s := range sups {
		refs.supplier[s.Code] = s.ID
	}
	var cuss []model.Customer
	if err := global.GVA_DB.Select("id", "code").Find(&cuss).Error; err != nil {
		return nil, err
	}
	for _, c := range cuss {
		refs.customer[c.Code] = c.ID
	}
	var whs []model.Warehouse
	if err := global.GVA_DB.Select("id", "name").Find(&whs).Error; err != nil {
		return nil, err
	}
	for _, w := range whs {
		refs.warehouse[w.Name] = w.ID
	}
	var locs []model.Location
	if err := global.GVA_DB.Select("id", "name").Find(&locs).Error; err != nil {
		return nil, err
	}
	for _, l := range locs {
		refs.location[l.Name] = l.ID
	}
	return refs, nil
}

func (r *simRefs) firstSupplier() uint {
	for _, id := range r.supplier {
		return id
	}
	return 0
}

func (r *simRefs) firstCustomer() uint {
	for _, id := range r.customer {
		return id
	}
	return 0
}

// generateSimulationData 主编排。
func generateSimulationData(r *SimulationRange, seed int64, scanAlarm bool) (*SimulationResult, error) {
	// 主数据补齐单独用一条随机序列：这样第一次生成（要补主数据）和
	// 第二次生成（主数据已存在）不会因为少抽了几次随机数而让业务数据变样。
	seedRnd := rand.New(rand.NewSource(seed ^ 0x5f3759df))
	warnings, err := ensureSimulationMasters(r, seedRnd)
	if err != nil {
		return nil, err
	}
	// 主数据确认齐全后再清业务数据，避免“清完了发现缺配方”。
	if err := clearSimulationBusinessData(); err != nil {
		return nil, err
	}
	refs, err := loadSimRefs()
	if err != nil {
		return nil, fmt.Errorf("读取主数据失败：%w", err)
	}
	// 每条业务线用独立随机序列：生产批次因库存不足被跳过时，
	// 不会把后面质量/能源的随机数整体错位，演示数据才能稳定复现。
	periodRnd := rand.New(rand.NewSource(seed ^ 0x2222))
	openRnd := rand.New(rand.NewSource(seed ^ 0x1111))
	returnRnd := rand.New(rand.NewSource(seed ^ 0x3333))
	qualityRnd := rand.New(rand.NewSource(seed ^ 0x4444))
	devRnd := rand.New(rand.NewSource(seed ^ 0x5555))
	energyRnd := rand.New(rand.NewSource(seed ^ 0x6666))
	pvRnd := rand.New(rand.NewSource(seed ^ 0x7777))

	if err := seedSimulationOpeningStock(refs, r.Start, openRnd); err != nil {
		return nil, fmt.Errorf("生成期初库存失败：%w", err)
	}

	periods := simulationPeriods(r)
	skipped := 0
	for i, p := range periods {
		isLast := i == len(periods)-1
		sk, w, e := runSimulationPeriod(refs, p, isLast, r, periodRnd)
		if e != nil {
			return nil, fmt.Errorf("生成 %s ~ %s 失败：%w",
				p.Start.Format("2006-01-02"), p.End.Format("2006-01-02"), e)
		}
		skipped += sk
		warnings = append(warnings, w...)
	}

	if skipped > 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%d 个生产批次因原料库存不足被跳过；可扩大时间范围或在主数据中补充期初库存", skipped))
	}
	if err := syncSimulationPlanStatuses(); err != nil {
		return nil, fmt.Errorf("回写生产计划状态失败：%w", err)
	}
	warnings = append(warnings, generateSimulationReturns(r, returnRnd)...)
	if err := generateSimulationQuality(r, qualityRnd); err != nil {
		return nil, fmt.Errorf("生成质量数据失败：%w", err)
	}
	if err := generateSimulationDevHistory(r, devRnd); err != nil {
		return nil, fmt.Errorf("生成设备数据失败：%w", err)
	}
	if err := generateSimulationEnergy(r, energyRnd); err != nil {
		return nil, fmt.Errorf("生成能源数据失败：%w", err)
	}
	if _, err := RecalcDeviceEnergy(r.Start.Format("2006-01-02"), r.End.Format("2006-01-02")); err != nil {
		return nil, fmt.Errorf("计算设备能耗失败：%w", err)
	}
	if err := generateSimulationPv(r, pvRnd); err != nil {
		return nil, fmt.Errorf("生成光伏数据失败：%w", err)
	}
	if scanAlarm {
		warnings = append(warnings, generateSimulationAlarms(r)...)
	}
	if err := generateSimulationCosts(r); err != nil {
		warnings = append(warnings, "批次成本核算部分失败："+err.Error())
	}

	counts, _, err := collectSimulationCounts()
	if err != nil {
		return nil, fmt.Errorf("统计生成结果失败：%w", err)
	}
	out := make([]SimulationCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, SimulationCount{Group: c.Group, Key: c.Key, Label: c.Label, Count: c.Count})
	}
	return &SimulationResult{
		StartDate:      r.Start.Format("2006-01-02"),
		EndDate:        r.End.Format("2006-01-02"),
		Seed:           seed,
		Counts:         out,
		Warnings:       dedupeStrings(warnings),
		SkippedBatches: skipped,
	}, nil
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// ---- 期初库存 ----

// seedSimulationOpeningStock 在区间开始前放一批原料，保证第一批生产有料。
func seedSimulationOpeningStock(refs *simRefs, start time.Time, rnd *rand.Rand) error {
	type opening struct {
		code  string
		loc   string
		qty   float64
		price float64
	}
	list := []opening{
		{"2010100001", "高沸物罐I", 600, 2800},
		{"2010300001", "低沸物罐I", 260, 2200},
		{"2010300006", "低沸物罐I", 180, 2250},
		{"2011000002", "高沸物罐II", 200, 3100},
		{"LQ030101", "三甲储罐", 150, 4200},
		{"LQ050201", "高沸物罐II", 180, 3000},
	}
	at := start.AddDate(0, 0, -1)
	dateStr := at.Format("2006-01-02")

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		code, err := NextDocCodeAt(tx, "pur_inbound", "CGRK", at)
		if err != nil {
			return err
		}
		supplierID := refs.supplier["GYS001"]
		if supplierID == 0 {
			supplierID = refs.firstSupplier()
		}
		head := model.PurInbound{
			DocFields:   model.DocFields{Code: code, Status: model.DocAudited},
			SupplierID:  supplierID,
			InboundType: "期初库存",
			InboundDate: dateStr,
			Remark:      "模拟数据：期初库存",
		}
		if err := tx.Create(&head).Error; err != nil {
			return err
		}
		var total float64
		for _, o := range list {
			mid := refs.material[o.code]
			lid := refs.location[o.loc]
			if mid == 0 || lid == 0 {
				continue
			}
			wid := refs.warehouse["原料仓"]
			if wid == 0 {
				continue
			}
			batch := fmt.Sprintf("LQ001%s%03d-A", at.Format("0601"), rnd.Intn(900)+100)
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

// ---- 周期业务 ----

var errSimStockShortage = errors.New("simulation: stock shortage")

type simBatch struct {
	productID uint
	qty       float64
	shift     string
	date      time.Time
	planID    uint
}

// runSimulationPeriod 跑一个自然月片段：计划 → 采购 → 生产 → 销售。
func runSimulationPeriod(refs *simRefs, p SimulationRange, isLast bool, whole *SimulationRange,
	rnd *rand.Rand) (skipped int, warnings []string, err error) {

	density := simMax(0.15, float64(p.Days)/30.0)
	day := func(offset int) time.Time {
		return simClampDate(p.Start.AddDate(0, 0, offset), p.Start, p.End)
	}

	// ---- 1. 采购 ----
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
		"LQ050201":   {90 + float64(rnd.Intn(40)), 3000, "GYS001", "高沸物罐II"},
	}
	codes := make([]string, 0, len(rawPlan))
	for c := range rawPlan {
		codes = append(codes, c)
	}
	for i := len(codes) - 1; i > 0; i-- {
		j := rnd.Intn(i + 1)
		codes[i], codes[j] = codes[j], codes[i]
	}
	// 每个月把配方用到的 6 种原料都补一遍。之前随机只买 4~6 种，
	// 缺一种就会让整批生产因库存不足被跳过，演示数据出现空洞。
	buyN := len(codes)
	purchaseSeq := &chemBatchSeq{}
	for i := 0; i < buyN; i++ {
		c := codes[i]
		sp := rawPlan[c]
		mid := refs.material[c]
		if mid == 0 {
			continue
		}
		supID := refs.supplier[sp.sup]
		if supID == 0 {
			supID = refs.firstSupplier()
		}
		wid := refs.warehouse["原料仓"]
		lid := refs.location[sp.loc]
		if supID == 0 || wid == 0 || lid == 0 {
			continue
		}
		qty := roundN(sp.qty*simMax(density, 0.35), 2)
		d := day(i)
		if err := mkPurchase(mid, supID, wid, lid, qty, sp.price,
			d.Format("2006-01-02"), purchaseSeq, rnd); err != nil {
			return skipped, warnings, err
		}
	}

	// ---- 2. 生产计划 + 批次 ----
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
	batchN := clampInt(int(math.Round((3+float64(rnd.Intn(2)))*density)), 1, 5)
	// 最后一段如果只有 1 批，又要把这一批留成“待生产”，当月就没有任何产出。
	// 区间够 4 天时至少排 2 批：一批完工进当月报表，一批留在制给首页看。
	if isLast && p.Days >= 4 && batchN < 3 {
		batchN = 3
	}
	batches := make([]simBatch, 0, batchN)
	for i := 0; i < batchN; i++ {
		sp := products[rnd.Intn(len(products))]
		mid := refs.material[sp.code]
		if mid == 0 {
			continue
		}
		offset := 3
		if batchN > 1 && p.Days > 6 {
			offset = 3 + i*(p.Days-6)/(batchN-1)
		}
		batches = append(batches, simBatch{
			productID: mid,
			qty:       sp.qty[rnd.Intn(len(sp.qty))],
			shift:     sp.shift[rnd.Intn(len(sp.shift))],
			date:      day(offset),
		})
	}

	// 先建计划：同一产品按本段批次合计一张计划。
	planByProduct := map[uint]uint{}
	productQty := map[uint]float64{}
	productFirst := map[uint]time.Time{}
	productLast := map[uint]time.Time{}
	for _, b := range batches {
		productQty[b.productID] += b.qty
		if _, ok := productFirst[b.productID]; !ok || b.date.Before(productFirst[b.productID]) {
			productFirst[b.productID] = b.date
		}
		if b.date.After(productLast[b.productID]) {
			productLast[b.productID] = b.date
		}
	}
	for i, b := range batches {
		if _, ok := planByProduct[b.productID]; ok {
			batches[i].planID = planByProduct[b.productID]
			continue
		}
		plan, e := createSimPlan(b.productID, productQty[b.productID],
			productFirst[b.productID], productLast[b.productID], rnd)
		if e != nil {
			return skipped, warnings, e
		}
		planByProduct[b.productID] = plan.ID
		batches[i].planID = plan.ID
	}

	// ---- 3. 生产 ----
	for i, b := range batches {
		complete := true
		if isLast && i == len(batches)-1 && whole.End.After(time.Now().AddDate(0, 0, -7)) {
			// 最后一张停在“待生产”，留一个可完整演示流程的入口。
			if _, e := createSimPendingOrder(refs, b, rnd); e != nil {
				return skipped, warnings, e
			}
			continue
		}
		if isLast && len(batches) >= 3 && i == len(batches)-2 &&
			whole.End.After(time.Now().AddDate(0, 0, -7)) {
			complete = false // 倒数第二张停在“进行中”，演示领料/报工但未入库
		}
		ok, e := mkSimProduction(refs, b, complete, p.End, rnd)
		if e != nil {
			if errors.Is(e, errSimStockShortage) {
				skipped++
				continue
			}
			return skipped, warnings, e
		}
		if !ok {
			skipped++
		}
	}

	// ---- 4. 销售 ----
	salProducts := []string{"LQ010801", "LQ010803", "LQ010804", "LQ010806"}
	customers := []string{"KH001", "KH002", "KH003", "KH004"}
	salN := clampInt(int(math.Round(4*density)), 1, 6)
	for i := 0; i < salN; i++ {
		c := salProducts[rnd.Intn(len(salProducts))]
		mid := refs.material[c]
		if mid == 0 {
			continue
		}
		avail, _ := StockQty(global.GVA_DB, mid)
		if avail < 3 {
			continue
		}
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
		sup := refs.customer[customers[rnd.Intn(len(customers))]]
		if sup == 0 {
			sup = refs.firstCustomer()
		}
		if sup == 0 {
			continue
		}
		wid := refs.warehouse["成品仓"]
		if wid == 0 {
			continue
		}
		d := day(15 + i*3)
		if err := mkSale(mid, sup, wid, qty, price, d.Format("2006-01-02"), rnd); err != nil {
			return skipped, warnings, err
		}
	}
	return skipped, warnings, nil
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func nextSimCode(tx *gorm.DB, m any, column, base string) (string, error) {
	var last string
	if err := tx.Model(m).Select(column).Where(column+" LIKE ?", base+"%").
		Order(column + " desc").Limit(1).Scan(&last).Error; err != nil {
		return "", err
	}
	seq := 1
	if len(last) >= len(base)+3 {
		var n int
		if _, e := fmt.Sscanf(last[len(base):len(base)+3], "%03d", &n); e == nil {
			seq = n + 1
		}
	}
	for i := 0; i < 300; i++ {
		code := fmt.Sprintf("%s%03d", base, seq+i)
		var n int64
		if err := tx.Model(m).Where(column+" = ?", code).Count(&n).Error; err != nil {
			return "", err
		}
		if n == 0 {
			return code, nil
		}
	}
	return "", fmt.Errorf("编号生成失败")
}

func createSimPlan(productID uint, qty float64, first, last time.Time, rnd *rand.Rand) (*model.MfgPlan, error) {
	base := "JH-" + first.Format("200601") + "-"
	code, err := nextSimCode(global.GVA_DB, &model.MfgPlan{}, "code", base)
	if err != nil {
		return nil, err
	}
	// 车间从产品默认配方/设备反查不到时留空，页面允许空车间。
	plan := model.MfgPlan{
		Code:      code,
		ProductID: productID,
		PlanQty:   roundN(qty, 2),
		StartDate: first.Format("2006-01-02"),
		EndDate:   last.Format("2006-01-02"),
		Status:    model.MfgPlanReleased,
		Remark:    "模拟数据",
	}
	if err := global.GVA_DB.Create(&plan).Error; err != nil {
		return nil, err
	}
	return &plan, nil
}

func createSimPendingOrder(refs *simRefs, b simBatch, rnd *rand.Rand) (*model.MfgWorkOrder, error) {
	team, device, dept := pickSimTeamDevice(b.shift)
	batchNo, err := NextBatchNo(global.GVA_DB, dept, team.Shift, b.date)
	if err != nil {
		return nil, err
	}
	codeBase := "GD-" + b.date.Format("200601") + "-"
	code, err := nextSimCode(global.GVA_DB, &model.MfgWorkOrder{}, "code", codeBase)
	if err != nil {
		return nil, err
	}
	bom, _ := FindDefaultBom(b.productID)
	route, _ := FindDefaultRoute(b.productID)
	order := &model.MfgWorkOrder{
		Code: code, PlanID: b.planID, ProductID: b.productID,
		PlanQty: b.qty, DoneQty: 0, BadQty: 0,
		DeviceID: device.ID, DeptID: dept,
		Team: team.Name, TeamID: team.ID,
		StartDate: b.date.Format("2006-01-02"),
		DueDate:   b.date.AddDate(0, 0, 5).Format("2006-01-02"),
		Status:    model.MfgOrderPending,
		BatchNo:   batchNo, FeedStatus: model.FeedNone,
		Remark:    "模拟数据：待生产，可完整演示流程",
	}
	if bom != nil {
		order.BomID = bom.ID
	}
	if route != nil {
		order.RouteID = route.ID
	}
	if err := global.GVA_DB.Create(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}

func pickSimTeamDevice(shift string) (model.Team, model.Device, uint) {
	shiftName := map[string]string{"A": "甲班", "B": "乙班"}[shift]
	if shiftName == "" {
		shiftName = "甲班"
	}
	var team model.Team
	if err := global.GVA_DB.Where("shift = ?", shiftName).Order("id asc").First(&team).Error; err != nil {
		global.GVA_DB.Order("id asc").First(&team)
	}
	var device model.Device
	if err := global.GVA_DB.Where("device_class = ?", "反应釜").Order("id asc").First(&device).Error; err != nil {
		global.GVA_DB.Order("id asc").First(&device)
	}
	var dept uint
	if device.AreaID > 0 {
		var area model.Area
		if global.GVA_DB.Select("dept_id").First(&area, device.AreaID).Error == nil {
			dept = area.DeptID
		}
	}
	return team, device, dept
}

// ---- 生产 ----

// mkSimProduction 生成一张完整或进行中的工单：
// 工单 → 领料 → 投料 → 报工 →（完成时）生产入库 + 联副产品。
func mkSimProduction(refs *simRefs, b simBatch, complete bool, periodEnd time.Time,
	rnd *rand.Rand) (bool, error) {

	at, err := parseDate(b.date.Format("2006-01-02"))
	if err != nil {
		return false, err
	}
	bom, err := FindDefaultBom(b.productID)
	if err != nil {
		return false, nil
	}
	var bomLines []model.BomLine
	if err := global.GVA_DB.Where("bom_id = ?", bom.ID).Find(&bomLines).Error; err != nil {
		return false, err
	}
	if len(bomLines) == 0 || bom.OutputQty <= 0 {
		return false, nil
	}
	ratio := b.qty / bom.OutputQty
	type feedPlan struct {
		line   model.BomLine
		theory float64
		actual float64
	}
	plans := make([]feedPlan, 0, len(bomLines))
	for _, l := range bomLines {
		theory := roundN(l.Qty*ratio*(1+l.LossRate), 4)
		if theory <= 0 {
			continue
		}
		if err := CheckStockEnough(global.GVA_DB, l.MaterialID, theory*1.05); err != nil {
			return false, errSimStockShortage
		}
		actual := roundN(theory*(1+(rnd.Float64()-0.5)*0.06), 4)
		plans = append(plans, feedPlan{line: l, theory: theory, actual: actual})
	}
	if len(plans) == 0 {
		return false, nil
	}
	team, device, dept := pickSimTeamDevice(b.shift)
	operator := "模拟操作工"
	outQty := roundN(b.qty*(0.86+rnd.Float64()*0.08), 4)
	if outQty <= 0 {
		outQty = roundN(b.qty*0.9, 4)
	}

	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		batchNo, e := NextBatchNo(tx, dept, team.Shift, at)
		if e != nil {
			return e
		}
		codeBase := "GD-" + at.Format("200601") + "-"
		code, e := nextSimCode(tx, &model.MfgWorkOrder{}, "code", codeBase)
		if e != nil {
			return e
		}
		order := model.MfgWorkOrder{
			Code: code, PlanID: b.planID, ProductID: b.productID,
			PlanQty: b.qty, DoneQty: 0, BadQty: 0,
			DeviceID: device.ID, DeptID: dept,
			Team: team.Name, TeamID: team.ID,
			StartDate: at.Format("2006-01-02"),
			DueDate:   at.AddDate(0, 0, 5).Format("2006-01-02"),
			Status:    model.MfgOrderRunning,
			BatchNo:   batchNo, BomID: bom.ID,
			FeedStatus: model.FeedNone,
			Remark:     "模拟数据",
		}
		if route, e := FindDefaultRoute(b.productID); e == nil {
			order.RouteID = route.ID
		}
		if e = tx.Create(&order).Error; e != nil {
			return e
		}

		// 领料单：只登记实领量，不扣库存。
		rc, e := NextDocCodeAt(tx, "mfg_requisition", "LL", at)
		if e != nil {
			return e
		}
		req := model.MfgRequisition{
			DocFields: model.DocFields{Code: rc, Status: model.DocAudited},
			OrderID:   order.ID, BatchNo: batchNo,
			ReqDate: at.Format("2006-01-02"), Operator: operator,
			Remark: "模拟数据",
		}
		if e = tx.Create(&req).Error; e != nil {
			return e
		}

		// 投料单：审核时按批次扣原料库存。
		fc, e := NextDocCodeAt(tx, "mfg_feeding", "TL", at)
		if e != nil {
			return e
		}
		feed := model.MfgFeeding{
			DocFields: model.DocFields{Code: fc, Status: model.DocAudited},
			OrderID:   order.ID, BatchNo: batchNo, DeviceID: device.ID,
			DeptID: dept, FeedDate: at.Format("2006-01-02"), Operator: operator,
			OutputQty: b.qty, Remark: "模拟数据",
		}
		if e = tx.Create(&feed).Error; e != nil {
			return e
		}
		for _, fp := range plans {
			var stocks []model.Stock
			if e = tx.Where("material_id = ? AND qty > 0", fp.line.MaterialID).
				Order("qty desc").Find(&stocks).Error; e != nil {
				return e
			}
			if len(stocks) == 0 {
				return errSimStockShortage
			}
			// 领料行用第一条库存的仓库/仓位/批号，与实际投料来源对齐。
			if e = tx.Create(&model.MfgRequisitionLine{
				RequisitionID: req.ID, MaterialID: fp.line.MaterialID,
				PlanQty: fp.theory, Qty: fp.actual, Unit: fp.line.Unit,
				WarehouseID: stocks[0].WarehouseID, LocationID: stocks[0].LocationID,
				BatchNo: stocks[0].BatchNo,
			}).Error; e != nil {
				return e
			}
			remain := fp.actual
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
				if e = tx.Create(&model.MfgFeedingLine{
					FeedingID: feed.ID, MaterialID: fp.line.MaterialID,
					TheoryQty: fp.theory, ActualQty: take, Unit: fp.line.Unit,
					WarehouseID: st.WarehouseID, LocationID: st.LocationID,
					BatchNo: st.BatchNo,
				}).Error; e != nil {
					return e
				}
				if e = ApplyStock(tx, stockMove{
					MaterialID: fp.line.MaterialID, WarehouseID: st.WarehouseID,
					LocationID: st.LocationID, BatchNo: st.BatchNo,
					Qty: take, Unit: fp.line.Unit,
					Direction: model.StockOut, BizType: model.StockBizFeeding,
					SourceType: "mfgFeeding", SourceID: feed.ID, SourceCode: fc,
					Operator: operator,
				}); e != nil {
					return e
				}
				remain = roundN(remain-take, 4)
			}
		}
		if e = RecalcFeedStatus(tx, order.ID); e != nil {
			return e
		}

		// 报工：完成单报满计划量；进行中单只报一半左右。
		totalReport := b.qty
		if !complete {
			totalReport = roundN(b.qty*0.55, 2)
		}
		reportCount := 2 + rnd.Intn(2)
		if totalReport < 1 {
			reportCount = 1
		}
		remaining := totalReport
		for i := 0; i < reportCount; i++ {
			part := remaining
			if i < reportCount-1 {
				part = roundN(totalReport/float64(reportCount), 2)
			}
			if part <= 0 {
				break
			}
			if part > remaining {
				part = remaining
			}
			bad := 0.0
			if rnd.Intn(7) == 0 {
				bad = roundN(part*0.02, 2)
				if bad <= 0 {
					bad = 0.01
				}
			}
			if bad >= part {
				bad = 0
			}
			good := roundN(part-bad, 2)
			rd := simClampDate(at.AddDate(0, 0, i*2), at, periodEnd)
			if e = tx.Create(&model.MfgReport{
				WorkOrderID: order.ID, ReportDate: rd.Format("2006-01-02"),
				GoodQty: good, BadQty: bad,
				Hours:    roundN(simMax(2, simHours(device.DutyHours)/2), 1),
				Operator: operator, Remark: "模拟数据",
			}).Error; e != nil {
				return e
			}
			remaining = roundN(remaining-part, 2)
		}

		// 完成单：成品入库 + 联副产品。
		var finLoc uint
		if lid, ok := refs.location["硅油成品罐A"]; ok {
			finLoc = lid
		} else if lid, ok := refs.location["硅油成品罐B"]; ok {
			finLoc = lid
		} else if lid, ok := refs.location["成品堆场"]; ok {
			finLoc = lid
		}
		wid := refs.warehouse["成品仓"]
		if complete && wid > 0 {
			if finLoc == 0 {
				finLoc = firstLocationID(tx, wid)
			}
			ic, e := NextDocCodeAt(tx, "mfg_inbound", "SCRK", at)
			if e != nil {
				return e
			}
			inbound := model.MfgInbound{
				DocFields: model.DocFields{Code: ic, Status: model.DocAudited},
				OrderID:   order.ID, FeedingID: feed.ID,
				InboundDate: at.Format("2006-01-02"), DeptID: dept,
				Keeper: "成品库管员", TotalQty: outQty, Remark: "模拟数据",
			}
			if e = tx.Create(&inbound).Error; e != nil {
				return e
			}
			if e = tx.Create(&model.MfgInboundLine{
				InboundID: inbound.ID, MaterialID: b.productID, Qty: outQty,
				Unit: "吨", BatchNo: batchNo, WarehouseID: wid, LocationID: finLoc,
				AuxAttr: "浅黄色透明油状液体，无明显可见机械杂质",
			}).Error; e != nil {
				return e
			}
			if e = PostMfgInbound(tx, &inbound, "成品库管员"); e != nil {
				return e
			}
			// 联副产品：每张完工批次都登记一种，保证「联副产品」页有数。
			// 一套有机硅装置同时出主产品和副牌货是常态，不是凑数。
			codes := []string{"LQ030101", "LQ030105", "LQ030104"}
			if mid := refs.material[codes[rnd.Intn(len(codes))]]; mid > 0 {
				_ = tx.Create(&model.MfgByproduct{
					OrderID: order.ID, MaterialID: mid,
					Qty: roundN(outQty*(0.04+rnd.Float64()*0.05), 4),
					Unit: "吨", BatchNo: batchNo,
					ShareRatio: roundN(0.05+rnd.Float64()*0.1, 4),
					Remark:     "模拟数据",
				}).Error
			}
		}
		if e = refreshOrderProgress(tx, order.ID, ""); e != nil {
			return e
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errSimStockShortage) {
			return false, err
		}
		return false, err
	}
	return true, nil
}

// ---- 质量 ----

func ensureSimQaItems() (map[string]model.QaItem, error) {
	type spec struct {
		code, name, stage, itemType, unit, method string
		target, lower, upper                      float64
		hasLimit                                  bool
	}
	specs := []spec{
		{"QI-PURITY", "纯度", model.QaStageFinal, model.QaItemNumeric, "%", "色谱分析", 99.0, 98.0, 100, true},
		{"QI-PH", "pH值", model.QaStageFinal, model.QaItemNumeric, "", "测量", 7.0, 6.0, 8.0, true},
		{"QI-MOIST", "水分", model.QaStageFinal, model.QaItemNumeric, "%", "滴定", 0.05, 0, 0.2, true},
		{"QI-APPEAR", "外观", model.QaStageFinal, model.QaItemText, "", "目检", 0, 0, 0, false},
		{"QI-IP-VISC", "粘度", model.QaStageInprocess, model.QaItemNumeric, "mPa·s", "测量", 500, 400, 650, true},
		{"QI-IP-TEMP", "反应温度", model.QaStageInprocess, model.QaItemNumeric, "℃", "测量", 140, 130, 155, true},
		{"QI-RM-PURITY", "来料纯度", model.QaStageIncoming, model.QaItemNumeric, "%", "色谱分析", 92.0, 88.0, 100, true},
		{"QI-RM-APPEAR", "来料外观", model.QaStageIncoming, model.QaItemText, "", "目检", 0, 0, 0, false},
	}
	var existing []model.QaItem
	if err := global.GVA_DB.Find(&existing).Error; err != nil {
		return nil, err
	}
	byCode := map[string]model.QaItem{}
	for _, it := range existing {
		byCode[it.Code] = it
	}
	for _, sp := range specs {
		if _, ok := byCode[sp.code]; ok {
			continue
		}
		has := sp.hasLimit
		item := model.QaItem{
			Code: sp.code, Name: sp.name, Stage: sp.stage, ItemType: sp.itemType,
			Unit: sp.unit, Target: sp.target, LowerLimit: sp.lower, UpperLimit: sp.upper,
			HasLimit: &has, Method: sp.method, Remark: "模拟数据自动补齐",
		}
		if err := global.GVA_DB.Create(&item).Error; err != nil {
			return nil, err
		}
		byCode[sp.code] = item
	}
	return byCode, nil
}

func generateSimulationQuality(r *SimulationRange, rnd *rand.Rand) error {
	items, err := ensureSimQaItems()
	if err != nil {
		return err
	}
	start := r.Start.Format("2006-01-02")
	end := r.End.Format("2006-01-02")

	// 来料检验：每张采购入库单一张，并补物料行。
	var inbounds []model.PurInbound
	if err := global.GVA_DB.Where("status = ? AND inbound_date >= ? AND inbound_date <= ?",
		model.DocAudited, start, end).Order("id asc").Find(&inbounds).Error; err != nil {
		return err
	}
	seq := 0
	for _, inb := range inbounds {
		var lines []model.PurInboundLine
		if err := global.GVA_DB.Where("inbound_id = ?", inb.ID).Find(&lines).Error; err != nil {
			return err
		}
		if len(lines) == 0 {
			continue
		}
		var sup model.Supplier
		_ = global.GVA_DB.First(&sup, inb.SupplierID).Error
		seq++
		insp := model.QaInspection{
			Code: fmt.Sprintf("JY-RM-%04d", seq), Stage: model.QaStageIncoming,
			MaterialID: lines[0].MaterialID, BatchNo: lines[0].BatchNo,
			Supplier: sup.Name, PurOrderID: inb.OrderID,
			InspectDate: inb.InboundDate,
			InspectQty:  roundN(sumInboundQty(lines), 2),
			SampleQty:   roundN(simMax(1, sumInboundQty(lines)*0.05), 2),
			Result:      model.QaResultPass, Inspector: "化验员甲",
			Remark: "模拟数据",
		}
		insp.QualifiedQty = insp.SampleQty
		if seq%11 == 0 || rnd.Intn(12) == 0 {
			insp.Result = model.QaResultFail
			insp.QualifiedQty = roundN(insp.SampleQty*0.8, 2)
		}
		if err := global.GVA_DB.Create(&insp).Error; err != nil {
			return err
		}
		for _, l := range lines {
			var mat model.Material
			_ = global.GVA_DB.First(&mat, l.MaterialID).Error
			if err := global.GVA_DB.Create(&model.QaInspectionLine{
				InspectionID: insp.ID, MaterialID: l.MaterialID,
				Code: mat.Code, Name: mat.Name, Category: mat.Category,
				Spec: mat.Spec, Unit: l.Unit, BatchNo: l.BatchNo,
				InspectQty: l.Qty, QualifiedQty: l.Qty,
			}).Error; err != nil {
				return err
			}
		}
		if err := makeQaDetails(insp.ID, []string{"QI-RM-PURITY", "QI-RM-APPEAR"},
			items, insp.Result == model.QaResultPass, rnd); err != nil {
			return err
		}
	}

	// 过程检验：每张工单一张，关联一条报工。
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Where("start_date >= ? AND start_date <= ?", start, end).
		Order("id asc").Find(&orders).Error; err != nil {
		return err
	}
	for _, o := range orders {
		var rep model.MfgReport
		if err := global.GVA_DB.Where("work_order_id = ?", o.ID).
			Order("report_date asc").First(&rep).Error; err != nil {
			continue
		}
		seq++
		ip := model.QaInspection{
			Code: fmt.Sprintf("JY-IP-%04d", seq), Stage: model.QaStageInprocess,
			MaterialID: o.ProductID, BatchNo: o.BatchNo, WorkOrderID: o.ID,
			ReportID: rep.ID, InspectDate: rep.ReportDate,
			InspectQty: 1, SampleQty: 1, QualifiedQty: 1,
			Result: model.QaResultPass, Inspector: "中控员乙", Remark: "模拟数据",
		}
		if seq%10 == 0 || rnd.Intn(10) == 0 {
			ip.Result = model.QaResultFail
			ip.QualifiedQty = 0
			ip.Remark = "粘度偏高，已调整工艺"
		}
		if err := global.GVA_DB.Create(&ip).Error; err != nil {
			return err
		}
		if err := makeQaDetails(ip.ID, []string{"QI-IP-VISC", "QI-IP-TEMP"},
			items, ip.Result == model.QaResultPass, rnd); err != nil {
			return err
		}
	}

	// 成品检验：每张生产入库单一张，合格出 COA + 留样。
	var mfgInbounds []model.MfgInbound
	if err := global.GVA_DB.Where("status = ? AND inbound_date >= ? AND inbound_date <= ?",
		model.DocAudited, start, end).Order("id asc").Find(&mfgInbounds).Error; err != nil {
		return err
	}
	for _, inb := range mfgInbounds {
		var line model.MfgInboundLine
		if err := global.GVA_DB.Where("inbound_id = ?", inb.ID).First(&line).Error; err != nil {
			continue
		}
		seq++
		fin := model.QaInspection{
			Code: fmt.Sprintf("JY-FG-%04d", seq), Stage: model.QaStageFinal,
			MaterialID: line.MaterialID, BatchNo: line.BatchNo, WorkOrderID: inb.OrderID,
			InspectDate: inb.InboundDate,
			InspectQty:  line.Qty,
			SampleQty:   roundN(simMax(1, math.Ceil(math.Sqrt(line.Qty))), 2),
			Result:      model.QaResultPass, Inspector: "化验员丙", Remark: "模拟数据",
		}
		fin.QualifiedQty = fin.SampleQty
		if seq%9 == 0 || rnd.Intn(14) == 0 {
			fin.Result = model.QaResultFail
			fin.QualifiedQty = roundN(fin.SampleQty*0.7, 2)
			fin.Remark = "纯度偏低，待返工"
		}
		if err := global.GVA_DB.Create(&fin).Error; err != nil {
			return err
		}
		if err := makeQaDetails(fin.ID, []string{"QI-PURITY", "QI-PH", "QI-MOIST", "QI-APPEAR"},
			items, fin.Result == model.QaResultPass, rnd); err != nil {
			return err
		}
		if fin.Result == model.QaResultPass {
			_, _ = ConfirmCoa(fin.ID)
			due := shiftYears(inb.InboundDate, 3)
			status := "在库"
			if today, e := parseDate(time.Now().Format("2006-01-02")); e == nil {
				if d, e2 := parseDate(due); e2 == nil && d.Before(today) {
					status = "已销毁"
				}
			}
			_ = global.GVA_DB.Create(&model.QaSample{
				SampleNo:     fmt.Sprintf("LY-%s", line.BatchNo),
				InspectionID: fin.ID,
				MaterialID:   line.MaterialID,
				BatchNo:      line.BatchNo,
				SampleDate:   inb.InboundDate,
				DueDate:      due,
				Qty:          0.5,
				Unit:         "kg",
				Location:     fmt.Sprintf("留样柜A-第%d层", rnd.Intn(4)+1),
				Status:       status,
			}).Error
		}
	}
	return nil
}

func sumInboundQty(lines []model.PurInboundLine) float64 {
	var total float64
	for _, l := range lines {
		total += l.Qty
	}
	return total
}

// ---- 设备 ----

func generateSimulationDevHistory(r *SimulationRange, rnd *rand.Rand) error {
	var devices []model.Device
	if err := global.GVA_DB.Order("id asc").Find(&devices).Error; err != nil {
		return err
	}
	if len(devices) == 0 {
		return nil
	}
	start := r.Start
	startStr := start.Format("2006-01-02")

	logs := make([]model.DevStatusLog, 0, len(devices)*r.Days*2)
	add := func(dev model.Device, at time.Time, from, to, remark string) {
		logs = append(logs, model.DevStatusLog{
			DeviceID: dev.ID, FromStatus: from, ToStatus: to,
			ChangedAt: at.Format("2006-01-02 15:04:05"),
			Operator:  []string{"王师傅", "李师傅", "张师傅"}[rnd.Intn(3)],
			Remark:    remark,
		})
	}
	for _, dev := range devices {
		// 区间起点前先给一个初始状态，运开率才能从第一天算起。
		add(dev, start.AddDate(0, 0, -1), "", model.DevStatusIdle, "模拟数据：初始状态")
		duty := simHours(dev.DutyHours)
		for d := 0; d < r.Days; d++ {
			day := start.AddDate(0, 0, d)
			wd := day.Weekday()
			work := wd != time.Saturday && wd != time.Sunday
			hours := duty
			if !work {
				hours = simMax(2, duty*0.5)
			}
			if duty >= 20 {
				hours = 23.5
			}
			runStart := time.Date(day.Year(), day.Month(), day.Day(), 8, 0, 0, 0, time.Local)
			if duty >= 20 {
				runStart = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
			}
			runEnd := runStart.Add(time.Duration(hours * float64(time.Hour)))
			add(dev, runStart, model.DevStatusIdle, model.DevStatusRunning, "")
			if runEnd.Before(day.AddDate(0, 0, 1)) {
				add(dev, runEnd, model.DevStatusRunning, model.DevStatusIdle, "")
			}
			// 偶发故障，维修单与状态流水对得上。
			if rnd.Intn(150) == 0 {
				faultAt := runStart.Add(2 * time.Hour)
				add(dev, faultAt, model.DevStatusRunning, model.DevStatusFault, "运行中报警")
				add(dev, faultAt.Add(4*time.Hour), model.DevStatusFault, model.DevStatusRunning, "修复后恢复")
			}
		}
		add(dev, r.End.AddDate(0, 0, 1), "", dev.Status, "模拟数据：区间结束状态")
	}
	if len(logs) > 0 {
		if err := global.GVA_DB.CreateInBatches(&logs, 500).Error; err != nil {
			return err
		}
	}

	// 维保计划 + 记录
	for i, dev := range devices {
		cycle := 90
		if dev.MaintainCycle > 0 {
			cycle = dev.MaintainCycle
		}
		last := r.End.AddDate(0, 0, -(20 + rnd.Intn(70)))
		if last.Before(r.Start) {
			last = r.Start
		}
		plan := model.DevMaintainPlan{
			Code:      fmt.Sprintf("WB-%04d", 1001+i),
			Name:      fmt.Sprintf("%s 月度保养", dev.Name),
			DeviceID:  dev.ID,
			CycleDays: cycle,
			LastDate:  last.Format("2006-01-02"),
			NextDate:  last.AddDate(0, 0, cycle).Format("2006-01-02"),
			Owner:     "设备部",
			Content:   "润滑、紧固、清洁、精度校验、密封检查",
			Status:    model.MaintPending,
			Remark:    "模拟数据",
		}
		if err := global.GVA_DB.Create(&plan).Error; err != nil {
			return err
		}
		if err := global.GVA_DB.Create(&model.DevMaintainRecord{
			PlanID: plan.ID, DeviceID: dev.ID,
			ExecuteDate: last.Format("2006-01-02"), Executor: "王师傅",
			Result: "正常", Cost: float64(300 + rnd.Intn(1200)),
			Content: "按计划完成保养，更换密封件",
		}).Error; err != nil {
			return err
		}
	}

	// 维修单：覆盖区间内，状态已修复。
	faults := []string{"主轴异响", "密封泄漏", "传感器失效", "皮带打滑", "控制板报警", "轴承过热"}
	for i := 0; i < simMinInt(10, len(devices)*2); i++ {
		dev := devices[rnd.Intn(len(devices))]
		d := r.Start.AddDate(0, 0, rnd.Intn(r.Days))
		if r.Days <= 0 {
			d = r.Start
		}
		down := 60 + rnd.Intn(300)
		order := model.DevRepairOrder{
			Code: fmt.Sprintf("WX-%04d", 2001+i), DeviceID: dev.ID,
			ReportAt: d.Format("2006-01-02") + " 09:00",
			Reporter: "当班操作工",
			FaultType: []string{"机械故障", "电气故障", "密封故障"}[rnd.Intn(3)],
			FaultDesc: faults[rnd.Intn(len(faults))],
			FaultCause: "长期运行部件磨损",
			Solution: "更换备件并重新调试",
			Repairer: "李师傅",
			FixedAt: d.Add(time.Duration(down) * time.Minute).Format("2006-01-02 15:04"),
			DownMinutes: down, Cost: float64(500 + rnd.Intn(4000)),
			Status: model.RepairFixed, Remark: "模拟数据",
		}
		if err := global.GVA_DB.Create(&order).Error; err != nil {
			return err
		}
	}

	// 预测性维护规则：没有就补两条。
	if countModel(&model.DevPredictRule{}) == 0 {
		on := true
		rules := []model.DevPredictRule{
			{Name: "关键设备周期保养提醒", RuleType: "按周期", DeviceType: "生产设备", Threshold: 90, Level: "重要", Enabled: &on, Advice: "到期前 7 天安排停机保养"},
			{Name: "高频故障设备提醒", RuleType: "按故障次数", DeviceType: "生产设备", Threshold: 3, WindowDays: 30, Level: "紧急", Enabled: &on, Advice: "检查根因，评估是否更换部件"},
		}
		if err := global.GVA_DB.Create(&rules).Error; err != nil {
			return err
		}
	}
	_ = startStr
	return nil
}

func simMinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---- 能源 ----

func generateSimulationEnergy(r *SimulationRange, rnd *rand.Rand) error {
	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return err
	}
	var devs []model.Device
	if err := global.GVA_DB.Find(&devs).Error; err != nil {
		return err
	}
	devKwhByArea := map[uint]float64{}
	for _, d := range devs {
		if d.RatedPower <= 0 || d.AreaID == 0 {
			continue
		}
		load := simulationFloatOr(d.LoadFactor, 0.75)
		duty := simulationFloatOr(d.DutyHours, 8)
		devKwhByArea[d.AreaID] += d.RatedPower * duty * load
	}
	baseKwhByArea := map[uint]float64{}
	for _, a := range areas {
		density := a.LoadDensity
		if density <= 0 {
			density = model.DefaultLoadDensity(a.AreaType)
		}
		baseKwhByArea[a.ID] = a.AreaM2 * density / 1000 * baseLoadHours
	}
	peak := map[int]bool{
		int(float64(r.Days) * 0.15): true,
		int(float64(r.Days) * 0.50): true,
		int(float64(r.Days) * 0.85): true,
	}
	rows := make([]model.EnergyDaily, 0, r.Days*(len(areas)+4))
	for d := 0; d < r.Days; d++ {
		day := r.Start.AddDate(0, 0, d)
		date := day.Format("2006-01-02")
		season := 1.0
		switch m := int(day.Month()); {
		case m >= 6 && m <= 9:
			season = 1.08
		case m == 12 || m <= 2:
			season = 1.05
		}
		weekend := 1.0
		if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
			weekend = 0.82
		}
		noise := func() float64 { return 1 + (rnd.Float64()-0.5)*0.10 }
		peakFactor := 1.0
		if peak[d] {
			peakFactor = 1.55
		}
		var plantTotal float64
		for _, a := range areas {
			kwh := (devKwhByArea[a.ID] + baseKwhByArea[a.ID]) * season * weekend * noise() * peakFactor
			if kwh <= 0 {
				continue
			}
			rows = append(rows, model.EnergyDaily{
				StatDate: date, EnergyType: model.EnergyElectricity,
				UsageAmount: roundN(kwh, 1), Unit: "kWh",
				AreaID: a.ID, DeptID: a.DeptID,
				DataSource: model.SourceManual, Remark: "模拟数据：区域分表",
			})
			plantTotal += kwh
		}
		if plantTotal <= 0 {
			plantTotal = 5000 * season * weekend * noise() * peakFactor
		}
		rows = append(rows, model.EnergyDaily{
			StatDate: date, EnergyType: model.EnergyElectricity,
			UsageAmount: roundN(plantTotal*(0.97+rnd.Float64()*0.08), 1), Unit: "kWh",
			DataSource: model.SourceManual, Remark: "模拟数据：全厂总表",
		})
		rows = append(rows,
			model.EnergyDaily{
				StatDate: date, EnergyType: model.EnergyWater,
				UsageAmount: roundN(420*season*weekend*noise()*peakFactor, 1), Unit: "吨",
				DataSource: model.SourceManual, Remark: "模拟数据：全厂水表",
			},
			model.EnergyDaily{
				StatDate: date, EnergyType: model.EnergySteam,
				UsageAmount: roundN(180*season*weekend*noise()*peakFactor, 1), Unit: "吨",
				DataSource: model.SourceManual, Remark: "模拟数据：蒸汽总表",
			},
			model.EnergyDaily{
				StatDate: date, EnergyType: model.EnergyGas,
				UsageAmount: roundN(260*season*weekend*noise()*peakFactor, 1), Unit: "m³",
				DataSource: model.SourceManual, Remark: "模拟数据：天然气总表",
			},
		)
	}
	if len(rows) == 0 {
		return nil
	}
	return global.GVA_DB.CreateInBatches(&rows, 500).Error
}

func generateSimulationPv(r *SimulationRange, rnd *rand.Rand) error {
	var pvs []model.PvDevice
	if err := global.GVA_DB.Find(&pvs).Error; err != nil {
		return err
	}
	var capacity float64
	for _, p := range pvs {
		if p.DeviceType == "逆变器" || p.DeviceType == "组件" {
			capacity += p.Capacity
		}
	}
	if capacity <= 0 {
		capacity = 800
	}
	usage := map[string]float64{}
	var rows []struct {
		D string
		V float64
	}
	global.GVA_DB.Model(&model.EnergyDaily{}).
		Select("stat_date AS d, SUM(usage_amount) AS v").
		Where("energy_type = ? AND area_id = 0 AND stat_date >= ? AND stat_date <= ?",
			model.EnergyElectricity, r.Start.Format("2006-01-02"), r.End.Format("2006-01-02")).
		Group("stat_date").Scan(&rows)
	for _, x := range rows {
		usage[x.D] = x.V
	}
	out := make([]model.PvDaily, 0, r.Days)
	for d := 0; d < r.Days; d++ {
		day := r.Start.AddDate(0, 0, d)
		date := day.Format("2006-01-02")
		gen := capacity * demoIrradiance[int(day.Month())] * (1 + (rnd.Float64()-0.5)*0.2)
		gen = roundN(gen, 1)
		use := roundN(gen*0.6, 1)
		if u := usage[date]; u > 0 && use > u*0.6 {
			use = roundN(u*0.6, 1)
		}
		if use < 0 {
			use = 0
		}
		out = append(out, model.PvDaily{
			StatDate: date, PvDeviceID: 0,
			Generation: gen, SelfUse: use, ExportAmount: roundN(gen-use, 1),
			Remark: "模拟数据",
		})
	}
	if len(out) == 0 {
		return nil
	}
	return global.GVA_DB.CreateInBatches(&out, 500).Error
}

// ---- 报警 ----

func generateSimulationAlarms(r *SimulationRange) []string {
	warnings := []string{}
	var rules []model.AlarmRule
	global.GVA_DB.Where("rule_type = ?", model.AlarmUsage).Find(&rules)
	if len(rules) == 0 {
		return warnings
	}
	sample := map[int]bool{}
	for d := 0; d < r.Days; d += 14 {
		sample[d] = true
	}
	for _, frac := range []float64{0.15, 0.50, 0.85} {
		idx := int(float64(r.Days) * frac)
		if idx >= 0 && idx < r.Days {
			sample[idx] = true
		}
	}
	for d := range sample {
		day := r.Start.AddDate(0, 0, d)
		_, _ = scanAlarmsAt(day.Format("2006-01-02"),
			time.Date(day.Year(), day.Month(), day.Day(), 8, 30, 0, 0, time.Local))
	}

	start := r.Start.Format("2006-01-02") + " 00:00:00"
	end := r.End.Format("2006-01-02") + " 23:59:59"
	var records []model.AlarmRecord
	global.GVA_DB.Where("triggered_at >= ? AND triggered_at <= ?", start, end).
		Order("triggered_at asc").Find(&records)
	if len(records) == 0 {
		// 阈值可能被调高；补一条边界记录，保证报警页有数据可演示。
		first := rules[0]
		at := r.End.Add(-4 * time.Hour)
		rec := model.AlarmRecord{
			RuleID: first.ID, RuleName: first.Name, AlarmType: first.RuleType,
			Level: first.Level, PeriodDesc: r.End.Format("2006-01-02"),
			ActualValue: roundN(first.ThresholdValue*1.25, 2),
			ThresholdValue: first.ThresholdValue, Unit: first.Unit,
			TriggeredAt: at, Status: model.AlarmPending,
		}
		if err := global.GVA_DB.Create(&rec).Error; err == nil {
			records = append(records, rec)
		}
	}
	statuses := []string{model.AlarmConfirmed, model.AlarmHandled, model.AlarmClosed}
	recent := time.Now().AddDate(0, 0, -15)
	for i, rec := range records {
		// 近 15 天的报警保持待确认：首页工作台/报警中心需要有未处理事项。
		if i%2 == 1 || rec.TriggeredAt.After(recent) {
			continue
		}
		at := rec.TriggeredAt.Add(2 * time.Hour)
		status := statuses[i%len(statuses)]
		_ = global.GVA_DB.Model(&model.AlarmRecord{}).Where("id = ?", rec.ID).
			Updates(map[string]any{
				"status": status, "handle_by": "能源管理员",
				"handle_at": &at, "handle_remark": "模拟数据：已核实并处理",
			}).Error
	}
	return warnings
}

// ---- 成本 / 退料 ----

func generateSimulationCosts(r *SimulationRange) error {
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Where("start_date >= ? AND start_date <= ? AND output_qty > 0",
		r.Start.Format("2006-01-02"), r.End.Format("2006-01-02")).
		Order("id asc").Find(&orders).Error; err != nil {
		return err
	}
	var firstErr error
	for _, o := range orders {
		if _, err := SaveBatchCostAt(o.ID, o.StartDate); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func generateSimulationReturns(r *SimulationRange, rnd *rand.Rand) []string {
	warnings := []string{}
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Where("start_date >= ? AND start_date <= ?",
		r.Start.Format("2006-01-02"), r.End.Format("2006-01-02")).
		Order("id asc").Find(&orders).Error; err != nil {
		return []string{"生成退料单失败：" + err.Error()}
	}
	for i, o := range orders {
		if i%9 != 0 || o.Status == model.MfgOrderPending {
			continue
		}
		var line model.MfgFeedingLine
		var feed model.MfgFeeding
		if err := global.GVA_DB.Table("mfg_feeding_line AS l").
			Select("l.*").
			Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id").
			Where("h.order_id = ?", o.ID).First(&line).Error; err != nil {
			continue
		}
		_ = global.GVA_DB.First(&feed, line.FeedingID).Error
		qty := roundN(line.ActualQty*(0.04+rnd.Float64()*0.06), 4)
		if qty <= 0 {
			continue
		}
		at, _ := parseDate(o.StartDate)
		at = simClampDate(at.AddDate(0, 0, 2), r.Start, r.End)
		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			code, e := NextDocCodeAt(tx, "mfg_return", "TLTH", at)
			if e != nil {
				return e
			}
			head := model.MfgReturn{
				DocFields: model.DocFields{Code: code, Status: model.DocAudited},
				OrderID:   o.ID, BatchNo: o.BatchNo, FeedingID: feed.ID,
				ReturnDate: at.Format("2006-01-02"), DeptID: o.DeptID,
				Operator: "车间退料员", Reason: "工艺调整，余料退回",
				TotalQty: qty, Remark: "模拟数据",
			}
			if e = tx.Create(&head).Error; e != nil {
				return e
			}
			if e = tx.Create(&model.MfgReturnLine{
				ReturnID: head.ID, MaterialID: line.MaterialID, Qty: qty,
				Unit: line.Unit, WarehouseID: line.WarehouseID,
				LocationID: line.LocationID, BatchNo: line.BatchNo,
			}).Error; e != nil {
				return e
			}
			return PostMfgReturn(tx, &head, "车间退料员")
		})
		if err != nil {
			warnings = append(warnings, "部分退料单生成失败："+err.Error())
		}
	}
	return warnings
}


// syncSimulationPlanStatuses 按工单执行情况回写计划状态。
// 计划页的「下达工单」按钮只对未完成计划显示；全部完工后应显示「已完成」。
func syncSimulationPlanStatuses() error {
	var plans []model.MfgPlan
	if err := global.GVA_DB.Find(&plans).Error; err != nil {
		return err
	}
	for _, p := range plans {
		var total, unfinished int64
		if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
			Where("plan_id = ?", p.ID).Count(&total).Error; err != nil {
			return err
		}
		if total == 0 {
			continue
		}
		if err := global.GVA_DB.Model(&model.MfgWorkOrder{}).
			Where("plan_id = ? AND status NOT IN ?", p.ID,
				[]string{model.MfgOrderFinished, model.MfgOrderClosed}).
			Count(&unfinished).Error; err != nil {
			return err
		}
		status := model.MfgPlanReleased
		if unfinished == 0 {
			status = model.MfgPlanDone
		}
		if err := global.GVA_DB.Model(&model.MfgPlan{}).Where("id = ?", p.ID).
			Update("status", status).Error; err != nil {
			return err
		}
	}
	return nil
}
