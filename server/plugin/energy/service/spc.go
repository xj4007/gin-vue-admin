package service

import (
	"fmt"
	"math"
	"time"
)

// SPC 统计引擎。
//
// 支持四种控制图，全部基于 qa_inspection_detail 的实测值：
//   xbar-r  子组均值 + 极差（子组 n=2..10，最常用）
//   xbar-s  子组均值 + 标准差（子组 n>10 更灵敏）
//   i-mr    单值 + 移动极差（每次只测一个值）
//   p       不良率（按检验批次，用 qa_inspection 的抽检数/合格数）
//
// 控制限系数取 GB/T 4091 / ASTM 手册的常用值，没有自由参数。

// 子组均值图系数 A2/A3、极差图 D3/D4、标准差图 B3/B4、d2/c4
var spcA2 = map[int]float64{2: 1.880, 3: 1.023, 4: 0.729, 5: 0.577, 6: 0.483, 7: 0.419, 8: 0.373, 9: 0.337, 10: 0.308}
var spcD3 = map[int]float64{2: 0, 3: 0, 4: 0, 5: 0, 6: 0, 7: 0.076, 8: 0.136, 9: 0.184, 10: 0.223}
var spcD4 = map[int]float64{2: 3.267, 3: 2.574, 4: 2.282, 5: 2.114, 6: 2.004, 7: 1.924, 8: 1.864, 9: 1.816, 10: 1.777}
var spcA3 = map[int]float64{2: 2.659, 3: 1.954, 4: 1.628, 5: 1.427, 6: 1.287, 7: 1.182, 8: 1.099, 9: 1.032, 10: 0.975}
var spcB3 = map[int]float64{2: 0, 3: 0, 4: 0, 5: 0, 6: 0.030, 7: 0.118, 8: 0.185, 9: 0.239, 10: 0.284}
var spcB4 = map[int]float64{2: 3.267, 3: 2.568, 4: 2.266, 5: 2.089, 6: 1.970, 7: 1.882, 8: 1.815, 9: 1.761, 10: 1.716}
var spcD2 = map[int]float64{2: 1.128, 3: 1.693, 4: 2.059, 5: 2.326, 6: 2.534, 7: 2.704, 8: 2.847, 9: 2.970, 10: 3.078}
var spcC4 = map[int]float64{2: 0.7979, 3: 0.8862, 4: 0.9213, 5: 0.9400, 6: 0.9515, 7: 0.9594, 8: 0.9650, 9: 0.9693, 10: 0.9727}

// SpcPoint 一个子组（或一个单值 / 一个检验批次）
type SpcPoint struct {
	Index int     `json:"index"`
	Label string  `json:"label"`
	Value float64 `json:"value"`
	Ucl   float64 `json:"ucl"`
	Lcl   float64 `json:"lcl"`
	OOC   bool    `json:"ooc"`
}

// SpcResult SPC 分析结果
type SpcResult struct {
	ChartType    string     `json:"chartType"`
	ChartName    string     `json:"chartName"`
	ItemID       uint       `json:"itemId"`
	ItemName     string     `json:"itemName"`
	Unit         string     `json:"unit"`
	SubgroupSize int        `json:"subgroupSize"`
	SampleCount  int        `json:"sampleCount"`
	Points       []SpcPoint `json:"points"`
	Cl           float64    `json:"cl"`
	Ucl          float64    `json:"ucl"`
	Lcl          float64    `json:"lcl"`

	// 副图：极差 / 标准差 / 移动极差（p 图没有副图）
	SecName string     `json:"secName"`
	Sec     []SpcPoint `json:"sec"`
	SecCl   float64    `json:"secCl"`
	SecUcl  float64    `json:"secUcl"`
	SecLcl  float64    `json:"secLcl"`

	USL    float64 `json:"usl"`
	LSL    float64 `json:"lsl"`
	Target float64 `json:"target"`

	Cp          float64 `json:"cp"`
	Cpk         float64 `json:"cpk"`
	Pp          float64 `json:"pp"`
	Ppk         float64 `json:"ppk"`
	SigmaWithin float64 `json:"sigmaWithin"`
	SigmaOver   float64 `json:"sigmaOver"`

	OutOfControl int      `json:"outOfControl"`
	Violations   []string `json:"violations"`
	Note         string   `json:"note"`
}

func r4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*10000) / 10000
}

// labelAt 安全取标签：标签数量与值数量不一致时退化为空串，避免 panic
func labelAt(labels []string, i int) string {
	if i >= 0 && i < len(labels) {
		return labels[i]
	}
	return ""
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

// sampleStd 样本标准差（n-1）
func sampleStd(xs []float64) float64 {
	n := len(xs)
	if n < 2 {
		return 0
	}
	m := mean(xs)
	var s float64
	for _, x := range xs {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(n-1))
}

// buildXbarR 子组均值 + 极差
func buildXbarR(values []float64, labels []string, n int) (*SpcResult, error) {
	if n < 2 || n > 10 {
		return nil, fmt.Errorf("子组大小需在 2-10 之间")
	}
	means, ranges := []float64{}, []float64{}
	mlabels := []string{}
	for i := 0; i+n <= len(values); i += n {
		grp := values[i : i+n]
		means = append(means, mean(grp))
		ranges = append(ranges, maxOf(grp)-minOf(grp))
		mlabels = append(mlabels, labelAt(labels, i))
	}
	if len(means) < 2 {
		return nil, fmt.Errorf("样本不足：至少需要 %d 个实测值（2 个子组）", n*2)
	}

	xx := mean(means)
	rbar := mean(ranges)
	res := &SpcResult{
		ChartType: "xbar-r", ChartName: "X̄-R 控制图", SubgroupSize: n,
		SampleCount: len(values), Cl: r4(xx),
		Ucl:     r4(xx + spcA2[n]*rbar),
		Lcl:     r4(xx - spcA2[n]*rbar),
		SecName: "极差 R", SecCl: r4(rbar),
		SecUcl: r4(spcD4[n] * rbar), SecLcl: r4(spcD3[n] * rbar),
		SigmaWithin: r4(rbar / spcD2[n]),
	}
	for i, v := range means {
		res.Points = append(res.Points, makePoint(i, mlabels[i], v, res.Ucl, res.Lcl))
	}
	for i, v := range ranges {
		res.Sec = append(res.Sec, makePoint(i, mlabels[i], v, res.SecUcl, res.SecLcl))
	}
	res.SigmaOver = r4(sampleStd(values))
	res.countOOC()
	return res, nil
}

// buildXbarS 子组均值 + 标准差
func buildXbarS(values []float64, labels []string, n int) (*SpcResult, error) {
	if n < 2 || n > 10 {
		return nil, fmt.Errorf("子组大小需在 2-10 之间")
	}
	means, stds := []float64{}, []float64{}
	mlabels := []string{}
	for i := 0; i+n <= len(values); i += n {
		grp := values[i : i+n]
		means = append(means, mean(grp))
		stds = append(stds, sampleStd(grp))
		mlabels = append(mlabels, labelAt(labels, i))
	}
	if len(means) < 2 {
		return nil, fmt.Errorf("样本不足：至少需要 %d 个实测值（2 个子组）", n*2)
	}

	xx := mean(means)
	sbar := mean(stds)
	res := &SpcResult{
		ChartType: "xbar-s", ChartName: "X̄-S 控制图", SubgroupSize: n,
		SampleCount: len(values), Cl: r4(xx),
		Ucl:     r4(xx + spcA3[n]*sbar),
		Lcl:     r4(xx - spcA3[n]*sbar),
		SecName: "标准差 S", SecCl: r4(sbar),
		SecUcl: r4(spcB4[n] * sbar), SecLcl: r4(spcB3[n] * sbar),
		SigmaWithin: r4(sbar / spcC4[n]),
	}
	for i, v := range means {
		res.Points = append(res.Points, makePoint(i, mlabels[i], v, res.Ucl, res.Lcl))
	}
	for i, v := range stds {
		res.Sec = append(res.Sec, makePoint(i, mlabels[i], v, res.SecUcl, res.SecLcl))
	}
	res.SigmaOver = r4(sampleStd(values))
	res.countOOC()
	return res, nil
}

// buildIMR 单值 + 移动极差
func buildIMR(values []float64, labels []string) (*SpcResult, error) {
	if len(values) < 3 {
		return nil, fmt.Errorf("样本不足：I-MR 至少需要 3 个实测值")
	}
	mrs := []float64{}
	for i := 1; i < len(values); i++ {
		mrs = append(mrs, math.Abs(values[i]-values[i-1]))
	}
	xx := mean(values)
	mrbar := mean(mrs)
	const e2 = 2.66 // n=2 时的 E2
	res := &SpcResult{
		ChartType: "i-mr", ChartName: "I-MR 单值移动极差图", SubgroupSize: 1,
		SampleCount: len(values), Cl: r4(xx),
		Ucl:     r4(xx + e2*mrbar),
		Lcl:     r4(xx - e2*mrbar),
		SecName: "移动极差 MR", SecCl: r4(mrbar),
		SecUcl: r4(spcD4[2] * mrbar), SecLcl: 0,
		SigmaWithin: r4(mrbar / spcD2[2]),
	}
	for i, v := range values {
		res.Points = append(res.Points, makePoint(i, labelAt(labels, i), v, res.Ucl, res.Lcl))
	}
	// 移动极差图从第 2 个点才有值，用 0 占位保持索引对齐
	res.Sec = append(res.Sec, makePoint(0, labelAt(labels, 0), 0, res.SecUcl, res.SecLcl))
	for i, v := range mrs {
		res.Sec = append(res.Sec, makePoint(i+1, labelAt(labels, i+1), v, res.SecUcl, res.SecLcl))
	}
	res.SigmaOver = r4(sampleStd(values))
	res.countOOC()
	return res, nil
}

// buildP 不良率控制图。批次样本量不同，所以每个点有自己的控制限。
func buildP(defects, totals []float64, labels []string) (*SpcResult, error) {
	if len(totals) < 3 {
		return nil, fmt.Errorf("样本不足：P 图至少需要 3 个检验批次")
	}
	var totalDefect, totalSample float64
	for i := range totals {
		if totals[i] <= 0 {
			return nil, fmt.Errorf("第 %d 个批次的抽检数为 0，无法计算不良率", i+1)
		}
		totalDefect += defects[i]
		totalSample += totals[i]
	}
	pbar := totalDefect / totalSample
	res := &SpcResult{
		ChartType: "p", ChartName: "P 不良率控制图", SubgroupSize: 0,
		SampleCount: int(totalSample), Cl: r4(pbar),
		SecName: "", SigmaWithin: r4(math.Sqrt(pbar * (1 - pbar))),
	}
	for i := range totals {
		n := totals[i]
		p := defects[i] / n
		sigma := math.Sqrt(pbar * (1 - pbar) / n)
		ucl := pbar + 3*sigma
		lcl := pbar - 3*sigma
		if lcl < 0 {
			lcl = 0
		}
		if ucl > 1 {
			ucl = 1
		}
		pt := makePoint(i, labels[i], p, r4(ucl), r4(lcl))
		res.Points = append(res.Points, pt)
	}
	res.countOOC()
	return res, nil
}

func makePoint(idx int, label string, v, ucl, lcl float64) SpcPoint {
	p := SpcPoint{Index: idx, Label: label, Value: r4(v), Ucl: ucl, Lcl: lcl}
	if ucl != 0 || lcl != 0 {
		p.OOC = v > ucl || v < lcl
	}
	return p
}

// countOOC 统计超控制限点数 + 两条常用判异规则
func (r *SpcResult) countOOC() {
	for _, p := range r.Points {
		if p.OOC {
			r.OutOfControl++
		}
	}
	if r.OutOfControl > 0 {
		r.Violations = append(r.Violations, fmt.Sprintf("%d 个点超出控制限", r.OutOfControl))
	}
	// 连续 7 点在中心线上方或下方
	above, below := 0, 0
	for _, p := range r.Points {
		if p.Value > r.Cl {
			above++
			below = 0
		} else if p.Value < r.Cl {
			below++
			above = 0
		} else {
			above, below = 0, 0
		}
		if above >= 7 || below >= 7 {
			r.Violations = append(r.Violations, "连续 7 点位于中心线同一侧")
			break
		}
	}
	// 连续 7 点单调递增/递减
	up, down := 0, 0
	for i := 1; i < len(r.Points); i++ {
		switch {
		case r.Points[i].Value > r.Points[i-1].Value:
			up++
			down = 0
		case r.Points[i].Value < r.Points[i-1].Value:
			down++
			up = 0
		default:
			up, down = 0, 0
		}
		if up >= 6 || down >= 6 { // 6 次比较 = 7 个连续点
			r.Violations = append(r.Violations, "连续 7 点单调上升或下降")
			break
		}
	}
}

// applyCapability 计算 Cp/Cpk/Pp/Ppk。只有配了规格上下限才算。
func (r *SpcResult) applyCapability(usl, lsl float64) {
	r.USL, r.LSL = r4(usl), r4(lsl)
	if usl <= lsl || r.SigmaWithin <= 0 || r.SigmaOver <= 0 {
		r.Note = "该检验项未配置规格上下限，或样本不足，无法计算过程能力"
		return
	}
	cp := (usl - lsl) / (6 * r.SigmaWithin)
	cpk := math.Min(usl-r.Cl, r.Cl-lsl) / (3 * r.SigmaWithin)
	pp := (usl - lsl) / (6 * r.SigmaOver)
	ppk := math.Min(usl-r.Cl, r.Cl-lsl) / (3 * r.SigmaOver)
	r.Cp, r.Cpk, r.Pp, r.Ppk = r4(cp), r4(cpk), r4(pp), r4(ppk)

	switch {
	case r.Cpk >= 1.33:
		r.Note = "过程能力充足（Cpk ≥ 1.33）"
	case r.Cpk >= 1.0:
		r.Note = "过程能力尚可（1.0 ≤ Cpk < 1.33），建议关注波动"
	default:
		r.Note = "过程能力不足（Cpk < 1.0），需要改善"
	}
}

func maxOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func minOf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs[1:] {
		if x < m {
			m = x
		}
	}
	return m
}

// 供上层拼标签用
func spcLabel(date, code string) string {
	if len(date) >= 10 {
		date = date[:10]
	}
	if t, err := time.Parse("2006-01-02", date); err == nil {
		return t.Format("01-02")
	}
	return code
}
