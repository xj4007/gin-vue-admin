package service

import (
	"fmt"
	"sort"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 设备域业务规则。
//
// 关键约定：
//   - 设备状态只由人工切换，维修单/维保记录都不会自动改设备状态
//   - 每次切换必须写一条 dev_status_log，驾驶舱的运开率完全依赖它
//   - 维保记录执行后，把计划的「上次执行/下次到期」往前推一个周期
//   - 预测性维护是「规则提醒」不是机器学习预测，产出的是待办清单

// ---- 设备台账 ----

func PrepareDeviceExt(d *model.Device) error {
	if d.Status == "" {
		d.Status = model.DevStatusIdle
	}
	valid := false
	for _, s := range model.DevStatuses() {
		if s == d.Status {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("设备状态不合法：%s", d.Status)
	}
	if d.CommissionDate != "" {
		if err := checkDate(d.CommissionDate); err != nil {
			return fmt.Errorf("投运日期：%w", err)
		}
	}
	if d.MaintainCycle < 0 {
		return fmt.Errorf("维保周期不能为负")
	}
	return nil
}

// SwitchDeviceStatus 人工切换设备状态：写流水 + 改设备当前状态，同一事务。
func SwitchDeviceStatus(deviceID uint, toStatus, operator, remark string) (err error) {
	valid := false
	for _, s := range model.DevStatuses() {
		if s == toStatus {
			valid = true
			break
		}
	}
	if !valid {
		return fmt.Errorf("设备状态不合法：%s", toStatus)
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var dev model.Device
		if e := tx.Select("id", "status").First(&dev, deviceID).Error; e != nil {
			return fmt.Errorf("设备不存在")
		}
		if dev.Status == toStatus {
			return fmt.Errorf("设备已经是「%s」状态", toStatus)
		}
		log := model.DevStatusLog{
			DeviceID: deviceID, FromStatus: dev.Status, ToStatus: toStatus,
			ChangedAt: time.Now().Format("2006-01-02 15:04:05"),
			Operator:  operator, Remark: remark,
		}
		if e := tx.Create(&log).Error; e != nil {
			return e
		}
		return tx.Model(&model.Device{}).Where("id = ?", deviceID).
			Update("status", toStatus).Error
	})
}

// ---- 维保计划 ----

func PrepareMaintainPlan(p *model.DevMaintainPlan) error {
	if p.Code == "" || p.Name == "" {
		return fmt.Errorf("计划号和名称不能为空")
	}
	if p.DeviceID == 0 {
		return fmt.Errorf("请选择设备")
	}
	if p.CycleDays <= 0 {
		return fmt.Errorf("维保周期必须大于 0 天")
	}
	if p.LastDate != "" {
		if err := checkDate(p.LastDate); err != nil {
			return fmt.Errorf("上次执行日期：%w", err)
		}
	}
	// 车间没填时按设备归属自动带出，避免计划列表全是空白车间
	if p.DeptID == 0 {
		p.DeptID = deviceDeptID(p.DeviceID)
	}
	p.NextDate = nextMaintainDate(p.LastDate, p.CycleDays)
	// 状态不再只靠人工维护：上次执行过且未到期为「已执行」；
	// 从没执行过、或已经到期/逾期为「待执行」。已跳过保留人工选择。
	if p.Status != model.MaintSkipped {
		p.Status = maintainStatus(p.LastDate, p.NextDate)
	}
	return nil
}

// deviceDeptID 按设备台账的部门/区域反查车间；设备没挂部门时从区域反查。
func deviceDeptID(deviceID uint) uint {
	if deviceID == 0 {
		return 0
	}
	var dev model.Device
	if err := global.GVA_DB.Select("dept_id", "area_id").First(&dev, deviceID).Error; err != nil {
		return 0
	}
	if dev.DeptID > 0 {
		return dev.DeptID
	}
	if dev.AreaID > 0 {
		var area model.Area
		if err := global.GVA_DB.Select("dept_id").First(&area, dev.AreaID).Error; err == nil {
			return area.DeptID
		}
	}
	return 0
}

// maintainStatus 根据上次执行日和下次到期日推导维保计划状态。
// 日期都是 YYYY-MM-DD，可直接按字符串比较；到期当天算「待执行」。
func maintainStatus(lastDate, nextDate string) string {
	today := time.Now().Format("2006-01-02")
	if lastDate == "" || nextDate == "" || nextDate <= today {
		return model.MaintPending
	}
	return model.MaintDone
}

// RefreshMaintainPlanStatuses 批量修正计划状态，供列表查询前调用。
// 只改「待执行/已执行」，人工标记的「已跳过」不动。
func RefreshMaintainPlanStatuses() error {
	var plans []model.DevMaintainPlan
	if err := global.GVA_DB.Select("id", "device_id", "dept_id", "last_date", "next_date", "status").
		Find(&plans).Error; err != nil {
		return err
	}
	for _, p := range plans {
		updates := map[string]any{}
		if p.Status != model.MaintSkipped {
			status := maintainStatus(p.LastDate, p.NextDate)
			if status != p.Status {
				updates["status"] = status
			}
		}
		// 老数据可能没有车间，按设备归属补一次，避免新增字段后列表全是空白
		if p.DeptID == 0 {
			if deptID := deviceDeptID(p.DeviceID); deptID > 0 {
				updates["dept_id"] = deptID
			}
		}
		if len(updates) > 0 {
			if err := global.GVA_DB.Model(&model.DevMaintainPlan{}).
				Where("id = ?", p.ID).Updates(updates).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func nextMaintainDate(last string, cycleDays int) string {
	if last == "" || cycleDays <= 0 {
		return ""
	}
	t, err := parseDate(last)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, cycleDays).Format("2006-01-02")
}

// ExecuteMaintain 登记一次维保执行：写记录 + 把计划推进一个周期。
func ExecuteMaintain(rec *model.DevMaintainRecord) (err error) {
	if err := checkDate(rec.ExecuteDate); err != nil {
		return fmt.Errorf("执行日期：%w", err)
	}
	if rec.PlanID == 0 {
		return fmt.Errorf("请选择维保计划")
	}
	// 费用可以为空（未产生费用），填了就必须是非负数
	if rec.Cost != nil && *rec.Cost < 0 {
		return fmt.Errorf("费用不能为负")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var plan model.DevMaintainPlan
		if e := tx.Select("id", "device_id", "cycle_days", "last_date").First(&plan, rec.PlanID).Error; e != nil {
			return fmt.Errorf("维保计划不存在")
		}
		rec.DeviceID = plan.DeviceID
		if rec.Result == "" {
			rec.Result = "正常"
		}
		if e := tx.Create(rec).Error; e != nil {
			return e
		}
		nextDate := nextMaintainDate(rec.ExecuteDate, plan.CycleDays)
		return tx.Model(&model.DevMaintainPlan{}).Where("id = ?", plan.ID).Updates(map[string]any{
			"last_date": rec.ExecuteDate,
			"next_date": nextDate,
			"status":    maintainStatus(rec.ExecuteDate, nextDate),
		}).Error
	})
}

// ---- 维保计划检查项 ----

// GetMaintainPlanItems 查计划配置的检查项明细。
func GetMaintainPlanItems(planID uint) ([]model.DevMaintainPlanItem, error) {
	var items []model.DevMaintainPlanItem
	if err := global.GVA_DB.Where("plan_id = ?", planID).Order("sort asc, id asc").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// SaveMaintainPlanItems 整单替换计划的检查项明细。
// 计划表单和检查项明细一起提交时，先保存计划，再调用这里保存子表。
func SaveMaintainPlanItems(planID uint, items []model.DevMaintainPlanItem) error {
	if planID == 0 {
		return fmt.Errorf("缺少维保计划")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("plan_id = ?", planID).
			Delete(&model.DevMaintainPlanItem{}).Error; err != nil {
			return err
		}
		rows := make([]model.DevMaintainPlanItem, 0, len(items))
		for i, it := range items {
			if it.Name == "" {
				continue
			}
			it.ID = 0
			it.PlanID = planID
			if it.Sort <= 0 {
				it.Sort = i + 1
			}
			rows = append(rows, it)
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

// GetMaintainRecordItems 查一次维保记录录入的检查项结果。
func GetMaintainRecordItems(recordID uint) ([]model.DevMaintainRecordItem, error) {
	var items []model.DevMaintainRecordItem
	if err := global.GVA_DB.Where("record_id = ?", recordID).Order("sort asc, id asc").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// SaveMaintainRecordItems 整单替换维保记录的检查项结果。
func SaveMaintainRecordItems(recordID uint, items []model.DevMaintainRecordItem) error {
	if recordID == 0 {
		return fmt.Errorf("缺少维保记录")
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().Where("record_id = ?", recordID).
			Delete(&model.DevMaintainRecordItem{}).Error; err != nil {
			return err
		}
		rows := make([]model.DevMaintainRecordItem, 0, len(items))
		for i, it := range items {
			if it.Name == "" {
				continue
			}
			it.ID = 0
			it.RecordID = recordID
			if it.Sort <= 0 {
				it.Sort = i + 1
			}
			rows = append(rows, it)
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.Create(&rows).Error
	})
}

// ---- 设备维修 ----

func PrepareRepairOrder(r *model.DevRepairOrder) error {
	if r.Code == "" {
		return fmt.Errorf("维修单号不能为空")
	}
	if r.DeviceID == 0 {
		return fmt.Errorf("请选择设备")
	}
	if r.ReportAt == "" {
		return fmt.Errorf("报修时间不能为空")
	}
	if r.DownMinutes < 0 {
		return fmt.Errorf("停机时长不能为负")
	}
	if r.Cost < 0 {
		return fmt.Errorf("维修费用不能为负")
	}
	if r.Status == "" {
		r.Status = model.RepairPending
	}
	if r.Status == model.RepairFixed || r.Status == model.RepairClosed {
		if r.FixedAt == "" {
			r.FixedAt = time.Now().Format("2006-01-02 15:04")
		}
		if r.DownMinutes == 0 && r.ReportAt != "" {
			if m := minutesBetweenText(r.ReportAt, r.FixedAt); m > 0 {
				r.DownMinutes = m
			}
		}
	}
	return nil
}

// minutesBetweenText 两个「YYYY-MM-DD HH:mm」之间相差的分钟数，解析失败返回 0
func minutesBetweenText(from, to string) int {
	a, ok1 := parseDateTime(from)
	b, ok2 := parseDateTime(to)
	if !ok1 || !ok2 || b.Before(a) {
		return 0
	}
	return int(b.Sub(a).Minutes())
}

func parseDateTime(s string) (time.Time, bool) {
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// ---- 预测性维护规则 ----

func PreparePredictRule(r *model.DevPredictRule) error {
	if r.Name == "" {
		return fmt.Errorf("规则名称不能为空")
	}
	switch r.RuleType {
	case model.PredictByCycle, model.PredictByFaults, model.PredictByIdle:
	default:
		return fmt.Errorf("规则类型只能是 按周期 / 按故障次数 / 按运行时长")
	}
	if r.Threshold <= 0 {
		return fmt.Errorf("阈值必须大于 0")
	}
	if r.RuleType == model.PredictByFaults && r.WindowDays <= 0 {
		return fmt.Errorf("按故障次数需要填统计窗口天数")
	}
	if r.Enabled == nil {
		v := true
		r.Enabled = &v
	}
	return nil
}

// PredictHit 一条预测性维护提醒
type PredictHit struct {
	RuleID     uint   `json:"ruleId"`
	RuleName   string `json:"ruleName"`
	RuleType   string `json:"ruleType"`
	Level      string `json:"level"`
	DeviceID   uint   `json:"deviceId"`
	DeviceCode string `json:"deviceCode"`
	DeviceName string `json:"deviceName"`
	Actual     string `json:"actual"`
	Threshold  int    `json:"threshold"`
	Advice     string `json:"advice"`
}

// ScanPredictRules 评估所有启用的规则，产出待办提醒清单。
// 这是规则提醒，不是预测：命中条件是确定的、可解释的。
func ScanPredictRules() ([]PredictHit, error) {
	var rules []model.DevPredictRule
	if err := global.GVA_DB.Where("enabled = ?", true).Find(&rules).Error; err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return []PredictHit{}, nil
	}

	var devices []model.Device
	if err := global.GVA_DB.Select("id", "code", "name", "device_type", "status").
		Where("status <> ?", model.DevStatusStopped).Find(&devices).Error; err != nil {
		return nil, err
	}

	today := time.Now()
	hits := []PredictHit{}
	for _, rule := range rules {
		for _, dev := range devices {
			if rule.DeviceID != 0 && rule.DeviceID != dev.ID {
				continue
			}
			if rule.DeviceID == 0 && rule.DeviceType != "" && rule.DeviceType != dev.DeviceType {
				continue
			}
			hit, ok, err := evalPredictRule(rule, dev, today)
			if err != nil {
				return hits, err
			}
			if ok {
				hits = append(hits, hit)
			}
		}
	}
	// 紧急的排前面
	rank := map[string]int{"紧急": 0, "重要": 1, "主要": 2, "一般": 3}
	sort.SliceStable(hits, func(i, j int) bool { return rank[hits[i].Level] < rank[hits[j].Level] })
	return hits, nil
}

func evalPredictRule(rule model.DevPredictRule, dev model.Device, today time.Time) (PredictHit, bool, error) {
	hit := PredictHit{
		RuleID: rule.ID, RuleName: rule.Name, RuleType: rule.RuleType, Level: rule.Level,
		DeviceID: dev.ID, DeviceCode: dev.Code, DeviceName: dev.Name,
		Threshold: rule.Threshold, Advice: rule.Advice,
	}

	switch rule.RuleType {
	case model.PredictByCycle:
		// 距上次维保超过阈值天数
		var last string
		if err := global.GVA_DB.Model(&model.DevMaintainRecord{}).
			Where("device_id = ?", dev.ID).Order("execute_date desc").
			Limit(1).Pluck("execute_date", &last).Error; err != nil {
			return hit, false, err
		}
		if last == "" {
			return hit, false, nil // 从没维保过，交给维保计划去管
		}
		t, err := parseDate(last)
		if err != nil {
			return hit, false, nil
		}
		days := int(today.Sub(t).Hours() / 24)
		if days > rule.Threshold {
			hit.Actual = fmt.Sprintf("距上次维保 %d 天（上次 %s）", days, last)
			return hit, true, nil
		}

	case model.PredictByFaults:
		// 近 WindowDays 天内故障次数达到阈值
		from := today.AddDate(0, 0, -rule.WindowDays).Format("2006-01-02")
		var cnt int64
		if err := global.GVA_DB.Model(&model.DevRepairOrder{}).
			Where("device_id = ? AND substr(report_at, 1, 10) >= ?", dev.ID, from).
			Count(&cnt).Error; err != nil {
			return hit, false, err
		}
		if int(cnt) >= rule.Threshold {
			hit.Actual = fmt.Sprintf("近 %d 天报修 %d 次", rule.WindowDays, cnt)
			return hit, true, nil
		}

	case model.PredictByIdle:
		// 累计运行天数达到阈值（用状态流水估算）
		var minutes float64
		if err := global.GVA_DB.Model(&model.DevStatusLog{}).
			Where("device_id = ?", dev.ID).Count(new(int64)).Error; err != nil {
			return hit, false, err
		}
		// 从第一次记录算到现在，按运行态占比折算
		var firstAt string
		if err := global.GVA_DB.Model(&model.DevStatusLog{}).
			Where("device_id = ?", dev.ID).Order("changed_at asc").
			Limit(1).Pluck("changed_at", &firstAt).Error; err != nil {
			return hit, false, err
		}
		if firstAt == "" {
			return hit, false, nil
		}
		start, ok := parseDateTime(firstAt)
		if !ok {
			return hit, false, nil
		}
		dur, err := deviceStatusMinutes(dev.ID, start, today)
		if err != nil {
			return hit, false, err
		}
		minutes = dur[model.DevStatusRunning]
		days := int(minutes / 60 / 24)
		if days >= rule.Threshold {
			hit.Actual = fmt.Sprintf("累计运行约 %d 天（自 %s 起）", days, firstAt[:10])
			return hit, true, nil
		}
	}
	return hit, false, nil
}

// deviceStatusMinutes 按状态流水把 [start, end] 切分成各状态的累计分钟数。
// 运开率、故障时长都从这里来，所以只实现这一份。
func deviceStatusMinutes(deviceID uint, start, end time.Time) (map[string]float64, error) {
	out := map[string]float64{}
	var logs []model.DevStatusLog
	if err := global.GVA_DB.Select("changed_at", "to_status").
		Where("device_id = ? AND changed_at <= ?", deviceID, end.Format("2006-01-02 15:04:05")).
		Order("changed_at asc").Find(&logs).Error; err != nil {
		return out, err
	}
	cur := start
	state := ""
	for _, l := range logs {
		t, ok := parseDateTime(l.ChangedAt)
		if !ok {
			continue
		}
		if t.Before(start) {
			state = l.ToStatus
			continue
		}
		if t.After(end) {
			break
		}
		if state != "" {
			out[state] += t.Sub(cur).Minutes()
		}
		cur = t
		state = l.ToStatus
	}
	if state != "" && end.After(cur) {
		out[state] += end.Sub(cur).Minutes()
	}
	return out, nil
}

// ---- 设备驾驶舱 ----

// DeviceDashboard 设备驾驶舱数据
type DeviceDashboard struct {
	TotalDevices int                `json:"totalDevices"`
	StatusCount  map[string]int     `json:"statusCount"`
	RunningRate  float64            `json:"runningRate"` // 区间内运行时长占比
	Devices      []DeviceStateBrief `json:"devices"`
	MaintainDue  []MaintainDueItem  `json:"maintainDue"`
	FaultTop     []DeviceFaultStat  `json:"faultTop"`
	PredictHits  []PredictHit       `json:"predictHits"`
	RangeDays    int                `json:"rangeDays"`
}

type DeviceStateBrief struct {
	ID          uint    `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	DeviceType  string  `json:"deviceType"`
	Status      string  `json:"status"`
	RunningRate float64 `json:"runningRate"`
	FaultHours  float64 `json:"faultHours"`
}

type MaintainDueItem struct {
	PlanID     uint   `json:"planId"`
	PlanCode   string `json:"planCode"`
	PlanName   string `json:"planName"`
	DeviceName string `json:"deviceName"`
	NextDate   string `json:"nextDate"`
	DaysLeft   int    `json:"daysLeft"` // 负数=已逾期
}

type DeviceFaultStat struct {
	DeviceID   uint    `json:"deviceId"`
	DeviceName string  `json:"deviceName"`
	FaultCount int     `json:"faultCount"`
	DownHours  float64 `json:"downHours"`
	Cost       float64 `json:"cost"`
}

// GetDeviceDashboard 设备驾驶舱聚合。区间默认最近 30 天。
func GetDeviceDashboard(start, end string) (*DeviceDashboard, error) {
	if start == "" {
		start = time.Now().AddDate(0, 0, -30).Format("2006-01-02")
	}
	if end == "" {
		end = time.Now().Format("2006-01-02")
	}
	st, err := parseDate(start)
	if err != nil {
		return nil, fmt.Errorf("startDate 格式应为 YYYY-MM-DD")
	}
	et, err := parseDate(end)
	if err != nil {
		return nil, fmt.Errorf("endDate 格式应为 YYYY-MM-DD")
	}
	et = et.Add(24*time.Hour - time.Second) // 含结束日整日
	if et.Before(st) {
		return nil, fmt.Errorf("开始日期不能晚于结束日期")
	}

	var devices []model.Device
	if err = global.GVA_DB.Select("id", "code", "name", "device_type", "status").
		Order("id asc").Find(&devices).Error; err != nil {
		return nil, err
	}

	res := &DeviceDashboard{
		TotalDevices: len(devices),
		StatusCount:  map[string]int{},
		Devices:      make([]DeviceStateBrief, 0, len(devices)),
		MaintainDue:  []MaintainDueItem{},
		FaultTop:     []DeviceFaultStat{},
		RangeDays:    int(et.Sub(st).Hours()/24) + 1,
	}
	totalMinutes := et.Sub(st).Minutes()
	var runningMinutes float64

	for _, d := range devices {
		res.StatusCount[d.Status]++
		dur, e := deviceStatusMinutes(d.ID, st, et)
		if e != nil {
			return nil, e
		}
		// 没有状态流水的设备按当前状态视为区间内保持不变。
		// 设备台账刚导入时没有历史流水，如果直接按流水算，运开率会一律是 0，
		// 和「设备 1000 台、994 台运行」的当前状态完全对不上。
		if len(dur) == 0 {
			dur = map[string]float64{d.Status: totalMinutes}
		}
		brief := DeviceStateBrief{
			ID: d.ID, Code: d.Code, Name: d.Name, DeviceType: d.DeviceType, Status: d.Status,
			FaultHours: roundN(dur[model.DevStatusFault]/60, 2),
		}
		if totalMinutes > 0 {
			brief.RunningRate = roundN(dur[model.DevStatusRunning]/totalMinutes, 4)
		}
		runningMinutes += dur[model.DevStatusRunning]
		res.Devices = append(res.Devices, brief)
	}
	if totalMinutes > 0 && len(devices) > 0 {
		res.RunningRate = roundN(runningMinutes/(totalMinutes*float64(len(devices))), 4)
	}

	// 维保到期（未来 30 天内到期 + 已逾期）
	dueLimit := time.Now().AddDate(0, 0, 30).Format("2006-01-02")
	var plans []model.DevMaintainPlan
	if err = global.GVA_DB.Select("id", "code", "name", "device_id", "next_date").
		Where("next_date <> '' AND next_date <= ?", dueLimit).
		Order("next_date asc").Limit(50).Find(&plans).Error; err != nil {
		return nil, err
	}
	devName := map[uint]string{}
	for _, d := range devices {
		devName[d.ID] = d.Name
	}
	todayStr := time.Now().Format("2006-01-02")
	todayT, _ := parseDate(todayStr)
	for _, p := range plans {
		item := MaintainDueItem{
			PlanID: p.ID, PlanCode: p.Code, PlanName: p.Name,
			DeviceName: devName[p.DeviceID], NextDate: p.NextDate,
		}
		if t, e := parseDate(p.NextDate); e == nil {
			item.DaysLeft = int(t.Sub(todayT).Hours() / 24)
		}
		res.MaintainDue = append(res.MaintainDue, item)
	}

	// 故障 TOP：区间内维修单按设备聚合
	var faults []struct {
		DeviceID   uint
		FaultCount int
		DownMin    int
		Cost       float64
	}
	if err = global.GVA_DB.Model(&model.DevRepairOrder{}).
		Select("device_id, COUNT(*) as fault_count, COALESCE(SUM(down_minutes),0) as down_min, COALESCE(SUM(cost),0) as cost").
		Where("substr(report_at, 1, 10) >= ? AND substr(report_at, 1, 10) <= ?", start, end).
		Group("device_id").Order("fault_count desc").Limit(10).
		Scan(&faults).Error; err != nil {
		return nil, err
	}
	for _, f := range faults {
		res.FaultTop = append(res.FaultTop, DeviceFaultStat{
			DeviceID: f.DeviceID, DeviceName: devName[f.DeviceID],
			FaultCount: f.FaultCount, DownHours: roundN(float64(f.DownMin)/60, 2),
			Cost: roundN(f.Cost, 2),
		})
	}

	// 预测性维护提醒
	if res.PredictHits, err = ScanPredictRules(); err != nil {
		return nil, err
	}
	return res, nil
}

// DueDateLimit 未来 N 天内的截止日期，供「即将到期」筛选使用
func DueDateLimit(days int) string {
	return time.Now().AddDate(0, 0, days).Format("2006-01-02")
}

// DeleteMaintainRecord 删除维保记录并把计划的到期日按剩余记录重算。
// 与报工一样用重算而不是硬编码回退，历史数据有偏差时能自我修正。
func DeleteMaintainRecord(id uint) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var rec model.DevMaintainRecord
		if e := tx.Select("id", "plan_id").First(&rec, id).Error; e != nil {
			return fmt.Errorf("维保记录不存在")
		}
		if e := tx.Delete(&model.DevMaintainRecord{}, id).Error; e != nil {
			return e
		}
		if rec.PlanID == 0 {
			return nil
		}
		var last string
		if e := tx.Model(&model.DevMaintainRecord{}).
			Where("plan_id = ?", rec.PlanID).
			Order("execute_date desc").Limit(1).Pluck("execute_date", &last).Error; e != nil {
			return e
		}
		var plan model.DevMaintainPlan
		if e := tx.Select("id", "cycle_days").First(&plan, rec.PlanID).Error; e != nil {
			return nil // 计划已删，忽略
		}
		nextDate := nextMaintainDate(last, plan.CycleDays)
		return tx.Model(&model.DevMaintainPlan{}).Where("id = ?", plan.ID).Updates(map[string]any{
			"last_date": last,
			"next_date": nextDate,
			"status":    maintainStatus(last, nextDate),
		}).Error
	})
}

// float64Ptr 取 float64 的地址，用于给可空数值字段（如维保费用）赋值。
func float64Ptr(v float64) *float64 { return &v }
