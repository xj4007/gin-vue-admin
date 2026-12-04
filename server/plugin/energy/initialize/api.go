package initialize

import (
	"context"
	"strings"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/api"
	toolUtils "github.com/flipped-aurora/gin-vue-admin/server/plugin/plugin-tool/utils"
	pkgUtils "github.com/flipped-aurora/gin-vue-admin/server/utils"
	"go.uber.org/zap"
)

// superAdminAuthority GVA 内置的超级管理员角色 ID
const superAdminAuthority = "888"

// Api 接口权限直接从路由表派生，加接口不会漏权限。
func Api(ctx context.Context) {
	// 先把历史 sys_apis 的「报警」组名改成「提醒」，再按新组名注册，
	// 否则 FirstOrCreate 会按新组名再插一套重复接口。
	renameAlarmAPIGroups()
	entities := make([]model.SysApi, 0, len(api.MasterRoutes))
	for _, r := range api.MasterRoutes {
		entities = append(entities, model.SysApi{
			Path:        "/energy/" + r.Path,
			Description: r.Description,
			ApiGroup:    "能碳-" + r.Group,
			Method:      r.Method,
		})
	}
	toolUtils.RegisterApis(entities...)
	grantToSuperAdmin(entities)
	grantAPIsToRoles(entities, []string{"1000", "1002"}, isDevCheckAPI)
	// 批量新建计划是生产计划菜单里的新增入口，已能新增计划的角色都要能用，
	// 否则前端弹框点确定会被 casbin 拦成「权限不足」。
	grantAPIsToRoles(entities, []string{"1000", "1001"}, isMfgPlanBatchCreateAPI)
}

// grantAPIsToRoles 把新增接口授给指定角色。
// GVA 的 casbin 策略按初始化时的接口生成，插件新加的接口不会自动进已有角色。
func grantAPIsToRoles(apis []model.SysApi, roles []string, match func(path string) bool) {
	enforcer := pkgUtils.GetCasbin()
	if enforcer == nil {
		return
	}
	rules := make([][]string, 0)
	for _, role := range roles {
		for _, a := range apis {
			if !match(a.Path) {
				continue
			}
			ok, err := enforcer.HasPolicy(role, a.Path, a.Method)
			if err != nil || ok {
				continue
			}
			rules = append(rules, []string{role, a.Path, a.Method})
		}
	}
	if len(rules) == 0 {
		return
	}
	if _, err := enforcer.AddPolicies(rules); err != nil {
		zap.L().Error("接口授权失败", zap.Error(err))
		return
	}
	zap.L().Info("新接口已授予指定角色", zap.Int("count", len(rules)))
}

func isDevCheckAPI(path string) bool {
	if strings.HasPrefix(path, "/energy/devCheckItem/") {
		return true
	}
	switch path {
	case "/energy/devMaintainPlan/items", "/energy/devMaintainPlan/saveItems",
		"/energy/devMaintainRecord/items", "/energy/devMaintainRecord/saveItems":
		return true
	}
	return false
}

func isMfgPlanBatchCreateAPI(path string) bool {
	return path == "/energy/mfgPlan/batchCreate"
}

// grantToSuperAdmin 把能碳接口授予超级管理员角色。
//
// 这一步必须显式做，不能指望 GVA 自动授权：
// GVA 的 casbin 策略是在「系统初始化」时按**当时的** sys_apis 批量生成的，
// 而本插件是在数据库就绪事件之后才注册路由和接口 —— 时序上永远晚一步，
// 能碳接口会进 sys_apis 但一条 casbin 策略都没有。
//
// 不补这一步，客户新部署完登录进去，点能碳平台每一个菜单都是「权限不足」。
// 已存在的策略会跳过，重复启动不会重复插入。
func grantToSuperAdmin(apis []model.SysApi) {
	enforcer := pkgUtils.GetCasbin()
	if enforcer == nil {
		zap.L().Error("能碳平台接口授权失败：casbin 未就绪（数据库可能还没初始化）")
		return
	}

	rules := make([][]string, 0, len(apis))
	for _, a := range apis {
		ok, err := enforcer.HasPolicy(superAdminAuthority, a.Path, a.Method)
		if err != nil {
			zap.L().Error("查询 casbin 策略失败", zap.Error(err), zap.String("path", a.Path))
			continue
		}
		if ok {
			continue
		}
		rules = append(rules, []string{superAdminAuthority, a.Path, a.Method})
	}
	if len(rules) == 0 {
		return
	}
	// AddPolicies 内部会清掉对应决策缓存，所以不用额外 InvalidateCache
	if _, err := enforcer.AddPolicies(rules); err != nil {
		zap.L().Error("能碳平台接口授权失败", zap.Error(err))
		return
	}
	zap.L().Info("能碳平台接口已授予超级管理员", zap.Int("count", len(rules)))
}
