package api

import (
	"strconv"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 分析接口。全部只读，支持 startDate / endDate 过滤，默认查当月。

func analysisRoutes() []Route {
	return []Route{
		route("能耗分析", "analysis/overview", "GET", "总览KPI", overviewHandler),
		route("能耗分析", "analysis/trend", "GET", "能耗费用趋势", trendHandler),
		route("能耗分析", "analysis/ranking", "GET", "部门区域排名", rankingHandler),
		route("费用分析", "analysis/cost", "GET", "费用构成", costHandler),
		route("能耗分析", "analysis/target", "GET", "目标完成进度", targetHandler),
		route("能耗分析", "analysis/basis", "GET", "计算口径", calcBasisHandler),
		route("能耗分析", "analysis/recalc", "POST", "重算设备能耗", recalcHandler),
		route("能耗分析", "analysis/unit", "GET", "单耗趋势", unitHandler),
		route("能耗分析", "analysis/orderCost", "GET", "工单能耗成本", orderCostHandler),
	}
}

// calcBasisHandler 「这个数字怎么算出来的」：公式、系数、每台设备的运行时长与能耗、校准系数。
func calcBasisHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	energyType := c.DefaultQuery("energyType", "电")
	data, err := service.GetCalibrationInfo(energyType, start, end)
	if err != nil {
		global.GVA_LOG.Error("计算口径查询失败", zap.Error(err))
		response.FailWithMessage("查询失败："+err.Error(), c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

// recalcHandler 重算设备能耗。改了设备功率/负载系数/班制，或补录了状态流水之后调一次。
func recalcHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	n, err := service.RecalcDeviceEnergy(start, end)
	if err != nil {
		global.GVA_LOG.Error("重算设备能耗失败", zap.Error(err))
		response.FailWithMessage("重算失败："+err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"rows": n, "start": start, "end": end},
		"重算完成，共 "+strconv.Itoa(n)+" 条设备日能耗", c)
}

// dateParams 解析日期区间，缺省为当月至今。日期非法时直接写回错误并返回 false。
func dateParams(c *gin.Context) (start, end string, ok bool) {
	end = c.DefaultQuery("endDate", time.Now().Format("2006-01-02"))
	if _, err := time.Parse("2006-01-02", end); err != nil {
		response.FailWithMessage("endDate 格式应为 YYYY-MM-DD", c)
		return "", "", false
	}
	start = c.Query("startDate")
	if start == "" {
		t, _ := time.Parse("2006-01-02", end)
		start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", start); err != nil {
		response.FailWithMessage("startDate 格式应为 YYYY-MM-DD", c)
		return "", "", false
	}
	if start > end {
		response.FailWithMessage("开始日期不能晚于结束日期", c)
		return "", "", false
	}
	return start, end, true
}

func overviewHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	scope, err := scopeOf(c)
	if err != nil {
		global.GVA_LOG.Error("解析数据权限失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	data, err := service.GetOverview(start, end, scope)
	if err != nil {
		global.GVA_LOG.Error("获取总览失败", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

func trendHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	points, err := service.GetTrend(start, end, c.DefaultQuery("granularity", "day"))
	if err != nil {
		global.GVA_LOG.Error("获取趋势失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"points": points, "startDate": start, "endDate": end}, "获取成功", c)
}

func rankingHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	scope, err := scopeOf(c)
	if err != nil {
		global.GVA_LOG.Error("解析数据权限失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	items, estimated, err := service.GetRanking(start, end, c.DefaultQuery("dim", "dept"), scope)
	if err != nil {
		global.GVA_LOG.Error("获取排名失败", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"items": items, "estimated": estimated}, "获取成功", c)
}

func costHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	scope, err := scopeOf(c)
	if err != nil {
		global.GVA_LOG.Error("解析数据权限失败", zap.Error(err))
		response.FailWithMessage("查询失败", c)
		return
	}
	data, err := service.GetCost(start, end, scope)
	if err != nil {
		global.GVA_LOG.Error("获取费用分析失败", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

func targetHandler(c *gin.Context) {
	year, _ := strconv.Atoi(c.DefaultQuery("year", strconv.Itoa(time.Now().Year())))
	month, _ := strconv.Atoi(c.DefaultQuery("month", "0"))
	if year < 2000 || year > 2100 || month < 0 || month > 12 {
		response.FailWithMessage("year / month 取值不合法", c)
		return
	}
	items, err := service.GetTargetProgress(year, month)
	if err != nil {
		global.GVA_LOG.Error("获取目标进度失败", zap.Error(err))
		response.FailWithMessage("获取失败", c)
		return
	}
	response.OkWithDetailed(gin.H{"items": items, "year": year, "month": month}, "获取成功", c)
}

// ---- 单耗与工单能耗成本 ----

// unitHandler 单耗趋势：折标煤 ÷ 完工良品数
func unitHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	data, err := service.GetUnitConsumption(start, end, c.DefaultQuery("granularity", "month"))
	if err != nil {
		global.GVA_LOG.Error("单耗查询失败", zap.Error(err))
		response.FailWithMessage("查询失败："+err.Error(), c)
		return
	}
	response.OkWithDetailed(data, "获取成功", c)
}

// orderCostHandler 工单能耗成本：按工时分摊期间能源费用
func orderCostHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	list, total, err := service.GetOrderEnergyCost(start, end, limit)
	if err != nil {
		global.GVA_LOG.Error("工单能耗成本查询失败", zap.Error(err))
		response.FailWithMessage("查询失败："+err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"list": list, "totalCost": total}, "获取成功", c)
}
