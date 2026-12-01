package service

import (
	"testing"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 演示数据是给客户演示用的，两个硬要求：
// 1) 必须能重跑出一样的结果（固定种子），否则每次演示数字都在变，讲不通
// 2) 必须真的造出超阈值的那几天，否则报警中心演示时是空的

func TestGenerateDemoData(t *testing.T) {
	db := setupImportDB(t)

	// 3 个月足够覆盖第 12/45/80 天三个峰值点
	res, err := GenerateDemoData(3)
	if err != nil {
		t.Fatalf("生成演示数据失败: %v", err)
	}
	// 天数跟当天日期有关：月初生成 3 个月只有 62 天左右，月末能到 92 天，
	// 所以只断言「至少 60 天」，不要再和具体月长绑死
	if res.Days < 60 {
		t.Fatalf("3 个月应至少 60 天，实际 %d", res.Days)
	}
	if len(res.PeakDays) != 3 {
		t.Errorf("应造出 3 个超阈值日，实际 %d: %v", len(res.PeakDays), res.PeakDays)
	}
	if res.PvCapacity <= 0 {
		t.Errorf("应自动创建演示光伏设备，实际容量 %v", res.PvCapacity)
	}

	// 峰值日必须显著高于相邻日（具体数值由物理模型 × 1.35 得出，不再写死）
	for _, day := range res.PeakDays {
		var e model.EnergyDaily
		if err = db.Where("stat_date = ? AND energy_type = ?", day, model.EnergyElectricity).First(&e).Error; err != nil {
			t.Fatalf("峰值日 %s 没有用电记录: %v", day, err)
		}
		if e.UsageAmount <= 0 {
			t.Errorf("峰值日 %s 用电量应大于 0，实际 %v", day, e.UsageAmount)
		}
		// 取全期均值，峰值应高出至少 20%
		var avg float64
		db.Model(&model.EnergyDaily{}).
			Where("energy_type = ?", model.EnergyElectricity).
			Select("COALESCE(AVG(usage_amount),0)").Row().Scan(&avg)
		if avg > 0 && e.UsageAmount < avg*1.2 {
			t.Errorf("峰值日 %s 用电 %v 应明显高于均值 %v", day, e.UsageAmount, avg)
		}
	}

	// 演示数据必须与设备功率模型自洽：总表与模型偏差应在 20% 以内，
	// 否则「计算口径」里会一直是红色「数据异常」。
	if err := ensureDeviceEnergy("2000-01-01", "2099-12-31"); err != nil {
		t.Fatalf("重算设备能耗失败: %v", err)
	}
	model2, e := areaModelEnergy("电", res.PeakDays[0], res.PeakDays[len(res.PeakDays)-1])
	if e != nil {
		t.Fatalf("模型核算失败: %v", e)
	}
	if model2.ModelTotal > 0 && model2.MeterTotal > 0 {
		if model2.Calibration < 0.8 || model2.Calibration > 1.25 {
			t.Errorf("演示数据的校准系数应在 0.8~1.25，实际 %.3f —— 总表与设备模型脱钩", model2.Calibration)
		}
	}

	// 四类能源每天都要有
	var perDay int64
	db.Model(&model.EnergyDaily{}).Where("stat_date = ?", res.PeakDays[0]).Count(&perDay)
	if perDay != 4 {
		t.Errorf("每天应有 4 类能源，实际 %d", perDay)
	}

	// 光伏：自用 + 上网 = 发电量，且自用不超过用电量 60%（+1 容差）
	var pv model.PvDaily
	if err = db.Order("stat_date asc").First(&pv).Error; err != nil {
		t.Fatalf("没有生成光伏数据: %v", err)
	}
	if !closeTo(pv.SelfUse+pv.ExportAmount, pv.Generation, 0.11) {
		t.Errorf("自用+上网应等于发电量：%v + %v != %v", pv.SelfUse, pv.ExportAmount, pv.Generation)
	}
	var usage model.EnergyDaily
	db.Where("stat_date = ? AND energy_type = ?", pv.StatDate, model.EnergyElectricity).First(&usage)
	if pv.SelfUse > usage.UsageAmount*0.6+0.11 {
		t.Errorf("自用 %v 不应超过用电量 %v 的 60%%", pv.SelfUse, usage.UsageAmount)
	}

	// 年度 KPI 目标必须补上，否则大屏进度条永远显示「未设置」
	var targets int64
	db.Model(&model.KpiTarget{}).Where("year = ?", time.Now().Year()).Count(&targets)
	if targets == 0 {
		t.Errorf("应自动补一套年度 KPI 目标")
	}
}

func TestGenerateDemoDataIsDeterministic(t *testing.T) {
	db := setupImportDB(t)

	first, err := GenerateDemoData(2)
	if err != nil {
		t.Fatalf("第一次生成失败: %v", err)
	}
	probe := first.PeakDays[0]
	var a, b model.EnergyDaily
	if err = db.Where("stat_date = ? AND energy_type = ?", probe, model.EnergyElectricity).First(&a).Error; err != nil {
		t.Fatalf("读取失败: %v", err)
	}

	// 重跑一次，同一天的数字必须完全一致
	if _, err = GenerateDemoData(2); err != nil {
		t.Fatalf("第二次生成失败: %v", err)
	}
	if err = db.Where("stat_date = ? AND energy_type = ?", probe, model.EnergyElectricity).First(&b).Error; err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if a.UsageAmount != b.UsageAmount {
		t.Errorf("固定种子下重跑结果应一致：%v vs %v", a.UsageAmount, b.UsageAmount)
	}

	// 也不能因为重跑而产生重复行
	var cnt int64
	db.Model(&model.EnergyDaily{}).Where("stat_date = ? AND energy_type = ?", probe, model.EnergyElectricity).Count(&cnt)
	if cnt != 1 {
		t.Errorf("重跑不应产生重复行，实际 %d 行", cnt)
	}
}

func TestGenerateDemoDataValidation(t *testing.T) {
	setupImportDB(t)

	for _, m := range []int{0, -1, 37} {
		if _, err := GenerateDemoData(m); err == nil {
			t.Errorf("months=%d 应被拒绝", m)
		}
	}
}
