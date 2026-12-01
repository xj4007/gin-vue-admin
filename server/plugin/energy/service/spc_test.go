package service

import (
	"math"
	"testing"
)

// SPC 是纯数学，公式错了客户一眼能看出来（控制限画歪、Cpk 算错）。
// 这里用人工可验算的数据固定住结果。

// 10 个子组，每个都是 [9, 9.5, 10, 10.5, 11]
// → 子组均值 10，极差 2，样本标准差 0.7905689
func uniformSubgroups(groups int) (values []float64, labels []string) {
	pattern := []float64{9, 9.5, 10, 10.5, 11}
	for g := 0; g < groups; g++ {
		for _, v := range pattern {
			values = append(values, v)
			labels = append(labels, "g") // 每个实测值一个标签，与生产代码一致
		}
	}
	return values, labels
}

func TestXbarR(t *testing.T) {
	values, labels := uniformSubgroups(10)
	res, err := buildXbarR(values, labels, 5)
	if err != nil {
		t.Fatalf("Xbar-R 失败: %v", err)
	}
	if res.ChartType != "xbar-r" || res.SubgroupSize != 5 || len(res.Points) != 10 {
		t.Fatalf("结构不对: %+v", res)
	}
	// x̄̄ = 10, R̄ = 2, A2(5) = 0.577 → UCL = 11.154 / LCL = 8.846
	if !closeTo(res.Cl, 10, 1e-4) {
		t.Errorf("CL 应为 10，实际 %v", res.Cl)
	}
	if !closeTo(res.Ucl, 11.154, 1e-3) {
		t.Errorf("UCL 应为 11.154，实际 %v", res.Ucl)
	}
	if !closeTo(res.Lcl, 8.846, 1e-3) {
		t.Errorf("LCL 应为 8.846，实际 %v", res.Lcl)
	}
	// 极差图：R̄=2, D4(5)=2.114 → 4.228；D3(5)=0
	if !closeTo(res.SecCl, 2, 1e-4) || !closeTo(res.SecUcl, 4.228, 1e-3) || res.SecLcl != 0 {
		t.Errorf("R 图控制限不对: cl=%v ucl=%v lcl=%v", res.SecCl, res.SecUcl, res.SecLcl)
	}
	// σ_within = R̄/d2(5) = 2/2.326 = 0.859845
	if !closeTo(res.SigmaWithin, 0.8598, 1e-3) {
		t.Errorf("σ_within 应为 0.8598，实际 %v", res.SigmaWithin)
	}
	// 全过程无超限点
	if res.OutOfControl != 0 {
		t.Errorf("不应有超控制限点，实际 %d", res.OutOfControl)
	}

	// 能力：USL=12 LSL=8 → Cp = 4/(6*0.859845) = 0.7753
	res.applyCapability(12, 8)
	if !closeTo(res.Cp, 0.7753, 1e-3) || !closeTo(res.Cpk, 0.7753, 1e-3) {
		t.Errorf("Cp/Cpk 应各为 0.7753，实际 Cp=%v Cpk=%v", res.Cp, res.Cpk)
	}
	// 整体标准差是 50 个值的样本标准差：√(25/49) = 0.71429
	// （0.7906 是单个子组内部的样本标准差，两者不同，别混）
	if !closeTo(res.SigmaOver, 0.7143, 1e-3) {
		t.Errorf("σ_overall 应为 0.7143，实际 %v", res.SigmaOver)
	}
	// Pp = 4/(6*0.71429) = 0.9333
	if !closeTo(res.Pp, 0.9333, 1e-3) {
		t.Errorf("Pp 应为 0.9333，实际 %v", res.Pp)
	}
}

func TestXbarS(t *testing.T) {
	values, labels := uniformSubgroups(10)
	res, err := buildXbarS(values, labels, 5)
	if err != nil {
		t.Fatalf("Xbar-S 失败: %v", err)
	}
	if res.ChartType != "xbar-s" {
		t.Fatalf("类型不对: %s", res.ChartType)
	}
	// S̄ = 0.7905689, A3(5)=1.427 → UCL = 10 + 1.12813 = 11.1281
	if !closeTo(res.SecCl, 0.7906, 1e-3) {
		t.Errorf("S̄ 应为 0.7906，实际 %v", res.SecCl)
	}
	if !closeTo(res.Ucl, 11.1281, 1e-3) {
		t.Errorf("UCL 应为 11.1281，实际 %v", res.Ucl)
	}
	// B4(5)=2.089 → SUCL = 1.6515
	if !closeTo(res.SecUcl, 1.6515, 1e-3) {
		t.Errorf("S 图 UCL 应为 1.6515，实际 %v", res.SecUcl)
	}
	// σ_within = S̄/c4(5) = 0.7905689/0.94 = 0.84103
	if !closeTo(res.SigmaWithin, 0.8410, 1e-3) {
		t.Errorf("σ_within 应为 0.8410，实际 %v", res.SigmaWithin)
	}
}

func TestIMR(t *testing.T) {
	values := []float64{10, 12, 11, 13, 12}
	labels := []string{"a", "b", "c", "d", "e"}
	res, err := buildIMR(values, labels)
	if err != nil {
		t.Fatalf("I-MR 失败: %v", err)
	}
	// x̄ = 11.6, MR̄ = 1.5 → UCL = 11.6 + 2.66*1.5 = 15.59，LCL = 7.61
	if !closeTo(res.Cl, 11.6, 1e-4) {
		t.Errorf("CL 应为 11.6，实际 %v", res.Cl)
	}
	if !closeTo(res.Ucl, 15.59, 1e-3) || !closeTo(res.Lcl, 7.61, 1e-3) {
		t.Errorf("单值图控制限不对: ucl=%v lcl=%v", res.Ucl, res.Lcl)
	}
	// MR̄ = 1.5, D4(2)=3.267 → 4.9005
	if !closeTo(res.SecCl, 1.5, 1e-4) || !closeTo(res.SecUcl, 4.9005, 1e-3) {
		t.Errorf("MR 图不对: cl=%v ucl=%v", res.SecCl, res.SecUcl)
	}
	// σ_within = 1.5/1.128 = 1.3298；σ_over = 1.1402
	if !closeTo(res.SigmaWithin, 1.3298, 1e-3) {
		t.Errorf("σ_within 应为 1.3298，实际 %v", res.SigmaWithin)
	}
	if !closeTo(res.SigmaOver, 1.1402, 1e-3) {
		t.Errorf("σ_overall 应为 1.1402，实际 %v", res.SigmaOver)
	}
	// 移动极差图第 0 点是占位，应共有 5 个点与主图对齐
	if len(res.Sec) != len(res.Points) {
		t.Errorf("副图点数应与主图对齐：%d vs %d", len(res.Sec), len(res.Points))
	}
}

func TestPChart(t *testing.T) {
	defects := []float64{1, 2, 1}
	totals := []float64{100, 100, 100}
	res, err := buildP(defects, totals, []string{"a", "b", "c"})
	if err != nil {
		t.Fatalf("P 图失败: %v", err)
	}
	// p̄ = 4/300 = 0.013333
	if !closeTo(res.Cl, 0.0133, 1e-3) {
		t.Errorf("p̄ 应为 0.0133，实际 %v", res.Cl)
	}
	// 3σ = 3*sqrt(0.013333*0.986667/100) = 0.034407 → UCL = 0.04774，LCL 截到 0
	if !closeTo(res.Points[0].Ucl, 0.0477, 1e-3) {
		t.Errorf("UCL 应为 0.0477，实际 %v", res.Points[0].Ucl)
	}
	if res.Points[0].Lcl != 0 {
		t.Errorf("LCL 应截到 0，实际 %v", res.Points[0].Lcl)
	}
	if res.OutOfControl != 0 {
		t.Errorf("不应有超限点，实际 %d", res.OutOfControl)
	}
}

func TestSpcDetectsOutOfControl(t *testing.T) {
	// 10 个正常子组 + 1 个异常子组（均值 20），异常点必须被识别
	values, labels := uniformSubgroups(10)
	for i := 0; i < 5; i++ {
		values = append(values, 20)
	}
	labels = append(labels, "bad")
	res, err := buildXbarR(values, labels, 5)
	if err != nil {
		t.Fatalf("Xbar-R 失败: %v", err)
	}
	if res.OutOfControl < 1 {
		t.Fatalf("应识别出超控制限点，实际 %d", res.OutOfControl)
	}
	last := res.Points[len(res.Points)-1]
	if !last.OOC || last.Value != 20 {
		t.Errorf("最后一个点应为超限点，实际 %+v", last)
	}
	if len(res.Violations) == 0 {
		t.Errorf("应至少给出一条判异说明")
	}
}

func TestSpcRunRule(t *testing.T) {
	// 连续 9 个点都在中心线上方（但都在控制限内）→ 应命中「同侧」判异
	var values []float64
	var labels []string
	// 9 组均值都是 10（极差 2），最后 1 组均值 14 → CL = 10.4，
	// 前 9 个点全部低于中心线，必然命中「连续 7 点同侧」
	for i := 0; i < 9; i++ {
		values = append(values, 9, 9.5, 10, 10.5, 11)
		labels = append(labels, make([]string, 5)...)
	}
	values = append(values, 13.5, 13.5, 14, 14.5, 14.5)
	labels = append(labels, make([]string, 5)...)
	res, err := buildXbarR(values, labels, 5)
	if err != nil {
		t.Fatalf("Xbar-R 失败: %v", err)
	}
	hit := false
	for _, v := range res.Violations {
		if v == "连续 7 点位于中心线同一侧" {
			hit = true
		}
	}
	if !hit {
		t.Errorf("应命中连续同侧判异，实际判异=%v", res.Violations)
	}
}

func TestSpcInsufficientSamples(t *testing.T) {
	if _, err := buildXbarR([]float64{1, 2, 3}, []string{"a"}, 5); err == nil {
		t.Errorf("子组不足应报错")
	}
	if _, err := buildIMR([]float64{1, 2}, []string{"a", "b"}); err == nil {
		t.Errorf("I-MR 样本不足应报错")
	}
	if _, err := buildP([]float64{1}, []float64{100}, []string{"a"}); err == nil {
		t.Errorf("P 图批次不足应报错")
	}
	if _, err := buildP([]float64{1, 1, 1}, []float64{0, 100, 100}, []string{"a", "b", "c"}); err == nil {
		t.Errorf("抽检数为 0 应报错")
	}
	if _, err := buildXbarR([]float64{1, 2, 3, 4}, []string{"a"}, 1); err == nil {
		t.Errorf("子组大小 1 应报错（应用于 I-MR）")
	}
}

func TestApplyCapabilityNoLimits(t *testing.T) {
	res := &SpcResult{Cl: 10, SigmaWithin: 1, SigmaOver: 1}
	res.applyCapability(0, 0) // 没配上下限
	if res.Cp != 0 || res.Cpk != 0 {
		t.Errorf("没有规格限时不应算能力，实际 Cp=%v Cpk=%v", res.Cp, res.Cpk)
	}
	if res.Note == "" {
		t.Errorf("应给出说明文案")
	}
	if math.Abs(res.Cp) > 1e-9 {
		t.Errorf("Cp 应为 0")
	}
}
