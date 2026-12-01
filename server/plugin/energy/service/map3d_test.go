package service

import (
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 3D 厂区的数据有两个容易出错的点：
// 1) 一条布局都没配时，必须给一版自动布局，否则前端是一片空白
// 2) 楼块大小和颜色都依赖分摊后的能耗强度，算错了整个场景会失真

func seedPlant(t *testing.T) {
	t.Helper()
	db := setupImportDB(t)
	seedBase(t, db) // 电 factor 0.1229 kgce/kWh，单一费率 0.6，企业档案 25000m²

	prod := model.Department{Code: "D1", Name: "生产部"}
	db.Create(&prod)

	db.Create(&model.Area{Code: "A1", Name: "A号厂房", DeptID: prod.ID, AreaM2: 15000, AreaType: "生产车间", Floors: 1})
	db.Create(&model.Area{Code: "A2", Name: "B号厂房", DeptID: prod.ID, AreaM2: 12000, AreaType: "生产车间", Floors: 2})
	db.Create(&model.Area{Code: "A3", Name: "办公楼", DeptID: prod.ID, AreaM2: 5000, AreaType: "办公", Floors: 5})
	db.Create(&model.Area{Code: "A4", Name: "动力站", DeptID: prod.ID, AreaM2: 3000, AreaType: "动力", Floors: 1})

	// 总 35000 m²，当月用电 70000 kWh → 8.603 tce
	db.Create(&model.EnergyDaily{StatDate: "2025-04-01", EnergyType: model.EnergyElectricity, UsageAmount: 70000})
}

func areaByName(t *testing.T, m *PlantMap, name string) PlantArea {
	t.Helper()
	for _, a := range m.Areas {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("结果里没有区域 %s", name)
	return PlantArea{}
}

func TestGetPlantMapAutoLayout(t *testing.T) {
	seedPlant(t)

	m, err := GetPlantMap("2025-04")
	if err != nil {
		t.Fatalf("取厂区数据失败: %v", err)
	}
	if !m.AutoLayout {
		t.Errorf("一条布局都没配时应标记为自动布局")
	}
	if m.GridSize < 2 {
		t.Errorf("4 个区域至少需要 2×2 网格，实际 %d", m.GridSize)
	}
	// 每个区域都要有合法坐标，否则前端摆不出来
	seen := map[string]bool{}
	for _, a := range m.Areas {
		if a.PosX < 1 || a.PosY < 1 {
			t.Errorf("%s 自动布局坐标非法: (%d,%d)", a.Name, a.PosX, a.PosY)
		}
		key := string(rune('A'+a.PosX)) + string(rune('0'+a.PosY))
		if seen[key] {
			t.Errorf("自动布局出现重叠坐标 %s", key)
		}
		seen[key] = true
	}
	if m.PowerStation == nil || m.PowerStation.Name != "动力站" {
		t.Errorf("动力站应被识别为能源流向的起点，实际 %+v", m.PowerStation)
	}
}

func TestGetPlantMapIntensityAndPv(t *testing.T) {
	seedPlant(t)
	db := global.GVA_DB

	// 在 A 号厂房屋顶放光伏
	var a model.Area
	db.Where("name = ?", "A号厂房").First(&a)
	db.Create(&model.PvDevice{Code: "PV1", Name: "逆变器#1", Capacity: 500, AreaID: a.ID})

	m, err := GetPlantMap("2025-04")
	if err != nil {
		t.Fatalf("取厂区数据失败: %v", err)
	}

	// 新模型：权重 = 面积 × 区域类型功率密度（无设备时基础负荷主导）
	//   A 号厂房 15000×6=90000W   B 号厂房 12000×6=72000W
	//   办公楼    5000×10=50000W  动力站     3000×3=9000W   合计 221000W
	// 总 8.603 tce：A 号厂房 90000/221000 = 40.72% → 3.5035 tce，强度 0.2336 kgce/m²
	pa := areaByName(t, m, "A号厂房")
	if !closeTo(pa.Tce, 3.5035, 0.01) {
		t.Errorf("A 号厂房折标煤应约 3.5035，实际 %v", pa.Tce)
	}
	if !closeTo(pa.Intensity, 0.2336, 0.002) {
		t.Errorf("A 号厂房强度应约 0.2336 kgce/m²，实际 %v", pa.Intensity)
	}
	if !pa.HasPv || pa.PvCapacity != 500 {
		t.Errorf("A 号厂房应识别到 500kW 光伏，实际 hasPv=%v cap=%v", pa.HasPv, pa.PvCapacity)
	}

	// 关键改进：按功率模型分摊后，各区域强度【不再】相同——这正是旧面积占比模型的毛病。
	// 办公楼（照明/空调主导 10W/m²）应明显高于生产车间（5→6W/m²）与动力站（3W/m²）。
	office := areaByName(t, m, "办公楼")
	workshop := areaByName(t, m, "A号厂房")
	power := areaByName(t, m, "动力站")
	if office.Intensity <= workshop.Intensity {
		t.Errorf("办公区强度应高于生产车间（密度 10 vs 6），实际 办公=%v 车间=%v",
			office.Intensity, workshop.Intensity)
	}
	if power.Intensity >= workshop.Intensity {
		t.Errorf("动力站强度应低于生产车间（密度 3 vs 6），实际 动力=%v 车间=%v",
			power.Intensity, workshop.Intensity)
	}
	// 同类型区域密度相同，强度应当一致
	b := areaByName(t, m, "B号厂房")
	if !closeTo(workshop.Intensity, b.Intensity, 1e-6) {
		t.Errorf("同为生产车间的 A/B 厂房强度应一致：%v vs %v", workshop.Intensity, b.Intensity)
	}

	var maxI float64
	for _, x := range m.Areas {
		if x.Intensity > maxI {
			maxI = x.Intensity
		}
	}
	if !closeTo(m.MaxIntensity, maxI, 1e-9) {
		t.Errorf("MaxIntensity 应等于各区域最大值：%v vs %v", m.MaxIntensity, maxI)
	}
	// 分摊总和应等于全厂
	var sum float64
	for _, x := range m.Areas {
		sum += x.Tce
	}
	if !closeTo(sum, m.TotalTce, 0.01) {
		t.Errorf("各区域折标煤合计应等于全厂：%v vs %v", sum, m.TotalTce)
	}
}

func TestGetPlantMapWithManualLayout(t *testing.T) {
	seedPlant(t)
	db := global.GVA_DB

	var a model.Area
	db.Where("name = ?", "A号厂房").First(&a)

	err := SaveAreaLayout([]AreaPos{
		{ID: a.ID, PosX: 3, PosY: 2},
	})
	if err != nil {
		t.Fatalf("保存布局失败: %v", err)
	}

	m, err := GetPlantMap("2025-04")
	if err != nil {
		t.Fatalf("取厂区数据失败: %v", err)
	}
	if m.AutoLayout {
		t.Errorf("已手工摆放后不应再标记为自动布局")
	}
	pa := areaByName(t, m, "A号厂房")
	if pa.PosX != 3 || pa.PosY != 2 {
		t.Errorf("坐标未持久化: (%d,%d)", pa.PosX, pa.PosY)
	}
	if m.GridSize < 3 {
		t.Errorf("网格应至少容纳到 x=3，实际 %d", m.GridSize)
	}

	// 负坐标要拒绝，否则前端会算出奇怪的位置
	if err = SaveAreaLayout([]AreaPos{{ID: a.ID, PosX: -1}}); err == nil {
		t.Errorf("负坐标应被拒绝")
	}
}

func TestGetPlantMapEmpty(t *testing.T) {
	setupImportDB(t)

	m, err := GetPlantMap("")
	if err != nil {
		t.Fatalf("空库时应能返回，不能报错: %v", err)
	}
	if m.Areas == nil {
		t.Errorf("areas 必须是空数组而不是 null，前端会崩")
	}
	if len(m.Areas) != 0 || m.TotalTce != 0 {
		t.Errorf("空库应为空场景，实际 areas=%d tce=%v", len(m.Areas), m.TotalTce)
	}
	if _, err = GetPlantMap("2025-13"); err == nil {
		t.Errorf("非法月份应报错")
	}
}
