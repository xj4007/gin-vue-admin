package service

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 工单驱动的生产流程。
//
// 对齐金蝶的操作习惯：一张生产工单上把动作串起来
//   启动 → 领料 → 报工 → 送检 → 入库
// 每个动作都会改工单上的某个状态字段，列表上一眼能看出卡在哪一步。
//
//   启动  ：业务状态 待生产 → 进行中
//   领料  ：生成领料单，审核后回写领料状态（未领料/部分领料/已领料）
//   报工  ：累计产量，报满计划量 → 业务状态 已完成
//   送检  ：生成完工检验单
//   入库  ：生成生产入库单，回写合格产出和收率

// StartOrder 启动工单：待生产 → 进行中。
//
// 金蝶里「启动」这个动作就是让工单进入执行态，车间才能对它领料报工。
func StartOrder(orderID uint) error {
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var o model.MfgWorkOrder
		if err := tx.First(&o, orderID).Error; err != nil {
			return fmt.Errorf("生产工单不存在")
		}
		switch o.Status {
		case model.MfgOrderRunning:
			return fmt.Errorf("工单已是进行中，不用重复启动")
		case model.MfgOrderFinished:
			return fmt.Errorf("工单已完成，不能启动")
		case model.MfgOrderClosed:
			return fmt.Errorf("工单已关闭，不能启动")
		}
		// 启动前提醒：没有配方就没法按配方领料
		if o.BomID == 0 {
			var n int64
			tx.Model(&model.Bom{}).Where("material_id = ? AND status = ?", o.ProductID, "启用").Count(&n)
			if n == 0 {
				return fmt.Errorf("该产品没有启用中的配方，无法按配方领料；请先在「配方管理」配置，或手工建领料单")
			}
		}
		return tx.Model(&model.MfgWorkOrder{}).Where("id = ?", orderID).
			Update("status", model.MfgOrderRunning).Error
	})
}

// FeedDemand 某工单按配方算出的原料需求总量。
// 没有配方时返回 0，调用方据此退化为「有领料即已领料」。
func FeedDemand(tx *gorm.DB, o model.MfgWorkOrder) float64 {
	if o.BomID == 0 || o.PlanQty <= 0 {
		return 0
	}
	var bom model.Bom
	if err := tx.Select("id", "output_qty").First(&bom, o.BomID).Error; err != nil || bom.OutputQty <= 0 {
		return 0
	}
	var lines []model.BomLine
	if err := tx.Where("bom_id = ?", bom.ID).Find(&lines).Error; err != nil {
		return 0
	}
	ratio := o.PlanQty / bom.OutputQty
	var demand float64
	for _, l := range lines {
		demand += l.Qty * ratio * (1 + l.LossRate)
	}
	return roundN(demand, 4)
}

// FeedLineRow 按配方算出的领料/投料明细行。
// 领料单、投料单新建时都用它带出：物料信息、默认仓库/仓位、剩余库存、理论用量。
type FeedLineRow struct {
	MaterialID  uint    `json:"materialId"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Spec        string  `json:"spec"`
	Unit        string  `json:"unit"`
	WarehouseID uint    `json:"warehouseId"`
	LocationID  uint    `json:"locationId"`
	StockQty    float64 `json:"stockQty"`
	Qty         float64 `json:"qty"`
}

// OrderFeedLines 按工单（计划产量 × 配方）算出领料明细。
// 工单没指定配方时退回到产品当前启用中的配方。
func OrderFeedLines(tx *gorm.DB, o model.MfgWorkOrder) ([]FeedLineRow, error) {
	if o.PlanQty <= 0 {
		return nil, fmt.Errorf("工单计划产量为 0，无法按配方算用量")
	}
	var bom model.Bom
	if o.BomID != 0 {
		if err := tx.First(&bom, o.BomID).Error; err != nil {
			return nil, fmt.Errorf("工单关联的配方不存在，请检查工单")
		}
	} else {
		b, err := FindDefaultBom(o.ProductID)
		if err != nil {
			return nil, fmt.Errorf("该产品没有启用中的配方，请先在「配方管理」配置")
		}
		bom = *b
	}
	if bom.OutputQty <= 0 {
		return nil, fmt.Errorf("配方标准产出量为 0，请检查配方")
	}
	var lines []model.BomLine
	if err := tx.Where("bom_id = ?", bom.ID).Order("seq asc").Find(&lines).Error; err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("配方没有原料明细")
	}

	ratio := o.PlanQty / bom.OutputQty
	out := make([]FeedLineRow, 0, len(lines))
	for _, l := range lines {
		var mat model.Material
		if err := tx.Select("id", "code", "name", "category", "spec", "unit", "default_warehouse").
			First(&mat, l.MaterialID).Error; err != nil {
			return nil, fmt.Errorf("配方里的原料(ID %d)已不存在", l.MaterialID)
		}
		stock, _ := StockQty(tx, mat.ID)
		out = append(out, FeedLineRow{
			MaterialID:  mat.ID,
			Code:        mat.Code,
			Name:        mat.Name,
			Category:    mat.Category,
			Spec:        mat.Spec,
			Unit:        mat.Unit,
			WarehouseID: mat.DefaultWarehouse,
			LocationID:  firstLocationID(tx, mat.DefaultWarehouse),
			StockQty:    stock,
			Qty:         roundN(l.Qty*ratio*(1+l.LossRate), 4),
		})
	}
	return out, nil
}

// firstLocationID 取仓库下的第一个仓位。物料还没有「默认仓位」字段，先这么兜底。
func firstLocationID(tx *gorm.DB, warehouseID uint) uint {
	if warehouseID == 0 {
		return 0
	}
	var loc model.Location
	if err := tx.Select("id").Where("warehouse_id = ?", warehouseID).Order("id asc").First(&loc).Error; err != nil {
		return 0
	}
	return loc.ID
}

// RecalcFeedStatus 重算工单的领料状态。
//
// 已领量 = Σ已审核领料单实投量 − Σ已审核退料单数量
// 退料要冲减，否则领了又退回的工单会一直显示「已领料」。
func RecalcFeedStatus(tx *gorm.DB, orderID uint) error {
	var o model.MfgWorkOrder
	if err := tx.First(&o, orderID).Error; err != nil {
		return err
	}

	var fed struct{ Qty float64 }
	if err := tx.Table("mfg_feeding_line AS l").
		Select("COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&fed).Error; err != nil {
		return err
	}
	fedQty := fed.Qty

	// 领料单和投料单是两套账：车间先凭领料单把料领到现场，再凭投料单投进釜。
	// 同一批料两条单都会记一次，求和会把量算成两倍，所以取较大者。
	// ponytail: 领/投取 max 的上限——以后上线边仓（领料=移库、投料=从线边仓扣减）
	// 时改成两条相加。
	var req struct{ Qty float64 }
	if err := tx.Table("mfg_requisition_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_requisition AS h ON h.id = l.requisition_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&req).Error; err != nil {
		return err
	}
	if req.Qty > fedQty {
		fedQty = req.Qty
	}

	var ret struct{ Qty float64 }
	if err := tx.Table("mfg_return_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_return AS h ON h.id = l.return_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&ret).Error; err != nil {
		return err
	}
	netQty := fedQty - ret.Qty

	status := model.FeedNone
	switch {
	case netQty <= 1e-9:
		status = model.FeedNone
	default:
		demand := FeedDemand(tx, o)
		// 没有配方就没法算需求，只能按「有领料即已领料」粗判
		if demand <= 0 || netQty+1e-9 >= demand*0.95 {
			status = model.FeedAll
		} else {
			status = model.FeedPartial
		}
	}
	return tx.Model(&model.MfgWorkOrder{}).Where("id = ?", orderID).
		Update("feed_status", status).Error
}

// PrepareMfgReturn 退料单校验
func PrepareMfgReturn(c interface {
	Query(string) string
}, h *model.MfgReturn, lines *[]model.MfgReturnLine) error {
	if h.OrderID == 0 {
		return fmt.Errorf("请选择生产工单")
	}
	if h.ReturnDate == "" {
		h.ReturnDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.ReturnDate); err != nil {
		return fmt.Errorf("退料日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行退料明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：退料数量必须大于 0", i+1)
		}
		if l.WarehouseID == 0 || l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请选择退回的仓库和仓位", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// PostMfgReturn 退料审核：原料回库
func PostMfgReturn(tx *gorm.DB, h *model.MfgReturn, operator string) error {
	var lines []model.MfgReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("退料单没有明细")
	}
	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizReturn,
			SourceType: "mfgReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行退料入库失败：%w", l.ID, err)
		}
	}
	return RecalcFeedStatus(tx, h.OrderID)
}

// UnpostMfgReturn 退料弃审：把料又领回去
func UnpostMfgReturn(tx *gorm.DB, h *model.MfgReturn, operator string) error {
	var lines []model.MfgReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := checkStockAt(tx, l.MaterialID, l.WarehouseID, l.LocationID, l.BatchNo, l.Qty); err != nil {
			return fmt.Errorf("批号「%s」已退回原料已被领用，无法弃审：%w", l.BatchNo, err)
		}
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizReturn,
			SourceType: "mfgReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	return RecalcFeedStatus(tx, h.OrderID)
}

// SyncMaterialUnit 物料保存时把 unit_code 对应的单位名称写回 unit。
//
// 单位名称单独冗余一份，是因为所有单据都存了中文单位（"吨"），
// 改成每次查表会让单据查询多一层 join。
func SyncMaterialUnit(m *model.Material) {
	if m.UnitCode == "" {
		return
	}
	var u model.Unit
	if err := global.GVA_DB.Select("name").Where("code = ?", m.UnitCode).
		First(&u).Error; err == nil && u.Name != "" {
		m.Unit = u.Name
	}
}

// ---- 送检 / 入库跳转时的预填值 ----

// InspectPrefill 成品检验单新建时的默认值。
// 工单页点「送检」跳到成品检验页时，一次把单号、批号、物料、送检数、抽检数带出来。
type InspectPrefill struct {
	OrderID     uint    `json:"orderId"`
	OrderCode   string  `json:"orderCode"`
	BatchNo     string  `json:"batchNo"`
	ProductID   uint    `json:"productId"`
	Code        string  `json:"code"`
	InspectQty  float64 `json:"inspectQty"`
	SampleQty   float64 `json:"sampleQty"`
	InspectDate string  `json:"inspectDate"`
	// ExistingID 该工单已有的成品检验单，有值就提示去编辑，别重复建
	ExistingID   uint   `json:"existingId"`
	ExistingCode string `json:"existingCode"`
}

// BuildInspectPrefill 算成品检验单的预填值。
func BuildInspectPrefill(tx *gorm.DB, orderID uint) (*InspectPrefill, error) {
	var wo model.MfgWorkOrder
	if err := tx.First(&wo, orderID).Error; err != nil {
		return nil, fmt.Errorf("工单不存在")
	}
	qty, err := orderGoodQty(tx, orderID)
	if err != nil {
		return nil, err
	}
	out := &InspectPrefill{
		OrderID: wo.ID, OrderCode: wo.Code, BatchNo: wo.BatchNo,
		ProductID: wo.ProductID, Code: "FA-" + wo.Code,
		InspectQty: qty, SampleQty: sampleQtyOf(qty),
		InspectDate: time.Now().Format("2006-01-02"),
	}
	var exist model.QaInspection
	e := tx.Select("id", "code").Where("work_order_id = ? AND stage = ?", orderID, model.QaStageFinal).
		Order("id desc").First(&exist).Error
	if e == nil {
		out.ExistingID, out.ExistingCode = exist.ID, exist.Code
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	return out, nil
}

// InboundPrefill 生产入库单新建时的默认值。
// 有成品检验单就用它的合格数量当入库量，没有就留 0 让库管自己填。
type InboundPrefill struct {
	OrderID        uint    `json:"orderId"`
	OrderCode      string  `json:"orderCode"`
	BatchNo        string  `json:"batchNo"`
	MaterialID     uint    `json:"materialId"`
	MaterialCode   string  `json:"materialCode"`
	MaterialName   string  `json:"materialName"`
	Unit           string  `json:"unit"`
	Qty            float64 `json:"qty"`
	WarehouseID    uint    `json:"warehouseId"`
	LocationID     uint    `json:"locationId"`
	InspectionID   uint    `json:"inspectionId"`
	InspectionCode string  `json:"inspectionCode"`
}

// BuildInboundPrefill 算生产入库单的预填值。
func BuildInboundPrefill(tx *gorm.DB, orderID uint) (*InboundPrefill, error) {
	var wo model.MfgWorkOrder
	if err := tx.First(&wo, orderID).Error; err != nil {
		return nil, fmt.Errorf("工单不存在")
	}
	var mat model.Material
	if err := tx.Select("id", "code", "name", "unit", "default_warehouse").
		First(&mat, wo.ProductID).Error; err != nil {
		return nil, fmt.Errorf("工单的成品物料不存在，请检查工单")
	}
	out := &InboundPrefill{
		OrderID: wo.ID, OrderCode: wo.Code, BatchNo: wo.BatchNo,
		MaterialID: mat.ID, MaterialCode: mat.Code, MaterialName: mat.Name,
		Unit: mat.Unit, WarehouseID: mat.DefaultWarehouse,
		LocationID: firstLocationID(tx, mat.DefaultWarehouse),
	}
	var insp model.QaInspection
	e := tx.Select("id", "code", "qualified_qty").
		Where("work_order_id = ? AND stage = ?", orderID, model.QaStageFinal).
		Order("id desc").First(&insp).Error
	if e == nil {
		out.InspectionID, out.InspectionCode = insp.ID, insp.Code
		out.Qty = insp.QualifiedQty
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	return out, nil
}

// orderGoodQty 工单可送检的良品数：优先报工累计，没报工就退回已审核入库合计。
func orderGoodQty(tx *gorm.DB, orderID uint) (float64, error) {
	var agg struct{ Good float64 }
	if err := tx.Model(&model.MfgReport{}).
		Select("COALESCE(SUM(good_qty),0) AS good").
		Where("work_order_id = ?", orderID).Scan(&agg).Error; err != nil {
		return 0, err
	}
	if agg.Good > 0 {
		return agg.Good, nil
	}
	var in struct{ Qty float64 }
	if err := tx.Table("mfg_inbound_line AS l").
		Select("COALESCE(SUM(l.qty),0) AS qty").
		Joins("JOIN mfg_inbound AS h ON h.id = l.inbound_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&in).Error; err != nil {
		return 0, err
	}
	return in.Qty, nil
}

// sampleQtyOf 抽样规则：批量 ≤ 10 全检；否则按 √n 向上取整。
func sampleQtyOf(qty float64) float64 {
	if qty <= 10 {
		return qty
	}
	s := math.Ceil(math.Sqrt(qty))
	if s > qty {
		s = qty
	}
	return s
}
