package api

import (
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// crudOpts 描述一个基础数据表的「差异点」，公共的增删改查由 crudModule 统一实现。
// 8 个基础数据模块因此不用各写 6 个几乎一样的 handler。
type crudOpts[M any] struct {
	path     string                                     // 路由段，如 "area"
	title    string                                     // 中文名，用于权限分组与日志
	filter   func(db *gorm.DB, c *gin.Context) *gorm.DB // 搜索条件
	order    string                                     // 列表默认排序，空=id desc；业务表按业务日期倒序
	scoped   bool                                       // 是否套用部门数据权限
	prepare  func(c *gin.Context, m *M) error           // 写入前校验
	guard    func(id uint) error                        // 删除前校验
	noDelete bool                                       // 不允许删除（如排放因子，只能改）
}

func crudModule[M any](o crudOpts[M]) []Route {
	routes := []Route{}
	base := o.path

	parseID := func(c *gin.Context) (uint, bool) {
		v, err := strconv.Atoi(c.Query("ID"))
		if err != nil || v <= 0 {
			response.FailWithMessage("ID 不合法", c)
			return 0, false
		}
		return uint(v), true
	}
	// 校验错误直接回给前端；数据库错误只记日志，避免把表名列名透出去
	fail := func(c *gin.Context, action string, err error) {
		global.GVA_LOG.Error(o.title+action+"失败", zap.Error(err))
		response.FailWithMessage(action+"失败", c)
	}
	runPrepare := func(c *gin.Context, m *M) bool {
		if o.prepare == nil {
			return true
		}
		if err := o.prepare(c, m); err != nil {
			response.FailWithMessage(err.Error(), c)
			return false
		}
		return true
	}
	listFilter := func(c *gin.Context) func(*gorm.DB) *gorm.DB {
		if o.filter == nil {
			return nil
		}
		return func(db *gorm.DB) *gorm.DB { return o.filter(db, c) }
	}
	listScoped := func(c *gin.Context) (func(*gorm.DB) *gorm.DB, bool) {
		if !o.scoped {
			return nil, true
		}
		scope, err := scopeOf(c)
		if err != nil {
			fail(c, "解析数据权限", err)
			return nil, false
		}
		return deptScope(scope), true
	}

	routes = append(routes, route(o.title, base+"/create", "POST", "新建"+o.title, func(c *gin.Context) {
		var m M
		if err := c.ShouldBindJSON(&m); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		if !runPrepare(c, &m) {
			return
		}
		if err := service.CrudCreate(&m); err != nil {
			fail(c, "创建", err)
			return
		}
		// 带上新记录 ID：主子表一起提交时（如检验单+检验明细）前端要用
		response.OkWithDetailed(gin.H{"id": headerID(&m)}, "创建成功", c)
	}))

	routes = append(routes, route(o.title, base+"/update", "PUT", "更新"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		var m M
		if err := c.ShouldBindJSON(&m); err != nil {
			response.FailWithMessage(err.Error(), c)
			return
		}
		// 前端约定 ID 走 query（?ID=），请求体里不带 ID；这里既写回模型
		// （prepare 里读 m.ID 的「排除自身」校验要用），也放进 context
		// （RecordID(c, ...) 的通用取值入口）。少了这一步，编辑任何已存在的
		// 记录都会被自己的唯一性校验判成重复，报「xxx 已存在」。
		setHeaderID(&m, id)
		c.Set("crudID", id)
		if !runPrepare(c, &m) {
			return
		}
		if err := service.CrudUpdate(id, &m); err != nil {
			fail(c, "更新", err)
			return
		}
		response.OkWithMessage("更新成功", c)
	}))

	if !o.noDelete {
		routes = append(routes, route(o.title, base+"/delete", "DELETE", "删除"+o.title, func(c *gin.Context) {
			id, ok := parseID(c)
			if !ok {
				return
			}
			if o.guard != nil {
				if err := o.guard(id); err != nil {
					response.FailWithMessage(err.Error(), c)
					return
				}
			}
			if err := service.CrudDelete[M](id); err != nil {
				fail(c, "删除", err)
				return
			}
			response.OkWithMessage("删除成功", c)
		}))

		routes = append(routes, route(o.title, base+"/deleteByIds", "DELETE", "批量删除"+o.title, func(c *gin.Context) {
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
				response.FailWithMessage("请选择要删除的数据", c)
				return
			}
			if o.guard != nil {
				for _, id := range ids {
					if err := o.guard(id); err != nil {
						response.FailWithMessage(err.Error(), c)
						return
					}
				}
			}
			if err := service.CrudDeleteByIds[M](ids); err != nil {
				fail(c, "批量删除", err)
				return
			}
			response.OkWithMessage("批量删除成功", c)
		}))
	}

	routes = append(routes, route(o.title, base+"/find", "GET", "按ID查询"+o.title, func(c *gin.Context) {
		id, ok := parseID(c)
		if !ok {
			return
		}
		m, err := service.CrudFind[M](id)
		if err != nil {
			fail(c, "查询", err)
			return
		}
		response.OkWithDetailed(gin.H{"reData": m}, "查询成功", c)
	}))

	routes = append(routes, route(o.title, base+"/list", "GET", "分页查询"+o.title, func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
		scoped, ok := listScoped(c)
		if !ok {
			return
		}
		list, total, err := service.CrudListOrdered[M](page, pageSize, listFilter(c), scoped, o.order)
		if err != nil {
			fail(c, "获取列表", err)
			return
		}
		response.OkWithDetailed(response.PageResult{
			List: list, Total: total, Page: page, PageSize: pageSize,
		}, "获取成功", c)
	}))

	routes = append(routes, route(o.title, base+"/all", "GET", "获取"+o.title+"选项", func(c *gin.Context) {
		list, err := service.CrudListAll[M](listFilter(c), "id desc")
		if err != nil {
			fail(c, "获取选项", err)
			return
		}
		response.OkWithDetailed(gin.H{"list": list}, "获取成功", c)
	}))

	return routes
}

// deptScope 把部门权限范围翻译成查询条件。nil = 不限部门，空切片 = 什么都看不到。
func deptScope(scope []uint) func(*gorm.DB) *gorm.DB {
	if scope == nil {
		return nil
	}
	return func(db *gorm.DB) *gorm.DB {
		if len(scope) == 0 {
			return db.Where("1 = 0")
		}
		return db.Where("dept_id IN ?", scope)
	}
}

// applyKeyword 有关键字时对多个字段做 OR LIKE。
func applyKeyword(db *gorm.DB, keyword string, fields ...string) *gorm.DB {
	if keyword == "" || len(fields) == 0 {
		return db
	}
	like := "%" + keyword + "%"
	matches := make([]clause.Expression, 0, len(fields))
	for _, field := range fields {
		matches = append(matches, clause.Like{Column: clause.Column{Name: field}, Value: like})
	}
	// 单独分组，不能让关键字 OR 条件绕过部门范围等已有的 AND 条件。
	return db.Where(clause.Or(matches...))
}

// applyEq 非空时追加等值条件，用于下拉筛选。
func applyEq(db *gorm.DB, c *gin.Context, param, column string) *gorm.DB {
	if v := c.Query(param); v != "" {
		return db.Where(column+" = ?", v)
	}
	return db
}
