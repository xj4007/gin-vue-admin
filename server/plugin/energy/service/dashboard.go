package service

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 大屏数据聚合：屏幕每 30 秒刷一次，一次请求取回所有区块。
// 分成 8 个请求的话，投屏时任何一个慢请求都会让画面一半是空的。

// PvSummary 光伏概况
type PvSummary struct {
	Generation float64 `json:"generation"` // 区间发电量 kWh
	SelfUse    float64 `json:"selfUse"`
	Export     float64 `json:"exportAmount"`
	GreenRatio float64 `json:"greenRatio"` // 自发自用 / 总用电量
}

// AlarmBrief 提醒摘要（大屏轮播用，不带处理详情）
type AlarmBrief struct {
	ID          uint    `json:"id"`
	RuleName    string  `json:"ruleName"`
	Level       string  `json:"level"`
	PeriodDesc  string  `json:"periodDesc"`
	ActualValue float64 `json:"actualValue"`
	Threshold   float64 `json:"thresholdValue"`
	Unit        string  `json:"unit"`
	Status      string  `json:"status"`
	TriggeredAt string  `json:"triggeredAt"`
}

// AlarmSummary 提醒概况
type AlarmSummary struct {
	Pending int64        `json:"pending"`
	Recent  []AlarmBrief `json:"recent"`
}

// DashboardData 大屏一次取回的全部数据
type DashboardData struct {
	EnterpriseName string        `json:"enterpriseName"`
	Month          string        `json:"month"`
	UpdatedAt      string        `json:"updatedAt"`
	Overview       *Overview     `json:"overview"`
	Trend          []TrendPoint  `json:"trend"`
	Top            []RankItem    `json:"top"`
	PV             *PvSummary    `json:"pv"`
	Alarms         *AlarmSummary `json:"alarms"`
	Targets        []TargetItem  `json:"targets"`
}

// GetDashboard 生成大屏数据。month 为空时取当月。
func GetDashboard(month string) (*DashboardData, error) {
	return getDashboard(month, false)
}

// GetDashboardLatest 生成大屏数据。month 为空时取全厂总表最近有数据的月份；
// 一条数据都没有时才回退到当月。只给「大屏默认月份」使用：
// 首页工作台仍走 GetDashboard 盯当月，避免把上月数据标成「本月」。
func GetDashboardLatest(month string) (*DashboardData, error) {
	return getDashboard(month, true)
}

func getDashboard(month string, preferLatest bool) (*DashboardData, error) {
	if month == "" {
		if preferLatest {
			month = latestEnergyMonth()
		} else {
			month = time.Now().Format("2006-01")
		}
	}
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}

	data := &DashboardData{
		Month:     month,
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
		Trend:     []TrendPoint{},
		Top:       []RankItem{},
		Targets:   []TargetItem{},
	}

	if ent, e := GetEnterprise(); e == nil {
		data.EnterpriseName = ent.Name
	}

	if data.Overview, err = GetOverview(start, end, nil); err != nil {
		return nil, err
	}
	if data.Trend, err = GetTrend(start, end, "day"); err != nil {
		return nil, err
	}

	// 部门排名取前 8，屏幕放不下更多
	items, _, err := GetRanking(start, end, "dept", nil)
	if err != nil {
		return nil, err
	}
	for i, it := range items {
		if i >= 8 {
			break
		}
		data.Top = append(data.Top, it)
	}

	if data.PV, err = pvSummary(start, end); err != nil {
		return nil, err
	}
	if data.Alarms, err = alarmSummary(); err != nil {
		return nil, err
	}

	year, _ := strconv.Atoi(month[:4])
	mon, _ := strconv.Atoi(month[5:7])
	// 先取当月目标，没有就退到年度目标；甲方模板里只填了年度目标的情况很常见。
	// 注意：退到年度目标时，GetTargetProgress(year, 0) 算的是全年累计实际值，
	// 不是本月值 —— 拿一个月的用量去比全年预算没有意义。
	if data.Targets, err = GetTargetProgress(year, mon); err != nil {
		return nil, err
	}
	if len(data.Targets) == 0 {
		if data.Targets, err = GetTargetProgress(year, 0); err != nil {
			return nil, err
		}
	}
	return data, nil
}

// latestEnergyMonth 返回全厂总表最近有数据的月份（YYYY-MM）。
// 只看总表，不能把区域分表当成“有数据”；没有总表数据时回退到当月。
func latestEnergyMonth() string {
	var latest string
	err := plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("COALESCE(MAX(stat_date), '')").
		Row().Scan(&latest)
	if err == nil && len(latest) >= 7 {
		return latest[:7]
	}
	return time.Now().Format("2006-01")
}

func pvSummary(start, end string) (*PvSummary, error) {
	var agg struct {
		Generation float64
		SelfUse    float64
		Export     float64
	}
	err := global.GVA_DB.Model(&model.PvDaily{}).
		Select("COALESCE(SUM(generation),0) as generation, COALESCE(SUM(self_use),0) as self_use, COALESCE(SUM(export_amount),0) as export").
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Scan(&agg).Error
	if err != nil {
		return nil, err
	}

	// 绿电占比的分母是全厂总用电量
	var electricity float64
	err = plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("COALESCE(SUM(usage_amount),0)").
		Where("stat_date >= ? AND stat_date <= ? AND energy_type = ?", start, end, model.EnergyElectricity).
		Row().Scan(&electricity)
	if err != nil {
		return nil, err
	}

	pv := &PvSummary{
		Generation: roundN(agg.Generation, 2),
		SelfUse:    roundN(agg.SelfUse, 2),
		Export:     roundN(agg.Export, 2),
	}
	if electricity > 0 && agg.SelfUse > 0 {
		pv.GreenRatio = roundN(agg.SelfUse/electricity, 4)
	}
	return pv, nil
}

func alarmSummary() (*AlarmSummary, error) {
	pending, err := AlarmPendingCount()
	if err != nil {
		return nil, err
	}
	var records []model.AlarmRecord
	if err = global.GVA_DB.Order("triggered_at desc, id desc").Limit(6).Find(&records).Error; err != nil {
		return nil, err
	}

	s := &AlarmSummary{Pending: pending, Recent: make([]AlarmBrief, 0, len(records))}
	for _, r := range records {
		s.Recent = append(s.Recent, AlarmBrief{
			ID: r.ID, RuleName: r.RuleName, Level: r.Level, PeriodDesc: r.PeriodDesc,
			ActualValue: r.ActualValue, Threshold: r.ThresholdValue, Unit: r.Unit,
			Status: r.Status, TriggeredAt: r.TriggeredAt.Format("2006-01-02 15:04"),
		})
	}
	return s, nil
}
