package router

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/middleware"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/api"
	"github.com/gin-gonic/gin"
)

var Master = new(master)

type master struct{}

// Init 按 api.MasterRoutes 批量注册路由。
// 写操作额外挂操作记录中间件，GET 不挂，避免把操作日志表刷满。
func (r *master) Init(public *gin.RouterGroup, private *gin.RouterGroup) {
	g := private.Group("energy")
	for _, rt := range api.MasterRoutes {
		handlers := make([]gin.HandlerFunc, 0, 2)
		if rt.Method != "GET" {
			handlers = append(handlers, middleware.OperationRecord())
		}
		handlers = append(handlers, rt.Handler)
		g.Handle(rt.Method, rt.Path, handlers...)
	}
	global.GVA_LOG.Debug("能碳平台路由注册完成")
}
