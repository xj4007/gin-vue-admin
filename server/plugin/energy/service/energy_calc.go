package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 能耗核算引擎。
//
// 一条主线：
//   设备额定功率 × 有效运行小时 × 负载系数  →  设备日能耗
//   Σ 设备日能耗 + 区域基础负荷              →  区域模型能耗
//   区域模型能耗 × 折标煤系数                →  折标煤
//   全厂总表 ÷ Σ 区域模型能耗                →  校准系数 K
//   区域分摊能耗 = 全厂总表 × 区域模型占比
//
// 设计上有两条硬约束：
//  1. 各区域分摊结果之和必须严格等于总表读数（财务/审计要对账），所以用模型【占比】做权重，
//     而不是直接把模型绝对值当结果。
//  2. 每一个数字都要能说出它怎么来的。运行时长取自哪一级、用了什么系数、K 是多少，
//     全部落库并能在「计算口径」里展开。

// baseLoadHours 区域基础负荷（照明+插座）的日运行小时。
// 取 12 小时的单一常量：不区分区域类型会让办公区偏大、车间偏小，
// 但这部分占比通常不到 20%，交给校准系数 K 吸收即可。
const baseLoadHours = 12.0

// RunSourceLabel 运行时长来源的中文说明，界面直接用。
var RunSourceLabel = map[string]string{
	model.RunSourceStatus: "状态流水",
	model.RunSourceReport: "报工工时",
	model.RunSourceDuty:   "默认班制",
	model.RunSourceNone:   "无依据",
}

// statusChange 状态流水的一个时间点
type statusChange struct {
	t time.Time
	s string
}

// runningMinutes 返回 [dayStart, dayEnd) 内状态为「运行」的分钟数。
// initState 是 dayStart 时刻的状态（由当天之前的最后一条流水决定）。
func runningMinutes(logs []statusChange, dayStart, dayEnd time.Time, initState string) float64 {
	cur := dayStart
	state := initState
	var total float64
	for _, l := range logs {
		if l.t.Before(dayStart) {
			state = l.s
			continue
		}
		if !l.t.Before(dayEnd) {
			break
		}
		if state == model.DevStatusRunning {
			total += l.t.Sub(cur).Minutes()
		}
		cur = l.t
		state = l.s
	}
	if state == model.DevStatusRunning && dayEnd.After(cur) {
		total += dayEnd.Sub(cur).Minutes()
	}
	return total
}

// loadStatusLogs 一次取出某设备的全部状态流水，避免逐日查库。
func loadStatusLogs(deviceID uint) ([]statusChange, error) {
	var logs []model.DevStatusLog
	if err := global.GVA_DB.Select("changed_at", "to_status").
		Where("device_id = ?", deviceID).
		Order("changed_at asc").Find(&logs).Error; err != nil {
		return nil, err
	}
	out := make([]statusChange, 0, len(logs))
	for _, l := range logs {
		if t, ok := parseDateTime(l.ChangedAt); ok {
			out = append(out, statusChange{t: t, s: l.ToStatus})
		}
	}
	return out, nil
}

// reportHoursByDay 某设备区间内每天的报工工时合计（按工单关联的设备聚合）。
// 这张 map 只在状态流水缺失时才被查，正常路径不会读它。
func reportHoursByDay(deviceID uint, start, end string) (map[string]float64, error) {
	var rows []struct {
		D string
		H float64
	}
	err := global.GVA_DB.Table("mfg_report AS r").
		Select("r.report_date AS d, SUM(r.hours) AS h").
		Joins("JOIN mfg_work_order AS w ON w.id = r.work_order_id").
		Where("w.device_id = ? AND r.report_date >= ? AND r.report_date <= ?", deviceID, start, end).
		Where("r.deleted_at IS NULL AND w.deleted_at IS NULL").
		Group("r.report_date").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, r := range rows {
		out[r.D] = r.H
	}
	return out, nil
}

// DeviceEnergyCalc 单台设备单日的计算明细，供「计算口径」展示。
type DeviceEnergyCalc struct {
	StatDate   string  `json:"statDate"`
	DeviceID   uint    `json:"deviceId"`
	DeviceCode string  `json:"deviceCode"`
	DeviceName string  `json:"deviceName"`
	AreaID     uint    `json:"areaId"`
	AreaName   string  `json:"areaName"`
	EnergyType string  `json:"energyType"`
	RatedPower float64 `json:"ratedPower"`
	LoadFactor float64 `json:"loadFactor"`
	RunHours   float64 `json:"runHours"`
	RunSource  string  `json:"runSource"`
	Amount     float64 `json:"amount"`
	Tce        float64 `json:"tce"`
}

// CalcDeviceEnergyRange 计算设备在区间内每天的能耗，返回明细（不落库）。
func CalcDeviceEnergyRange(dev model.Device, start, end string) ([]DeviceEnergyCalc, error) {
	s, err1 := parseDate(start)
	e, err2 := parseDate(end)
	if err1 != nil || err2 != nil || e.Before(s) {
		return nil, fmt.Errorf("日期区间非法：%s ~ %s", start, end)
	}

	logs, err := loadStatusLogs(dev.ID)
	if err != nil {
		return nil, err
	}
	// 报工工时按需查询：只有真的缺流水时才查，避免每台设备都多一次查询
	var reportHours map[string]float64

	pf := dev.LoadFactor
	if pf <= 0 {
		pf = 1
	}
	duty := dev.DutyHours
	if duty <= 0 {
		duty = 8
	}

	out := make([]DeviceEnergyCalc, 0, dateSpan(start, end))
	for d := s; !d.After(e); d = d.AddDate(0, 0, 1) {
		day := d.Format("2006-01-02")
		dayEnd := d.AddDate(0, 0, 1)

		hours, src := 0.0, model.RunSourceNone

		// ① 状态流水：该设备在这个日期或之前有过切换，才算有依据
		if len(logs) > 0 && !logs[0].t.After(dayEnd) {
			hours = runningMinutes(logs, d, dayEnd, "") / 60.0
			src = model.RunSourceStatus
		}

		// ② 报工工时兜底
		if src == model.RunSourceNone {
			if reportHours == nil {
				reportHours, err = reportHoursByDay(dev.ID, start, end)
				if err != nil {
					return nil, err
				}
			}
			if h, ok := reportHours[day]; ok && h > 0 {
				hours, src = h, model.RunSourceReport
			}
		}

		// ③ 默认班制兜底
		if src == model.RunSourceNone && dev.Status != "停用" {
			hours, src = duty, model.RunSourceDuty
		}

		amount := dev.RatedPower * hours * pf
		out = append(out, DeviceEnergyCalc{
			StatDate: day,
			DeviceID: dev.ID, DeviceCode: dev.Code, DeviceName: dev.Name,
			AreaID: dev.AreaID, EnergyType: dev.EnergyType,
			RatedPower: dev.RatedPower, LoadFactor: pf,
			RunHours: roundN(hours, 2), RunSource: src, Amount: amount,
		})
	}
	return out, nil
}

// RecalcDeviceEnergy 重算区间内全部设备的日能耗并落库。
// 幂等：按 (stat_date, device_id) 唯一索引 upsert，重复调用不会产生重复行。
func RecalcDeviceEnergy(start, end string) (int, error) {
	var devices []model.Device
	if err := global.GVA_DB.Find(&devices).Error; err != nil {
		return 0, err
	}
	factors, err := factorByEnergy(end)
	if err != nil {
		return 0, err
	}

	rows := make([]model.DeviceEnergy, 0, len(devices)*dateSpan(start, end))
	for _, dev := range devices {
		list, e := CalcDeviceEnergyRange(dev, start, end)
		if e != nil {
			return 0, e
		}
		for _, c := range list {
			unit := model.DefaultUnit(dev.EnergyType)
			var tce float64
			if f, ok := factors[dev.EnergyType]; ok {
				tce = c.Amount * f.CoalFactor * unitScale(unit, f.CoalUnit) / 1000
			}
			rows = append(rows, model.DeviceEnergy{
				StatDate: c.StatDate, DeviceID: dev.ID, AreaID: dev.AreaID,
				DeptID: dev.DeptID, EnergyType: dev.EnergyType,
				RunHours: c.RunHours, RunSource: c.RunSource,
				Amount: roundN(c.Amount, 4), Tce: roundN(tce, 6),
			})
		}
	}

	if len(rows) == 0 {
		return 0, nil
	}
	// 先清掉区间内旧结果，再批量插入：比逐行 upsert 快得多，且天然幂等
	if err = global.GVA_DB.Where("stat_date >= ? AND stat_date <= ?", start, end).
		Unscoped().Delete(&model.DeviceEnergy{}).Error; err != nil {
		return 0, err
	}
	if err = global.GVA_DB.CreateInBatches(rows, 500).Error; err != nil {
		return 0, err
	}
	return len(rows), nil
}

// ensureDeviceEnergy 查询前确保区间内有结果，缺了就算一遍。
func ensureDeviceEnergy(start, end string) error {
	var n int64
	if err := global.GVA_DB.Model(&model.DeviceEnergy{}).
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var devCount int64
	if err := global.GVA_DB.Model(&model.Device{}).Count(&devCount).Error; err != nil {
		return err
	}
	if devCount == 0 {
		return nil
	}
	_, err := RecalcDeviceEnergy(start, end)
	return err
}

// AreaModel 区域模型能耗明细
type AreaModel struct {
	AreaID      uint    `json:"areaId"`
	AreaCode    string  `json:"areaCode"`
	AreaName    string  `json:"areaName"`
	AreaType    string  `json:"areaType"`
	DeptID      uint    `json:"deptId"`
	AreaM2      float64 `json:"areaM2"`
	LoadDensity float64 `json:"loadDensity"`
	DeviceKwh   float64 `json:"deviceKwh"`   // Σ 设备能耗
	BaseKwh     float64 `json:"baseKwh"`     // 基础负荷
	ModelKwh    float64 `json:"modelKwh"`    // 合计
	ModelTce    float64 `json:"modelTce"`    // 折标煤
	DeviceCount int     `json:"deviceCount"` // 挂了几台设备
	Share       float64 `json:"share"`       // 模型占比，分摊权重
}

// AreaModelResult 区域模型核算结果
type AreaModelResult struct {
	EnergyType  string      `json:"energyType"`
	Start       string      `json:"start"`
	End         string      `json:"end"`
	Days        int         `json:"days"`
	Areas       []AreaModel `json:"areas"`
	ModelTotal  float64     `json:"modelTotal"`  // Σ 区域模型能耗
	MeterTotal  float64     `json:"meterTotal"`  // 总表实测
	Calibration float64     `json:"calibration"` // K = 总表 / 模型
	Confidence  string      `json:"confidence"`  // good/warn/bad
	SourceMix   SourceMix   `json:"sourceMix"`
}

// SourceMix 运行时长来源构成，用来告诉用户这个结果有多少可信度。
type SourceMix struct {
	ByStatus int `json:"byStatus"`
	ByReport int `json:"byReport"`
	ByDuty   int `json:"byDuty"`
	None     int `json:"none"`
}

// areaModelEnergy 计算某能源类型下各区域的模型能耗。
// 只有电走设备功率模型；其他能源类型没有设备功率，返回 nil 由调用方按电比例分摊。
func areaModelEnergy(energyType, start, end string) (*AreaModelResult, error) {
	// 自己保证结果表已算过，调用方不用记得先调 RecalcDeviceEnergy
	if err := ensureDeviceEnergy(start, end); err != nil {
		return nil, err
	}
	var areas []model.Area
	if err := global.GVA_DB.Order("id asc").Find(&areas).Error; err != nil {
		return nil, err
	}
	days := dateSpan(start, end)
	res := &AreaModelResult{
		EnergyType: energyType, Start: start, End: end, Days: days,
		Areas: make([]AreaModel, 0, len(areas)),
	}
	if len(areas) == 0 {
		return res, nil
	}

	// 设备能耗按区域聚合
	var devAgg []struct {
		AreaID uint
		Amount float64
		N      int
	}
	if err := global.GVA_DB.Model(&model.DeviceEnergy{}).
		Select("area_id, SUM(amount) AS amount, COUNT(DISTINCT device_id) AS n").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Group("area_id").Scan(&devAgg).Error; err != nil {
		return nil, err
	}
	devByArea := make(map[uint]struct {
		Amount float64
		N      int
	}, len(devAgg))
	for _, d := range devAgg {
		devByArea[d.AreaID] = struct {
			Amount float64
			N      int
		}{d.Amount, d.N}
	}

	// 运行时长来源构成
	var mix []struct {
		RunSource string
		N         int
	}
	if err := global.GVA_DB.Model(&model.DeviceEnergy{}).
		Select("run_source, COUNT(*) AS n").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Group("run_source").Scan(&mix).Error; err != nil {
		return nil, err
	}
	for _, m := range mix {
		switch m.RunSource {
		case model.RunSourceStatus:
			res.SourceMix.ByStatus = m.N
		case model.RunSourceReport:
			res.SourceMix.ByReport = m.N
		case model.RunSourceDuty:
			res.SourceMix.ByDuty = m.N
		default:
			res.SourceMix.None += m.N
		}
	}

	var modelTotal float64
	for _, a := range areas {
		density := a.LoadDensity
		if density <= 0 {
			density = model.DefaultLoadDensity(a.AreaType)
		}
		base := a.AreaM2 * density / 1000 * baseLoadHours * float64(days)
		dev := devByArea[a.ID]
		total := dev.Amount + base
		modelTotal += total
		res.Areas = append(res.Areas, AreaModel{
			AreaID: a.ID, AreaCode: a.Code, AreaName: a.Name, AreaType: a.AreaType,
			DeptID: a.DeptID, AreaM2: a.AreaM2, LoadDensity: density,
			DeviceKwh: roundN(dev.Amount, 2), BaseKwh: roundN(base, 2),
			ModelKwh: roundN(total, 2), DeviceCount: dev.N,
		})
	}

	res.ModelTotal = roundN(modelTotal, 2)
	for i := range res.Areas {
		if modelTotal > 0 {
			res.Areas[i].Share = res.Areas[i].ModelKwh / modelTotal
		}
	}

	// 总表实测（无区域/设备归属的行）
	var meter struct{ Amount float64 }
	if err := global.GVA_DB.Model(&model.EnergyDaily{}).
		Select("COALESCE(SUM(usage_amount),0) AS amount").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Where("(area_id IS NULL OR area_id = 0) AND (device_id IS NULL OR device_id = 0)").
		Scan(&meter).Error; err != nil {
		return nil, err
	}
	res.MeterTotal = roundN(meter.Amount, 2)

	// 先算出 K，再判等级：顺序不能倒，否则 switch 拿到的永远是 0
	if res.ModelTotal > 0 {
		res.Calibration = roundN(res.MeterTotal/res.ModelTotal, 4)
	}
	switch {
	case res.ModelTotal <= 0 || res.MeterTotal <= 0:
		res.Confidence = "none"
	case res.Calibration >= 0.9 && res.Calibration <= 1.1:
		res.Confidence = "good"
	case res.Calibration >= 0.75 && res.Calibration <= 1.25:
		res.Confidence = "warn"
	default:
		res.Confidence = "bad"
	}
	return res, nil
}

// energyAreaResult 某能源类型按区域的分摊结果
type energyAreaResult struct {
	Areas   []AreaAmount
	Basis   string  // 分摊依据的中文说明
	Total   float64 // 总表实测
	ByMeter bool    // 是否走了分表实测
}

// AreaAmount 区域能耗
type AreaAmount struct {
	AreaID uint    `json:"areaId"`
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
	Tce    float64 `json:"tce"`
	Share  float64 `json:"share"`
	Source string  `json:"source"` // meter/model/share
}

// energyAreaBreakdown 按能源类型算区域分摊。
//
// 优先级：
//  1. 该能源类型有区域级分表数据（ent_energy_daily.area_id > 0）→ 直接用实测
//  2. 有设备功率模型（仅电）→ 总表 × 模型占比
//  3. 其他能源（水/天然气/生物质）→ 总表 × 电模型占比，并标注「按电耗结构推算」
func energyAreaBreakdown(energyType, start, end string) (*energyAreaResult, error) {
	out := &energyAreaResult{}

	// ① 区域分表实测
	var meterRows []struct {
		AreaID uint
		Amount float64
	}
	if err := global.GVA_DB.Model(&model.EnergyDaily{}).
		Select("area_id, SUM(usage_amount) AS amount").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Where("area_id > 0").
		Group("area_id").Scan(&meterRows).Error; err != nil {
		return nil, err
	}
	if len(meterRows) > 0 {
		var areas []model.Area
		if err := global.GVA_DB.Find(&areas).Error; err != nil {
			return nil, err
		}
		names := make(map[uint]string, len(areas))
		for _, a := range areas {
			names[a.ID] = a.Name
		}
		var total float64
		for _, r := range meterRows {
			total += r.Amount
		}
		for _, r := range meterRows {
			share := 0.0
			if total > 0 {
				share = r.Amount / total
			}
			out.Areas = append(out.Areas, AreaAmount{
				AreaID: r.AreaID, Name: names[r.AreaID], Amount: roundN(r.Amount, 2),
				Share: share, Source: "meter",
			})
		}
		sort.Slice(out.Areas, func(i, j int) bool { return out.Areas[i].Amount > out.Areas[j].Amount })
		out.Total = roundN(total, 2)
		out.Basis = "区域分表实测"
		out.ByMeter = true
		return out, nil
	}

	// ②③ 按电模型占比分摊
	if err := ensureDeviceEnergy(start, end); err != nil {
		return nil, err
	}
	base, err := areaModelEnergy("电", start, end)
	if err != nil {
		return nil, err
	}
	if base.ModelTotal <= 0 {
		return out, nil
	}

	// 该能源类型自己的总表量（只算全厂总表，区域分表不能加进来）
	var meter struct{ Amount float64 }
	if err := plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("COALESCE(SUM(usage_amount),0) AS amount").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Scan(&meter).Error; err != nil {
		return nil, err
	}
	out.Total = roundN(meter.Amount, 2)

	for _, a := range base.Areas {
		if a.Share <= 0 {
			continue
		}
		out.Areas = append(out.Areas, AreaAmount{
			AreaID: a.AreaID, Name: a.AreaName,
			Amount: roundN(meter.Amount*a.Share, 2),
			Share:  roundN(a.Share, 6), Source: "model",
		})
	}
	sort.Slice(out.Areas, func(i, j int) bool { return out.Areas[i].Amount > out.Areas[j].Amount })

	if energyType == "电" {
		out.Basis = "总表 × 设备功率模型占比"
	} else {
		out.Basis = fmt.Sprintf("%s总表 × 电耗结构推算（该能源无独立表计）", energyType)
	}
	return out, nil
}

// deptModelAgg 部门维度的模型能耗聚合结果
type deptModelAgg struct {
	DeptID uint
	Amount float64
}

// energyDeptBreakdown 按部门口径的区域分摊（部门通过区域归属汇总）。
func energyDeptBreakdown(energyType, start, end string) ([]AreaAmount, string, error) {
	res, err := energyAreaBreakdown(energyType, start, end)
	if err != nil {
		return nil, "", err
	}
	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return nil, "", err
	}
	areaDept := make(map[uint]uint, len(areas))
	for _, a := range areas {
		areaDept[a.ID] = a.DeptID
	}
	var depts []model.Department
	if err := global.GVA_DB.Find(&depts).Error; err != nil {
		return nil, "", err
	}
	deptName := make(map[uint]string, len(depts))
	parent := make(map[uint]uint, len(depts))
	for _, d := range depts {
		deptName[d.ID] = d.Name
		parent[d.ID] = d.ParentID
	}

	acc := map[uint]float64{}
	for _, a := range res.Areas {
		did := areaDept[a.AreaID]
		acc[did] += a.Amount
	}
	out := make([]AreaAmount, 0, len(acc))
	for id, amt := range acc {
		out = append(out, AreaAmount{AreaID: id, Name: deptName[id], Amount: roundN(amt, 2)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Amount > out[j].Amount })
	return out, res.Basis, nil
}

// CalibrationInfo 「计算口径」抽屉的数据
type CalibrationInfo struct {
	Start       string          `json:"start"`
	End         string          `json:"end"`
	Days        int             `json:"days"`
	EnergyType  string          `json:"energyType"`
	Factor      float64         `json:"factor"`
	FactorUnit  string          `json:"factorUnit"`
	FactorFrom  string          `json:"factorFrom"`
	Areas       []AreaModel     `json:"areas"`
	ModelTotal  float64         `json:"modelTotal"`
	MeterTotal  float64         `json:"meterTotal"`
	Calibration float64         `json:"calibration"`
	Confidence  string          `json:"confidence"`
	SourceMix   SourceMix       `json:"sourceMix"`
	Devices     []DeviceCalcRow `json:"devices"`
	Formula     []string        `json:"formula"`
	Basis       string          `json:"basis"`
}

// DeviceCalcRow 计算口径里展开的每台设备一行
type DeviceCalcRow struct {
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	AreaName   string  `json:"areaName"`
	EnergyType string  `json:"energyType"`
	RatedPower float64 `json:"ratedPower"`
	RunHours   float64 `json:"runHours"`
	LoadFactor float64 `json:"loadFactor"`
	Amount     float64 `json:"amount"`
	MainSource string  `json:"mainSource"`
}

// GetCalibrationInfo 组装「这个数字怎么算出来的」。
func GetCalibrationInfo(energyType, start, end string) (*CalibrationInfo, error) {
	if energyType == "" {
		energyType = "电"
	}
	if err := ensureDeviceEnergy(start, end); err != nil {
		return nil, err
	}
	res, err := areaModelEnergy(energyType, start, end)
	if err != nil {
		return nil, err
	}

	info := &CalibrationInfo{
		Start: start, End: end, Days: res.Days, EnergyType: energyType,
		Areas: res.Areas, ModelTotal: res.ModelTotal, MeterTotal: res.MeterTotal,
		Calibration: res.Calibration, Confidence: res.Confidence, SourceMix: res.SourceMix,
	}

	factors, err := factorByEnergy(end)
	if err != nil {
		return nil, err
	}
	if f, ok := factors[energyType]; ok {
		info.Factor = f.CoalFactor
		info.FactorUnit = f.CoalUnit
		info.FactorFrom = f.Source
	}

	// 设备维度明细：区间内每台设备的累计运行小时与能耗
	var devRows []struct {
		DeviceID   uint
		RunHours   float64
		Amount     float64
		RatedPower float64
		LoadFactor float64
		EnergyType string
		AreaID     uint
	}
	if err = global.GVA_DB.Model(&model.DeviceEnergy{}).
		Select("device_id, SUM(run_hours) AS run_hours, SUM(amount) AS amount, "+
			"MAX(area_id) AS area_id, MAX(energy_type) AS energy_type").
		Where("energy_type = ? AND stat_date >= ? AND stat_date <= ?", energyType, start, end).
		Group("device_id").Scan(&devRows).Error; err != nil {
		return nil, err
	}

	var devices []model.Device
	if err = global.GVA_DB.Find(&devices).Error; err != nil {
		return nil, err
	}
	devMap := make(map[uint]model.Device, len(devices))
	for _, d := range devices {
		devMap[d.ID] = d
	}
	var areas []model.Area
	if err = global.GVA_DB.Find(&areas).Error; err != nil {
		return nil, err
	}
	areaName := make(map[uint]string, len(areas))
	for _, a := range areas {
		areaName[a.ID] = a.Name
	}

	for _, r := range devRows {
		d := devMap[r.DeviceID]
		src, _ := dominantRunSource(r.DeviceID, start, end)
		info.Devices = append(info.Devices, DeviceCalcRow{
			Code: d.Code, Name: d.Name, AreaName: areaName[d.AreaID],
			EnergyType: r.EnergyType, RatedPower: d.RatedPower,
			RunHours: roundN(r.RunHours, 1), LoadFactor: d.LoadFactor,
			Amount: roundN(r.Amount, 1), MainSource: src,
		})
	}
	sort.Slice(info.Devices, func(i, j int) bool { return info.Devices[i].Amount > info.Devices[j].Amount })

	info.Formula = []string{
		"设备日能耗 = 额定功率(kW) × 有效运行小时(h) × 负载系数",
		"有效运行小时取值顺序：状态流水 → 报工工时 → 默认班制",
		fmt.Sprintf("区域基础负荷 = 面积(m²) × 功率密度(W/m²) ÷ 1000 × %.0f小时/天 × 天数", baseLoadHours),
		"区域模型能耗 = Σ 该区域设备能耗 + 区域基础负荷",
		fmt.Sprintf("折标煤 = 能耗量 × %s (kgce/kWh) ÷ 1000", fmtUnit(info.Factor)),
		"区域分摊能耗 = 全厂总表 × (该区域模型能耗 ÷ Σ各区域模型能耗)",
	}
	info.Basis = "总表 × 模型占比"
	return info, nil
}

// dominantRunSource 某设备区间内占主导的运行时长来源
func dominantRunSource(deviceID uint, start, end string) (string, error) {
	var rows []struct {
		RunSource string
		N         int
	}
	err := global.GVA_DB.Model(&model.DeviceEnergy{}).
		Select("run_source, COUNT(*) AS n").
		Where("device_id = ? AND stat_date >= ? AND stat_date <= ?", deviceID, start, end).
		Group("run_source").Order("n desc").Limit(1).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return RunSourceLabel[rows[0].RunSource], nil
}

func fmtUnit(v float64) string {
	s := fmt.Sprintf("%g", v)
	return strings.TrimSpace(s)
}
