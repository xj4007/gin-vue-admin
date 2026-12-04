package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func dashboardRoutes() []Route {
	return []Route{
		route("工作台", "dashboard/workbench", "GET", "首页工作台", func(c *gin.Context) {
			data, err := service.GetWorkbench()
			if err != nil {
				global.GVA_LOG.Error("获取工作台数据失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(data, "获取成功", c)
		}),
		route("大屏", "dashboard/kpi", "GET", "大屏聚合数据", func(c *gin.Context) {
			// latest=1 只给大屏首次进入用：当月还没数据时回退到最近有数据的月份。
			// 首页工作台不带 latest，仍按当月统计，避免把上月数据标成「本月」。
			month := c.Query("month")
			var data *service.DashboardData
			var err error
			if c.Query("latest") == "1" {
				data, err = service.GetDashboardLatest(month)
			} else {
				data, err = service.GetDashboard(month)
			}
			if err != nil {
				global.GVA_LOG.Error("获取大屏数据失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(data, "获取成功", c)
		}),
		route("BI", "dashboard/production", "GET", "生产统计", func(c *gin.Context) {
			data, err := service.GetProductionStats(c.Query("startDate"), c.Query("endDate"))
			if err != nil {
				global.GVA_LOG.Error("获取生产统计失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(data, "获取成功", c)
		}),
		route("设备", "dashboard/device", "GET", "设备驾驶舱数据", func(c *gin.Context) {
			data, err := service.GetDeviceDashboard(c.Query("startDate"), c.Query("endDate"))
			if err != nil {
				global.GVA_LOG.Error("获取设备驾驶舱失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(data, "获取成功", c)
		}),
		route("大屏", "dashboard/map3d", "GET", "3D厂区场景数据", func(c *gin.Context) {
			data, err := service.GetPlantMap(c.Query("month"))
			if err != nil {
				global.GVA_LOG.Error("获取3D厂区数据失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithDetailed(data, "获取成功", c)
		}),
	}
}
