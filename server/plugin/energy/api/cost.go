package api

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
)

// 批次成本与单位产品能耗接口。

func costRoutes() []Route {
	return []Route{
		route("批次成本", "cost/calc", "GET", "核算批次成本", calcBatchCostHandler),
		route("批次成本", "cost/save", "POST", "核算并保存", saveBatchCostHandler),
		route("批次成本", "cost/list", "GET", "批次成本列表", batchCostListHandler),
		route("批次成本", "cost/unitEnergy", "GET", "单位产品能耗", unitEnergyHandler),
	}
}

// calcBatchCostHandler 试算：不落库，让用户先看对不对
func calcBatchCostHandler(c *gin.Context) {
	id, ok := reqID(c, "orderId")
	if !ok {
		return
	}
	res, err := service.CalcBatchCost(id)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, res, "核算完成")
}

func saveBatchCostHandler(c *gin.Context) {
	var req struct {
		OrderID uint `json:"orderId"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.OrderID == 0 {
		responseFailMsg(c, "请指定生产订单")
		return
	}
	res, err := service.SaveBatchCost(req.OrderID)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkData(c, res, "已保存批次成本")
}

func batchCostListHandler(c *gin.Context) {
	start, end, _ := dateParams(c)
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	list, err := service.ListBatchCost(start, end, limit)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, list)
}

func unitEnergyHandler(c *gin.Context) {
	start, end, ok := dateParams(c)
	if !ok {
		return
	}
	list, err := service.GetUnitEnergy(start, end)
	if err != nil {
		responseFail(c, err)
		return
	}
	responseOkList(c, list)
}
