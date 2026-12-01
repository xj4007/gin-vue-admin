package api

import "github.com/gin-gonic/gin"

// Route 一条能碳平台接口。
// 路由注册（router）与接口权限注册（initialize/api.go）都从同一张表派生，
// 避免「加了接口忘了加权限」这种低级事故。
type Route struct {
	Group       string // 权限分组中文名，如「区域」
	Path        string // 相对 /energy 的路径，如 "area/create"
	Method      string // GET / POST / PUT / DELETE
	Description string // 接口中文描述，写入 sys_apis
	Handler     gin.HandlerFunc
}

// route 是构造 Route 的小工具，省掉重复填 Group。
func route(group, path, method, desc string, h gin.HandlerFunc) Route {
	return Route{Group: group, Path: path, Method: method, Description: desc, Handler: h}
}
