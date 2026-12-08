package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 统计分析层。全部统计口径以 docs/energy-carbon-platform.md §7 为准。
//
// 数据形态：ent_energy_daily 同时存全厂总表（area_id=0）和区域分表（area_id>0）。
// 所有「全厂总量」必须走 plantLevel() 过滤，否则区域数据会与总表重复累加。
// 部门与区域维度的数字按「面积占比」分摊得出，响应里用 Estimated 标记，
// 前端必须把「按面积占比估算」显示出来，不能当作实测数据。
// 碳排不在本项目范围内，与碳相关的计算一律不做。

// EnergyAmount 单一能源的汇总
type EnergyAmount struct {
	EnergyType string  `json:"energyType"`
	Amount     float64 `json:"amount"`
	Unit       string  `json:"unit"`
	CoalFactor float64 `json:"coalFactor"`
	Tce        float64 `json:"tce"`   // 吨标煤
	Price      float64 `json:"price"` // 元/单位（复费率为加权均价）
	Cost       float64 `json:"cost"`  // 元
	Share      float64 `json:"share"` // 按折标煤占比
}

// Overview 总览
type Overview struct {
	StartDate       string         `json:"startDate"`
	EndDate         string         `json:"endDate"`
	Days            int            `json:"days"`
	TotalTce        float64        `json:"totalTce"`
	TotalCost       float64        `json:"totalCost"`
	Energies        []EnergyAmount `json:"energies"`
	AreaIntensity   float64        `json:"areaIntensity"`   // kgce/m²
	PersonIntensity float64        `json:"personIntensity"` // kgce/人
	TceQoQ          *float64       `json:"tceQoQ"`          // 环比
	TceYoY          *float64       `json:"tceYoY"`          // 同比
	CostQoQ         *float64       `json:"costQoQ"`
	CostYoY         *float64       `json:"costYoY"`
	Estimated       bool           `json:"estimated"` // 是否受部门分摊影响
}

// TrendPoint 趋势点
type TrendPoint struct {
	Period   string             `json:"period"`
	Tce      float64            `json:"tce"`
	Cost     float64            `json:"cost"`
	Energies map[string]float64 `json:"energies"`
}

// RankItem 排名项
type RankItem struct {
	ID     uint    `json:"id"`
	Name   string  `json:"name"`
	AreaM2 float64 `json:"areaM2"`
	Amount float64 `json:"amount"`
	Tce    float64 `json:"tce"`
	Cost   float64 `json:"cost"`
	Share  float64 `json:"share"`
}

// PeriodView 电价时段（只展示结构，不编造分时电量）
type PeriodView struct {
	PeriodType string  `json:"periodType"`
	StartTime  string  `json:"startTime"`
	EndTime    string  `json:"endTime"`
	Minutes    int     `json:"minutes"`
	Price      float64 `json:"price"`
}

// CostResult 费用分析
type CostResult struct {
	Items              []EnergyAmount `json:"items"`
	TotalCost          float64        `json:"totalCost"`
	ElectricityPrice   float64        `json:"electricityPrice"` // 电的加权均价
	ElectricityPeriods []PeriodView   `json:"electricityPeriods"`
	Note               string         `json:"note"`
}

// TargetItem 目标完成度
type TargetItem struct {
	TargetType string  `json:"targetType"`
	Target     float64 `json:"target"`
	Actual     float64 `json:"actual"`
	Unit       string  `json:"unit"`
	Progress   float64 `json:"progress"`
}

// ---- 因子与单价 ----

func factorByEnergy(until string) (map[string]model.Factor, error) {
	var list []model.Factor
	db := global.GVA_DB.Model(&model.Factor{})
	if until != "" {
		db = db.Where("effective_date <= ?", until)
	}
	// 升序遍历，后写入的覆盖前面的 = 取最新生效版本
	if err := db.Order("effective_date asc").Find(&list).Error; err != nil {
		return nil, err
	}
	m := map[string]model.Factor{}
	for _, f := range list {
		m[f.EnergyType] = f
	}
	return m, nil
}

type priceInfo struct {
	Price     float64
	PriceType string
	Periods   []model.PricePeriod
}

func priceByEnergy(until string) (map[string]priceInfo, error) {
	var list []model.EnergyPrice
	db := global.GVA_DB.Model(&model.EnergyPrice{})
	if until != "" {
		db = db.Where("effective_date <= ?", until)
	}
	if err := db.Order("effective_date asc").Find(&list).Error; err != nil {
		return nil, err
	}
	latest := map[string]model.EnergyPrice{}
	for _, p := range list {
		latest[p.EnergyType] = p
	}

	out := map[string]priceInfo{}
	for energyType, p := range latest {
		info := priceInfo{Price: p.Price, PriceType: p.PriceType}
		if p.PriceType == "复费率" {
			var periods []model.PricePeriod
			if err := global.GVA_DB.Where("price_id = ?", p.ID).Order("start_time asc").Find(&periods).Error; err != nil {
				return nil, err
			}
			info.Periods = periods
			info.Price = weightedPrice(periods)
		}
		out[energyType] = info
	}
	return out, nil
}

// weightedPrice 分时电价加权均价 = Σ(时段分钟 × 单价) / Σ时段分钟。
// 这是估算：真实复费率结算需要分时电量，而当前只有日总量。
func weightedPrice(periods []model.PricePeriod) float64 {
	var sum float64
	var mins int
	for _, p := range periods {
		m := minutesBetween(p.StartTime, p.EndTime)
		if m <= 0 {
			continue
		}
		sum += float64(m) * p.Price
		mins += m
	}
	if mins == 0 {
		return 0
	}
	return sum / float64(mins)
}

func minutesBetween(start, end string) int {
	s, ok1 := hhmm(start)
	e, ok2 := hhmm(end)
	if !ok1 || !ok2 {
		return 0
	}
	if e <= s {
		e += 24 * 60 // 跨零点，如 23:00-07:00
	}
	return e - s
}

func hhmm(s string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 24 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// unitScale 因子单位与用量单位不一致时的换算系数。
// 例如生物质用量按「吨」，而折标煤系数是 kgce/kg，需要 ×1000。
func unitScale(usageUnit, factorUnit string) float64 {
	denom := factorUnit
	if i := strings.Index(factorUnit, "/"); i >= 0 {
		denom = factorUnit[i+1:]
	}
	switch {
	case denom == "kg" && usageUnit == "吨":
		return 1000
	case denom == "吨" && usageUnit == "kg":
		return 0.001
	}
	return 1
}

// ---- 基础聚合 ----

// plantLevel 只要全厂总表行。
//
// ent_energy_daily 里同时存两类数据：
//
//	area_id = 0  全厂总表读数（权威，对外报送用这个）
//	area_id > 0  区域/车间分表读数（只用于分摊，不能和总表相加）
//
// 任何「全厂总量」都必须加这个条件，否则区域数据和总表会被重复累加，
// 算出来的能耗直接翻倍。
func plantLevel(db *gorm.DB) *gorm.DB {
	return db.Where("(area_id IS NULL OR area_id = 0)")
}

// aggEnergies 区间内按能源类型汇总用量，并折算折标煤与费用。
func aggEnergies(start, end string) ([]EnergyAmount, error) {
	var rows []struct {
		EnergyType string
		Amount     float64
	}
	err := plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("energy_type, SUM(usage_amount) as amount").
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Group("energy_type").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	factors, err := factorByEnergy(end)
	if err != nil {
		return nil, err
	}
	prices, err := priceByEnergy(end)
	if err != nil {
		return nil, err
	}

	out := make([]EnergyAmount, 0, len(rows))
	var totalTce float64
	for _, r := range rows {
		unit := model.DefaultUnit(r.EnergyType)
		ea := EnergyAmount{EnergyType: r.EnergyType, Amount: r.Amount, Unit: unit}
		if f, ok := factors[r.EnergyType]; ok {
			ea.CoalFactor = f.CoalFactor
			ea.Tce = r.Amount * f.CoalFactor * unitScale(unit, f.CoalUnit) / 1000
		}
		if p, ok := prices[r.EnergyType]; ok {
			ea.Price = p.Price
			ea.Cost = r.Amount * p.Price
		}
		totalTce += ea.Tce
		out = append(out, ea)
	}
	if totalTce > 0 {
		for i := range out {
			out[i].Share = out[i].Tce / totalTce
		}
	}
	return out, nil
}

func periodTotals(start, end string) (tce, cost float64, err error) {
	list, err := aggEnergies(start, end)
	if err != nil {
		return 0, 0, err
	}
	for _, e := range list {
		tce += e.Tce
		cost += e.Cost
	}
	return tce, cost, nil
}

// ---- 日期工具 ----

// parseDate 按本地时区解析业务日期。
// 必须用 ParseInLocation：设备状态流水的时间戳是用 ParseInLocation(Local) 解析的，
// 这里如果用 time.Parse（UTC 零点），在 +8 时区下窗口边界会整体偏 8 小时，
// 运开率就会被算歪。
func parseDate(s string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", s, time.Local)
}

func dateSpan(start, end string) int {
	s, err1 := parseDate(start)
	e, err2 := parseDate(end)
	if err1 != nil || err2 != nil || e.Before(s) {
		return 0
	}
	return int(e.Sub(s).Hours()/24) + 1
}

func shiftDays(d string, days int) string {
	t, err := parseDate(d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

func shiftYears(d string, years int) string {
	t, err := parseDate(d)
	if err != nil {
		return d
	}
	return t.AddDate(years, 0, 0).Format("2006-01-02")
}

// ratio 变化率。基期为 0 时返回 nil，前端显示「—」而不是 infinity。
func ratio(cur, base float64) *float64 {
	if base == 0 {
		return nil
	}
	v := (cur - base) / base
	return &v
}

// ---- 面积分摊 ----

func subtreeSum(id uint, children map[uint][]uint, direct map[uint]float64, depth int) float64 {
	if depth > 32 {
		return direct[id]
	}
	sum := direct[id]
	for _, c := range children[id] {
		sum += subtreeSum(c, children, direct, depth+1)
	}
	return sum
}

// areaShares 区域能耗占比。
//
// 权重来自区域模型能耗（Σ 设备功率×运行时长 + 区域基础负荷），不再用面积占比。
// 面积占比的问题是它假设每个平方米的耗能一样，算出各区域强度恒等于全厂均值，
// 区域对比/排名/3D 热力图都没有区分能力。
func areaShares(start, end string) (shares map[uint]float64, names map[uint]string, err error) {
	if err = ensureDeviceEnergy(start, end); err != nil {
		return nil, nil, err
	}
	res, err := areaModelEnergy("电", start, end)
	if err != nil {
		return nil, nil, err
	}

	shares = map[uint]float64{}
	names = map[uint]string{}
	var total float64
	for _, a := range res.Areas {
		names[a.AreaID] = a.AreaName
		total += a.ModelKwh
	}
	if total <= 0 {
		return areaSharesByArea()
	}
	for _, a := range res.Areas {
		shares[a.AreaID] = a.ModelKwh / total
	}
	return shares, names, nil
}

// areaSharesByArea 兜底：没有任何设备/区域依据时退回面积占比，避免整页全 0。
func areaSharesByArea() (shares map[uint]float64, names map[uint]string, err error) {
	var areas []model.Area
	if err = global.GVA_DB.Where("area_m2 > 0").Find(&areas).Error; err != nil {
		return nil, nil, err
	}
	shares = map[uint]float64{}
	names = map[uint]string{}
	var total float64
	for _, a := range areas {
		total += a.AreaM2
	}
	if total <= 0 {
		return shares, names, nil
	}
	for _, a := range areas {
		names[a.ID] = a.Name
		shares[a.ID] = a.AreaM2 / total
	}
	return shares, names, nil
}

// deptShares 每个部门（含全部下级）的能耗占比。
//
// 由区域的模型能耗占比汇总到部门，不再按部门下面积占比。
func deptShares(start, end string) (shares map[uint]float64, names map[uint]string, err error) {
	aShares, _, err := areaShares(start, end)
	if err != nil {
		return nil, nil, err
	}

	var areas []model.Area
	if err = global.GVA_DB.Find(&areas).Error; err != nil {
		return nil, nil, err
	}
	direct := map[uint]float64{}
	for _, a := range areas {
		if s, ok := aShares[a.ID]; ok && s > 0 {
			direct[a.DeptID] += s
		}
	}

	var depts []model.Department
	if err = global.GVA_DB.Find(&depts).Error; err != nil {
		return nil, nil, err
	}
	names = map[uint]string{}
	children := map[uint][]uint{}
	for _, d := range depts {
		names[d.ID] = d.Name
		children[d.ParentID] = append(children[d.ParentID], d.ID)
	}
	shares = map[uint]float64{}
	for _, d := range depts {
		shares[d.ID] = subtreeSum(d.ID, children, direct, 0)
	}
	return shares, names, nil
}

// scopeShareSum 部门权限的范围占全厂比例。nil 表示不限部门。
func scopeShareSum(scope []uint, shares map[uint]float64) float64 {
	if scope == nil {
		return 1
	}
	var s float64
	for _, id := range scope {
		s += shares[id]
	}
	return s
}

// ---- 对外查询 ----

// totalAreaForIntensity 取强度指标的分母面积。
// 企业档案的「总建筑面积」允许为空（甲方模板里经常没填），此时退回区域主数据面积合计；
// 两边都没有才返回 0，避免大屏「单位面积能耗」被错误显示成 0。
func totalAreaForIntensity(ent model.Enterprise) (float64, error) {
	if ent.TotalArea > 0 {
		return ent.TotalArea, nil
	}
	var total float64
	err := global.GVA_DB.Model(&model.Area{}).
		Select("COALESCE(SUM(area_m2),0)").
		Scan(&total).Error
	return total, err
}

// GetOverview 总览 KPI。scope 不为 nil 时按部门能耗占比折算。
func GetOverview(start, end string, scope []uint) (*Overview, error) {
	energies, err := aggEnergies(start, end)
	if err != nil {
		return nil, err
	}

	shares, _, err := deptShares(start, end)
	if err != nil {
		return nil, err
	}
	share := scopeShareSum(scope, shares)

	ov := &Overview{
		StartDate: start, EndDate: end, Days: dateSpan(start, end),
		Energies: energies, Estimated: scope != nil,
	}
	for i := range ov.Energies {
		ov.TotalTce += ov.Energies[i].Tce
		ov.TotalCost += ov.Energies[i].Cost
	}
	ov.TotalTce *= share
	ov.TotalCost *= share

	// 强度指标的分母：企业档案总建筑面积优先，未填时退回区域面积合计；
	// 人数仍用企业档案员工数。
	ent, err := GetEnterprise()
	if err != nil {
		return nil, err
	}
	area, err := totalAreaForIntensity(ent)
	if err != nil {
		return nil, err
	}
	if area > 0 {
		ov.AreaIntensity = ov.TotalTce * 1000 / area // kgce/m²
	}
	if ent.EmployeeCount > 0 {
		ov.PersonIntensity = ov.TotalTce * 1000 / float64(ent.EmployeeCount)
	}

	// 环比：紧邻的等长区间；同比：去年同期
	days := ov.Days
	if days > 0 {
		prevEnd := shiftDays(start, -1)
		prevStart := shiftDays(prevEnd, -(days - 1))
		curTceFromBase := ov.TotalTce / safeDiv(share)
		curCostFromBase := ov.TotalCost / safeDiv(share)
		if prevTce, prevCost, e := periodTotals(prevStart, prevEnd); e == nil {
			ov.TceQoQ = ratio(curTceFromBase, prevTce)
			ov.CostQoQ = ratio(curCostFromBase, prevCost)
		}
		if lyTce, lyCost, e := periodTotals(shiftYears(start, -1), shiftYears(end, -1)); e == nil {
			ov.TceYoY = ratio(curTceFromBase, lyTce)
			ov.CostYoY = ratio(curCostFromBase, lyCost)
		}
	}
	return ov, nil
}

// safeDiv 分摊比例可能是 0（部门没面积），避免除零
func safeDiv(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// GetTrend 趋势。granularity: day / month / year
func GetTrend(start, end, granularity string) ([]TrendPoint, error) {
	expr := "stat_date"
	switch granularity {
	case "month":
		expr = "substr(stat_date, 1, 7)"
	case "year":
		expr = "substr(stat_date, 1, 4)"
	case "", "day":
		granularity = "day"
	default:
		return nil, fmt.Errorf("不支持的粒度：%s（可选 day/month/year）", granularity)
	}

	var rows []struct {
		Bucket     string
		EnergyType string
		Amount     float64
	}
	err := global.GVA_DB.Model(&model.EnergyDaily{}).
		Select(expr+" as bucket, energy_type, SUM(usage_amount) as amount").
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Group(expr + ", energy_type").
		Order("bucket asc").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	factors, err := factorByEnergy(end)
	if err != nil {
		return nil, err
	}
	prices, err := priceByEnergy(end)
	if err != nil {
		return nil, err
	}

	points := []TrendPoint{}
	index := map[string]int{}
	for _, r := range rows {
		i, ok := index[r.Bucket]
		if !ok {
			points = append(points, TrendPoint{Period: r.Bucket, Energies: map[string]float64{}})
			i = len(points) - 1
			index[r.Bucket] = i
		}
		p := &points[i]
		p.Energies[r.EnergyType] = r.Amount
		if f, ok := factors[r.EnergyType]; ok {
			p.Tce += r.Amount * f.CoalFactor * unitScale(model.DefaultUnit(r.EnergyType), f.CoalUnit) / 1000
		}
		if pr, ok := prices[r.EnergyType]; ok {
			p.Cost += r.Amount * pr.Price
		}
	}
	return points, nil
}

// GetRanking 排名。dim: dept / area
func GetRanking(start, end, dim string, scope []uint) ([]RankItem, bool, error) {
	energies, err := aggEnergies(start, end)
	if err != nil {
		return nil, false, err
	}
	var totalTce, totalCost, totalAmount float64
	for _, e := range energies {
		totalTce += e.Tce
		totalCost += e.Cost
		totalAmount += e.Amount
	}

	items := []RankItem{}

	switch dim {
	case "area":
		var areas []model.Area
		if err = global.GVA_DB.Where("area_m2 > 0").Order("area_m2 desc").Find(&areas).Error; err != nil {
			return nil, false, err
		}
		var totalArea float64
		for _, a := range areas {
			totalArea += a.AreaM2
		}
		if totalArea <= 0 {
			return items, true, nil
		}
		for _, a := range areas {
			if scope != nil && !containsUint(scope, a.DeptID) {
				continue
			}
			share := a.AreaM2 / totalArea
			items = append(items, RankItem{
				ID: a.ID, Name: a.Name, AreaM2: a.AreaM2, Share: share,
				Amount: totalAmount * share, Tce: totalTce * share, Cost: totalCost * share,
			})
		}
	case "", "dept":
		shares, names, e := deptShares(start, end)
		if e != nil {
			return nil, false, e
		}
		for id, share := range shares {
			if scope != nil && !containsUint(scope, id) {
				continue
			}
			items = append(items, RankItem{
				ID: id, Name: names[id], Share: share,
				Amount: totalAmount * share, Tce: totalTce * share, Cost: totalCost * share,
			})
		}
		sortRankItems(items)
	default:
		return nil, false, fmt.Errorf("不支持的维度：%s（可选 dept/area）", dim)
	}
	return items, true, nil
}

func containsUint(list []uint, v uint) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func sortRankItems(items []RankItem) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Tce > items[j-1].Tce; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// GetCost 费用分析。附带电价时段结构，方便甲方核对加权均价。
func GetCost(start, end string, scope []uint) (*CostResult, error) {
	energies, err := aggEnergies(start, end)
	if err != nil {
		return nil, err
	}
	shares, _, err := deptShares(start, end)
	if err != nil {
		return nil, err
	}
	share := scopeShareSum(scope, shares)

	res := &CostResult{
		Items: energies,
		Note:  "电费按分时时段加权均价估算，与电网结算单存在差异；其他能源按方案单价计算。",
	}
	for i := range res.Items {
		res.Items[i].Cost *= share
		res.Items[i].Amount *= share
		res.TotalCost += res.Items[i].Cost
	}

	prices, err := priceByEnergy(end)
	if err != nil {
		return nil, err
	}
	if p, ok := prices[model.EnergyElectricity]; ok {
		res.ElectricityPrice = p.Price
		for _, it := range p.Periods {
			res.ElectricityPeriods = append(res.ElectricityPeriods, PeriodView{
				PeriodType: it.PeriodType,
				StartTime:  it.StartTime,
				EndTime:    it.EndTime,
				Minutes:    minutesBetween(it.StartTime, it.EndTime),
				Price:      it.Price,
			})
		}
	}
	if res.ElectricityPeriods == nil {
		res.ElectricityPeriods = []PeriodView{}
	}
	return res, nil
}

// GetTargetProgress 目标完成度。month 为 0 时按全年统计。
func GetTargetProgress(year, month int) ([]TargetItem, error) {
	start := fmt.Sprintf("%04d-01-01", year)
	end := fmt.Sprintf("%04d-12-31", year)
	if month > 0 {
		start = fmt.Sprintf("%04d-%02d-01", year, month)
		last := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC)
		end = last.Format("2006-01-02")
	}

	var targets []model.KpiTarget
	q := global.GVA_DB.Where("year = ?", year)
	if month > 0 {
		q = q.Where("month = ?", month)
	} else {
		q = q.Where("month = 0")
	}
	if err := q.Order("target_type asc").Find(&targets).Error; err != nil {
		return nil, err
	}

	energies, err := aggEnergies(start, end)
	if err != nil {
		return nil, err
	}
	var totalTce float64
	byEnergy := map[string]float64{}
	for _, e := range energies {
		totalTce += e.Tce
		byEnergy[e.EnergyType] = e.Amount
	}
	ent, err := GetEnterprise()
	if err != nil {
		return nil, err
	}
	areaIntensity := 0.0
	area, err := totalAreaForIntensity(ent)
	if err != nil {
		return nil, err
	}
	if area > 0 {
		areaIntensity = totalTce * 1000 / area
	}

	items := []TargetItem{}
	for _, t := range targets {
		var actual float64
		switch t.TargetType {
		case "总能耗":
			actual = totalTce
		case "用电量":
			actual = byEnergy[model.EnergyElectricity]
		case "用水量":
			actual = byEnergy[model.EnergyWater]
		case "单位面积能耗":
			actual = areaIntensity
		default:
			continue
		}
		progress := 0.0
		if t.TargetValue > 0 {
			progress = actual / t.TargetValue
		}
		items = append(items, TargetItem{
			TargetType: t.TargetType, Target: t.TargetValue,
			Actual: actual, Unit: t.Unit, Progress: progress,
		})
	}
	return items, nil
}
