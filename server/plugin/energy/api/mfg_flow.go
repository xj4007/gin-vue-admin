package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 工单驱动流程的接口：启动 / 领料状态 / 送检 / 退料单。
//
// 对齐金蝶：生产工单的【操作】列上挂着
//   启动 / 领料 / 报工 / 送检 / 入库
// 每个按钮点完只做一件事，状态在列表上一眼可见。

func mfgFlowRoutes() []Route {
	routes := []Route{}
	routes = append(routes, mfgReturnRoutes()...)
	routes = append(routes,
		route("生产工单", "mfgWorkOrder/start", "POST", "启动工单", startOrderHandler),
		route("生产工单", "mfgWorkOrder/recalcFeed", "POST", "重算领料状态", recalcFeedHandler),
		route("生产工单", "mfgWorkOrder/feedDemand", "GET", "配方原料需求量", feedDemandHandler),
		// 领料单/投料单从工单跳过来时，按配方把明细一次性带出
		route("生产工单", "mfgWorkOrder/feedLines", "GET", "按配方算领料明细", feedLinesHandler),
		// 送检/入库跳转到对方页面时，先把能算的字段一次带出
		route("生产工单", "mfgWorkOrder/inspectPrefill", "GET", "成品检验单预填值", inspectPrefillHandler),
		route("生产工单", "mfgWorkOrder/inboundPrefill", "GET", "生产入库单预填值", inboundPrefillHandler),
	)
	return routes
}

// ---- 退料单 ----

func mfgReturnRoutes() []Route {
	return docModule[model.MfgReturn, model.MfgReturnLine](
		docOpts[model.MfgReturn, model.MfgReturnLine]{
			path:       "mfgReturn",
			title:      "退料单",
			table:      "mfg_return",
			lineTable:  "mfg_return_line",
			lineFK:     "return_id",
			codePrefix: "TLTH",
			docOf:      func(h *model.MfgReturn) model.DocHeader { return h },
			setLineFK:  func(l *model.MfgReturnLine, id uint) { l.ReturnID = id },
			prepare: func(c *gin.Context, h *model.MfgReturn, lines *[]model.MfgReturnLine) error {
				return service.PrepareMfgReturn(c, h, lines)
			},
			afterPrepare: func(h *model.MfgReturn, lines []model.MfgReturnLine) {
				var qty float64
				for _, l := range lines {
					qty += l.Qty
				}
				h.TotalQty = qty
			},
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "batch_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("orderId"); v != "" {
					db = db.Where("order_id = ?", v)
				}
				return dateRange(db, c, "return_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgReturn) error {
				return service.PostMfgReturn(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgReturn) error {
				return service.UnpostMfgReturn(tx, h, getUserName(c))
			},
		})
}

// ---- 工单动作 ----

// startOrderHandler 启动工单：待生产 → 进行中
func startOrderHandler(c *gin.Context) {
	var req struct {
		ID uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定工单")
		return
	}
	if err := service.StartOrder(req.ID); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "工单已启动，可以进行领料和报工")
}

// recalcFeedHandler 手工重算领料状态（领料单数据被外部改动时兜底用）
func recalcFeedHandler(c *gin.Context) {
	var req struct {
		ID uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定工单")
		return
	}
	if err := service.RecalcFeedStatus(global.GVA_DB, req.ID); err != nil {
		responseFail(c, err)
		return
	}
	responseOkMsg(c, "领料状态已重算")
}

// feedDemandHandler 查该工单按配方算出的原料需求量，领料时给用户做参考
func feedDemandHandler(c *gin.Context) {
	id, ok := reqID(c, "orderId")
	if !ok {
		return
	}
	var o model.MfgWorkOrder
	if err := global.GVA_DB.First(&o, id).Error; err != nil {
		responseFailMsg(c, "工单不存在")
		return
	}
	demand := service.FeedDemand(global.GVA_DB, o)
	responseOkData(c, gin.H{
		"orderId": o.ID, "batchNo": o.BatchNo,
		"planQty": o.PlanQty, "demand": demand,
	}, "获取成功")
}

// feedLinesHandler 按工单的配方 × 计划产量算出领料明细。
//
// 领料单和投料单新建时都调它：前端一次拿到物料信息、默认仓库/仓位、
// 剩余库存和理论用量，用户只需要改实际领多少。
func feedLinesHandler(c *gin.Context) {
	id, ok := reqID(c, "orderId")
	if !ok {
		return
	}
	var o model.MfgWorkOrder
	if err := global.GVA_DB.First(&o, id).Error; err != nil {
		responseFailMsg(c, "工单不存在")
		return
	}
	lines, err := service.OrderFeedLines(global.GVA_DB, o)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{
		"orderId":   o.ID,
		"orderCode": o.Code,
		"batchNo":   o.BatchNo,
		"planQty":   o.PlanQty,
		"productId": o.ProductID,
		"lines":     lines,
	}, "获取成功")
}

// inspectPrefillHandler 工单「送检」跳转到成品检验单新增页时，带出检验单默认值。
func inspectPrefillHandler(c *gin.Context) {
	id, ok := reqID(c, "orderId")
	if !ok {
		return
	}
	d, err := service.BuildInspectPrefill(global.GVA_DB, id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, d, "获取成功")
}

// inboundPrefillHandler 工单「入库」跳转到生产入库单新增页时，带出成品和默认入库量。
func inboundPrefillHandler(c *gin.Context) {
	id, ok := reqID(c, "orderId")
	if !ok {
		return
	}
	d, err := service.BuildInboundPrefill(global.GVA_DB, id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, d, "获取成功")
}
