package api

import (
	"fmt"
	"reflect"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 通用单据模块：表头 + 明细行 + 单据号 + 审核/弃审。
//
// 为什么要有这个：甲方截图里的各种单据（采购订单、收料通知单、采购入库单、
// 生产入库单、发货通知单…）结构完全一样——表头一堆字段，下面挂明细行，
// 走「新建 → 审核（过账）→ 弃审（反冲）」的流程。
// 给每种单据各写一套 handler 会产生大量复制品，改一处要改十处。
//
// 用法：docModule[PurOrder, PurOrderLine](docOpts{...})，
// 每种单据只写「业务差异」：明细外键怎么设、审核时怎么过账。

type docOpts[H any, L any] struct {
	path       string // 路由段，如 "purOrder"
	title      string // 中文名，用于权限分组与报错
	table      string // 表头表名，如 "pur_order"
	lineTable  string // 明细表名，如 "pur_order_line"
	lineFK     string // 明细表指向表头的列名，如 "order_id"
	codePrefix string // 单据号前缀，如 "CGDD"

	docOf     func(*H) model.DocHeader
	setLineFK func(*L, uint)

	// prepare 校验表头+明细。错误信息直接回给用户，要写成人话。
	prepare func(c *gin.Context, h *H, lines *[]L) error
	// filter 列表搜索条件
	filter func(db *gorm.DB, c *gin.Context) *gorm.DB
	// order 列表默认排序。空=id desc；单据列表按业务日期倒序，最新单据排在最前。
	order string
	// afterPrepare 表头算完以后补总数（合计数量、合计金额）
	afterPrepare func(h *H, lines []L)
	// onAudit 审核后置：过账。必须用传入的 tx，不能摸 global.GVA_DB——
	// 否则「改单据状态」和「过账」落在两个连接上，事务回滚时库存却已经动了。
	onAudit func(c *gin.Context, tx *gorm.DB, h *H) error
	// onUnaudit 弃审前置：反冲。要能把 onAudit 做的事撤干净。
	onUnaudit func(c *gin.Context, tx *gorm.DB, h *H) error
	// auditMsg / unauditMsg 自定义审核提示。默认是「审核成功，已过账」，
	// 领料单这类不扣库存的单据要覆盖，否则用户以为库存动了。
	auditMsg   string
	unauditMsg string
}

func docModule[H any, L any](o docOpts[H, L]) []Route {
	routes := []Route{}
	base := o.path

	// 校验类错误原样回给用户（都是人话），数据库错误记日志避免透表名
	fail := func(c *gin.Context, action string, err error) {
		global.GVA_LOG.Error(o.title+action+"失败", zap.Error(err))
		response.FailWithMessage(action+"失败："+err.Error(), c)
	}
	parseID := func(c *gin.Context) (uint, bool) {
		v, err := strconv.Atoi(c.Query("ID"))
		if err != nil || v <= 0 {
			response.FailWithMessage("ID 不合法", c)
			return 0, false
		}
		return uint(v), true
	}

	// 请求体：表头 + 明细一起提交，一次事务写完
	type docReq struct {
		Header H   `json:"header"`
		Lines  []L `json:"lines"`
	}

	// ---- 新建 ----
	routes = append(routes, route(o.title, base+"/create", "POST", "新建"+o.title, func(c *gin.Context) {
		var req docReq
		if err := c.ShouldBindJSON(&req); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		if o.prepare != nil {
			if err := o.prepare(c, &req.Header, &req.Lines); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
		}
		if o.afterPrepare != nil {
			o.afterPrepare(&req.Header, req.Lines)
		}

		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			doc := o.docOf(&req.Header)
			if doc.DocFieldsPtr().Code == "" {
				code, e := service.NextDocCode(tx, o.table, o.codePrefix)
				if e != nil {
					return e
				}
				doc.DocFieldsPtr().Code = code
			}
			if doc.DocFieldsPtr().Status == "" {
				doc.DocFieldsPtr().Status = model.DocPending
			}
			if e := tx.Create(&req.Header).Error; e != nil {
				return e
			}
			return saveLines(tx, o, &req.Header, req.Lines)
		})
		if err != nil {
			fail(c, "创建", err)
			return
		}
		code := o.docOf(&req.Header).DocFieldsPtr().Code
		response.OkWithDetailed(gin.H{"code": code}, "已生成单据 "+code, c)
	}))

	// ---- 更新：只允许改待审核的单据 ----
	routes = append(routes, route(o.title, base+"/update", "PUT", "更新"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var req docReq
		if err := c.ShouldBindJSON(&req); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		if o.prepare != nil {
			if err := o.prepare(c, &req.Header, &req.Lines); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
		}
		if o.afterPrepare != nil {
			o.afterPrepare(&req.Header, req.Lines)
		}

		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			var cur H
			if e := tx.First(&cur, id).Error; e != nil {
				return errNotFound
			}
			curDoc := o.docOf(&cur).DocFieldsPtr()
			if e := service.DeleteGuard(curDoc.Status); e != nil {
				return e
			}
			// 单据号和状态由系统维护，不信任前端传值
			newDoc := o.docOf(&req.Header).DocFieldsPtr()
			newDoc.Code = curDoc.Code
			newDoc.Status = curDoc.Status

			// Select("*") 才能把 0 值也写进去（普通 Updates 会跳过零值，
			// 导致清空某个数值字段时更新不生效）
			if e := tx.Model(&cur).Select("*").
				Omit("id", "created_at", "deleted_at").
				Updates(&req.Header).Error; e != nil {
				return e
			}
			// 明细整批替换：单据明细没有独立生命周期，改一次就是全量重写。
			// 这里用 cur 而不是 req.Header：前端不传表头 ID，req.Header.ID 恒为 0，
			// 直接拿它写明细会报「表头ID为空」。
			if e := tx.Exec("DELETE FROM "+o.lineTable+" WHERE "+o.lineFK+" = ?", id).Error; e != nil {
				return e
			}
			return saveLines(tx, o, &cur, req.Lines)
		})
		if err != nil {
			fail(c, "更新", err)
			return
		}
		response.OkWithMessage("更新成功", c)
	}))

	// ---- 删除（连带明细）----
	routes = append(routes, route(o.title, base+"/delete", "DELETE", "删除"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			var cur H
			if e := tx.First(&cur, id).Error; e != nil {
				return errNotFound
			}
			if e := service.DeleteGuard(o.docOf(&cur).DocFieldsPtr().Status); e != nil {
				return e
			}
			if e := tx.Exec("DELETE FROM "+o.lineTable+" WHERE "+o.lineFK+" = ?", id).Error; e != nil {
				return e
			}
			return tx.Delete(&cur).Error
		})
		if err != nil {
			fail(c, "删除", err)
			return
		}
		response.OkWithMessage("删除成功", c)
	}))

	// ---- 详情：表头 + 明细 ----
	routes = append(routes, route(o.title, base+"/find", "GET", "按ID查询"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var h H
		if err := global.GVA_DB.First(&h, id).Error; err != nil {
			response.FailWithMessage("单据不存在", c)
			return
		}
		var lines []L
		if err := global.GVA_DB.Table(o.lineTable).Where(o.lineFK+" = ?", id).
			Order("id asc").Find(&lines).Error; err != nil {
			fail(c, "查询明细", err)
			return
		}
		response.OkWithDetailed(gin.H{"reData": h, "lines": lines}, "查询成功", c)
	}))

	// ---- 列表 ----
	routes = append(routes, route(o.title, base+"/list", "GET", "分页查询"+o.title, func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
		if pageSize > 200 {
			pageSize = 200
		}
		db := global.GVA_DB.Model(new(H))
		if o.filter != nil {
			db = o.filter(db, c)
		}
		var total int64
		if err := db.Count(&total).Error; err != nil {
			fail(c, "统计", err)
			return
		}
		var list []H
		order := o.order
		if order == "" {
			order = "id desc"
		}
		if err := db.Order(order).Limit(pageSize).Offset((page - 1) * pageSize).
			Find(&list).Error; err != nil {
			fail(c, "获取列表", err)
			return
		}
		response.OkWithDetailed(response.PageResult{
			List: list, Total: total, Page: page, PageSize: pageSize,
		}, "获取成功", c)
	}))

	// ---- 审核：改状态 + 过账，同一事务 ----
	routes = append(routes, route(o.title, base+"/audit", "POST", "审核"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			var h H
			if e := tx.First(&h, id).Error; e != nil {
				return errNotFound
			}
			if e := service.AuditGuard(o.docOf(&h).DocFieldsPtr().Status); e != nil {
				return e
			}
			if e := tx.Model(&h).Update("status", model.DocAudited).Error; e != nil {
				return e
			}
			if o.onAudit != nil {
				return o.onAudit(c, tx, &h)
			}
			return nil
		})
		if err != nil {
			fail(c, "审核", err)
			return
		}
		msg := o.auditMsg
		if msg == "" {
			msg = "审核成功，已过账"
		}
		response.OkWithMessage(msg, c)
	}))

	// ---- 弃审：先改状态再反冲 ----
	routes = append(routes, route(o.title, base+"/unaudit", "POST", "弃审"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
			var h H
			if e := tx.First(&h, id).Error; e != nil {
				return errNotFound
			}
			if e := service.UnauditGuard(o.docOf(&h).DocFieldsPtr().Status); e != nil {
				return e
			}
			// 先把状态改回「待审核」，再做反冲。
			//
			// 顺序很重要：反冲逻辑里会重算工单产出和收率，而重算的查询条件是
			// 「该单据已审核」。如果状态还没改，自己这张单会被算进去，
			// 结果就是「弃审了但产出仍留在工单上」。
			//
			// 两种顺序在事务原子性上没有区别（失败都整体回滚），
			// 差别只在回调可见的数据，所以必须让状态先落库。
			if e := tx.Model(&h).Update("status", model.DocPending).Error; e != nil {
				return e
			}
			if o.onUnaudit != nil {
				if e := o.onUnaudit(c, tx, &h); e != nil {
					return e
				}
			}
			return nil
		})
		if err != nil {
			fail(c, "弃审", err)
			return
		}
		msg := o.unauditMsg
		if msg == "" {
			msg = "弃审成功，库存已反冲"
		}
		response.OkWithMessage(msg, c)
	}))

	return routes
}

// saveLines 把明细行挂到表头后写库。明细先清后建由调用方负责，这里只负责建。
func saveLines[H any, L any](tx *gorm.DB, o docOpts[H, L], h *H, lines []L) error {
	if len(lines) == 0 {
		return nil
	}
	id := headerID(h)
	if id == 0 {
		return errNoHeaderID
	}
	for i := range lines {
		o.setLineFK(&lines[i], id)
	}
	return tx.CreateInBatches(lines, 100).Error
}

// headerID 取表头自增 ID。
// 泛型参数 H 上访问不到字段，所有表头都内嵌 global.GVA_MODEL（含 ID），
// 所以这里用一处受控的反射取值，比给每张单据写一套存取方法省事。
func headerID[H any](h *H) uint {
	rv := reflect.Indirect(reflect.ValueOf(h))
	f := rv.FieldByName("ID")
	if !f.IsValid() || !f.CanUint() {
		return 0
	}
	return uint(f.Uint())
}

// setHeaderID 把路径上的 ID 写回请求体结构。
// 前端更新接口约定 ID 走 query（?ID=），请求体里不带 ID；
// prepare 里的「排除记录自身」唯一性校验要读模型 ID，不写回就会读到 0，
// 把这条记录自己当成重复数据拒绝掉（编辑保存必报「已存在」）。
func setHeaderID[H any](h *H, id uint) {
	rv := reflect.Indirect(reflect.ValueOf(h))
	f := rv.FieldByName("ID")
	if !f.IsValid() || !f.CanSet() || !f.CanUint() {
		return
	}
	f.SetUint(uint64(id))
}

// 通用单据模块用到的两个哨兵错误。
// 写成变量而不是每次都 fmt.Errorf，是为了让上层能按错误类型区分处理。
var (
	errNotFound   = fmt.Errorf("单据不存在")
	errNoHeaderID = fmt.Errorf("表头ID为空，无法写入明细")
)
