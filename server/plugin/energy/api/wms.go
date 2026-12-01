package api

import (
	"fmt"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 仓储管理：库存台账、库存流水、过磅单、调拨、盘点。
//
// 调拨和盘点不单独建单据表，而是直接操作库存 + 写流水。
// 理由：这两种操作在甲方那儿也就是「挪一下」「盘一下」，
// 没有审批诉求，做成单据反而多两层点击。

func wmsRoutes() []Route {
	return []Route{
		route("库存查询", "stock/list", "GET", "库存台账", stockListHandler),
		route("库存查询", "stock/summary", "GET", "物料库存汇总", stockSummaryHandler),
		route("库存查询", "stock/logs", "GET", "库存流水", stockLogsHandler),
		route("库存查询", "stock/transfer", "POST", "库存调拨", stockTransferHandler),
		route("库存查询", "stock/check", "POST", "盘点调整", stockCheckHandler),
		route("过磅管理", "weighbridge/list", "GET", "过磅单列表", weighListHandler),
		route("过磅管理", "weighbridge/create", "POST", "新建过磅单", weighCreateHandler),
		route("过磅管理", "weighbridge/delete", "DELETE", "删除过磅单", weighDeleteHandler),
	}
}

// ---- 库存 ----

// StockRow 库存台账行（带物料/仓库/仓位名称）
type StockRow struct {
	model.Stock
	MaterialCode string `json:"materialCode"`
	MaterialName string `json:"materialName"`
	Category     string `json:"category"`
	Warehouse    string `json:"warehouse"`
	Location     string `json:"location"`
}

func stockListHandler(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if pageSize > 200 {
		pageSize = 200
	}

	// 只展示有库存的行：化工厂仓位多，0 库存的行没人看
	db := global.GVA_DB.Model(&model.Stock{}).Where("qty > 0")
	if v := c.Query("materialId"); v != "" {
		db = db.Where("material_id = ?", v)
	}
	if v := c.Query("warehouseId"); v != "" {
		db = db.Where("warehouse_id = ?", v)
	}
	if v := c.Query("batchNo"); v != "" {
		db = db.Where("batch_no LIKE ?", "%"+v+"%")
	}
	if kw := c.Query("keyword"); kw != "" {
		// 关键字要匹配物料名，先查出物料 ID
		ids := service.MaterialIDsByKeyword(kw)
		if len(ids) == 0 {
			response.OkWithDetailed(response.PageResult{List: []StockRow{}, Total: 0, Page: page, PageSize: pageSize}, "获取成功", c)
			return
		}
		db = db.Where("material_id IN ?", ids)
	}

	var total int64
	if err := db.Count(&total).Error; err != nil {
		responseFail(c, err)
		return
	}
	var list []model.Stock
	if err := db.Order("material_id asc, batch_no asc").Limit(pageSize).
		Offset((page - 1) * pageSize).Find(&list).Error; err != nil {
		responseFail(c, err)
		return
	}

	rows, err := service.DecorateStock(list)
	if err != nil {
		responseFail(c, err)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List: rows, Total: total, Page: page, PageSize: pageSize,
	}, "获取成功", c)
}

// StockSummaryRow 按物料合并的库存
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

func stockSummaryHandler(c *gin.Context) {
	list, err := service.StockSummary(c.Query("category"))
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, list)
}

func stockLogsHandler(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if pageSize > 200 {
		pageSize = 200
	}

	db := global.GVA_DB.Model(&model.StockLog{})
	if v := c.Query("materialId"); v != "" {
		db = db.Where("material_id = ?", v)
	}
	if v := c.Query("batchNo"); v != "" {
		db = db.Where("batch_no = ?", v)
	}
	if v := c.Query("bizType"); v != "" {
		db = db.Where("biz_type = ?", v)
	}
	if v := c.Query("sourceCode"); v != "" {
		db = db.Where("source_code = ?", v)
	}
	db = dateRange(db, c, "created_at")

	var total int64
	if err := db.Count(&total).Error; err != nil {
		responseFail(c, err)
		return
	}
	var list []model.StockLog
	if err := db.Order("id desc").Limit(pageSize).Offset((page - 1) * pageSize).
		Find(&list).Error; err != nil {
		responseFail(c, err)
		return
	}
	rows, err := service.DecorateStockLogs(list)
	if err != nil {
		responseFail(c, err)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List: rows, Total: total, Page: page, PageSize: pageSize,
	}, "获取成功", c)
}

func stockTransferHandler(c *gin.Context) {
	var req service.TransferReq
	if err := c.ShouldBindJSON(&req); err != nil {
		responseFailMsg(c, err.Error())
		return
	}
	if err := service.TransferStock(req, getUserName(c)); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "调拨完成")
}

func stockCheckHandler(c *gin.Context) {
	var req service.CheckReq
	if err := c.ShouldBindJSON(&req); err != nil {
		responseFailMsg(c, err.Error())
		return
	}
	diff, err := service.CheckStock(req, getUserName(c))
	if err != nil {
		responseFail(c, err)
		return
	}
	if diff == 0 {
		responseOkMsg(c, "账实相符，无需调整")
		return
	}
	responseOkData(c, gin.H{"diff": diff}, "盘点调整完成，差异 "+strconv.FormatFloat(diff, 'f', 4, 64))
}

// ---- 过磅 ----

func weighListHandler(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	if pageSize > 200 {
		pageSize = 200
	}
	db := global.GVA_DB.Model(&model.Weighbridge{})
	if v := c.Query("supplierId"); v != "" {
		db = db.Where("supplier_id = ?", v)
	}
	if v := c.Query("materialId"); v != "" {
		db = db.Where("material_id = ?", v)
	}
	if v := c.Query("keyword"); v != "" {
		db = applyKeyword(db, v, "weigh_no", "vehicle_no")
	}
	db = dateRange(db, c, "weigh_date")

	var total int64
	if err := db.Count(&total).Error; err != nil {
		responseFail(c, err)
		return
	}
	var list []model.Weighbridge
	if err := db.Order("id desc").Limit(pageSize).Offset((page - 1) * pageSize).
		Find(&list).Error; err != nil {
		responseFail(c, err)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List: list, Total: total, Page: page, PageSize: pageSize,
	}, "获取成功", c)
}

func weighCreateHandler(c *gin.Context) {
	var w model.Weighbridge
	if err := c.ShouldBindJSON(&w); err != nil {
		responseFailMsg(c, err.Error())
		return
	}
	if err := service.CreateWeighbridge(&w, getUserName(c)); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "磅单已保存，磅号 "+w.WeighNo)
}

func weighDeleteHandler(c *gin.Context) {
	id, ok := reqIDFormQuery(c)
	if !ok {
		return
	}
	if err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		// 已经关联入库单的磅单不能删：删了磅差就查不到了
		var w model.Weighbridge
		if err := tx.First(&w, id).Error; err != nil {
			return err
		}
		if w.InboundID > 0 {
			return errWeighLinked
		}
		return tx.Delete(&w).Error
	}); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "删除成功")
}

// 本文件用到的哨兵错误与小工具
var errWeighLinked = fmt.Errorf("该磅单已关联入库单，不能删除")

// reqIDFormQuery 从 query 取 ID，失败时写回错误
func reqIDFormQuery(c *gin.Context) (uint, bool) {
	id, err := strconv.Atoi(c.Query("ID"))
	if err != nil || id <= 0 {
		responseFailMsg(c, "ID 不合法")
		return 0, false
	}
	return uint(id), true
}
