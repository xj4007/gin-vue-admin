package api

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

func alarmRoutes() []Route {
	routes := crudModule[model.AlarmRule](crudOpts[model.AlarmRule]{
		path:  "alarmRule",
		title: "提醒规则",
		prepare: func(c *gin.Context, m *model.AlarmRule) error {
			return service.PrepareAlarmRule(m)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "name")
			db = applyEq(db, c, "ruleType", "rule_type")
			return db
		},
	})

	routes = append(routes,
		route("提醒记录", "alarmRecord/list", "GET", "分页查询提醒记录", func(c *gin.Context) {
			page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
			pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
			list, total, err := service.CrudList[model.AlarmRecord](page, pageSize, func(db *gorm.DB) *gorm.DB {
				db = applyEq(db, c, "status", "status")
				db = applyEq(db, c, "level", "level")
				db = applyEq(db, c, "alarmType", "alarm_type")
				db = dateRange(db, c, "substr(period_desc, 1, 10)")
				return db
			}, nil)
			if err != nil {
				global.GVA_LOG.Error("获取提醒记录失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(response.PageResult{
				List: list, Total: total, Page: page, PageSize: pageSize,
			}, "获取成功", c)
		}),
		route("提醒记录", "alarmRecord/handle", "PUT", "处理提醒记录", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			var req struct {
				Status string `json:"status"`
				Remark string `json:"remark"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			by := getUserName(c)
			if err := service.HandleAlarmRecord(id, req.Status, by, req.Remark); err != nil {
				global.GVA_LOG.Error("处理提醒记录失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("处理成功", c)
		}),
		route("提醒记录", "alarmRecord/pendingCount", "GET", "待确认提醒数量", func(c *gin.Context) {
			n, err := service.AlarmPendingCount()
			if err != nil {
				global.GVA_LOG.Error("获取待确认数量失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"count": n}, "获取成功", c)
		}),
		route("提醒记录", "alarm/scan", "POST", "手动触发提醒扫描", func(c *gin.Context) {
			date := c.DefaultQuery("date", time.Now().AddDate(0, 0, -1).Format("2006-01-02"))
			res, err := service.ScanAlarms(date)
			if err != nil {
				global.GVA_LOG.Error("提醒扫描失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(res, "扫描完成", c)
		}),
	)
	return routes
}
