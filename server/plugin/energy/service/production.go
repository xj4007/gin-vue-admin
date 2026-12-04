package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 生产管理（化工批次）与销售。
//
// 主线：
//   生产订单（批号+配方+工艺）
//     └→ 投料单（按配方算理论量，实际投料扣减原料库存）
//          └→ 生产入库单（成品入库，算收率）
//               ├→ 联副产品登记（同时产出的副牌货）
//               └→ 批次成本（料 + 能源 + 工）

// ================= 投料 =================

// PrepareFeeding 投料单校验
func PrepareFeeding(c *gin.Context, h *model.MfgFeeding, lines *[]model.MfgFeedingLine) error {
	if h.OrderID == 0 {
		return fmt.Errorf("请选择生产订单")
	}
	if h.FeedDate == "" {
		h.FeedDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.FeedDate); err != nil {
		return fmt.Errorf("投料日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行投料明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择原料", i+1)
		}
		if l.ActualQty <= 0 {
			return fmt.Errorf("第 %d 行：实际投料量必须大于 0", i+1)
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

// PostFeeding 投料审核：逐行扣减原料库存
func PostFeeding(tx *gorm.DB, h *model.MfgFeeding, operator string) error {
	var lines []model.MfgFeedingLine
	if err := tx.Where("feeding_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("投料单没有明细")
	}
	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.ActualQty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizFeeding,
			SourceType: "mfgFeeding", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行领料失败：%w", l.ID, err)
		}
	}
	// 领料完必须回写工单的领料状态，否则列表上一直显示「未领料」
	return RecalcFeedStatus(tx, h.OrderID)
}

// UnpostFeeding 投料弃审：把原料退回去
func UnpostFeeding(tx *gorm.DB, h *model.MfgFeeding, operator string) error {
	var lines []model.MfgFeedingLine
	if err := tx.Where("feeding_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.ActualQty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizFeeding,
			SourceType: "mfgFeeding", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	return RecalcFeedStatus(tx, h.OrderID)
}

// ================= 领料 =================

// PrepareRequisition 领料单校验
func PrepareRequisition(_ *gin.Context, h *model.MfgRequisition, lines *[]model.MfgRequisitionLine) error {
	if h.OrderID == 0 {
		return fmt.Errorf("请选择生产工单")
	}
	if h.ReqDate == "" {
		h.ReqDate = time.Now().Format("2006-01-02")
	}
	if err := checkDate(h.ReqDate); err != nil {
		return fmt.Errorf("领料日期：%w", err)
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行领料明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择原料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：领料数量必须大于 0", i+1)
		}
		if l.WarehouseID == 0 || l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请选择来源仓库和仓位", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// PostRequisition 领料单审核：只登记实领量并回写工单领料状态，不扣库存。
//
// 库存是投料单审核时扣的（领料=仓库领到现场，投料=投进釜）。两边都扣会重复。
func PostRequisition(tx *gorm.DB, h *model.MfgRequisition) error {
	if h.OrderID == 0 {
		return nil
	}
	return RecalcFeedStatus(tx, h.OrderID)
}

// UnpostRequisition 领料单弃审：重算工单领料状态即可，没有库存要冲回。
func UnpostRequisition(tx *gorm.DB, h *model.MfgRequisition) error {
	if h.OrderID == 0 {
		return nil
	}
	return RecalcFeedStatus(tx, h.OrderID)
}

// ================= 生产入库 =================

// PrepareMfgInbound 生产入库单校验
func PrepareMfgInbound(c *gin.Context, h *model.MfgInbound, lines *[]model.MfgInboundLine) error {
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
			return fmt.Errorf("第 %d 行：请选择成品", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：入库数量必须大于 0", i+1)
		}
		// 仓库/仓位是库管在单据上手填的，不引用物料主数据的默认仓库/仓位。
		// 老单据可能只有 ID 没有名称（历史数据），保留兼容，审核时按 ID 反查名称。
		l.WarehouseName = strings.TrimSpace(l.WarehouseName)
		l.LocationName = strings.TrimSpace(l.LocationName)
		if l.WarehouseName == "" && l.WarehouseID == 0 {
			return fmt.Errorf("第 %d 行：请填写仓库", i+1)
		}
		if l.LocationName == "" && l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请填写仓位", i+1)
		}
		if l.BatchNo == "" {
			return fmt.Errorf("第 %d 行：请填写批号（化工必须按批次入库）", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// PostMfgInbound 生产入库审核：成品入库 + 算收率
func PostMfgInbound(tx *gorm.DB, h *model.MfgInbound, operator string) error {
	var lines []model.MfgInboundLine
	if err := tx.Where("inbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("入库单没有明细")
	}

	var totalOut float64
	for i := range lines {
		l := &lines[i]
		// 手填的仓库/仓位在过账前落到主数据 ID 上，库存台账才能和单据显示一致。
		if err := resolveInboundStorage(tx, l, i+1); err != nil {
			return err
		}
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizMfgIn,
			SourceType: "mfgInbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator, AuxAttr: l.AuxAttr,
		}); err != nil {
			return fmt.Errorf("第 %d 行入库失败：%w", l.ID, err)
		}
		totalOut += l.Qty
	}

	// 回写生产订单：合格产出 + 收率
	if h.OrderID > 0 {
		if err := updateOrderYield(tx, h.OrderID, totalOut); err != nil {
			return err
		}
	}
	return nil
}

// resolveInboundStorage 把生产入库行上手填的仓库/仓位落到主数据 ID 上。
//
// 甲方不做仓储，仓库/仓位由库管在单据上直接填，不再引用物料主数据的默认仓库；
// 但审核过账必须写 wms_stock 的 warehouse_id/location_id，所以这里按名称解析：
//   - 名称已存在：引用现有档案，单据名称以档案为准；
//   - 名称不存在：自动补一条主数据（备注标明来源），保证「填了就能审核」；
//   - 老单据只有 ID 没有名称：按 ID 反查名称，保持原来的库存目标不变。
//
// 必须在审核事务内调用：解析、补档案、写明细 ID 与过账要么一起成功，要么一起回滚。
func resolveInboundStorage(tx *gorm.DB, l *model.MfgInboundLine, row int) error {
	name := strings.TrimSpace(l.WarehouseName)
	locName := strings.TrimSpace(l.LocationName)

	var wh model.Warehouse
	if name == "" {
		if l.WarehouseID == 0 {
			return fmt.Errorf("第 %d 行：请填写仓库", row)
		}
		if err := tx.First(&wh, l.WarehouseID).Error; err != nil {
			return fmt.Errorf("第 %d 行：仓库(ID %d)不存在，请重新填写仓库", row, l.WarehouseID)
		}
	} else {
		err := tx.Where("name = ?", name).Order("id asc").First(&wh).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			code, e := NextDocCode(tx, "mdm_warehouse", "CK")
			if e != nil {
				return e
			}
			wh = model.Warehouse{Code: code, Name: name, Type: inferWarehouseType(name), Remark: "生产入库单手填自动创建"}
			if e := tx.Create(&wh).Error; e != nil {
				return fmt.Errorf("第 %d 行：仓库「%s」创建失败：%w", row, name, e)
			}
		} else if err != nil {
			return err
		}
	}

	var loc model.Location
	if locName == "" {
		if l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请填写仓位", row)
		}
		if err := tx.First(&loc, l.LocationID).Error; err != nil {
			return fmt.Errorf("第 %d 行：仓位(ID %d)不存在，请重新填写仓位", row, l.LocationID)
		}
	} else {
		err := tx.Where("warehouse_id = ? AND name = ?", wh.ID, locName).Order("id asc").First(&loc).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// 同名仓位已经挂在别的仓库下时不能悄悄复用，否则库存会对到错误仓库
			var other model.Location
			if e := tx.Where("name = ? AND warehouse_id <> ?", locName, wh.ID).First(&other).Error; e == nil {
				var otherWh model.Warehouse
				_ = tx.Select("name").First(&otherWh, other.WarehouseID).Error
				return fmt.Errorf("第 %d 行：仓位「%s」已属于仓库「%s」，请核对仓库是否填错", row, locName, otherWh.Name)
			}
			code, e := NextDocCode(tx, "mdm_location", "CW")
			if e != nil {
				return e
			}
			loc = model.Location{Code: code, Name: locName, WarehouseID: wh.ID, Type: inferLocationType(locName), Remark: "生产入库单手填自动创建"}
			if e := tx.Create(&loc).Error; e != nil {
				return fmt.Errorf("第 %d 行：仓位「%s」创建失败：%w", row, locName, e)
			}
		} else if err != nil {
			return err
		}
	}

	l.WarehouseID, l.LocationID = wh.ID, loc.ID
	l.WarehouseName, l.LocationName = wh.Name, loc.Name
	return tx.Model(&model.MfgInboundLine{}).Where("id = ?", l.ID).Updates(map[string]any{
		"warehouse_id":   l.WarehouseID,
		"location_id":    l.LocationID,
		"warehouse_name": l.WarehouseName,
		"location_name":  l.LocationName,
	}).Error
}

// inferWarehouseType 手填仓库没有类型时按名称猜一个，猜不到就留空。
func inferWarehouseType(name string) string {
	switch {
	case strings.Contains(name, "原料"):
		return "原料仓"
	case strings.Contains(name, "辅料"):
		return "辅料仓"
	case strings.Contains(name, "成品"):
		return "成品仓"
	}
	return ""
}

// inferLocationType 手填仓位没有类型时按名称猜一个：带「罐」的算罐区，其余算堆场。
func inferLocationType(name string) string {
	if strings.Contains(name, "罐") {
		return model.LocationTank
	}
	return model.LocationArea
}

// UnpostMfgInbound 生产入库弃审：冲回成品库存
func UnpostMfgInbound(tx *gorm.DB, h *model.MfgInbound, operator string) error {
	var lines []model.MfgInboundLine
	if err := tx.Where("inbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for i, l := range lines {
		// 审核时已把手填名称解析成 ID；历史单据的 ID 也在。没有 ID 就无法定位冲回哪笔库存。
		if l.WarehouseID == 0 || l.LocationID == 0 {
			return fmt.Errorf("第 %d 行缺少仓库/仓位，无法冲回库存", i+1)
		}
		if err := checkStockAt(tx, l.MaterialID, l.WarehouseID, l.LocationID, l.BatchNo, l.Qty); err != nil {
			return fmt.Errorf("批号「%s」的成品已出库，无法弃审：%w", l.BatchNo, err)
		}
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizMfgIn,
			SourceType: "mfgInbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	if h.OrderID > 0 {
		return updateOrderYield(tx, h.OrderID, 0)
	}
	return nil
}

// updateOrderYield 重算订单的合格产出与收率。
//
// 收率 = 合格产出 / 投料总量。投料总量取已审核投料单的合计。
// 用重算而不是累加：弃审、改单、补单都能自己修正回来。
func updateOrderYield(tx *gorm.DB, orderID uint, _ float64) error {
	// 合格产出 = 所有已审核生产入库单的合计
	outQty, err := auditedInboundQty(tx, orderID)
	if err != nil {
		return err
	}

	// 投料总量 = 所有已审核投料单的合计
	var feed struct{ Qty float64 }
	if err := tx.Table("mfg_feeding_line AS l").
		Select("COALESCE(SUM(l.actual_qty),0) AS qty").
		Joins("JOIN mfg_feeding AS h ON h.id = l.feeding_id AND h.deleted_at IS NULL").
		Where("h.order_id = ? AND h.status = ?", orderID, model.DocAudited).
		Scan(&feed).Error; err != nil {
		return err
	}

	yield := 0.0
	if feed.Qty > 0 {
		yield = roundN(outQty/feed.Qty, 4)
	}
	if err := tx.Model(&model.MfgWorkOrder{}).Where("id = ?", orderID).Updates(map[string]any{
		"output_qty": roundN(outQty, 4),
		"yield_rate": yield,
	}).Error; err != nil {
		return err
	}
	// 产出变了要重算业务状态：
	// 入库审核后「报工满+有入库」可能刚好成立，弃审后又该退回进行中。
	return refreshOrderProgress(tx, orderID, "")
}

// ================= 销售 =================

// PrepareSalOrder 销售订单校验
func PrepareSalOrder(c *gin.Context, h *model.SalOrder, lines *[]model.SalOrderLine) error {
	if h.CustomerID == 0 {
		return fmt.Errorf("请选择客户")
	}
	if h.OrderDate == "" {
		h.OrderDate = time.Now().Format("2006-01-02")
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行销售明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：数量必须大于 0", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
		l.Amount = roundN(l.Qty*l.Price, 2)
		l.ShippedQty = 0
	}
	return nil
}

// PrepareSalNotice 发货通知单校验
func PrepareSalNotice(c *gin.Context, h *model.SalDeliveryNotice, lines *[]model.SalDeliveryNoticeLine) error {
	if h.CustomerID == 0 {
		return fmt.Errorf("请选择客户")
	}
	if h.NoticeDate == "" {
		h.NoticeDate = time.Now().Format("2006-01-02")
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行发货明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：数量必须大于 0", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
	}
	return nil
}

// PrepareSalOutbound 销售出库单校验
func PrepareSalOutbound(c *gin.Context, h *model.SalOutbound, lines *[]model.SalOutboundLine) error {
	if h.CustomerID == 0 {
		return fmt.Errorf("请选择客户")
	}
	if h.OutDate == "" {
		h.OutDate = time.Now().Format("2006-01-02")
	}
	if len(*lines) == 0 {
		return fmt.Errorf("请至少添加一行出库明细")
	}
	for i := range *lines {
		l := &(*lines)[i]
		if l.MaterialID == 0 {
			return fmt.Errorf("第 %d 行：请选择物料", i+1)
		}
		if l.Qty <= 0 {
			return fmt.Errorf("第 %d 行：数量必须大于 0", i+1)
		}
		if l.WarehouseID == 0 || l.LocationID == 0 {
			return fmt.Errorf("第 %d 行：请选择仓库和仓位", i+1)
		}
		if l.BatchNo == "" {
			return fmt.Errorf("第 %d 行：请指定批号（化工出库必须可追溯）", i+1)
		}
		if l.Unit == "" {
			l.Unit = MaterialUnit(global.GVA_DB, l.MaterialID)
		}
		l.Amount = roundN(l.Qty*l.Price, 2)
	}
	return nil
}

// PrepareSalReturn 销售退货校验
func PrepareSalReturn(c *gin.Context, h *model.SalReturn, lines *[]model.SalReturnLine) error {
	if h.CustomerID == 0 {
		return fmt.Errorf("请选择客户")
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
			return fmt.Errorf("第 %d 行：数量必须大于 0", i+1)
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

// PostSalOutbound 销售出库审核：按批次出库 + 回写订单已发货量
func PostSalOutbound(tx *gorm.DB, h *model.SalOutbound, operator string) error {
	var lines []model.SalOutboundLine
	if err := tx.Where("outbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	if len(lines) == 0 {
		return fmt.Errorf("出库单没有明细")
	}
	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizSalOut,
			SourceType: "salOutbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行出库失败：%w", l.ID, err)
		}
	}
	if h.OrderID > 0 {
		return addShippedQty(tx, h.OrderID, lines)
	}
	return nil
}

// UnpostSalOutbound 销售出库弃审：货退回仓库
func UnpostSalOutbound(tx *gorm.DB, h *model.SalOutbound, operator string) error {
	var lines []model.SalOutboundLine
	if err := tx.Where("outbound_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockOut, BizType: model.StockBizSalOut,
			SourceType: "salOutbound", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	if h.OrderID > 0 {
		return subShippedQty(tx, h.OrderID, lines)
	}
	return nil
}

func addShippedQty(tx *gorm.DB, orderID uint, lines []model.SalOutboundLine) error {
	byMat := map[uint]float64{}
	for _, l := range lines {
		byMat[l.MaterialID] += l.Qty
	}
	var orderLines []model.SalOrderLine
	if err := tx.Where("order_id = ?", orderID).Find(&orderLines).Error; err != nil {
		return err
	}
	for i := range orderLines {
		if add, ok := byMat[orderLines[i].MaterialID]; ok {
			if err := tx.Model(&model.SalOrderLine{}).Where("id = ?", orderLines[i].ID).
				Update("shipped_qty", roundN(orderLines[i].ShippedQty+add, 4)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func subShippedQty(tx *gorm.DB, orderID uint, lines []model.SalOutboundLine) error {
	byMat := map[uint]float64{}
	for _, l := range lines {
		byMat[l.MaterialID] += l.Qty
	}
	var orderLines []model.SalOrderLine
	if err := tx.Where("order_id = ?", orderID).Find(&orderLines).Error; err != nil {
		return err
	}
	for i := range orderLines {
		if sub, ok := byMat[orderLines[i].MaterialID]; ok {
			nv := roundN(orderLines[i].ShippedQty-sub, 4)
			if nv < 0 {
				nv = 0
			}
			if err := tx.Model(&model.SalOrderLine{}).Where("id = ?", orderLines[i].ID).
				Update("shipped_qty", nv).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// PostSalReturn 销售退货审核：货回仓库
func PostSalReturn(tx *gorm.DB, h *model.SalReturn, operator string) error {
	var lines []model.SalReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := ApplyStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizSalReturn,
			SourceType: "salReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行退货入库失败：%w", l.ID, err)
		}
	}
	return nil
}

// UnpostSalReturn 销售退货弃审
func UnpostSalReturn(tx *gorm.DB, h *model.SalReturn, operator string) error {
	var lines []model.SalReturnLine
	if err := tx.Where("return_id = ?", h.ID).Find(&lines).Error; err != nil {
		return err
	}
	for _, l := range lines {
		if err := RevertStock(tx, stockMove{
			MaterialID: l.MaterialID, WarehouseID: l.WarehouseID, LocationID: l.LocationID,
			BatchNo: l.BatchNo, Qty: l.Qty, Unit: l.Unit,
			Direction: model.StockIn, BizType: model.StockBizSalReturn,
			SourceType: "salReturn", SourceID: h.ID, SourceCode: h.Code,
			Operator: operator,
		}); err != nil {
			return fmt.Errorf("第 %d 行冲回失败：%w", l.ID, err)
		}
	}
	return nil
}

// ================= 销售下推 =================

// SalOrderRemainRow 销售订单未发货明细
type SalOrderRemainRow struct {
	LineID     uint    `json:"lineId"`
	MaterialID uint    `json:"materialId"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Unit       string  `json:"unit"`
	OrderQty   float64 `json:"orderQty"`
	ShippedQty float64 `json:"shippedQty"`
	RemainQty  float64 `json:"remainQty"`
	Price      float64 `json:"price"`
}

// SalOrderRemain 查销售订单未发货明细
func SalOrderRemain(orderID uint) ([]SalOrderRemainRow, error) {
	var lines []model.SalOrderLine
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

	out := make([]SalOrderRemainRow, 0, len(lines))
	for _, l := range lines {
		remain := roundN(l.Qty-l.ShippedQty, 4)
		if remain <= 0 {
			continue
		}
		m := idx[l.MaterialID]
		out = append(out, SalOrderRemainRow{
			LineID: l.ID, MaterialID: l.MaterialID,
			Code: m.Code, Name: m.Name, Unit: l.Unit,
			OrderQty: l.Qty, ShippedQty: l.ShippedQty, RemainQty: remain,
			Price: l.Price,
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("该订单已全部发货，没有可下推的量")
	}
	return out, nil
}

// PushSalNotice 销售订单 → 发货通知单
func PushSalNotice(orderID uint, operator string) (*model.SalDeliveryNotice, error) {
	var notice *model.SalDeliveryNotice

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var order model.SalOrder
		if e := tx.First(&order, orderID).Error; e != nil {
			return fmt.Errorf("销售订单不存在")
		}
		if order.Status != model.DocAudited {
			return fmt.Errorf("订单未审核，请先审核再下推")
		}

		rows, e := SalOrderRemain(orderID)
		if e != nil {
			return e
		}

		code, e := NextDocCode(tx, "sal_delivery_notice", "FHTZ")
		if e != nil {
			return e
		}
		var cust model.Customer
		_ = tx.Select("id", "address").First(&cust, order.CustomerID).Error

		n := &model.SalDeliveryNotice{
			DocFields:   model.DocFields{Code: code, Status: model.DocPending},
			CustomerID:  order.CustomerID,
			OrderID:     order.ID,
			NoticeDate:  time.Now().Format("2006-01-02"),
			DeliverDate: time.Now().Format("2006-01-02"),
			Address:     cust.Address,
			Remark:      fmt.Sprintf("由销售订单 %s 下推，操作人 %s", order.Code, operator),
		}
		if e = tx.Create(n).Error; e != nil {
			return e
		}

		lines := make([]model.SalDeliveryNoticeLine, 0, len(rows))
		for _, r := range rows {
			lines = append(lines, model.SalDeliveryNoticeLine{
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

// PushSalOutbound 发货通知单 → 销售出库单。
// 批号和仓位留空由库管填：出哪一批货，通知单上定不了。
func PushSalOutbound(noticeID uint, operator string) (*model.SalOutbound, error) {
	var out *model.SalOutbound

	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var notice model.SalDeliveryNotice
		if e := tx.First(&notice, noticeID).Error; e != nil {
			return fmt.Errorf("发货通知单不存在")
		}
		if notice.Status != model.DocAudited {
			return fmt.Errorf("通知单未审核，请先审核再下推")
		}

		var nLines []model.SalDeliveryNoticeLine
		if e := tx.Where("notice_id = ?", noticeID).Find(&nLines).Error; e != nil {
			return e
		}
		if len(nLines) == 0 {
			return fmt.Errorf("通知单没有明细")
		}

		code, e := NextDocCode(tx, "sal_outbound", "XSCK")
		if e != nil {
			return e
		}
		o := &model.SalOutbound{
			DocFields:  model.DocFields{Code: code, Status: model.DocPending},
			CustomerID: notice.CustomerID,
			NoticeID:   notice.ID,
			OrderID:    notice.OrderID,
			OutDate:    time.Now().Format("2006-01-02"),
			Logistics:  notice.Logistics,
			Remark:     fmt.Sprintf("由发货通知单 %s 下推，操作人 %s", notice.Code, operator),
		}
		if e = tx.Create(o).Error; e != nil {
			return e
		}

		priceByMat := map[uint]float64{}
		if notice.OrderID > 0 {
			var ol []model.SalOrderLine
			if e := tx.Select("material_id", "price").Where("order_id = ?", notice.OrderID).
				Find(&ol).Error; e == nil {
				for _, l := range ol {
					priceByMat[l.MaterialID] = l.Price
				}
			}
		}

		lines := make([]model.SalOutboundLine, 0, len(nLines))
		for _, nl := range nLines {
			price := priceByMat[nl.MaterialID]
			lines = append(lines, model.SalOutboundLine{
				OutboundID: o.ID, MaterialID: nl.MaterialID,
				Qty: nl.Qty, Unit: nl.Unit, BatchNo: nl.BatchNo,
				Price: price, Amount: roundN(nl.Qty*price, 2),
			})
		}
		if e = tx.CreateInBatches(lines, 100).Error; e != nil {
			return e
		}
		out = o
		return nil
	})
	return out, err
}
