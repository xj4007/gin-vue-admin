package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 报警引擎。
//
// 只扫「用能超标」：
//   - 碳排不在本项目范围内，不扫
//   - 设备异常（功率因数/电压/电流）当前没有任何数据源，规则可配但永不触发，
//     列表里会标注「未接入数据源」
//
// 幂等键是 (rule_id, period_desc)：同一条规则在同一个统计周期内只产生一条报警记录，
// 每天重复扫描不会刷屏。

// ScanResult 扫描结果
type ScanResult struct {
	Date    string `json:"date"`
	Created int    `json:"created"` // 新增报警数
	Skipped int    `json:"skipped"` // 已存在而跳过
	Rules   int    `json:"rules"`   // 参与扫描的规则数
}

// ScanAlarms 扫描指定日期是否触发用能超标报警。
func ScanAlarms(date string) (*ScanResult, error) {
	return scanAlarmsAt(date, time.Now())
}

// scanAlarmsAt 按指定触发时间扫描。
//
// 模拟历史数据时要让报警的 triggered_at 落在业务日期上，
// 不能全部写成“今天”，否则报警列表按时间一看就是假的。
func scanAlarmsAt(date string, triggeredAt time.Time) (*ScanResult, error) {
	if err := checkDate(date); err != nil {
		return nil, err
	}

	var rules []model.AlarmRule
	if err := global.GVA_DB.Where("rule_type = ? AND enabled = ?", model.AlarmUsage, true).
		Find(&rules).Error; err != nil {
		return nil, err
	}

	res := &ScanResult{Date: date, Rules: len(rules)}
	for _, r := range rules {
		period, value, err := alarmPeriodValue(r, date)
		if err != nil {
			return res, fmt.Errorf("规则「%s」取数失败: %w", r.Name, err)
		}
		if !breached(r, value) {
			continue
		}
		exists, err := CrudExists[model.AlarmRecord]("rule_id = ? AND period_desc = ?", r.ID, period)
		if err != nil {
			return res, err
		}
		if exists {
			res.Skipped++
			continue
		}
		rec := model.AlarmRecord{
			RuleID:         r.ID,
			RuleName:       r.Name,
			AlarmType:      r.RuleType,
			Level:          r.Level,
			PeriodDesc:     period,
			ActualValue:    value,
			ThresholdValue: r.ThresholdValue,
			Unit:           r.Unit,
			TriggeredAt:    triggeredAt,
			Status:         model.AlarmPending,
		}
		if err = global.GVA_DB.Create(&rec).Error; err != nil {
			return res, err
		}
		res.Created++
	}
	return res, nil
}

// alarmPeriodValue 按规则的统计周期汇总用量。
// 日：当天；月：当月至今；年：当年至今。
func alarmPeriodValue(r model.AlarmRule, date string) (period string, value float64, err error) {
	db := global.GVA_DB.Model(&model.EnergyDaily{})
	// 长度保护：日期已校验为 YYYY-MM-DD，这里只是防御
	if len(date) < 10 {
		return "", 0, fmt.Errorf("日期不合法: %s", date)
	}
	switch r.StatCycle {
	case "月":
		period = date[:7]
		db = db.Where("substr(stat_date, 1, 7) = ?", period)
	case "年":
		period = date[:4]
		db = db.Where("substr(stat_date, 1, 4) = ?", period)
	default:
		period = date
		db = db.Where("stat_date = ?", date)
	}
	if r.EnergyType != "" {
		db = db.Where("energy_type = ?", r.EnergyType)
	}
	err = db.Select("COALESCE(SUM(usage_amount), 0)").Row().Scan(&value)
	return
}

func breached(r model.AlarmRule, actual float64) bool {
	if r.ThresholdType == "下限" {
		return actual < r.ThresholdValue
	}
	return actual > r.ThresholdValue
}

// ---- 规则 ----

func PrepareAlarmRule(r *model.AlarmRule) error {
	if r.Name == "" {
		return fmt.Errorf("规则名称不能为空")
	}
	switch r.RuleType {
	case model.AlarmUsage, model.AlarmDevice:
	default:
		return fmt.Errorf("规则类型只能是「用能超标」或「设备异常」")
	}
	if r.RuleType == model.AlarmUsage && r.EnergyType == "" {
		return fmt.Errorf("用能超标规则必须指定能源类型")
	}
	switch r.StatCycle {
	case "日", "月", "年":
	default:
		return fmt.Errorf("统计周期只能是 日 / 月 / 年")
	}
	if r.ThresholdType != "下限" {
		r.ThresholdType = "上限"
	}
	if r.ThresholdValue <= 0 {
		return fmt.Errorf("阈值必须大于 0")
	}
	if r.Level == "" {
		r.Level = "一般"
	}
	if r.Unit == "" && r.EnergyType != "" {
		r.Unit = model.DefaultUnit(r.EnergyType)
	}
	if r.Enabled == nil {
		v := true
		r.Enabled = &v
	}
	return nil
}

// ---- 记录 ----

// HandleAlarmRecord 处理报警：确认 / 处理 / 关闭。
func HandleAlarmRecord(id uint, status, handleBy, remark string) error {
	switch status {
	case model.AlarmConfirmed, model.AlarmHandled, model.AlarmClosed:
	default:
		return fmt.Errorf("状态只能是 已确认 / 已处理 / 已关闭")
	}
	exists, err := CrudExists[model.AlarmRecord]("id = ?", id)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("报警记录不存在")
	}
	now := time.Now()
	return global.GVA_DB.Model(&model.AlarmRecord{}).Where("id = ?", id).Updates(map[string]any{
		"status":        status,
		"handle_by":     handleBy,
		"handle_at":     &now,
		"handle_remark": remark,
	}).Error
}

// AlarmPendingCount 待确认数量，用于页面与看板提示。
func AlarmPendingCount() (int64, error) {
	var n int64
	err := global.GVA_DB.Model(&model.AlarmRecord{}).Where("status = ?", model.AlarmPending).Count(&n).Error
	return n, err
}
