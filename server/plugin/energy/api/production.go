package api

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 生产（化工批次）与销售的路由。
// 单据部分全部交给 docModule，这里只写业务差异。

func mfgChemRoutes() []Route {
	routes := []Route{}
	routes = append(routes, requisitionRoutes()...)
	routes = append(routes, feedingRoutes()...)
	routes = append(routes, mfgInboundRoutes()...)
	routes = append(routes, byproductRoutes()...)
	return routes
}

// ---- 领料单 ----

// requisitionRoutes 领料单。审核只登记实领量、回写工单领料状态，不扣库存
// （库存由投料单审核扣减），所以没有事务外的库存冲回逻辑。
func requisitionRoutes() []Route {
	return docModule[model.MfgRequisition, model.MfgRequisitionLine](
		docOpts[model.MfgRequisition, model.MfgRequisitionLine]{
			path:       "mfgRequisition",
			title:      "领料单",
			table:      "mfg_requisition",
			lineTable:  "mfg_requisition_line",
			lineFK:     "requisition_id",
			codePrefix: "LL",
			docOf:      func(h *model.MfgRequisition) model.DocHeader { return h },
			setLineFK:  func(l *model.MfgRequisitionLine, id uint) { l.RequisitionID = id },
			prepare:    service.PrepareRequisition,
			// 领料单按领料日期倒序，最新领料记录排在最前
			order: "req_date desc, id desc",
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "batch_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("orderId"); v != "" {
					db = db.Where("order_id = ?", v)
				}
				return dateRange(db, c, "req_date")
			},
			onAudit: func(_ *gin.Context, tx *gorm.DB, h *model.MfgRequisition) error {
				return service.PostRequisition(tx, h)
			},
			onUnaudit: func(_ *gin.Context, tx *gorm.DB, h *model.MfgRequisition) error {
				return service.UnpostRequisition(tx, h)
			},
			// 领料单不扣库存，别回「已过账」/「库存已反冲」让人误会
			auditMsg:   "审核成功，已登记领料量",
			unauditMsg: "弃审成功",
		})
}

// ---- 投料单 ----

func feedingRoutes() []Route {
	return docModule[model.MfgFeeding, model.MfgFeedingLine](
		docOpts[model.MfgFeeding, model.MfgFeedingLine]{
			path:       "mfgFeeding",
			title:      "投料单",
			table:      "mfg_feeding",
			lineTable:  "mfg_feeding_line",
			lineFK:     "feeding_id",
			codePrefix: "TL",
			docOf:      func(h *model.MfgFeeding) model.DocHeader { return h },
			setLineFK:  func(l *model.MfgFeedingLine, id uint) { l.FeedingID = id },
			prepare:    service.PrepareFeeding,
			// 投料单按投料日期倒序，最新投料记录排在最前
			order: "feed_date desc, id desc",
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "batch_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("orderId"); v != "" {
					db = db.Where("order_id = ?", v)
				}
				return dateRange(db, c, "feed_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgFeeding) error {
				return service.PostFeeding(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgFeeding) error {
				return service.UnpostFeeding(tx, h, getUserName(c))
			},
		})
}

// ---- 生产入库单 ----

func mfgInboundRoutes() []Route {
	return docModule[model.MfgInbound, model.MfgInboundLine](
		docOpts[model.MfgInbound, model.MfgInboundLine]{
			path:       "mfgInbound",
			title:      "生产入库单",
			table:      "mfg_inbound",
			lineTable:  "mfg_inbound_line",
			lineFK:     "inbound_id",
			codePrefix: "SCRK",
			docOf:      func(h *model.MfgInbound) model.DocHeader { return h },
			setLineFK:  func(l *model.MfgInboundLine, id uint) { l.InboundID = id },
			prepare:    service.PrepareMfgInbound,
			// 生产入库单按入库日期倒序，最新入库记录排在最前
			order: "inbound_date desc, id desc",
			afterPrepare: func(h *model.MfgInbound, lines []model.MfgInboundLine) {
				var qty float64
				for _, l := range lines {
					qty += l.Qty
				}
				h.TotalQty = qty
			},
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("orderId"); v != "" {
					db = db.Where("order_id = ?", v)
				}
				return dateRange(db, c, "inbound_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgInbound) error {
				return service.PostMfgInbound(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.MfgInbound) error {
				return service.UnpostMfgInbound(tx, h, getUserName(c))
			},
		})
}

// ---- 联副产品：单表 CRUD，量小没必要走单据 ----

func byproductRoutes() []Route {
	return crudModule[model.MfgByproduct](crudOpts[model.MfgByproduct]{
		path:  "mfgByproduct",
		title: "联副产品",
		prepare: func(c *gin.Context, b *model.MfgByproduct) error {
			if b.OrderID == 0 {
				return fmt.Errorf("请选择生产订单")
			}
			if b.MaterialID == 0 {
				return fmt.Errorf("请选择副产品")
			}
			if b.Qty <= 0 {
				return fmt.Errorf("数量必须大于 0")
			}
			if b.Unit == "" {
				b.Unit = service.MaterialUnit(global.GVA_DB, b.MaterialID)
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			if v := c.Query("orderId"); v != "" {
				db = db.Where("order_id = ?", v)
			}
			return applyEq(db, c, "batchNo", "batch_no")
		},
	})
}

// ================= 销售 =================

func salRoutes() []Route {
	routes := []Route{}
	routes = append(routes, salOrderRoutes()...)
	routes = append(routes, salNoticeRoutes()...)
	routes = append(routes, salOutboundRoutes()...)
	routes = append(routes, salReturnRoutes()...)
	routes = append(routes,
		route("销售订单", "salOrder/pushNotice", "POST", "下推发货通知单", pushSalNoticeHandler),
		route("发货通知单", "salDeliveryNotice/pushOutbound", "POST", "下推销售出库单", pushSalOutboundHandler),
		route("销售订单", "salOrder/remain", "GET", "订单未发货量", salOrderRemainHandler),
	)
	return routes
}

func salOrderRoutes() []Route {
	return docModule[model.SalOrder, model.SalOrderLine](
		docOpts[model.SalOrder, model.SalOrderLine]{
			path:       "salOrder",
			title:      "销售订单",
			table:      "sal_order",
			lineTable:  "sal_order_line",
			lineFK:     "order_id",
			codePrefix: "XSDD",
			docOf:      func(h *model.SalOrder) model.DocHeader { return h },
			setLineFK:  func(l *model.SalOrderLine, id uint) { l.OrderID = id },
			prepare:    service.PrepareSalOrder,
			afterPrepare: func(h *model.SalOrder, lines []model.SalOrderLine) {
				var qty, amt float64
				for _, l := range lines {
					qty += l.Qty
					amt += l.Amount
				}
				h.TotalQty, h.TotalAmount = qty, amt
			},
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "contract_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("customerId"); v != "" {
					db = db.Where("customer_id = ?", v)
				}
				return dateRange(db, c, "order_date")
			},
		})
}

func salNoticeRoutes() []Route {
	return docModule[model.SalDeliveryNotice, model.SalDeliveryNoticeLine](
		docOpts[model.SalDeliveryNotice, model.SalDeliveryNoticeLine]{
			path:       "salDeliveryNotice",
			title:      "发货通知单",
			table:      "sal_delivery_notice",
			lineTable:  "sal_delivery_notice_line",
			lineFK:     "notice_id",
			codePrefix: "FHTZ",
			docOf:      func(h *model.SalDeliveryNotice) model.DocHeader { return h },
			setLineFK:  func(l *model.SalDeliveryNoticeLine, id uint) { l.NoticeID = id },
			prepare:    service.PrepareSalNotice,
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("customerId"); v != "" {
					db = db.Where("customer_id = ?", v)
				}
				return dateRange(db, c, "notice_date")
			},
		})
}

func salOutboundRoutes() []Route {
	return docModule[model.SalOutbound, model.SalOutboundLine](
		docOpts[model.SalOutbound, model.SalOutboundLine]{
			path:       "salOutbound",
			title:      "销售出库单",
			table:      "sal_outbound",
			lineTable:  "sal_outbound_line",
			lineFK:     "outbound_id",
			codePrefix: "XSCK",
			docOf:      func(h *model.SalOutbound) model.DocHeader { return h },
			setLineFK:  func(l *model.SalOutboundLine, id uint) { l.OutboundID = id },
			prepare:    service.PrepareSalOutbound,
			afterPrepare: func(h *model.SalOutbound, lines []model.SalOutboundLine) {
				var qty float64
				for _, l := range lines {
					qty += l.Qty
				}
				h.TotalQty = qty
			},
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("customerId"); v != "" {
					db = db.Where("customer_id = ?", v)
				}
				return dateRange(db, c, "out_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.SalOutbound) error {
				return service.PostSalOutbound(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.SalOutbound) error {
				return service.UnpostSalOutbound(tx, h, getUserName(c))
			},
		})
}

func salReturnRoutes() []Route {
	return docModule[model.SalReturn, model.SalReturnLine](
		docOpts[model.SalReturn, model.SalReturnLine]{
			path:       "salReturn",
			title:      "销售退货单",
			table:      "sal_return",
			lineTable:  "sal_return_line",
			lineFK:     "return_id",
			codePrefix: "XSTH",
			docOf:      func(h *model.SalReturn) model.DocHeader { return h },
			setLineFK:  func(l *model.SalReturnLine, id uint) { l.ReturnID = id },
			prepare:    service.PrepareSalReturn,
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code")
				db = applyEq(db, c, "status", "status")
				return dateRange(db, c, "return_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.SalReturn) error {
				return service.PostSalReturn(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.SalReturn) error {
				return service.UnpostSalReturn(tx, h, getUserName(c))
			},
		})
}

// ---- 销售下推 ----

func pushSalNoticeHandler(c *gin.Context) {
	var req pushReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定销售订单")
		return
	}
	notice, err := service.PushSalNotice(req.ID, getUserName(c))
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"id": notice.ID, "code": notice.Code}, "已生成发货通知单 "+notice.Code)
}

func pushSalOutboundHandler(c *gin.Context) {
	var req pushReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定发货通知单")
		return
	}
	out, err := service.PushSalOutbound(req.ID, getUserName(c))
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"id": out.ID, "code": out.Code}, "已生成销售出库单 "+out.Code)
}

func salOrderRemainHandler(c *gin.Context) {
	id, ok := reqID(c, "id")
	if !ok {
		return
	}
	rows, err := service.SalOrderRemain(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, rows)
}
