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

// 设备域接口：状态切换、状态流水、维保计划/记录、维修单、预测性维护规则、驾驶舱。

func devRoutes() []Route {
	routes := []Route{}
	routes = append(routes, devStatusRoutes()...)
	routes = append(routes, devMaintainPlanRoutes()...)
	routes = append(routes, devMaintainRecordRoutes()...)
	routes = append(routes, devRepairRoutes()...)
	routes = append(routes, devPredictRoutes()...)
	routes = append(routes, devCheckItemRoutes()...)
	return routes
}

// applyDeviceType 按「设备类型」筛选设备域单据。
// 维保计划/维保记录/维修单都只存 device_id，设备类型是设备台账的属性，
// 所以用 IN 子查询让设备台账说了算，不在业务表里冗余一份会随台账变更失真的副本。
func applyDeviceType(db *gorm.DB, c *gin.Context) *gorm.DB {
	deviceType := c.Query("deviceType")
	if deviceType == "" {
		return db
	}
	devices := global.GVA_DB.Model(&model.Device{}).Select("id").Where("device_type = ?", deviceType)
	return db.Where("device_id IN (?)", devices)
}

// ---- 状态切换与流水 ----

func devStatusRoutes() []Route {
	return []Route{
		route("设备状态", "dev/switchStatus", "POST", "人工切换设备状态", func(c *gin.Context) {
			var req struct {
				DeviceID uint   `json:"deviceId"`
				Status   string `json:"status"`
				Remark   string `json:"remark"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.SwitchDeviceStatus(req.DeviceID, req.Status, getUserName(c), req.Remark); err != nil {
				global.GVA_LOG.Error("切换设备状态失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("状态已切换", c)
		}),
		route("设备状态", "devStatusLog/list", "GET", "分页查询状态流水", func(c *gin.Context) {
			page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
			pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
			list, total, err := service.CrudList[model.DevStatusLog](page, pageSize, func(db *gorm.DB) *gorm.DB {
				if v := c.Query("deviceId"); v != "" {
					db = db.Where("device_id = ?", v)
				}
				db = applyEq(db, c, "toStatus", "to_status")
				db = dateRange(db, c, "substr(changed_at, 1, 10)")
				return db
			}, nil)
			if err != nil {
				global.GVA_LOG.Error("获取状态流水失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(response.PageResult{
				List: list, Total: total, Page: page, PageSize: pageSize,
			}, "获取成功", c)
		}),
	}
}

// ---- 维保计划 ----

func devMaintainPlanRoutes() []Route {
	routes := crudModule[model.DevMaintainPlan](crudOpts[model.DevMaintainPlan]{
		path:  "devMaintainPlan",
		title: "维保计划",
		prepare: func(c *gin.Context, m *model.DevMaintainPlan) error {
			return service.PrepareMaintainPlan(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			// 每次查列表前先把到期状态刷新：已到期/逾期的计划自动回到「待执行」，
			// 上次执行过且未到期的计划自动变「已执行」。
			if err := service.RefreshMaintainPlanStatuses(); err != nil {
				global.GVA_LOG.Error("刷新维保计划状态失败", zap.Error(err))
			}
			db = applyKeyword(db, c.Query("keyword"), "code", "name")
			if v := c.Query("deviceId"); v != "" {
				db = db.Where("device_id = ?", v)
			}
			db = applyDeviceType(db, c)
			if v := c.Query("deptId"); v != "" {
				db = db.Where("dept_id = ?", v)
			}
			db = applyEq(db, c, "status", "status")
			// dueDays>0 表示查未来 N 天内到期（含已逾期）
			if v := c.Query("dueDays"); v != "" {
				if d, e := strconv.Atoi(v); e == nil && d > 0 {
					db = db.Where("next_date <> '' AND next_date <= ?", service.DueDateLimit(d))
				}
			}
			return db
		},
	})
	routes = append(routes,
		route("维保计划", "devMaintainPlan/items", "GET", "查询维保计划检查项", func(c *gin.Context) {
			id := parseUintQuery(c, "planId")
			if id == 0 {
				response.FailWithMessage("缺少计划ID", c)
				return
			}
			items, err := service.GetMaintainPlanItems(id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, items)
		}),
		route("维保计划", "devMaintainPlan/saveItems", "POST", "保存维保计划检查项", func(c *gin.Context) {
			var req struct {
				PlanID uint                        `json:"planId"`
				Items  []model.DevMaintainPlanItem `json:"items"`
			}
			if err := c.ShouldBindJSON(&req); err != nil || req.PlanID == 0 {
				responseFailMsg(c, "参数错误：缺少维保计划")
				return
			}
			if err := service.SaveMaintainPlanItems(req.PlanID, req.Items); err != nil {
				responseFail(c, err)
				return
			}
			responseOkMsg(c, "检查项明细已保存")
		}),
	)
	return routes
}

// ---- 维保记录 ----

func devMaintainRecordRoutes() []Route {
	const t = "维保记录"
	return []Route{
		route(t, "devMaintainRecord/list", "GET", "分页查询维保记录", func(c *gin.Context) {
			page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
			pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
			list, total, err := service.CrudListOrdered[model.DevMaintainRecord](page, pageSize, func(db *gorm.DB) *gorm.DB {
				if v := c.Query("deviceId"); v != "" {
					db = db.Where("device_id = ?", v)
				}
				db = applyDeviceType(db, c)
				if v := c.Query("planId"); v != "" {
					db = db.Where("plan_id = ?", v)
				}
				db = dateRange(db, c, "execute_date")
				return db
			}, nil, "execute_date desc, id desc")
			if err != nil {
				global.GVA_LOG.Error("获取维保记录失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(response.PageResult{
				List: list, Total: total, Page: page, PageSize: pageSize,
			}, "获取成功", c)
		}),
		route(t, "devMaintainRecord/create", "POST", "登记维保执行", func(c *gin.Context) {
			var m model.DevMaintainRecord
			if err := c.ShouldBindJSON(&m); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.ExecuteMaintain(&m); err != nil {
				global.GVA_LOG.Error("登记维保失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(gin.H{"id": m.ID}, "已登记，计划下次到期日已顺延", c)
		}),
		route(t, "devMaintainRecord/delete", "DELETE", "删除维保记录", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			if err := service.DeleteMaintainRecord(id); err != nil {
				global.GVA_LOG.Error("删除维保记录失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("已删除，计划到期日已重算", c)
		}),
		route(t, "devMaintainRecord/items", "GET", "查询维保记录检查项结果", func(c *gin.Context) {
			id := parseUintQuery(c, "recordId")
			if id == 0 {
				response.FailWithMessage("缺少记录ID", c)
				return
			}
			items, err := service.GetMaintainRecordItems(id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, items)
		}),
		route(t, "devMaintainRecord/saveItems", "POST", "保存维保记录检查项结果", func(c *gin.Context) {
			var req struct {
				RecordID uint                          `json:"recordId"`
				Items    []model.DevMaintainRecordItem `json:"items"`
			}
			if err := c.ShouldBindJSON(&req); err != nil || req.RecordID == 0 {
				responseFailMsg(c, "参数错误：缺少维保记录")
				return
			}
			if err := service.SaveMaintainRecordItems(req.RecordID, req.Items); err != nil {
				responseFail(c, err)
				return
			}
			responseOkMsg(c, "检查项结果已保存")
		}),
	}
}

// ---- 维保检查项主数据 ----

func devCheckItemRoutes() []Route {
	return crudModule[model.DevCheckItem](crudOpts[model.DevCheckItem]{
		path:  "devCheckItem",
		title: "检查项",
		prepare: func(c *gin.Context, m *model.DevCheckItem) error {
			if m.Name == "" {
				return fmt.Errorf("检查项名称不能为空")
			}
			return nil
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			return applyKeyword(db, c.Query("keyword"), "name", "standard_value", "unit")
		},
	})
}

// ---- 维修单 ----

func devRepairRoutes() []Route {
	return crudModule[model.DevRepairOrder](crudOpts[model.DevRepairOrder]{
		path:  "devRepair",
		title: "维修单",
		prepare: func(c *gin.Context, m *model.DevRepairOrder) error {
			return service.PrepareRepairOrder(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "fault_desc", "fault_type")
			if v := c.Query("deviceId"); v != "" {
				db = db.Where("device_id = ?", v)
			}
			db = applyDeviceType(db, c)
			db = applyEq(db, c, "status", "status")
			db = dateRange(db, c, "substr(report_at, 1, 10)")
			return db
		},
	})
}

// ---- 预测性维护规则 ----

func devPredictRoutes() []Route {
	routes := crudModule[model.DevPredictRule](crudOpts[model.DevPredictRule]{
		path:  "devPredictRule",
		title: "预测性维护规则",
		prepare: func(c *gin.Context, m *model.DevPredictRule) error {
			return service.PreparePredictRule(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name")
			db = applyEq(db, c, "ruleType", "rule_type")
			return db
		},
	})
	routes = append(routes,
		route("预测性维护规则", "devPredict/scan", "GET", "评估预测性维护规则", func(c *gin.Context) {
			hits, err := service.ScanPredictRules()
			if err != nil {
				global.GVA_LOG.Error("扫描预测性维护规则失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(gin.H{"hits": hits, "total": len(hits)}, "扫描完成", c)
		}),
	)
	return routes
}
