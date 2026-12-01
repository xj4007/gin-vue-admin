package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/xuri/excelize/v2"
)

// 报表中心。
//
// 页面与 Excel 导出共用同一个 ReportTable 结构，口径只实现一次，
// 避免「页面上的数字和导出的文件对不上」这种最容易挨骂的问题。

// ReportTable 报表通用结构
type ReportTable struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Columns  []string `json:"columns"`
	Rows     [][]any  `json:"rows"`
	Footer   []any    `json:"footer"`
	Filename string   `json:"-"`
}

func roundN(v float64, d int) float64 {
	p := 1.0
	for i := 0; i < d; i++ {
		p *= 10
	}
	return float64(int64(v*p+signOf(v)*0.5)) / p
}

func signOf(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

// monthRange "2025-04" → 2025-04-01 ~ 2025-04-30
func monthRange(month string) (string, string, error) {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return "", "", fmt.Errorf("月份格式应为 YYYY-MM：%s", month)
	}
	start := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return start.Format("2006-01-02"), end.Format("2006-01-02"), nil
}

// yearRange "2025" → 2025-01-01 ~ 2025-12-31
func yearRange(year int) (string, string, error) {
	if year < 2000 || year > 2100 {
		return "", "", fmt.Errorf("年份不合法：%d", year)
	}
	return fmt.Sprintf("%04d-01-01", year), fmt.Sprintf("%04d-12-31", year), nil
}

// energyColumns 数据里实际出现过的能源类型，顺序与系统定义一致，避免列忽有忽无
func energyColumns(energies []EnergyAmount) []EnergyAmount {
	order := map[string]int{}
	for i, t := range energyTypeValues() {
		order[t] = i
	}
	out := append([]EnergyAmount{}, energies...)
	sort.Slice(out, func(i, j int) bool {
		oi, oki := order[out[i].EnergyType]
		oj, okj := order[out[j].EnergyType]
		if !oki {
			oi = 99
		}
		if !okj {
			oj = 99
		}
		return oi < oj
	})
	return out
}

// BuildMonthReport 月度能耗报表：行 = 部门（或区域），列 = 各能源用量 + 折标煤 + 费用。
// 部门/区域数字按面积占比分摊，属于估算值。
func BuildMonthReport(month, dim string, scope []uint) (*ReportTable, error) {
	start, end, err := monthRange(month)
	if err != nil {
		return nil, err
	}
	energies, err := energyColumns2(aggEnergies(start, end))
	if err != nil {
		return nil, err
	}
	if len(energies) == 0 {
		return &ReportTable{
			Title:    fmt.Sprintf("%s 能耗报表", month),
			Subtitle: fmt.Sprintf("统计区间 %s ~ %s（无数据）", start, end),
			Columns:  []string{"提示"},
			Rows:     [][]any{{"该月没有录入任何用量数据"}},
			Footer:   []any{},
		}, nil
	}

	var totalTce, totalCost float64
	for _, e := range energies {
		totalTce += e.Tce
		totalCost += e.Cost
	}

	dimLabel, dimExtraLabel := "部门", "能耗占比"
	type rowUnit struct {
		name  string
		share float64
		extra any
	}
	units := []rowUnit{}

	switch dim {
	case "area":
		dimLabel = "区域"
		aShares, aNames, e := areaShares(start, end)
		if e != nil {
			return nil, e
		}
		var areas []model.Area
		if err = global.GVA_DB.Find(&areas).Error; err != nil {
			return nil, err
		}
		for _, a := range areas {
			if scope != nil && !containsUint(scope, a.DeptID) {
				continue
			}
			sh := aShares[a.ID]
			units = append(units, rowUnit{name: aNames[a.ID], share: sh, extra: pctText(sh)})
		}
		sort.Slice(units, func(i, j int) bool { return units[i].share > units[j].share })
	default:
		shares, names, e := deptShares(start, end)
		if e != nil {
			return nil, e
		}
		for id, share := range shares {
			if scope != nil && !containsUint(scope, id) {
				continue
			}
			units = append(units, rowUnit{name: names[id], share: share, extra: pctText(share)})
		}
		sort.Slice(units, func(i, j int) bool { return units[i].share > units[j].share })
	}

	cols := []string{dimLabel, dimExtraLabel}
	for _, e := range energies {
		cols = append(cols, fmt.Sprintf("%s(%s)", e.EnergyType, e.Unit))
	}
	cols = append(cols, "折标煤(tce)", "费用(元)")

	rows := make([][]any, 0, len(units))
	var sumShare float64
	for _, u := range units {
		row := []any{u.name, u.extra}
		for _, e := range energies {
			row = append(row, roundN(e.Amount*u.share, 2))
		}
		row = append(row, roundN(totalTce*u.share, 3), roundN(totalCost*u.share, 2))
		rows = append(rows, row)
		sumShare += u.share
	}

	// 合计按「可见范围」算：全额部门用户是 100%，部门负责人是自己那份
	footer := []any{"合计", "—"}
	for _, e := range energies {
		footer = append(footer, roundN(e.Amount*sumShare, 2))
	}
	footer = append(footer, roundN(totalTce*sumShare, 3), roundN(totalCost*sumShare, 2))

	subtitle := fmt.Sprintf("统计区间 %s ~ %s", start, end)
	if dim != "area" {
		subtitle += "　｜　按设备功率模型（功率×运行时长）分摊，已用总表校准"
	} else {
		subtitle += "　｜　按区域设备功率模型分摊，已用总表校准"
	}

	return &ReportTable{
		Title:    fmt.Sprintf("%s 能耗报表", month),
		Subtitle: subtitle,
		Columns:  cols,
		Rows:     rows,
		Footer:   footer,
		Filename: fmt.Sprintf("月度能耗报表_%s.xlsx", month),
	}, nil
}

// energyColumns2 aggEnergies 的薄包装，保持调用处可读
func energyColumns2(list []EnergyAmount, err error) ([]EnergyAmount, error) {
	if err != nil {
		return nil, err
	}
	return energyColumns(list), nil
}

func pctText(v float64) string {
	return fmt.Sprintf("%.1f%%", v*100)
}

// BuildYearReport 年度能耗报表：行 = 12 个月，列 = 各能源用量 + 折标煤 + 费用。
func BuildYearReport(year int, scope []uint) (*ReportTable, error) {
	start, end, err := yearRange(year)
	if err != nil {
		return nil, err
	}
	points, err := GetTrend(start, end, "month")
	if err != nil {
		return nil, err
	}

	// 汇总全年出现过的能源类型
	seen := map[string]bool{}
	for _, p := range points {
		for t := range p.Energies {
			seen[t] = true
		}
	}
	energyTypes := []string{}
	for _, t := range energyTypeValues() {
		if seen[t] {
			energyTypes = append(energyTypes, t)
		}
	}

	shares, _, err := deptShares(start, end)
	if err != nil {
		return nil, err
	}
	share := scopeShareSum(scope, shares)

	byMonth := map[string]TrendPoint{}
	for _, p := range points {
		byMonth[p.Period] = p
	}

	cols := []string{"月份"}
	for _, t := range energyTypes {
		cols = append(cols, fmt.Sprintf("%s(%s)", t, model.DefaultUnit(t)))
	}
	cols = append(cols, "折标煤(tce)", "费用(元)")

	rows := make([][]any, 0, 12)
	var sumTce, sumCost float64
	sums := map[string]float64{}
	for m := 1; m <= 12; m++ {
		key := fmt.Sprintf("%04d-%02d", year, m)
		p := byMonth[key]
		row := []any{fmt.Sprintf("%d 月", m)}
		for _, t := range energyTypes {
			v := p.Energies[t] * share
			row = append(row, roundN(v, 2))
			sums[t] += v
		}
		row = append(row, roundN(p.Tce*share, 3), roundN(p.Cost*share, 2))
		sumTce += p.Tce * share
		sumCost += p.Cost * share
		rows = append(rows, row)
	}

	footer := []any{"全年合计"}
	for _, t := range energyTypes {
		footer = append(footer, roundN(sums[t], 2))
	}
	footer = append(footer, roundN(sumTce, 3), roundN(sumCost, 2))

	return &ReportTable{
		Title:    fmt.Sprintf("%d 年度能耗报表", year),
		Subtitle: fmt.Sprintf("统计区间 %s ~ %s", start, end),
		Columns:  cols,
		Rows:     rows,
		Footer:   footer,
		Filename: fmt.Sprintf("年度能耗报表_%d.xlsx", year),
	}, nil
}

// BuildAuditReport 能源审计表：行 = 能源类型，列 = 用量/系数/折标煤/单价/费用/占比。
func BuildAuditReport(start, end string, scope []uint) (*ReportTable, error) {
	if _, err := parseDate(start); err != nil {
		return nil, fmt.Errorf("startDate 格式应为 YYYY-MM-DD")
	}
	if _, err := parseDate(end); err != nil {
		return nil, fmt.Errorf("endDate 格式应为 YYYY-MM-DD")
	}
	list, err := energyColumns2(aggEnergies(start, end))
	if err != nil {
		return nil, err
	}

	shares, _, err := deptShares(start, end)
	if err != nil {
		return nil, err
	}
	share := scopeShareSum(scope, shares)

	cols := []string{"能源类型", "用量", "单位", "折标煤系数", "系数单位", "折标煤(tce)", "单价(元)", "费用(元)", "折标煤占比"}
	rows := make([][]any, 0, len(list))
	var sumTce, sumCost float64
	for _, e := range list {
		rows = append(rows, []any{
			e.EnergyType, roundN(e.Amount*share, 2), e.Unit,
			e.CoalFactor, coalUnitText(e), roundN(e.Tce*share, 3),
			roundN(e.Price, 4), roundN(e.Cost*share, 2), pctText(e.Share),
		})
		sumTce += e.Tce * share
		sumCost += e.Cost * share
	}
	footer := []any{"合计", "—", "—", "—", "—", roundN(sumTce, 3), "—", roundN(sumCost, 2), "100.0%"}

	return &ReportTable{
		Title:    "能源审计表",
		Subtitle: fmt.Sprintf("统计区间 %s ~ %s", start, end),
		Columns:  cols,
		Rows:     rows,
		Footer:   footer,
		Filename: fmt.Sprintf("能源审计表_%s_%s.xlsx", start, end),
	}, nil
}

// coalUnitText 折标煤系数的单位。表里存了 coal_unit，没有就按用量单位推一个。
func coalUnitText(e EnergyAmount) string {
	if e.CoalFactor == 0 {
		return "未配置"
	}
	// EnergyAmount 不带 coal_unit，这里按用量单位反推常用写法
	switch e.Unit {
	case "kWh":
		return "kgce/kWh"
	case "m³":
		return "kgce/m³"
	case "吨":
		return "kgce/吨"
	}
	return "kgce/kg"
}

// ---- Excel 导出 ----

// ExportReport 把 ReportTable 渲染成 xlsx。页面与导出共用数据，只有呈现方式是两套。
func ExportReport(t *ReportTable) (*excelize.File, error) {
	f := excelize.NewFile()
	const sheet = "报表"
	// 直接把默认的 Sheet1 改名，比「新建一个再删 Sheet1」干净：
	// 后者会在文件里留下 sheet2.xml 这种痕迹。
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}

	lastCol, err := excelize.ColumnNumberToName(len(t.Columns))
	if err != nil {
		return nil, err
	}

	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 16},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "595959"},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8EEF7"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
		Border:    thinBorder(),
	})
	bodyStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    thinBorder(),
	})
	numStyle, _ := f.NewStyle(&excelize.Style{
		CustomNumFmt: strPtr("#,##0.00###"),
		Alignment:    &excelize.Alignment{Horizontal: "right", Vertical: "center"},
		Border:       thinBorder(),
	})
	footerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F5F7FA"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
		Border:    thinBorder(),
	})

	// 标题 + 副标题
	f.MergeCell(sheet, "A1", lastCol+"1")
	f.SetCellValue(sheet, "A1", t.Title)
	f.SetCellStyle(sheet, "A1", lastCol+"1", titleStyle)
	f.SetRowHeight(sheet, 1, 28)

	f.MergeCell(sheet, "A2", lastCol+"2")
	f.SetCellValue(sheet, "A2", t.Subtitle)
	f.SetCellStyle(sheet, "A2", lastCol+"2", subStyle)
	f.SetRowHeight(sheet, 2, 20)

	// 表头
	const headerRow = 3
	for i, c := range t.Columns {
		cell, _ := excelize.CoordinatesToCellName(i+1, headerRow)
		f.SetCellValue(sheet, cell, c)
	}
	f.SetCellStyle(sheet, "A3", lastCol+"3", headerStyle)
	f.SetRowHeight(sheet, headerRow, 22)

	// 数据
	numFrom := numericColumnStart(t.Columns)
	for r, row := range t.Rows {
		excelRow := headerRow + 1 + r
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, excelRow)
			f.SetCellValue(sheet, cell, v)
			if c+1 >= numFrom && isNumber(v) {
				f.SetCellStyle(sheet, cell, cell, numStyle)
			} else {
				f.SetCellStyle(sheet, cell, cell, bodyStyle)
			}
		}
	}

	// 合计行
	if len(t.Footer) > 0 {
		excelRow := headerRow + 1 + len(t.Rows)
		for c, v := range t.Footer {
			cell, _ := excelize.CoordinatesToCellName(c+1, excelRow)
			f.SetCellValue(sheet, cell, v)
			f.SetCellStyle(sheet, cell, cell, footerStyle)
		}
	}

	// 列宽：首列宽一点，其余按表头长度估
	for i, c := range t.Columns {
		letter, _ := excelize.ColumnNumberToName(i + 1)
		width := float64(len([]rune(c))) * 2.2
		if width < 12 {
			width = 12
		}
		if i == 0 && width < 18 {
			width = 18
		}
		f.SetColWidth(sheet, letter, letter, width)
	}

	// 冻结表头
	f.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		YSplit:      headerRow,
		TopLeftCell: fmt.Sprintf("A%d", headerRow+1),
		ActivePane:  "bottomLeft",
	})
	return f, nil
}

// numericColumnStart 从这个列号开始用数字格式（前几列是名称/单位等文本）
func numericColumnStart(columns []string) int {
	for i, c := range columns {
		lc := strings.ToLower(c)
		if strings.Contains(c, "(") && !strings.Contains(c, "面积(m²)") || strings.Contains(lc, "tce") || strings.Contains(c, "费用") {
			return i + 1
		}
	}
	return len(columns) + 1
}

func isNumber(v any) bool {
	switch v.(type) {
	case float64, int, int64, float32:
		return true
	}
	return false
}

func thinBorder() []excelize.Border {
	c := "D0D7DE"
	return []excelize.Border{
		{Type: "left", Color: c, Style: 1},
		{Type: "right", Color: c, Style: 1},
		{Type: "top", Color: c, Style: 1},
		{Type: "bottom", Color: c, Style: 1},
	}
}

func strPtr(s string) *string { return &s }
