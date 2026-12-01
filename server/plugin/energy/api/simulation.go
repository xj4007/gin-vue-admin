package api

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

// 模拟数据接口。
//
// 这条业务只允许超管使用：接口权限只授予角色 888，handler 里再校验一次 authority，
// 防止后续有人误把接口加到别的角色上。admin_test 的角色 1000 没有这些 path。

const superAdminAuthorityID uint = 888

func simulationRoutes() []Route {
	return []Route{
		route("模拟数据", "simulation/preview", "GET", "模拟数据预检", simulationPreviewHandler),
		route("模拟数据", "simulation/generate", "POST", "生成业务流程模拟数据", simulationGenerateHandler),
	}
}

func requireSimulationAdmin(c *gin.Context) bool {
	if utils.GetUserAuthorityId(c) != superAdminAuthorityID {
		response.FailWithMessage("仅超级管理员可操作模拟数据", c)
		return false
	}
	return true
}

func simulationPreviewHandler(c *gin.Context) {
	if !requireSimulationAdmin(c) {
		return
	}
	seed, _ := parseInt64(c.Query("seed"))
	data, err := service.SimulationPreviewData(c.Query("startDate"), c.Query("endDate"), seed)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(data, "预检成功", c)
}

func simulationGenerateHandler(c *gin.Context) {
	if !requireSimulationAdmin(c) {
		return
	}
	var req service.SimulationParams
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("参数格式不正确："+err.Error(), c)
		return
	}
	res, err := service.GenerateSimulation(req)
	if err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(res, "模拟数据生成完成", c)
}

func parseInt64(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	return strconv.ParseInt(s, 10, 64)
}
