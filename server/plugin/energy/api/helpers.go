package api

import (
	"fmt"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// 响应与参数小工具。
//
// 新增的化工模块 handler 很多，每次都写 response.FailWithMessage + zap.Error
// 会让业务代码淹没在样板里，这里收四行成一行。

// responseFail 内部错误：日志记全，前端只看提示
func responseFail(c *gin.Context, err error) {
	global.GVA_LOG.Error("请求处理失败", zap.Error(err))
	response.FailWithMessage(func() string {
		if err == nil {
			return "操作失败"
		}
		return err.Error()
	}(), c)
}

// responseFailMsg 用户可见的业务错误
func responseFailMsg(c *gin.Context, msg string) {
	response.FailWithMessage(msg, c)
}

// responseOkMsg 成功提示
func responseOkMsg(c *gin.Context, msg string) {
	response.OkWithMessage(msg, c)
}

// responseOkList 列表结果。统一包成 {list: [...]}，
// 前端下拉和表格都能直接吃，不用为每个接口写不同的取数逻辑。
func responseOkList(c *gin.Context, list any) {
	response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
}

// reqID 从 query 取必填的 ID 参数，缺失时直接写回错误
func reqID(c *gin.Context, key string) (uint, bool) {
	v := parseUintQuery(c, key)
	if v == 0 {
		responseFailMsg(c, fmt.Sprintf("缺少参数 %s", key))
		return 0, false
	}
	return v, true
}

// responseOkData 成功并返回数据（下推生成新单据时用）
func responseOkData(c *gin.Context, data any, msg string) {
	response.OkWithDetailed(data, msg, c)
}

// parseFloat 解析数字字符串。用 strconv 而不是 fmt.Sscan，
// 因为 Scan 对 "12abc" 这种半截数字也会成功，容易掩盖录入错误。
func parseFloat(s string, out *float64) error {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return err
	}
	*out = v
	return nil
}
