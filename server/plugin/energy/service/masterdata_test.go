package service

import (
	"strings"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
)

// 配方可以投原料、辅料、半成品，不能投成品/副产品；这条规则同时影响
// 「选择物料」弹框的候选池和保存配方明细时的校验，单独验证。

func setupBomDB(t *testing.T) {
	t.Helper()
	db := setupImportDB(t)
	if err := db.AutoMigrate(&model.Material{}, &model.Bom{}, &model.BomLine{}); err != nil {
		t.Fatalf("建配方相关表失败: %v", err)
	}
}

func seedMaterial(t *testing.T, code, name, category, unit, status string) model.Material {
	t.Helper()
	m := model.Material{Code: code, Name: name, Category: category, Unit: unit, Status: status}
	if err := global.GVA_DB.Create(&m).Error; err != nil {
		t.Fatalf("造物料 %s 失败: %v", code, err)
	}
	return m
}

func TestMaterialOptionsByCategories(t *testing.T) {
	setupBomDB(t)
	seedMaterial(t, "R1", "原料1", model.MatCategoryRaw, "吨", "启用")
	seedMaterial(t, "A1", "辅料1", model.MatCategoryAuxiliary, "kg", "启用")
	seedMaterial(t, "S1", "半成品1", model.MatCategorySemi, "吨", "启用")
	seedMaterial(t, "F1", "成品1", model.MatCategoryFinished, "吨", "启用")
	seedMaterial(t, "R2", "停用原料", model.MatCategoryRaw, "吨", "停用")

	// 配方投料池：原料 + 辅料 + 半成品，停用的不要
	list, err := MaterialOptionsByCategories(model.BomInputCategories())
	if err != nil {
		t.Fatalf("取投料物料失败: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("投料物料应为 3 个，实际 %d: %+v", len(list), list)
	}
	got := []string{list[0].Code, list[1].Code, list[2].Code}
	if strings.Join(got, ",") != "A1,R1,S1" {
		t.Errorf("投料物料应按编码排序且只含原料/辅料/半成品，实际 %v", got)
	}

	// 空类别 = 全部启用物料，保持旧接口行为
	all, err := MaterialOptionsByCategories(nil)
	if err != nil {
		t.Fatalf("取全部物料失败: %v", err)
	}
	if len(all) != 4 {
		t.Errorf("全部启用物料应为 4 个（含成品、不含停用），实际 %d", len(all))
	}

	// 单类别仍按旧口径工作（来料检验等页面在用）
	raw, err := MaterialOptionsByCategories([]string{model.MatCategoryRaw})
	if err != nil {
		t.Fatalf("取原料失败: %v", err)
	}
	if len(raw) != 1 || raw[0].Code != "R1" {
		t.Errorf("原料应只有 R1，实际 %+v", raw)
	}
}

func TestSaveBomLinesAllowsRawAuxiliarySemi(t *testing.T) {
	setupBomDB(t)
	output := seedMaterial(t, "F1", "成品1", model.MatCategoryFinished, "吨", "启用")
	raw := seedMaterial(t, "R1", "原料1", model.MatCategoryRaw, "吨", "启用")
	aux := seedMaterial(t, "A1", "辅料1", model.MatCategoryAuxiliary, "kg", "启用")
	semi := seedMaterial(t, "S1", "半成品1", model.MatCategorySemi, "吨", "启用")

	bom := model.Bom{
		Code: "B1", Name: "测试配方", MaterialID: output.ID,
		OutputQty: 1, Unit: "吨", Status: "启用",
	}
	if err := global.GVA_DB.Create(&bom).Error; err != nil {
		t.Fatalf("造配方失败: %v", err)
	}

	// 单位留空，保存时应按物料基本单位兜底
	lines := []model.BomLine{
		{MaterialID: raw.ID, Qty: 1},
		{MaterialID: aux.ID, Qty: 0.02},
		{MaterialID: semi.ID, Qty: 0.5},
	}
	if err := SaveBomLines(bom.ID, lines); err != nil {
		t.Fatalf("保存原料/辅料/半成品配方应成功，实际失败: %v", err)
	}

	got, err := BomLines(bom.ID)
	if err != nil {
		t.Fatalf("读取配方明细失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("配方明细应为 3 行，实际 %d", len(got))
	}
	if got[1].Category != model.MatCategoryAuxiliary {
		t.Errorf("第 2 行类别应为辅料，实际 %q", got[1].Category)
	}
	if got[1].Unit != "kg" {
		t.Errorf("辅料单位应按物料兜底为 kg，实际 %q", got[1].Unit)
	}
}

func TestSaveBomLinesRejectsNonInputCategory(t *testing.T) {
	setupBomDB(t)
	output := seedMaterial(t, "F1", "成品1", model.MatCategoryFinished, "吨", "启用")
	finished := seedMaterial(t, "F2", "成品2", model.MatCategoryFinished, "吨", "启用")
	byproduct := seedMaterial(t, "B1", "副产品1", model.MatCategoryByproduct, "吨", "启用")
	raw := seedMaterial(t, "R1", "原料1", model.MatCategoryRaw, "吨", "启用")

	bom := model.Bom{Code: "BOM1", Name: "测试配方", MaterialID: output.ID, OutputQty: 1, Status: "启用"}
	if err := global.GVA_DB.Create(&bom).Error; err != nil {
		t.Fatalf("造配方失败: %v", err)
	}
	// 先存一行合法的，后面校验失败时不能被清掉
	if err := SaveBomLines(bom.ID, []model.BomLine{{MaterialID: raw.ID, Qty: 1}}); err != nil {
		t.Fatalf("保存合法配方失败: %v", err)
	}

	for _, tc := range []struct {
		name string
		id   uint
	}{
		{"成品", finished.ID},
		{"副产品", byproduct.ID},
	} {
		err := SaveBomLines(bom.ID, []model.BomLine{{MaterialID: tc.id, Qty: 1}})
		if err == nil {
			t.Errorf("%s不应能作为配方投料", tc.name)
		} else if !strings.Contains(err.Error(), "配方只能选原料/辅料/半成品") {
			t.Errorf("%s的报错应说明可选类别，实际: %v", tc.name, err)
		}
	}

	// 校验失败不能动原有明细
	got, err := BomLines(bom.ID)
	if err != nil {
		t.Fatalf("读取配方明细失败: %v", err)
	}
	if len(got) != 1 || got[0].MaterialID != raw.ID {
		t.Errorf("校验失败不应清掉原有配方明细，实际 %+v", got)
	}
}

func TestSaveBomLinesRejectsOutputAndDuplicate(t *testing.T) {
	setupBomDB(t)
	output := seedMaterial(t, "F1", "成品1", model.MatCategoryFinished, "吨", "启用")
	raw := seedMaterial(t, "R1", "原料1", model.MatCategoryRaw, "吨", "启用")

	bom := model.Bom{Code: "BOM1", Name: "测试配方", MaterialID: output.ID, OutputQty: 1, Status: "启用"}
	if err := global.GVA_DB.Create(&bom).Error; err != nil {
		t.Fatalf("造配方失败: %v", err)
	}

	// 产出物自己不能当投料
	if err := SaveBomLines(bom.ID, []model.BomLine{{MaterialID: output.ID, Qty: 1}}); err == nil {
		t.Error("产出物料不应能加入配方")
	}
	// 同一物料不能出现两行
	if err := SaveBomLines(bom.ID, []model.BomLine{
		{MaterialID: raw.ID, Qty: 1},
		{MaterialID: raw.ID, Qty: 2},
	}); err == nil {
		t.Error("重复物料不应能保存")
	}
}
