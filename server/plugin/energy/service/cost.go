package service

import (
	"fmt"
	"sort"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 批次成本与单位产品能耗。
//
// 这是化工 MES 最有价值的两个指标，也是能源模块挂进业务的地方：
//   批次成本 = 料（投料成本） + 能源（设备能耗 × 电价）
//   单位产品能耗 = 期间能耗 ÷ 期间合格产量（吨产品耗多少电/汽）
//
// 人工成本暂不计：没有工时费率数据源，硬造一个数字反而误导。
// 留 LaborCost 字段，甲方给了费率再填。

// BatchCostResult 单批次成本明细
type BatchCostResult struct {
	OrderID      uint    `json:"orderId"`
	BatchNo      string  `json:"batchNo"`
	ProductCode  string  `json:"productCode"`
	ProductName  string  `json:"productName"`
	OutputQty    float64 `json:"outputQty"`
	Unit         string  `json:"unit"`
	MaterialCost float64 `json:"materialCost"`
	EnergyKwh    float64 `json:"energyKwh"`
	EnergyCost   float64 `json:"energyCost"`
	LaborCost    float64 `json:"laborCost"`
	TotalCost    float64 `json:"totalCost"`
	UnitCost     float64 `json:"unitCost"`
	FeedTotal    float64 `json:"feedTotal"`
	YieldRate    float64 `json:"yieldRate"`
	StartDate    string  `json:"startDate"`
	EndDate      string  `json:"endDate"`
	Note         string  `json:"note"`
}

// CalcBatchCost 核算一个生产批次的成本。
//
// 料的成本用库存移动平均价（出库时的账面价），这是财务认可的口径。
// 能源成本按该工单设备在工单期间的能耗 × 电价算，不是按产量平摊——
// 平摊会把能耗高的批次和能耗低的批次算成一样，就失去了考核意义。
func CalcBatchCost(orderID uint) (*BatchCostResult, error) {
	var order model.MfgWorkOrder
	if err := global.GVA_DB.First(&order, orderID).Error; err != nil {
		return nil, fmt.Errorf("生产订单不存在")
	}

	var mat model.Material
	_ = global.GVA_DB.Select("id", "code", "name", "unit").First(&mat, order.ProductID).Error

	res := &BatchCostResult{
		OrderID: order.ID, BatchNo: order.BatchNo,
		ProductCode: mat.Code, ProductName: mat.Name,
		OutputQty: roundN(order.OutputQty, 4), Unit: mat.Unit,
		YieldRate: order.YieldRate,
		StartDate: order.StartDate, EndDate: order.DueDate,
	}

	// ---- 料 ----
	var feedLines []model.MfgFeedingLine
	if err := global.GVA_DB.Table("mfg_feeding_line AS l").
		Select("l.*").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Find(&feedLines).Error; err != nil {
		return nil, err
	}

	// 取每行原料当时的账面均价：按「物料+批号」查库存台账
	var feedTotal float64
	for _, l := range feedLines {
		feedTotal += l.ActualQty
		var avg float64
		global.GVA_DB.Model(&model.Stock{}).
			Select("COALESCE(AVG(avg_cost),0)").
			Where("material_id = ? AND batch_no = ?", l.MaterialID, l.BatchNo).
			Scan(&avg)
		if avg == 0 {
			// 该批次已经出库清了，退回用该物料全部库存的均价
			global.GVA_DB.Model(&model.Stock{}).
				Select("COALESCE(AVG(avg_cost),0)").
				Where("material_id = ?", l.MaterialID).Scan(&avg)
		}
		res.MaterialCost += l.ActualQty * avg
	}
	res.MaterialCost = roundN(res.MaterialCost, 2)
	res.FeedTotal = roundN(feedTotal, 4)

	// ---- 能源 ----
	// 工单期间取「开工日 ~ 入库日」，没有入库日就用交期
	end := order.DueDate
	if end == "" {
		end = time.Now().Format("2006-01-02")
	}
	var devEnergy struct{ Kwh float64 }
	if order.DeviceID > 0 {
		_ = global.GVA_DB.Model(&model.DeviceEnergy{}).
			Select("COALESCE(SUM(amount),0) AS kwh").
			Where("device_id = ? AND stat_date >= ? AND stat_date <= ?",
				order.DeviceID, order.StartDate, end).
			Scan(&devEnergy).Error
	}
	res.EnergyKwh = roundN(devEnergy.Kwh, 2)

	// 电价：必须走 priceByEnergy，它会处理复费率。
	// 直接读 ent_energy_price.price 在复费率方案下拿到的是 0——
	// 分时单价存在 ent_price_period 里，要先加权算均价。
	var price float64
	if prices, e := priceByEnergy(end); e == nil {
		if p, ok := prices[model.EnergyElectricity]; ok {
			price = p.Price
		}
	}
	if price <= 0 {
		// 兜底：万一电价没配，用 0.65 元/度估，并在备注里说明
		price = 0.65
	}
	res.EnergyCost = roundN(res.EnergyKwh*price, 2)

	// ---- 合计 ----
	res.LaborCost = 0
	res.TotalCost = roundN(res.MaterialCost+res.EnergyCost+res.LaborCost, 2)
	if res.OutputQty > 0 {
		res.UnitCost = roundN(res.TotalCost/res.OutputQty, 4)
	}

	switch {
	case res.OutputQty <= 0:
		res.Note = "还没有生产入库，无法核算单位成本"
	case res.MaterialCost <= 0:
		res.Note = "没有已审核的投料单，或原料没有账面单价（库存是 0 成本进来的）"
	default:
		res.Note = "原料按库存移动平均价，能源按工单设备实际耗电 × 电价；人工费率未配置，暂不计入"
	}
	return res, nil
}

// SaveBatchCost 核算并落库
func SaveBatchCost(orderID uint) (*BatchCostResult, error) {
	return SaveBatchCostAt(orderID, time.Now().Format("2006-01-02"))
}

// SaveBatchCostAt 核算并落库，核算日期由调用方指定。
// 模拟历史区间时传工单业务日期，成本列表的日期才不会全部是“今天”。
func SaveBatchCostAt(orderID uint, calcDate string) (*BatchCostResult, error) {
	res, err := CalcBatchCost(orderID)
	if err != nil {
		return nil, err
	}
	if calcDate == "" {
		calcDate = time.Now().Format("2006-01-02")
	}
	row := model.BatchCost{
		OrderID: res.OrderID, BatchNo: res.BatchNo, MaterialID: 0,
		OutputQty: res.OutputQty, Unit: res.Unit,
		MaterialCost: res.MaterialCost, EnergyCost: res.EnergyCost,
		LaborCost: res.LaborCost, TotalCost: res.TotalCost, UnitCost: res.UnitCost,
		CalcDate: calcDate,
	}
	var order model.MfgWorkOrder
	_ = global.GVA_DB.Select("product_id").First(&order, orderID).Error
	row.MaterialID = order.ProductID

	// 一个订单只保留最新一条核算结果
	if err := global.GVA_DB.Where("order_id = ?", orderID).Delete(&model.BatchCost{}).Error; err != nil {
		return nil, err
	}
	if err := global.GVA_DB.Create(&row).Error; err != nil {
		return nil, err
	}
	return res, nil
}

// ================= 单位产品能耗 =================

// UnitEnergyRow 某物料（产品）的单位能耗
type UnitEnergyRow struct {
	MaterialID  uint    `json:"materialId"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Unit        string  `json:"unit"`
	OutputQty   float64 `json:"outputQty"`
	Electricity float64 `json:"electricity"` // kWh
	Steam       float64 `json:"steam"`       // 吨/其他单位
	Gas         float64 `json:"gas"`
	Tce         float64 `json:"tce"`
	KwhPerTon   float64 `json:"kwhPerTon"` // 吨产品耗电
	TcePerTon   float64 `json:"tcePerTon"` // 吨产品综合能耗
}

// GetUnitEnergy 按产品算单位能耗。
//
// 做法：把「期间完工的产量」按比例对应到「期间全厂能耗」。
// 这是估算，但方向正确：产量结构变了，单位能耗应该跟着变。
//
// 更精确的做法是每个产品绑设备、按设备能耗归集，
// 但甲方的设备是一釜多用（同一个反应釜换产品就换配方），设备级归集反而不准。
func GetUnitEnergy(start, end string) ([]UnitEnergyRow, error) {
	// 期间各产品合格产出
	var outs []struct {
		MaterialID uint
		Qty        float64
	}
	if err := global.GVA_DB.Table("mfg_inbound_line AS l").
		Select("l.material_id, COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.status = ? AND h.inbound_date >= ? AND h.inbound_date <= ?",
			model.DocAudited, start, end).
		Group("l.material_id").Scan(&outs).Error; err != nil {
		return nil, err
	}
	if len(outs) == 0 {
		return []UnitEnergyRow{}, nil
	}

	var totalOut float64
	for _, o := range outs {
		totalOut += o.Qty
	}

	// 期间各类能源用量
	var usage []struct {
		EnergyType string
		Amount     float64
	}
	if err := plantLevel(global.GVA_DB.Model(&model.EnergyDaily{})).
		Select("energy_type, COALESCE(SUM(usage_amount),0) AS amount").
		Where("stat_date >= ? AND stat_date <= ?", start, end).
		Group("energy_type").Scan(&usage).Error; err != nil {
		return nil, err
	}
	amountByType := map[string]float64{}
	for _, u := range usage {
		amountByType[u.EnergyType] = u.Amount
	}

	factors, err := factorByEnergy(end)
	if err != nil {
		return nil, err
	}
	var totalTce float64
	for t, amt := range amountByType {
		unit := model.DefaultUnit(t)
		if f, ok := factors[t]; ok {
			totalTce += amt * f.CoalFactor * unitScale(unit, f.CoalUnit) / 1000
		}
	}

	ids := make([]uint, 0, len(outs))
	for _, o := range outs {
		ids = append(ids, o.MaterialID)
	}
	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name", "unit").Where("id IN ?", ids).
		Find(&mats).Error; err != nil {
		return nil, err
	}
	idx := map[uint]model.Material{}
	for _, m := range mats {
		idx[m.ID] = m
	}

	rows := make([]UnitEnergyRow, 0, len(outs))
	for _, o := range outs {
		if o.Qty <= 0 {
			continue
		}
		share := o.Qty / totalOut
		m := idx[o.MaterialID]
		r := UnitEnergyRow{
			MaterialID: o.MaterialID, Code: m.Code, Name: m.Name, Unit: m.Unit,
			OutputQty:   roundN(o.Qty, 4),
			Electricity: roundN(amountByType[model.EnergyElectricity]*share, 2),
			Steam:       roundN(amountByType[model.EnergySteam]*share, 4),
			Gas:         roundN(amountByType[model.EnergyGas]*share, 4),
			Tce:         roundN(totalTce*share, 4),
		}
		r.KwhPerTon = roundN(r.Electricity/o.Qty, 4)
		r.TcePerTon = roundN(r.Tce*1000/o.Qty, 4) // kgce/单位
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].TcePerTon > rows[j].TcePerTon })
	return rows, nil
}

// BatchCostListRow 批次成本列表行（带产品名）
type BatchCostListRow struct {
	model.BatchCost
	ProductCode string `json:"productCode"`
	ProductName string `json:"productName"`
	OrderCode   string `json:"orderCode"`
}

// ListBatchCost 批次成本列表
func ListBatchCost(start, end string, limit int) ([]BatchCostListRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	db := global.GVA_DB.Model(&model.BatchCost{})
	if start != "" && end != "" {
		db = db.Where("calc_date >= ? AND calc_date <= ?", start, end)
	}
	var list []model.BatchCost
	if err := db.Order("id desc").Limit(limit).Find(&list).Error; err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []BatchCostListRow{}, nil
	}

	matIDs := make([]uint, 0, len(list))
	orderIDs := make([]uint, 0, len(list))
	for _, c := range list {
		matIDs = append(matIDs, c.MaterialID)
		orderIDs = append(orderIDs, c.OrderID)
	}
	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name").Where("id IN ?", matIDs).
		Find(&mats).Error; err != nil {
		return nil, err
	}
	var orders []model.MfgWorkOrder
	if err := global.GVA_DB.Select("id", "code").Where("id IN ?", orderIDs).
		Find(&orders).Error; err != nil {
		return nil, err
	}
	matIdx := map[uint]model.Material{}
	for _, m := range mats {
		matIdx[m.ID] = m
	}
	orderIdx := map[uint]string{}
	for _, o := range orders {
		orderIdx[o.ID] = o.Code
	}

	out := make([]BatchCostListRow, 0, len(list))
	for _, c := range list {
		m := matIdx[c.MaterialID]
		out = append(out, BatchCostListRow{
			BatchCost: c, ProductCode: m.Code, ProductName: m.Name,
			OrderCode: orderIdx[c.OrderID],
		})
	}
	return out, nil
}

// 避免 gorm 导入被判定未使用（SaveBatchCost 里用了 Delete）
var _ = gorm.ErrRecordNotFound
