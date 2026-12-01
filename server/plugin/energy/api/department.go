package api

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model/request"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func departmentRoutes() []Route {
	const t = "部门"
	return []Route{
		route(t, "department/create", "POST", "新建部门", func(c *gin.Context) {
			var d model.Department
			if err := c.ShouldBindJSON(&d); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.Department.CreateDepartment(&d); err != nil {
				global.GVA_LOG.Error("创建部门失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("创建成功", c)
		}),
		route(t, "department/update", "PUT", "更新部门", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			var d model.Department
			if err := c.ShouldBindJSON(&d); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			d.ID = id
			if err := service.Department.UpdateDepartment(d); err != nil {
				global.GVA_LOG.Error("更新部门失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("更新成功", c)
		}),
		route(t, "department/delete", "DELETE", "删除部门", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			if err := service.Department.DeleteDepartment(id); err != nil {
				global.GVA_LOG.Error("删除部门失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("删除成功", c)
		}),
		route(t, "department/deleteByIds", "DELETE", "批量删除部门", func(c *gin.Context) {
			raw := c.QueryArray("IDs[]")
			ids := make([]uint, 0, len(raw))
			for _, s := range raw {
				v, err := strconv.Atoi(s)
				if err != nil || v <= 0 {
					response.FailWithMessage("ID 不合法", c)
					return
				}
				ids = append(ids, uint(v))
			}
			if len(ids) == 0 {
				response.FailWithMessage("请选择要删除的部门", c)
				return
			}
			if err := service.Department.DeleteDepartmentByIds(ids); err != nil {
				global.GVA_LOG.Error("批量删除部门失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("批量删除成功", c)
		}),
		route(t, "department/find", "GET", "按ID查询部门", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			d, err := service.Department.GetDepartment(id)
			if err != nil {
				global.GVA_LOG.Error("查询部门失败", zap.Error(err))
				response.FailWithMessage("查询失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"reData": d}, "查询成功", c)
		}),
		route(t, "department/list", "GET", "分页查询部门", func(c *gin.Context) {
			var search request.DepartmentSearch
			if err := c.ShouldBindQuery(&search); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			scope, err := scopeOf(c)
			if err != nil {
				global.GVA_LOG.Error("解析数据权限失败", zap.Error(err))
				response.FailWithMessage("查询失败", c)
				return
			}
			list, total, err := service.Department.GetDepartmentList(search, scope)
			if err != nil {
				global.GVA_LOG.Error("获取部门列表失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(response.PageResult{
				List: list, Total: total, Page: search.Page, PageSize: search.PageSize,
			}, "获取成功", c)
		}),
		route(t, "department/tree", "GET", "获取部门树", func(c *gin.Context) {
			scope, err := scopeOf(c)
			if err != nil {
				global.GVA_LOG.Error("解析数据权限失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			tree, err := service.Department.GetDepartmentTree(scope)
			if err != nil {
				global.GVA_LOG.Error("获取部门树失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"list": tree}, "获取成功", c)
		}),

		// ---- 部门成员（GVA 用户 ↔ 业务部门） ----
		route(t, "department/members", "GET", "获取部门成员", func(c *gin.Context) {
			id, ok := queryID(c)
			if !ok {
				return
			}
			list, err := service.GetDeptMembers(id)
			if err != nil {
				global.GVA_LOG.Error("获取部门成员失败", zap.Error(err))
				response.FailWithMessage("获取失败", c)
				return
			}
			response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
		}),
		route(t, "department/addMember", "POST", "添加部门成员", func(c *gin.Context) {
			var req struct {
				UserID   uint   `json:"userId"`
				DeptID   uint   `json:"deptId"`
				Position string `json:"position"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				response.FailWithMessage(err.Error(), c)
				return
			}
			if err := service.AddDeptMember(req.UserID, req.DeptID, req.Position); err != nil {
				global.GVA_LOG.Error("添加部门成员失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("添加成功", c)
		}),
		route(t, "department/removeMember", "DELETE", "移除部门成员", func(c *gin.Context) {
			v, err := strconv.Atoi(c.Query("userId"))
			if err != nil || v <= 0 {
				response.FailWithMessage("userId 不合法", c)
				return
			}
			if err = service.RemoveDeptMember(uint(v)); err != nil {
				global.GVA_LOG.Error("移除部门成员失败", zap.Error(err))
				response.FailWithMessage(err.Error(), c)
				return
			}
			response.OkWithMessage("移除成功", c)
		}),
	}
}

// queryID 统一解析 ?ID= 参数。ID 是 GVA 前端列表的既有约定，保留。
func queryID(c *gin.Context) (uint, bool) {
	v, err := strconv.Atoi(c.Query("ID"))
	if err != nil || v <= 0 {
		response.FailWithMessage("ID 不合法", c)
		return 0, false
	}
	return uint(v), true
}
