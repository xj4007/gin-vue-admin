package service

import (
	"fmt"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"gorm.io/gorm"
)

// 仓储业务逻辑：库存装饰、汇总、调拨、盘点、过磅。

// StockView 库存台账的展示行
type StockView struct {
	model.Stock
	MaterialCode string `json:"materialCode"`
	MaterialName string `json:"materialName"`
	Category     string `json:"category"`
	Warehouse    string `json:"warehouse"`
	Location     string `json:"location"`
}

// DecorateStock 给库存行补上物料名、仓库名、仓位名。
// 一次批量查维表，避免前端每行发一个请求。
func DecorateStock(list []model.Stock) ([]StockView, error) {
	out := make([]StockView, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}

	matIDs := make([]uint, 0, len(list))
	whIDs := make([]uint, 0, len(list))
	locIDs := make([]uint, 0, len(list))
	for _, s := range list {
		matIDs = append(matIDs, s.MaterialID)
		whIDs = append(whIDs, s.WarehouseID)
		locIDs = append(locIDs, s.LocationID)
	}

	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name", "category").
		Where("id IN ?", matIDs).Find(&mats).Error; err != nil {
		return nil, err
	}
	var whs []model.Warehouse
	if err := global.GVA_DB.Select("id", "name").Where("id IN ?", whIDs).Find(&whs).Error; err != nil {
		return nil, err
	}
	var locs []model.Location
	if err := global.GVA_DB.Select("id", "name").Where("id IN ?", locIDs).Find(&locs).Error; err != nil {
		return nil, err
	}

	matIdx := map[uint]model.Material{}
	for _, m := range mats {
		matIdx[m.ID] = m
	}
	whIdx := map[uint]string{}
	for _, w := range whs {
		whIdx[w.ID] = w.Name
	}
	locIdx := map[uint]string{}
	for _, l := range locs {
		locIdx[l.ID] = l.Name
	}

	for _, s := range list {
		m := matIdx[s.MaterialID]
		out = append(out, StockView{
			Stock: s, MaterialCode: m.Code, MaterialName: m.Name,
			Category: m.Category, Warehouse: whIdx[s.WarehouseID], Location: locIdx[s.LocationID],
		})
	}
	return out, nil
}

// StockLogView 库存流水展示行
type StockLogView struct {
	model.StockLog
	MaterialCode string `json:"materialCode"`
	MaterialName string `json:"materialName"`
	Warehouse    string `json:"warehouse"`
	Location     string `json:"location"`
}

// DecorateStockLogs 给流水补物料名
func DecorateStockLogs(list []model.StockLog) ([]StockLogView, error) {
	out := make([]StockLogView, 0, len(list))
	if len(list) == 0 {
		return out, nil
	}
	matIDs := make([]uint, 0, len(list))
	whIDs := make([]uint, 0, len(list))
	locIDs := make([]uint, 0, len(list))
	for _, s := range list {
		matIDs = append(matIDs, s.MaterialID)
		whIDs = append(whIDs, s.WarehouseID)
		locIDs = append(locIDs, s.LocationID)
	}

	var mats []model.Material
	if err := global.GVA_DB.Select("id", "code", "name").Where("id IN ?", matIDs).
		Find(&mats).Error; err != nil {
		return nil, err
	}
	var whs []model.Warehouse
	if err := global.GVA_DB.Select("id", "name").Where("id IN ?", whIDs).Find(&whs).Error; err != nil {
		return nil, err
	}
	var locs []model.Location
	if err := global.GVA_DB.Select("id", "name").Where("id IN ?", locIDs).Find(&locs).Error; err != nil {
		return nil, err
	}
	matIdx := map[uint]model.Material{}
	for _, m := range mats {
		matIdx[m.ID] = m
	}
	whIdx := map[uint]string{}
	for _, w := range whs {
		whIdx[w.ID] = w.Name
	}
	locIdx := map[uint]string{}
	for _, l := range locs {
		locIdx[l.ID] = l.Name
	}

	for _, s := range list {
		m := matIdx[s.MaterialID]
		out = append(out, StockLogView{
			StockLog: s, MaterialCode: m.Code, MaterialName: m.Name,
			Warehouse: whIdx[s.WarehouseID], Location: locIdx[s.LocationID],
		})
	}
	return out, nil
}

// MaterialIDsByKeyword 按关键字查物料 ID，供库存搜索用
func MaterialIDsByKeyword(kw string) []uint {
	var ids []uint
	like := "%" + kw + "%"
	global.GVA_DB.Model(&model.Material{}).
		Where("code LIKE ? OR name LIKE ?", like, like).Pluck("id", &ids)
	return ids
}

// StockSummary 按物料合并库存，并标出低于安全库存的
func StockSummary(category string) ([]StockSummaryRow, error) {
	db := global.GVA_DB.Model(&model.Material{}).Where("status = ?", "启用")
	if category != "" {
		db = db.Where("category = ?", category)
	}
	var mats []model.Material
	if err := db.Order("code asc").Find(&mats).Error; err != nil {
		return nil, err
	}

	// 一次查出所有物料的库存合计
	var agg []struct {
		MaterialID uint
		Qty        float64
	}
	if err := global.GVA_DB.Model(&model.Stock{}).
		Select("material_id, COALESCE(SUM(qty),0) AS qty").
		Where("qty > 0").Group("material_id").Scan(&agg).Error; err != nil {
		return nil, err
	}
	qtyByMat := make(map[uint]float64, len(agg))
	for _, a := range agg {
		qtyByMat[a.MaterialID] = a.Qty
	}

	out := make([]StockSummaryRow, 0, len(mats))
	for _, m := range mats {
		qty := roundN(qtyByMat[m.ID], 4)
		out = append(out, StockSummaryRow{
			MaterialID: m.ID, Code: m.Code, Name: m.Name,
			Category: m.Category, Spec: m.Spec, Unit: m.Unit,
			TotalQty: qty, Safety: m.SafetyStock,
			IsLow: m.SafetyStock > 0 && qty < m.SafetyStock,
		})
	}
	return out, nil
}

// StockSummaryRow 物料库存汇总
type StockSummaryRow struct {
	MaterialID uint    `json:"materialId"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Category   string  `json:"category"`
	Spec       string  `json:"spec"`
	Unit       string  `json:"unit"`
	TotalQty   float64 `json:"totalQty"`
	Safety     float64 `json:"safetyStock"`
	IsLow      bool    `json:"isLow"`
}

// TransferReq 调拨请求
type TransferReq struct {
	MaterialID uint    `json:"materialId"`
	BatchNo    string  `json:"batchNo"`
	FromWare   uint    `json:"fromWarehouseId"`
	FromLoc    uint    `json:"fromLocationId"`
	ToWare     uint    `json:"toWarehouseId"`
	ToLoc      uint    `json:"toLocationId"`
	Qty        float64 `json:"qty"`
	Remark     string  `json:"remark"`
}

// TransferStock 库存调拨：一处出、一处进，两条流水。
func TransferStock(req TransferReq, operator string) error {
	if req.MaterialID == 0 || req.Qty <= 0 {
		return fmt.Errorf("请选择物料并填写数量")
	}
	if req.FromWare == 0 || req.FromLoc == 0 || req.ToWare == 0 || req.ToLoc == 0 {
		return fmt.Errorf("请选择调出和调入的仓库仓位")
	}
	if req.FromWare == req.ToWare && req.FromLoc == req.ToLoc {
		return fmt.Errorf("调出和调入不能是同一个仓位")
	}

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		unit := MaterialUnit(tx, req.MaterialID)

		// 先出后进：先出能立刻暴露库存不足，避免出现「进来了但出不去」的半截状态
		if err := ApplyStock(tx, stockMove{
			MaterialID: req.MaterialID, WarehouseID: req.FromWare, LocationID: req.FromLoc,
			BatchNo: req.BatchNo, Qty: req.Qty, Unit: unit,
			Direction: model.StockOut, BizType: model.StockBizTransfer,
			SourceType: "transfer", Operator: operator,
		}); err != nil {
			return err
		}
		return ApplyStock(tx, stockMove{
			MaterialID: req.MaterialID, WarehouseID: req.ToWare, LocationID: req.ToLoc,
			BatchNo: req.BatchNo, Qty: req.Qty, Unit: unit,
			Direction: model.StockIn, BizType: model.StockBizTransfer,
			SourceType: "transfer", Operator: operator,
		})
	})
}

// CheckReq 盘点请求
type CheckReq struct {
	MaterialID  uint    `json:"materialId"`
	BatchNo     string  `json:"batchNo"`
	WarehouseID uint    `json:"warehouseId"`
	LocationID  uint    `json:"locationId"`
	ActualQty   float64 `json:"actualQty"`
	Remark      string  `json:"remark"`
}

// CheckStock 盘点：把账面数量调成实际数量，差额写流水。
// 返回差额（正数=盘盈，负数=盘亏）。
func CheckStock(req CheckReq, operator string) (float64, error) {
	if req.MaterialID == 0 || req.WarehouseID == 0 || req.LocationID == 0 {
		return 0, fmt.Errorf("请选择物料、仓库和仓位")
	}
	if req.ActualQty < 0 {
		return 0, fmt.Errorf("实际数量不能为负")
	}

	var diff float64
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		var st model.Stock
		err := tx.Where("material_id = ? AND warehouse_id = ? AND location_id = ? AND batch_no = ?",
			req.MaterialID, req.WarehouseID, req.LocationID, req.BatchNo).First(&st).Error
		if err == gorm.ErrRecordNotFound {
			// 账上没有但实际有货 = 纯盘盈
			diff = req.ActualQty
		} else if err != nil {
			return err
		} else {
			diff = roundN(req.ActualQty-st.Qty, 4)
		}
		if diff == 0 {
			return nil
		}

		unit := MaterialUnit(tx, req.MaterialID)
		direction := model.StockIn
		qty := diff
		if diff < 0 {
			direction = model.StockOut
			qty = -diff
		}
		return ApplyStock(tx, stockMove{
			MaterialID: req.MaterialID, WarehouseID: req.WarehouseID, LocationID: req.LocationID,
			BatchNo: req.BatchNo, Qty: qty, Unit: unit,
			Direction: direction, BizType: model.StockBizCheck,
			SourceType: "check", Operator: operator,
		})
	})
	return diff, err
}

// CreateWeighbridge 新建过磅单：自动生成磅号、算净重和磅差
func CreateWeighbridge(w *model.Weighbridge, operator string) error {
	if w.MaterialID == 0 {
		return fmt.Errorf("请选择物料")
	}
	if w.GrossWeight <= 0 {
		return fmt.Errorf("毛重必须大于 0")
	}
	if w.TareWeight < 0 {
		return fmt.Errorf("皮重不能为负")
	}
	if w.GrossWeight <= w.TareWeight {
		return fmt.Errorf("毛重必须大于皮重（毛重 %.2f ≤ 皮重 %.2f）", w.GrossWeight, w.TareWeight)
	}
	if w.WeighDate == "" {
		w.WeighDate = time.Now().Format("2006-01-02")
	}
	if w.Operator == "" {
		w.Operator = operator
	}

	// 净重和磅差由后端算：磅单给的就是毛重皮重，让人再手算一遍容易出错
	w.NetWeight = roundN(w.GrossWeight-w.TareWeight, 2)
	w.CalculateDiff()

	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		code, err := NextDocCode(tx, "wms_weighbridge", "BD")
		if err != nil {
			return err
		}
		w.WeighNo = code
		return tx.Create(w).Error
	})
}
