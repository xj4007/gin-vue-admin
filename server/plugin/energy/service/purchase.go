package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 采购业务逻辑。
//
// 整条采购线的数据流：
//   采购订单（约定了买什么、买多少）
//     └→ 收料通知单（货到了，通知仓库来收货）
//          └→ 采购入库单（实际入库，此时【才】产生库存）
//               └→ 采购退货单（有问题退回去，冲减库存）
//
// 只有「审核」过的入库单/退货单才动库存，所以库存变动点只有两处：
// PostPurInbound / PostPurReturn。这保证了账实一致的唯一入口。

// ================= 校验 =================

// PreparePurOrder 采购订单校验
func PreparePurOrder(c *gin.Context, h *model.PurOrder, lines *[]model.PurOrderLine) error {
	if h.SupplierID == 0 {
		return fmt.Errorf("请选择供应商")
	}
	if h.OrderDate == "" {
		h.OrderDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.OrderDate); err != nil {
		return fmt.Errorf("订单日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行采购明细")
	}

	// 明细行金额 = 数量 × 单价，后端重算不信任前端
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：数量必须大于 0", i+1)
		}
		if l.Price < 0 {
			return fmt.Errorf("第 %d 行：单价不能为负", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
		l.Amount = roundN(l.Qty*l.Price, 2)
		l.ArrivedQty = 0
	}
	return nil
}

// PreparePurNotice 收料通知单校验
func PreparePurNotice(c *gin.Context, h *model.PurReceiptNotice, lines *[]model.PurReceiptNoticeLine) error {
	if h.SupplierID == 0 {
		return fmt.Errorf("请选择供应商")
	}
	if h.NoticeDate == "" {
		h.NoticeDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.NoticeDate); err != nil {
		return fmt.Errorf("到货日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行到货明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：到货数量必须大于 0", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// PreparePurInbound 采购入库单校验
func PreparePurInbound(c *gin.Context, h *model.PurInbound, lines *[]model.PurInboundLine) error {
	if h.SupplierID == 0 {
		return fmt.Errorf("请选择供应商")
	}
	if h.InboundDate == "" {
		h.InboundDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.InboundDate); err != nil {
		return fmt.Errorf("入库日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行入库明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：实收数量必须大于 0", i+1)
		}
		if l.WarehouseID == 0 {
			return fmt.Errorf("第 %d 行：请选择仓库", i+1)
		}
		if l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请选择仓位", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
		// 批号必填：化工不做批次管理就没法追溯，这是硬约束
		if l.BatchNo == "" {
			return fmt.Errorf("第 %d 行：请填写批号（化工必须按批次入库）", i+1)
		}
		if l.Price < 0 {
			return fmt.Errorf("第 %d 行：单价不能为负", i+1)
		}
		l.Amount = roundN(l.Qty*l.Price, 2)
	}
	return nil
}

// PreparePurReturn 采购退货单校验
func PreparePurReturn(c *gin.Context, h *model.PurReturn, lines *[]model.PurReturnLine) error {
	if h.SupplierID == 0 {
		return fmt.Errorf("请选择供应商")
	}
	if h.ReturnDate == "" {
		h.ReturnDate = time.Now().Format("2006-01-02")
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行退货明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：退货数量必须大于 0", i+1)
		}
		if l.WarehouseID == 0 || l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请选择仓库和仓位", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// ================= 过账 =================

// PostPurInbound 采购入库审核：逐行入库存，并回写采购订单的已收货量。
func PostPurInbound(tx *gorm.DB, h *model.PurInbound, operator string) error {
	var lines []model.PurInboundLine
	if err := tx.Where("inbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("入库单没有明细，无法过账")
	}

	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizPurIn,
			SourceType: "purInbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator, Price: l.Price, AuxAttr: l.AuxAttr,
		}); err != nil {
			return fmt.Errorf("第 %d 行入库失败：%w", l.ID, err)
		}
	}

	// 回写订单已收货量：按物料汇总，避免同一物料多行时重复累加
	if h.OrderID > 0 {
		if err := addArrivedQty(tx, h.OrderID, lines); err != nil {
			return err
		}
	}
	return nil
}

// UnpostPurInbound 采购入库弃审：冲回库存，回退订单已收货量
func UnpostPurInbound(tx *gorm.DB, h *model.PurInbound, operator string) error {
	var lines []model.PurInboundLine
	if err := tx.Where("inbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}

	// 先检查库存够不够冲：货可能已经领用或卖出去了
	for _, l := range lines {
		if err := checkStockAt(tx, l.MaterialID, l.WarehouseID, l.LocationID, l.BatchNo, l.Qty); err != nil {
			return fmt.Errorf("批号「%s」的货已被领用，无法弃审：%w", l.BatchNo, err)
		}
	}

	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizPurIn,
			SourceType: "purInbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}

	if h.OrderID > 0 {
		return subArrivedQty(tx, h.OrderID, lines)
	}
	return nil
}

// PostPurReturn 采购退货审核：出库存
func PostPurReturn(tx *gorm.DB, h *model.PurReturn, operator string) error {
	var lines []model.PurReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("退货单没有明细")
	}
	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizPurReturn,
			SourceType: "purReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行退货出库失败：%w", l.ID, err)
		}
	}
	return nil
}

// UnpostPurReturn 采购退货弃审：把货退回来
func UnpostPurReturn(tx *gorm.DB, h *model.PurReturn, operator string) error {
	var lines []model.PurReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizPurReturn,
			SourceType: "purReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	return nil
}

// checkStockAt 检查某批次在指定仓位的库存够不够冲
func checkStockAt(tx *gorm.DB, materialID, warehouseID, locationID uint, batchNo string, need float64) error {
	var st model.Stock
	err := tx.Where("material_id = ? AND warehouse_id = ? AND location_id = ? AND batch_no = ?",
		materialID, warehouseID, locationID, batchNo).First(&st).Error
	if err != nil {
		return fmt.Errorf("找不到该批次库存")
	}
	if st.Qty+1e-9 < need {
		return fmt.Errorf("库存只剩 %.4f，不足 %.4f", st.Qty, need)
	}
	return nil
}

// addArrivedQty 按物料汇总本次收货量，累加到订单行的已收货量
func addArrivedQty(tx *gorm.DB, orderID uint, lines []model.PurInboundLine) error {
	byMat := map[uint]float64{}
	for _, l := range lines {
		byMat[l.MaterialID] += l.Qty
	}
	var orderLines []model.PurOrderLine
	if err := tx.Where("order_id = ?", orderID).Find(&orderLines).Error; err != nil {
		return err
	}
	for i := range orderLines {
		if add, ok := byMat[orderLines[i].MaterialID]; ok {
			newQty := roundN(orderLines[i].ArrivedQty+add, 4)
			if err := tx.Model(&model.PurOrderLine{}).Where("id = ?", orderLines[i].ID).
				Update("arrived_qty", newQty).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// subArrivedQty 弃审时回退已收货量
func subArrivedQty(tx *gorm.DB, orderID uint, lines []model.PurInboundLine) error {
	byMat := map[uint]float64{}
	for _, l := range lines {
		byMat[l.MaterialID] += l.Qty
	}
	var orderLines []model.PurOrderLine
	if err := tx.Where("order_id = ?", orderID).Find(&orderLines).Error; err != nil {
		return err
	}
	for i := range orderLines {
		if sub, ok := byMat[orderLines[i].MaterialID]; ok {
			newQty := roundN(orderLines[i].ArrivedQty-sub, 4)
			if newQty < 0 {
				newQty = 0
			}
			if err := tx.Model(&model.PurOrderLine{}).Where("id = ?", orderLines[i].ID).
				Update("arrived_qty", newQty).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// ================= 下推 =================

// PurOrderRemain 采购订单每行还剩多少没收
type PurOrderRemainRow struct {
	LineID     uint    `json:"lineId"`
	MaterialID uint    `json:"materialId"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	OrderQty   float64 `json:"orderQty"`
	ArrivedQty float64 `json:"arrivedQty"`
	RemainQty  float64 `json:"remainQty"`
	Price      float64 `json:"price"`
}

// PurOrderRemain 查订单未收货明细。
// 用「订单量 - 已收货量」而不是「订单量 - 已开通知量」，
// 因为通知单可能作废，用已收货量更不容易重复收货。
func PurOrderRemain(orderID uint) ([]PurOrderRemainRow, error) {
	var lines []model.PurOrderLine
	if err := global.GVA_DB.Where("order_id = ?", orderID).Order("id asc").Find(&lines).Error; err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("订单没有明细")
	}

	ids := make([]uint, 0, len(lines))
	for _, l := range lines {
		ids = append(ids, l.MaterialID)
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

	out := make([]PurOrderRemainRow, 0, len(lines))
	for _, l := range lines {
		remain := roundN(l.Qty-l.ArrivedQty, 4)
		if remain <= 0 {
			continue
		}
		m := idx[l.MaterialID]
		out = append(out, PurOrderRemainRow{
			LineID: l.ID, MaterialID: l.MaterialID,
			Code: m.Code, Name: m.Name, Unit: l.Unit,
			OrderQty: l.Qty, ArrivedQty: l.ArrivedQty, RemainQty: remain,
			Price: l.Price,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("该订单已全部收货，没有可下推的量")
	}
	return out, nil
}

// PushPurNotice 采购订单 → 收料通知单
func PushPurNotice(orderID uint, operator string) (*model.PurReceiptNotice, error) {
	var notice *model.PurReceiptNotice

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var order model.PurOrder
		if e := tx.First(&order, orderID).Error; e != nil {
			return fmt.Errorf("采购订单不存在")
		}
		if order.Status == model.DocVoided {
			return fmt.Errorf("订单已作废，不能下推")
		}
		if order.Status != model.DocAudited {
			return fmt.Errorf("订单未审核，请先审核再下推")
		}

		rows, e := PurOrderRemain(orderID)
		if e != nil {
			return e
		}

		code, e := NextDocCode(tx, "pur_receipt_notice", "SLTZ")
		if e != nil {
			return e
		}
		n := &model.PurReceiptNotice{
			DocFields:   model.DocFields{Code: code, Status: model.DocPending},
			SupplierID:  order.SupplierID,
			OrderID:     order.ID,
			ReceiveDept: order.PurDeptID,
			NoticeDate:  time.Now().Format("2006-01-02"),
			ContractNo:  order.ContractNo,
			Logistics:   order.Logistics,
			Remark:      fmt.Sprintf("由采购订单 %s 下推，操作人 %s", order.Code, operator),
		}
		if e = tx.Create(n).Error; e != nil {
			return e
		}

		lines := make([]model.PurReceiptNoticeLine, 0, len(rows))
		for _, r := range rows {
			lines = append(lines, model.PurReceiptNoticeLine{
				NoticeID: n.ID, MaterialID: r.MaterialID,
				Qty: r.RemainQty, Unit: r.Unit,
			})
		}
		if e = tx.CreateInBatches(lines, 100).Error; e != nil {
			return e
		}
		notice = n
		return nil
	})
	return notice, err
}

// PushPurInbound 收料通知单 → 采购入库单。
// 仓库/仓位/批号留空由库管填：货到哪、上哪个罐，通知单上不知道。
func PushPurInbound(noticeID uint, operator string) (*model.PurInbound, error) {
	var inbound *model.PurInbound

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var notice model.PurReceiptNotice
		if e := tx.First(&notice, noticeID).Error; e != nil {
			return fmt.Errorf("收料通知单不存在")
		}
		if notice.Status != model.DocAudited {
			return fmt.Errorf("通知单未审核，请先审核再下推")
		}

		var nLines []model.PurReceiptNoticeLine
		if e := tx.Where("notice_id = ?", noticeID).Find(&nLines).Error; e != nil {
			return e
		}
		if len(nLines) == 0 {
			return fmt.Errorf("通知单没有明细")
		}

		var order model.PurOrder
		if notice.OrderID > 0 {
			_ = tx.First(&order, notice.OrderID).Error
		}

		code, e := NextDocCode(tx, "pur_inbound", "CGRK")
		if e != nil {
			return e
		}
		b := &model.PurInbound{
			DocFields:   model.DocFields{Code: code, Status: model.DocPending},
			SupplierID:  notice.SupplierID,
			NoticeID:    notice.ID,
			OrderID:     notice.OrderID,
			InboundType: "标准采购入库",
			InboundDate: time.Now().Format("2006-01-02"),
			PurDeptID:   order.PurDeptID,
			ReceiveDept: notice.ReceiveDept,
			Keeper:      notice.Keeper,
			ContractNo:  notice.ContractNo,
			DeliveryWay: order.DeliveryWay,
			Logistics:   notice.Logistics,
			Remark:      fmt.Sprintf("由收料通知单 %s 下推，操作人 %s", notice.Code, operator),
		}
		if e = tx.Create(b).Error; e != nil {
			return e
		}

		// 单价从采购订单带过来，省得库管再翻一遍订单
		priceByMat := map[uint]float64{}
		if price, e2 := PurOrderPrices(notice.OrderID); e2 == nil {
			priceByMat = price
		}

		lines := make([]model.PurInboundLine, 0, len(nLines))
		for _, nl := range nLines {
			price := priceByMat[nl.MaterialID]
			lines = append(lines, model.PurInboundLine{
				InboundID: b.ID, MaterialID: nl.MaterialID,
				Qty: nl.Qty, WeighQty: nl.Qty, Unit: nl.Unit,
				Price: price, Amount: roundN(nl.Qty*price, 2),
			})
		}
		if e = tx.CreateInBatches(lines, 100).Error; e != nil {
			return e
		}
		inbound = b
		return nil
	})
	return inbound, err
}

// PurOrderPrices 取订单各物料的单价
func PurOrderPrices(orderID uint) (map[uint]float64, error) {
	out := map[uint]float64{}
	if orderID == 0 {
		return out, nil
	}
	var lines []model.PurOrderLine
	if err := global.GVA_DB.Select("material_id", "price").Where("order_id = ?", orderID).
		Find(&lines).Error; err != nil {
		return out, err
	}
	for _, l := range lines {
		out[l.MaterialID] = l.Price
	}
	return out, nil
}
