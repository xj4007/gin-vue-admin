package api

import (
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 采购管理：采购订单 → 收料通知单 → 采购入库单 → 退货。
//
// 四条单据都用 docModule 的通用实现，这里只写业务差异：
// 明细外键怎么设、审核时怎么过账、下推时下一条单据怎么生成。

func purRoutes() []Route {
	routes := []Route{}
	routes = append(routes, purOrderRoutes()...)
	routes = append(routes, purNoticeRoutes()...)
	routes = append(routes, purInboundRoutes()...)
	routes = append(routes, purReturnRoutes()...)
	// 下推：三种单据之间的转换
	routes = append(routes,
		route("采购订单", "purOrder/pushNotice", "POST", "下推收料通知单", pushNoticeHandler),
		route("收料通知单", "purReceiptNotice/pushInbound", "POST", "下推采购入库单", pushInboundHandler),
		route("采购订单", "purOrder/remain", "GET", "订单未收货量", orderRemainHandler),
	)
	return routes
}

// ---- 采购订单 ----

func purOrderRoutes() []Route {
	return docModule[model.PurOrder, model.PurOrderLine](docOpts[model.PurOrder, model.PurOrderLine]{
		path:       "purOrder",
		title:      "采购订单",
		table:      "pur_order",
		lineTable:  "pur_order_line",
		lineFK:     "order_id",
		codePrefix: "CGDD",
		docOf:      func(h *model.PurOrder) model.DocHeader { return h },
		setLineFK:  func(l *model.PurOrderLine, id uint) { l.OrderID = id },
		prepare:    service.PreparePurOrder,
		afterPrepare: func(h *model.PurOrder, lines []model.PurOrderLine) {
			var qty, amount float64
			for _, l := range lines {
				qty += l.Qty
				amount += l.Amount
			}
			h.TotalQty = qty
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "contract_no")
			db = applyEq(db, c, "status", "status")
			if v := c.Query("supplierId"); v != "" {
				db = db.Where("supplier_id = ?", v)
			}
			return dateRange(db, c, "order_date")
		},
	})
}

// ---- 收料通知单 ----

func purNoticeRoutes() []Route {
	return docModule[model.PurReceiptNotice, model.PurReceiptNoticeLine](
		docOpts[model.PurReceiptNotice, model.PurReceiptNoticeLine]{
			path:       "purReceiptNotice",
			title:      "收料通知单",
			table:      "pur_receipt_notice",
			lineTable:  "pur_receipt_notice_line",
			lineFK:     "notice_id",
			codePrefix: "SLTZ",
			docOf:      func(h *model.PurReceiptNotice) model.DocHeader { return h },
			setLineFK:  func(l *model.PurReceiptNoticeLine, id uint) { l.NoticeID = id },
			prepare:    service.PreparePurNotice,
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "contract_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("supplierId"); v != "" {
					db = db.Where("supplier_id = ?", v)
				}
				return dateRange(db, c, "notice_date")
			},
		})
}

// ---- 采购入库单 ----

func purInboundRoutes() []Route {
	return docModule[model.PurInbound, model.PurInboundLine](
		docOpts[model.PurInbound, model.PurInboundLine]{
			path:       "purInbound",
			title:      "采购入库单",
			table:      "pur_inbound",
			lineTable:  "pur_inbound_line",
			lineFK:     "inbound_id",
			codePrefix: "CGRK",
			docOf:      func(h *model.PurInbound) model.DocHeader { return h },
			setLineFK:  func(l *model.PurInboundLine, id uint) { l.InboundID = id },
			prepare:    service.PreparePurInbound,
			afterPrepare: func(h *model.PurInbound, lines []model.PurInboundLine) {
				var qty float64
				for _, l := range lines {
					qty += l.Qty
				}
				h.TotalQty = qty
			},
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code", "contract_no")
				db = applyEq(db, c, "status", "status")
				if v := c.Query("supplierId"); v != "" {
					db = db.Where("supplier_id = ?", v)
				}
				return dateRange(db, c, "inbound_date")
			},
			// 审核 → 入库过账。这是整条采购线真正产生库存的那一步。
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.PurInbound) error {
				return service.PostPurInbound(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.PurInbound) error {
				return service.UnpostPurInbound(tx, h, getUserName(c))
			},
		})
}

// ---- 采购退货单 ----

func purReturnRoutes() []Route {
	return docModule[model.PurReturn, model.PurReturnLine](
		docOpts[model.PurReturn, model.PurReturnLine]{
			path:       "purReturn",
			title:      "采购退货单",
			table:      "pur_return",
			lineTable:  "pur_return_line",
			lineFK:     "return_id",
			codePrefix: "CGTH",
			docOf:      func(h *model.PurReturn) model.DocHeader { return h },
			setLineFK:  func(l *model.PurReturnLine, id uint) { l.ReturnID = id },
			prepare:    service.PreparePurReturn,
			filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
				db = applyKeyword(db, c.Query("keyword"), "code")
				db = applyEq(db, c, "status", "status")
				return dateRange(db, c, "return_date")
			},
			onAudit: func(c *gin.Context, tx *gorm.DB, h *model.PurReturn) error {
				return service.PostPurReturn(tx, h, getUserName(c))
			},
			onUnaudit: func(c *gin.Context, tx *gorm.DB, h *model.PurReturn) error {
				return service.UnpostPurReturn(tx, h, getUserName(c))
			},
		})
}

// ---- 下推 ----

type pushReq struct {
	ID uint `json:"id"`
}

// pushNoticeHandler 采购订单 → 收料通知单。
// 只把「还没收完的量」带过去，避免重复收料。
func pushNoticeHandler(c *gin.Context) {
	var req pushReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定采购订单")
		return
	}
	notice, err := service.PushPurNotice(req.ID, getUserName(c))
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"id": notice.ID, "code": notice.Code}, "已生成收料通知单 "+notice.Code)
}

// pushInboundHandler 收料通知单 → 采购入库单
func pushInboundHandler(c *gin.Context) {
	var req pushReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定收料通知单")
		return
	}
	inbound, err := service.PushPurInbound(req.ID, getUserName(c))
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"id": inbound.ID, "code": inbound.Code}, "已生成采购入库单 "+inbound.Code)
}

// orderRemainHandler 查订单每行还剩多少没收，给下推前确认用
func orderRemainHandler(c *gin.Context) {
	id, ok := reqID(c, "id")
	if !ok {
		return
	}
	rows, err := service.PurOrderRemain(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, rows)
}

// 避免 fmt 未使用（本文件预留错误拼装）
var _ = fmt.Sprintf
