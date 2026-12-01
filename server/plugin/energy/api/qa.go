package api

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 质量域接口：检验项 → 检验单 → 检验明细 → SPC 分析。

func qaRoutes() []Route {
	routes := []Route{}
	routes = append(routes, qaItemRoutes()...)
	routes = append(routes, qaInspectionRoutes()...)
	routes = append(routes, qaDetailRoutes()...)
	routes = append(routes, qaSpcRoutes()...)
	routes = append(routes, qaChemRoutes()...)
	return routes
}

// ---- 化工质量：COA / 留样 / 三阶段统计 ----

func qaChemRoutes() []Route {
	routes := []Route{
		route("检验单", "qaInspection/coa", "GET", "生成COA质检报告", coaHandler),
		route("检验单", "qaInspection/confirmCoa", "POST", "确认出具COA", confirmCoaHandler),
		route("质量统计", "qa/chemStats", "GET", "化工质量统计", chemStatsHandler),
	}
	// 留样用单表 CRUD，量小不单独做页面
	routes = append(routes, crudModule[model.QaSample](crudOpts[model.QaSample]{
		path:  "qaSample",
		title: "留样",
		prepare: func(c *gin.Context, sp *model.QaSample) error {
			return service.PrepareSample(sp)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "sample_no", "batch_no")
			if v := c.Query("materialId"); v != "" {
				db = db.Where("material_id = ?", v)
			}
			return applyEq(db, c, "status", "status")
		},
	})...)
	return routes
}

func coaHandler(c *gin.Context) {
	id, ok := reqID(c, "id")
	if !ok {
		return
	}
	coa, err := service.BuildCoa(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, coa, "生成成功")
}

func confirmCoaHandler(c *gin.Context) {
	var req struct {
		ID uint `json:"id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.ID == 0 {
		responseFailMsg(c, "请指定检验单")
		return
	}
	no, err := service.ConfirmCoa(req.ID)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, gin.H{"coaNo": no}, "已出具质检报告 "+no)
}

func chemStatsHandler(c *gin.Context) {
	start := c.DefaultQuery("startDate", "")
	end := c.DefaultQuery("endDate", "")
	st, err := service.GetQaChemStats(start, end)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, st, "获取成功")
}

// ---- 检验项 ----

func qaItemRoutes() []Route {
	return crudModule[model.QaItem](crudOpts[model.QaItem]{
		path:  "qaItem",
		title: "检验项",
		prepare: func(c *gin.Context, m *model.QaItem) error {
			return service.PrepareQaItem(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name")
			db = applyEq(db, c, "stage", "stage")
			if v := c.Query("productId"); v != "" {
				db = db.Where("product_id = ?", v)
			}
			return db
		},
	})
}

// ---- 检验单 ----

func qaInspectionRoutes() []Route {
	routes := crudModule[model.QaInspection](crudOpts[model.QaInspection]{
		path:  "qaInspection",
		title: "检验单",
		// 检验单按检验日期倒序：来料/过程/成品三个阶段共用此列表，都按业务日期看最新
		order: "inspect_date desc, id desc",
		prepare: func(c *gin.Context, m *model.QaInspection) error {
			return service.PrepareInspection(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "batch_no", "supplier")
			db = applyEq(db, c, "stage", "stage")
			db = applyEq(db, c, "result", "result")
			if v := c.Query("productId"); v != "" {
				db = db.Where("product_id = ?", v)
			}
			db = dateRange(db, c, "inspect_date")
			return db
		},
	})
	// 表单联动：检验单号自动生成、批次号下拉
	routes = append(routes,
		route("检验单", "qaInspection/nextCode", "GET", "生成检验单号", func(c *gin.Context) {
			code, err := service.NextInspectionCode(c.Query("stage"))
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkData(c, gin.H{"code": code}, "获取成功")
		}),
		route("检验单", "qa/batchOptions", "GET", "批次号选项", func(c *gin.Context) {
			list, err := service.BatchOptions()
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, list)
		}),
		// 三个阶段各自的关联单据：来料←采购订单，过程←报工单（成品←工单，走 mfgWorkOrder/inspectPrefill）
		route("检验单", "qa/purchaseOptions", "GET", "采购订单选项", func(c *gin.Context) {
			list, err := service.PurOrderOptions()
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, list)
		}),
		route("检验单", "qa/purchasePrefill", "GET", "采购订单检验预填", func(c *gin.Context) {
			id, ok := reqID(c, "orderId")
			if !ok {
				return
			}
			d, err := service.BuildPurchaseInspectPrefill(global.GVA_DB, id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkData(c, d, "获取成功")
		}),
		route("检验单", "qa/reportOptions", "GET", "报工单选项", func(c *gin.Context) {
			list, err := service.ReportOptions()
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, list)
		}),
		route("检验单", "qa/reportPrefill", "GET", "报工单检验预填", func(c *gin.Context) {
			id, ok := reqID(c, "reportId")
			if !ok {
				return
			}
			d, err := service.BuildReportInspectPrefill(global.GVA_DB, id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkData(c, d, "获取成功")
		}),
	)
	return routes
}

// ---- 检验明细 ----

func qaDetailRoutes() []Route {
	const t = "检验明细"
	return []Route{
		route(t, "qaInspectionDetail/list", "GET", "查询检验明细", func(c *gin.Context) {
			id, e := strconv.Atoi(c.Query("inspectionId"))
			if e != nil || id <= 0 {
				response.FailWithMessage("inspectionId 不合法", c)
				return
			}
			list, err := service.CrudListAll[model.QaInspectionDetail](
				func(db *gorm.DB) *gorm.DB { return db.Where("inspection_id = ?", id) }, "id asc")
			if err != nil {
				global.GVA_LOG.Error("获取检验明细失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
		}),
		route(t, "qaInspectionDetail/create", "POST", "新增检验明细", func(c *gin.Context) {
			var m model.QaInspectionDetail
			if err := c.ShouldBindJSON(&m); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.AddInspectionDetail(&m); err != nil {
				global.GVA_LOG.Error("新增检验明细失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(gin.H{"judge": m.Judge}, "已录入", c)
		}),
		route(t, "qaInspectionDetail/delete", "DELETE", "删除检验明细", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			if err := service.DeleteInspectionDetail(id); err != nil {
				global.GVA_LOG.Error("删除检验明细失败", zap.Error(err))
				response.FailWithMessage("删除失败", c)
				return
			}
			response.OkWithMessage("已删除", c)
		}),
		// 新增/编辑检验单时整单提交明细：一次替换，前端不用先建单再逐条补录
		route(t, "qaInspectionDetail/saveAll", "POST", "整单保存检验明细", func(c *gin.Context) {
			var req struct {
				InspectionID uint                  `json:"inspectionId"`
				Details      []service.DetailInput `json:"details"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				responseFailMsg(c, err.Error())
				return
			}
			if req.InspectionID == 0 {
				responseFailMsg(c, "缺少检验单")
				return
			}
			if err := service.SaveInspectionDetails(global.GVA_DB, req.InspectionID, req.Details); err != nil {
				responseFail(c, err)
				return
			}
			responseOkMsg(c, "明细已保存")
		}),
		// 来料检验的物料行：一张单对应采购订单的多个物料
		route(t, "qaInspectionLine/list", "GET", "查询来料检验物料行", func(c *gin.Context) {
			id, e := strconv.Atoi(c.Query("inspectionId"))
			if e != nil || id <= 0 {
				response.FailWithMessage("inspectionId 不合法", c)
				return
			}
			list, err := service.CrudListAll[model.QaInspectionLine](
				func(db *gorm.DB) *gorm.DB { return db.Where("inspection_id = ?", id) }, "id asc")
			if err != nil {
				global.GVA_LOG.Error("获取来料检验物料行失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
		}),
		route(t, "qaInspectionLine/saveAll", "POST", "整单保存来料检验物料行", func(c *gin.Context) {
			var req struct {
				InspectionID uint                          `json:"inspectionId"`
				Lines        []service.InspectionLineInput `json:"lines"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				responseFailMsg(c, err.Error())
				return
			}
			if req.InspectionID == 0 {
				responseFailMsg(c, "缺少检验单")
				return
			}
			if err := service.SaveInspectionLines(global.GVA_DB, req.InspectionID, req.Lines); err != nil {
				responseFail(c, err)
				return
			}
			responseOkMsg(c, "物料行已保存")
		}),
	}
}

// ---- SPC ----

func qaSpcRoutes() []Route {
	return []Route{
		route("SPC", "qa/spc", "GET", "SPC控制图分析", func(c *gin.Context) {
			itemID, _ := strconv.Atoi(c.Query("itemId"))
			subgroup, _ := strconv.Atoi(c.DefaultQuery("subgroup", "5"))
			res, err := service.GetSpc(uint(itemID), c.DefaultQuery("chart", "xbar-r"), subgroup,
				c.Query("startDate"), c.Query("endDate"))
			if err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(res, "获取成功", c)
		}),
		route("SPC", "qa/statistics", "GET", "质量统计", func(c *gin.Context) {
			res, err := service.GetQaStatistics(c.Query("startDate"), c.Query("endDate"))
			if err != nil {
				global.GVA_LOG.Error("获取质量统计失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(res, "获取成功", c)
		}),
	}
}
