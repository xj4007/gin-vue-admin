package api

import (
	"fmt"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 生产域接口。产品/计划/工单是标准 CRUD，报工因为要累加工单进度，单独写。

func mfgRoutes() []Route {
	routes := []Route{}
	routes = append(routes, mfgProductRoutes()...)
	routes = append(routes, mfgPlanRoutes()...)
	routes = append(routes, mfgWorkOrderRoutes()...)
	routes = append(routes, mfgReportRoutes()...)
	return routes
}

// ---- 产品主数据 ----

func mfgProductRoutes() []Route {
	return crudModule[model.MfgProduct](crudOpts[model.MfgProduct]{
		path:  "mfgProduct",
		title: "产品",
		prepare: func(c *gin.Context, m *model.MfgProduct) error {
			return service.PrepareProduct(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name", "code", "spec")
			db = applyEq(db, c, "category", "category")
			return db
		},
	})
}

// ---- 生产计划 ----

func mfgPlanRoutes() []Route {
	routes := crudModule[model.MfgPlan](crudOpts[model.MfgPlan]{
		path:   "mfgPlan",
		title:  "生产计划",
		scoped: true,
		// 计划列表按计划开始日倒序：最近要排产/正在执行的计划排在最前
		order: "start_date desc, id desc",
		prepare: func(c *gin.Context, m *model.MfgPlan) error {
			return service.PreparePlan(c, m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			// 每次查列表前先按工单执行情况刷新计划状态：
			// 工单全部「已完成 + 完全入库」→ 计划「已完成」；
			// 入库/报工被弃审后，计划自动退回「已下达」。
			if err := service.RefreshPlanStatuses(); err != nil {
				global.GVA_LOG.Error("刷新生产计划状态失败", zap.Error(err))
			}
			db = applyKeyword(db, c.Query("keyword"), "code")
			db = applyEq(db, c, "status", "status")
			if v := c.Query("productId"); v != "" {
				db = db.Where("product_id = ?", v)
			}
			db = dateRange(db, c, "start_date")
			return db
		},
	})
	// 新增弹框支持一次勾选多个产品，落库时一个产品一张计划。
	// 通用 create 一次只能写一条，所以单独开一个批量入口。
	routes = append(routes, route("生产计划", "mfgPlan/batchCreate", "POST", "批量新建生产计划", batchCreatePlanHandler))
	return routes
}

type batchPlanItemReq struct {
	ProductID uint    `json:"productId"`
	PlanQty   float64 `json:"planQty"`
}

type batchPlanReq struct {
	Products  []batchPlanItemReq `json:"products"`
	StartDate string             `json:"startDate"`
	EndDate   string             `json:"endDate"`
	DeptID    uint               `json:"deptId"`
	Status    string             `json:"status"`
	Remark    string             `json:"remark"`
}

func batchCreatePlanHandler(c *gin.Context) {
	var req batchPlanReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	items := make([]service.PlanBatchItem, 0, len(req.Products))
	for _, p := range req.Products {
		items = append(items, service.PlanBatchItem{ProductID: p.ProductID, PlanQty: p.PlanQty})
	}
	plans, err := service.BatchCreatePlans(service.PlanBatchInput{
		Products:  items,
		StartDate: req.StartDate,
		EndDate:   req.EndDate,
		DeptID:    req.DeptID,
		Status:    req.Status,
		Remark:    req.Remark,
	})
	if err != nil {
		responseFailMsg(c, err.Error())
		return
	}
	codes := make([]string, 0, len(plans))
	for _, p := range plans {
		codes = append(codes, p.Code)
	}
	response.OkWithDetailed(gin.H{"count": len(plans), "codes": codes},
		fmt.Sprintf("已创建 %d 张生产计划", len(plans)), c)
}

// ---- 生产工单 ----

func mfgWorkOrderRoutes() []Route {
	return crudModule[model.MfgWorkOrder](crudOpts[model.MfgWorkOrder]{
		path:   "mfgWorkOrder",
		title:  "生产工单",
		scoped: true,
		prepare: func(c *gin.Context, m *model.MfgWorkOrder) error {
			return service.PrepareWorkOrder(c, m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "team", "plan_code")
			db = applyEq(db, c, "status", "status")
			db = applyEq(db, c, "inboundStatus", "inbound_status")
			if v := c.Query("productId"); v != "" {
				db = db.Where("product_id = ?", v)
			}
			if v := c.Query("planId"); v != "" {
				db = db.Where("plan_id = ?", v)
			}
			if v := c.Query("planCode"); v != "" {
				db = db.Where("plan_code LIKE ?", "%"+v+"%")
			}
			if v := c.Query("batchNo"); v != "" {
				db = db.Where("batch_no = ?", v)
			}
			db = dateRange(db, c, "start_date")
			return db
		},
	})
}

// ---- 完工报工 ----
// 不支持编辑：改错了删掉重录，避免累计值反复回滚出错。

func mfgReportRoutes() []Route {
	const t = "报工"
	return []Route{
		route(t, "mfgReport/list", "GET", "分页查询报工", func(c *gin.Context) {
			page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
			pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
			list, total, err := service.CrudListOrdered[model.MfgReport](page, pageSize, func(db *gorm.DB) *gorm.DB {
				if v := c.Query("workOrderId"); v != "" {
					db = db.Where("work_order_id = ?", v)
				}
				if v := c.Query("operator"); v != "" {
					db = db.Where("operator LIKE ?", "%"+v+"%")
				}
				db = dateRange(db, c, "report_date")
				return db
			}, nil, "report_date desc, id desc")
			if err != nil {
				global.GVA_LOG.Error("获取报工列表失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(response.PageResult{
				List: list, Total: total, Page: page, PageSize: pageSize,
			}, "获取成功", c)
		}),
		route(t, "mfgReport/find", "GET", "按ID查询报工", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			m, err := service.CrudFind[model.MfgReport](id)
			if err != nil {
				global.GVA_LOG.Error("查询报工失败", zap.Error(err))
				response.FailWithMessage("查询失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"reData": m}, "查询成功", c)
		}),
		route(t, "mfgReport/create", "POST", "新建报工", func(c *gin.Context) {
			var m model.MfgReport
			if err := c.ShouldBindJSON(&m); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.PrepareReport(c, &m); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.CreateReport(&m); err != nil {
				global.GVA_LOG.Error("创建报工失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("报工成功，工单进度已更新", c)
		}),
		route(t, "mfgReport/delete", "DELETE", "删除报工", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			if err := service.DeleteReport(id); err != nil {
				global.GVA_LOG.Error("删除报工失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("已删除，工单进度已重算", c)
		}),
		route(t, "mfgReport/deleteByIds", "DELETE", "批量删除报工", func(c *gin.Context) {
			raw := c.QueryArray("IDs[]")
			ids := make([]uint, 0, len(raw))
			for _, s := range raw {
				v, err := strconv.Atoi(s)
				if err != nil || v <= 0 {
					response.FailWithMessage("ID 不合法", c)
					return
				}
				ids = append(ids, uint(v))
			}
			if len(ids) == 0 {
				response.FailWithMessage("请选择要删除的报工", c)
				return
			}
			for _, id := range ids {
				if err := service.DeleteReport(id); err != nil {
					global.GVA_LOG.Error("批量删除报工失败", zap.Error(err), zap.Uint("id", id))
					response.FailWithMessage(err.Error(), c)
					return
				}
			}
			response.OkWithMessage("已删除，工单进度已重算", c)
		}),
	}
}

// ---- 流程串联：计划→工单、报工→检验 ----

func flowRoutes() []Route {
	return []Route{
		route("生产计划", "mfgPlan/progress", "GET", "计划执行情况", planProgressHandler),
		route("生产计划", "mfgPlan/genOrders", "POST", "下达为工单", genOrderHandler),
		route("完工报工", "mfgReport/genInspection", "POST", "生成完工检验", genInspectionHandler),
		route("生产工单", "mfgWorkOrder/inspections", "POST", "工单检验汇总", orderInspectionHandler),
	}
}

// planProgressHandler 计划已下达多少、还能不能再下达。
func planProgressHandler(c *gin.Context) {
	id := parseUintQuery(c, "id")
	if id == 0 {
		response.FailWithMessage("缺少计划 id", c)
		return
	}
	data, err := service.GetPlanProgress(id)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

type genOrderReq struct {
	ID       uint    `json:"id"`
	Qty      float64 `json:"qty"`      // 可选：本次下达数量，不填默认剩余全部
	TeamID   uint    `json:"teamId"`   // 必填：班组决定批号后缀和产量归属
	DeviceID uint    `json:"deviceId"` // 可选：主反应釜
	DeptID   uint    `json:"deptId"`   // 可选：默认取计划上的车间
}

// genOrderHandler 把计划未下达的部分生成一张工单。
// 批号由后端按规则自动生成，用户只需要选班组（和设备）。
func genOrderHandler(c *gin.Context) {
	var req genOrderReq
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		response.FailWithMessage("请指定计划", c)
		return
	}
	if req.TeamID == 0 {
		response.FailWithMessage("请选择班组（班组决定批号后缀）", c)
		return
	}
	order, err := service.GenerateOrderFromPlan(
		req.ID, req.TeamID, req.DeviceID, req.DeptID, req.Qty, getUserName(c))
	if err != nil {
		global.GVA_LOG.Error("下达工单失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{
		"id": order.ID, "code": order.Code, "batchNo": order.BatchNo,
	}, "已生成工单 "+order.Code+"，批号 "+order.BatchNo, c)
}

type genInspectionReq struct {
	WorkOrderID uint `json:"workOrderId"`
}

// genInspectionHandler 按工单已报工良品数生成完工检验单。
func genInspectionHandler(c *gin.Context) {
	var req genInspectionReq
	if err := c.ShouldBindJSON(&req); err != nil || req.WorkOrderID == 0 {
		response.FailWithMessage("请指定工单", c)
		return
	}
	insp, err := service.GenerateInspectionFromOrder(req.WorkOrderID, getUserName(c))
	if err != nil {
		global.GVA_LOG.Error("生成完工检验失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(insp, "已生成检验单 "+insp.Code, c)
}

type orderIDsReq struct {
	IDs []uint `json:"ids"`
}

// orderInspectionHandler 批量查工单检验汇总（工单列表上的质量列用）。
func orderInspectionHandler(c *gin.Context) {
	var req orderIDsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数错误", c)
		return
	}
	data, err := service.GetInspectionSummary(req.IDs)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

// parseUintQuery 取 query 里的无符号整数，解析失败返回 0
func parseUintQuery(c *gin.Context, key string) uint {
	v, err := strconv.ParseUint(c.Query(key), 10, 64)
	if err != nil {
		return 0
	}
	return uint(v)
}
