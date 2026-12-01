package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 班组 / 计量单位 / 物料父子关系 的接口。
//
// 班组和计量单位是标准单表 CRUD，直接复用 crudModule；
// 物料父子关系是双向查询 + 整批保存，单独写。

func mdmExtraRoutes() []Route {
	routes := []Route{}
	routes = append(routes, teamRoutes()...)
	routes = append(routes, unitRoutes()...)
	routes = append(routes, materialLinkRoutes()...)
	return routes
}

// ---- 班组 ----

func teamRoutes() []Route {
	return crudModule[model.Team](crudOpts[model.Team]{
		path:  "team",
		title: "班组",
		prepare: func(c *gin.Context, t *model.Team) error {
			return service.PrepareTeam(c, t)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name", "leader")
			db = applyEq(db, c, "shift", "shift")
			db = applyEq(db, c, "status", "status")
			if v := c.Query("deptId"); v != "" {
				db = db.Where("dept_id = ?", v)
			}
			return db
		},
	})
}

// ---- 计量单位 ----

func unitRoutes() []Route {
	routes := crudModule[model.Unit](crudOpts[model.Unit]{
		path:  "unit",
		title: "计量单位",
		prepare: func(c *gin.Context, u *model.Unit) error {
			return service.PrepareUnit(c, u)
		},
		filter: func(db *gorm.DB, c *gin.Context) *gorm.DB {
			db = applyKeyword(db, c.Query("keyword"), "code", "name", "group_name")
			db = applyEq(db, c, "groupCode", "group_code")
			return applyEq(db, c, "status", "status")
		},
	})

	// 按单位组聚合，前端配置界面按组展示「基本单位 + 换算率」
	routes = append(routes, route("计量单位", "unit/groups", "GET", "单位组及换算关系", func(c *gin.Context) {
		groups, err := service.UnitGroups()
		if err != nil {
			responseFail(c, err)
			return
		}
		responseOkList(c, groups)
	}))

	// 换算试算：验证「1 吨 = 1000 千克」这类配置对不对
	routes = append(routes, route("计量单位", "unit/convert", "GET", "单位换算试算", func(c *gin.Context) {
		from := c.Query("from")
		to := c.Query("to")
		if from == "" || to == "" {
			responseFailMsg(c, "请指定 from 和 to 单位编码")
			return
		}
		var qty float64 = 1
		if v := c.Query("qty"); v != "" {
			if err := parseFloat(v, &qty); err != nil {
				responseFailMsg(c, "qty 必须是数字")
				return
			}
		}
		out, err := service.ConvertUnit(qty, from, to)
		if err != nil {
			responseFail(c, err)
			return
		}
		responseOkData(c, gin.H{"from": from, "to": to, "qty": qty, "result": out}, "换算完成")
	}))
	return routes
}

// ---- 物料父子关系 ----

func materialLinkRoutes() []Route {
	return []Route{
		route("物料", "material/children", "GET", "物料子项", func(c *gin.Context) {
			id, ok := reqID(c, "materialId")
			if !ok {
				return
			}
			rows, err := service.MaterialChildren(id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, rows)
		}),
		route("物料", "material/parents", "GET", "物料被谁用到", func(c *gin.Context) {
			id, ok := reqID(c, "materialId")
			if !ok {
				return
			}
			rows, err := service.MaterialParents(id)
			if err != nil {
				responseFail(c, err)
				return
			}
			responseOkList(c, rows)
		}),
		route("物料", "material/saveLinks", "POST", "保存物料父子关系", func(c *gin.Context) {
			var req struct {
				ParentID uint                 `json:"parentId"`
				Links    []model.MaterialLink `json:"links"`
			}
			if err := c.ShouldBindJSON(&req); err != nil || req.ParentID == 0 {
				responseFailMsg(c, "参数错误：缺少父项物料")
				return
			}
			if err := service.SaveMaterialLinks(req.ParentID, req.Links); err != nil {
				responseFail(c, err)
				return
			}
			responseOkMsg(c, "子项物料已保存")
		}),
	}
}
