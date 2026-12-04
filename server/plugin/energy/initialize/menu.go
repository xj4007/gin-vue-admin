package initialize

import (
	"context"
	"strconv"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/plugin-tool/utils"
	"go.uber.org/zap"
)

// Menu 菜单分级注册。
// utils.RegisterMenus 只处理「第一个 = 父，其余 = 子」，三级菜单通过多次调用把中间层
// 当作父节点复用（FirstOrCreate 按 name 命中已有记录）实现。
func Menu(ctx context.Context) {
	utils.RegisterMenus(
		model.SysBaseMenu{
			ParentId: 0,
			Path:     "energy",
			Name:     "energy",
			Sort:     10,
			Meta:     model.Meta{Title: "能碳管理平台", Icon: "histogram"},
		},
		model.SysBaseMenu{Path: "energyMaster", Name: "energyMaster", Sort: 1, Meta: model.Meta{Title: "基础数据", Icon: "coin"}},
		model.SysBaseMenu{Path: "dev", Name: "dev", Sort: 3, Meta: model.Meta{Title: "设备管理", Icon: "set-up"}},
		model.SysBaseMenu{Path: "qa", Name: "qa", Sort: 4, Meta: model.Meta{Title: "质量管理", Icon: "stamp"}},
		model.SysBaseMenu{Path: "energyData", Name: "energyData", Sort: 2, Meta: model.Meta{Title: "能源数据", Icon: "data-line"}},
		model.SysBaseMenu{Path: "energyAnalysis", Name: "energyAnalysis", Sort: 3, Meta: model.Meta{Title: "分析报表", Icon: "trend-charts"}},
		model.SysBaseMenu{Path: "energyAlarm", Name: "energyAlarm", Sort: 4, Meta: model.Meta{Title: "提醒中心", Icon: "bell"}},
		model.SysBaseMenu{Path: "energyScreen", Name: "energyScreen", Component: "plugin/energy/view/screen/index.vue", Sort: 5, Meta: model.Meta{Title: "能碳驾驶舱", Icon: "monitor"}},
		model.SysBaseMenu{Path: "energyScreen3d", Name: "energyScreen3d", Component: "plugin/energy/view/screen3d/index.vue", Sort: 6, Meta: model.Meta{Title: "3D 厂区", Icon: "cpu"}},
		model.SysBaseMenu{Path: "energyReport", Name: "energyReport", Component: "plugin/energy/view/report/index.vue", Sort: 7, Meta: model.Meta{Title: "报表中心", Icon: "document"}},
		model.SysBaseMenu{Path: "biScreen", Name: "biScreen", Component: "plugin/energy/view/bi/index.vue", Sort: 8, Meta: model.Meta{Title: "BI 驾驶舱", Icon: "data-board"}},
		model.SysBaseMenu{Path: "energyConfig", Name: "energyConfig", Sort: 8, Meta: model.Meta{Title: "系统配置", Icon: "setting"}},
	)

	// 基础数据下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "energyMaster", Name: "energyMaster", Meta: model.Meta{Title: "基础数据"}},
		model.SysBaseMenu{Path: "energyEnterprise", Name: "energyEnterprise", Component: "plugin/energy/view/master/enterprise.vue", Sort: 1, Meta: model.Meta{Title: "企业档案", Icon: "office-building"}},
		model.SysBaseMenu{Path: "energyDepartment", Name: "energyDepartment", Component: "plugin/energy/view/master/department.vue", Sort: 2, Meta: model.Meta{Title: "部门管理", Icon: "share"}},
		model.SysBaseMenu{Path: "energyArea", Name: "energyArea", Component: "plugin/energy/view/master/area.vue", Sort: 3, Meta: model.Meta{Title: "区域建筑", Icon: "map-location"}},
		model.SysBaseMenu{Path: "energyDevice", Name: "energyDevice", Component: "plugin/energy/view/master/device.vue", Sort: 4, Meta: model.Meta{Title: "设备台账", Icon: "cpu"}},
		model.SysBaseMenu{Path: "energyMeter", Name: "energyMeter", Component: "plugin/energy/view/master/meter.vue", Sort: 5, Meta: model.Meta{Title: "计量仪表", Icon: "odometer"}},
		model.SysBaseMenu{Path: "energyPvDevice", Name: "energyPvDevice", Component: "plugin/energy/view/master/pvDevice.vue", Sort: 6, Meta: model.Meta{Title: "光伏设备", Icon: "sunny"}},
		model.SysBaseMenu{Path: "energyImport", Name: "energyImport", Component: "plugin/energy/view/data/import.vue", Sort: 9, Meta: model.Meta{Title: "数据导入", Icon: "upload"}},
	)

	// 设备管理下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "dev", Name: "dev", Meta: model.Meta{Title: "设备管理"}},
		model.SysBaseMenu{Path: "devStatus", Name: "devStatus", Component: "plugin/energy/view/dev/status.vue", Sort: 1, Meta: model.Meta{Title: "设备状态", Icon: "switch-button"}},
		model.SysBaseMenu{Path: "devMaintainPlan", Name: "devMaintainPlan", Component: "plugin/energy/view/dev/maintainPlan.vue", Sort: 2, Meta: model.Meta{Title: "维保计划", Icon: "calendar"}},
		model.SysBaseMenu{Path: "devMaintainRecord", Name: "devMaintainRecord", Component: "plugin/energy/view/dev/maintainRecord.vue", Sort: 3, Meta: model.Meta{Title: "维保记录", Icon: "document-checked"}},
		model.SysBaseMenu{Path: "devRepair", Name: "devRepair", Component: "plugin/energy/view/dev/repair.vue", Sort: 4, Meta: model.Meta{Title: "设备维修", Icon: "tools"}},
		model.SysBaseMenu{Path: "devPredictRule", Name: "devPredictRule", Component: "plugin/energy/view/dev/predictRule.vue", Sort: 5, Meta: model.Meta{Title: "预测性维护", Icon: "alarm-clock"}},
		model.SysBaseMenu{Path: "devDashboard", Name: "devDashboard", Component: "plugin/energy/view/dev/dashboard.vue", Sort: 6, Meta: model.Meta{Title: "设备驾驶舱", Icon: "monitor"}},
		model.SysBaseMenu{Path: "devCheckItem", Name: "devCheckItem", Component: "plugin/energy/view/dev/checkItem.vue", Sort: 7, Meta: model.Meta{Title: "检查项", Icon: "list"}},
	)

	// 质量管理下的页面。
	// 按检验发生的环节拆成三个独立菜单（对齐甲方金蝶的习惯）：
	//   来料检验（采购原料进场前）/ 过程检验（报工检、工序检）/ 成品检验（成品入库检）
	// 三个页面共用同一个组件，靠 lockedStage 锁死阶段。
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "qa", Name: "qa", Meta: model.Meta{Title: "质量管理"}},
		model.SysBaseMenu{Path: "qaIncoming", Name: "qaIncoming", Component: "plugin/energy/view/qa/incoming.vue", Sort: 1, Meta: model.Meta{Title: "来料检验", Icon: "download"}},
		model.SysBaseMenu{Path: "qaInprocess", Name: "qaInprocess", Component: "plugin/energy/view/qa/inprocess.vue", Sort: 2, Meta: model.Meta{Title: "过程检验", Icon: "set-up"}},
		model.SysBaseMenu{Path: "qaFinal", Name: "qaFinal", Component: "plugin/energy/view/qa/final.vue", Sort: 3, Meta: model.Meta{Title: "成品检验", Icon: "document-checked"}},
		model.SysBaseMenu{Path: "qaItem", Name: "qaItem", Component: "plugin/energy/view/qa/item.vue", Sort: 4, Meta: model.Meta{Title: "检验项配置", Icon: "list"}},
		model.SysBaseMenu{Path: "qaSpc", Name: "qaSpc", Component: "plugin/energy/view/qa/spc.vue", Sort: 5, Meta: model.Meta{Title: "SPC 分析", Icon: "trend-charts"}},
		model.SysBaseMenu{Path: "qaSample", Name: "qaSample", Component: "plugin/energy/view/qa/sample.vue", Sort: 6, Meta: model.Meta{Title: "留样管理", Icon: "folder"}},
	)

	// 能源数据下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "energyData", Name: "energyData", Meta: model.Meta{Title: "能源数据"}},
		model.SysBaseMenu{Path: "energyUsage", Name: "energyUsage", Component: "plugin/energy/view/data/usage.vue", Sort: 1, Meta: model.Meta{Title: "用量录入", Icon: "edit"}},
		model.SysBaseMenu{Path: "energyPv", Name: "energyPv", Component: "plugin/energy/view/data/pv.vue", Sort: 2, Meta: model.Meta{Title: "光伏发电", Icon: "sunny"}},
	)

	// 分析报表下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "energyAnalysis", Name: "energyAnalysis", Meta: model.Meta{Title: "分析报表"}},
		model.SysBaseMenu{Path: "energyAnalysisEnergy", Name: "energyAnalysisEnergy", Component: "plugin/energy/view/analysis/energy.vue", Sort: 1, Meta: model.Meta{Title: "能耗分析", Icon: "data-analysis"}},
		model.SysBaseMenu{Path: "energyAnalysisCost", Name: "energyAnalysisCost", Component: "plugin/energy/view/analysis/cost.vue", Sort: 2, Meta: model.Meta{Title: "费用分析", Icon: "money"}},
	)

	// 提醒中心下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "energyAlarm", Name: "energyAlarm", Meta: model.Meta{Title: "提醒中心"}},
		model.SysBaseMenu{Path: "energyAlarmRecord", Name: "energyAlarmRecord", Component: "plugin/energy/view/alarm/record.vue", Sort: 1, Meta: model.Meta{Title: "提醒记录", Icon: "bell"}},
		model.SysBaseMenu{Path: "energyAlarmRule", Name: "energyAlarmRule", Component: "plugin/energy/view/alarm/rule.vue", Sort: 2, Meta: model.Meta{Title: "提醒规则", Icon: "setting"}},
	)

	// 系统配置下的页面
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "energyConfig", Name: "energyConfig", Meta: model.Meta{Title: "系统配置"}},
		model.SysBaseMenu{Path: "energyPrice", Name: "energyPrice", Component: "plugin/energy/view/config/price.vue", Sort: 1, Meta: model.Meta{Title: "能源价格", Icon: "money"}},
		model.SysBaseMenu{Path: "energyFactor", Name: "energyFactor", Component: "plugin/energy/view/config/factor.vue", Sort: 2, Meta: model.Meta{Title: "能耗折算", Icon: "histogram"}},
		model.SysBaseMenu{Path: "energyKpiTarget", Name: "energyKpiTarget", Component: "plugin/energy/view/config/kpiTarget.vue", Sort: 3, Meta: model.Meta{Title: "KPI 目标", Icon: "aim"}},
		model.SysBaseMenu{Path: "energyLayout", Name: "energyLayout", Component: "plugin/energy/view/config/layout.vue", Sort: 4, Meta: model.Meta{Title: "厂区布局", Icon: "grid"}},
	)

	registerChemMenus()
	registerSimulationMenu()

	restructureMenus()
	grantMenusToSuperAdmin()
	grantMenuLikeSibling("devCheckItem", "devMaintainPlan")
	ensureSimulationMenuOnlySuperAdmin()

	// 按钮权限必须放在最后：此时菜单已注册、sys_authority_menus 已建立，
	// 才能按「菜单当前授权的角色」补齐 view/查看 按钮权限。
	ensureViewButtons()
	// 写操作按钮（切换状态）同样在菜单和 casbin 接口授权之后，
	// 按接口权限的实际角色播种，避免「按钮可见但提交被拒」。
	ensureActionButtons()
}

// restructureMenus 交付版菜单结构整理：
//  1. GVA 自带的「超级管理员」对最终用户来说就是「系统管理」
//  2. 取消「能源管理平台」这层容器，把它的子菜单提到一级（客户用 admin_test 登录后
//     点一层就能到功能，不用先点一个平台名）
//
// 做成幂等：每次启动都执行一遍，已经在目标状态时不做任何改动。
// 容器菜单不删除只隐藏 —— RegisterMenus 每次启动都会 FirstOrCreate 它，
// 删掉会在下次启动被重建出来。
func restructureMenus() {
	// ① 超级管理员 → 系统管理
	global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", "superAdmin").
		Update("title", "系统管理")

	// ② 能源管理平台的子菜单提到一级
	var container model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", "energy").First(&container).Error; err != nil {
		return
	}
	var children []model.SysBaseMenu
	if err := global.GVA_DB.Select("id", "name").Where("parent_id = ?", container.ID).Find(&children).Error; err != nil {
		return
	}
	// 显式指定一级菜单的排序，避免各模块 sort 值撞在一起导致顺序看起来是乱的
	sortOf := map[string]int{
		"energyMaster": 10, "mfg": 20, "dev": 30, "qa": 40,
		"energyData": 50, "energyAnalysis": 60, "energyAlarm": 70,
		"energyScreen": 80, "energyScreen3d": 85, "biScreen": 90,
		"energyReport": 95, "energyConfig": 100,
	}
	for _, c := range children {
		updates := map[string]any{"parent_id": 0}
		if v, ok := sortOf[c.Name]; ok {
			updates["sort"] = v
		}
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("id = ?", c.ID).Updates(updates)
	}
	// 容器本身直接物理删除，否则侧边栏会多出一个没有子项的空白「能源管理平台」。
	// 下次启动 RegisterMenus 会重建它，restructureMenus 再删一次 —— 结果稳定。
	global.GVA_DB.Exec("DELETE FROM sys_authority_menus WHERE sys_base_menu_id = ?", container.ID)
	global.GVA_DB.Unscoped().Delete(&model.SysBaseMenu{}, container.ID)

	// ③ 菜单收敛：把「基础数据」并进「主数据」，能源相关的收进「能源与设备」，
	//    并删掉被化工「生产批次」取代的旧「生产管理」。
	//
	//    为什么要收敛：化工模块加进来之后一级菜单有 22 个，侧边栏一屏放不下，
	//    客户第一眼就会觉得乱。收敛后 9 个，一屏能看完。
	consolidateMenus()

	// GVA 自带的一级菜单也排一下，让「系统管理」落到能源各模块之后
	for name, sort := range map[string]int{
		"dashboard": 1, "person": 200, "about": 300, "superAdmin": 210,
		"state": 400, "example": 410, "systemTools": 420, "plugin": 430, "AutoRoot": 440,
	} {
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", name).Update("sort", sort)
	}

	// 交付版不展示「关于我们」（GVA 项目介绍页，对客户无意义）。
	// 只隐藏菜单入口，路由与页面文件都保留，需要时在菜单管理里取消隐藏即可。
	global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", "about").Update("hidden", true)
}

// grantMenuLikeSibling 把新菜单授给已有某个兄弟菜单的角色。
// 设备管理下原来的维保计划/维保记录已经授给 888/1000/1002，
// 新增的「检查项」必须跟随这些角色，否则 admin_test 看不到菜单。
func grantMenuLikeSibling(menuName, siblingName string) {
	var menu, sibling model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", menuName).First(&menu).Error; err != nil {
		zap.L().Error("查询新菜单失败", zap.String("menu", menuName), zap.Error(err))
		return
	}
	if err := global.GVA_DB.Select("id").Where("name = ?", siblingName).First(&sibling).Error; err != nil {
		zap.L().Error("查询兄弟菜单失败", zap.String("menu", siblingName), zap.Error(err))
		return
	}
	type link struct {
		AuthorityID uint `gorm:"column:sys_authority_authority_id"`
	}
	var roleLinks []link
	if err := global.GVA_DB.Table("sys_authority_menus").
		Where("sys_base_menu_id = ?", sibling.ID).Find(&roleLinks).Error; err != nil {
		zap.L().Error("查询兄弟菜单授权失败", zap.Error(err))
		return
	}
	for _, rl := range roleLinks {
		var cnt int64
		if err := global.GVA_DB.Table("sys_authority_menus").
			Where("sys_base_menu_id = ? AND sys_authority_authority_id = ?", menu.ID, rl.AuthorityID).
			Count(&cnt).Error; err != nil {
			continue
		}
		if cnt == 0 {
			if err := global.GVA_DB.Table("sys_authority_menus").Create(map[string]any{
				"sys_base_menu_id":           menu.ID,
				"sys_authority_authority_id": rl.AuthorityID,
			}).Error; err != nil {
				zap.L().Error("检查项菜单授权失败", zap.Uint("authorityId", rl.AuthorityID), zap.Error(err))
			}
		}
	}
}

// registerSimulationMenu 注册超管专属「模拟数据」菜单。
//
// 这是唯一一个只属于超管的业务菜单：客户用 admin_test 登录时看不到。
// 菜单本身是顶级页面（不是容器），组件在 energy 插件里，路由由动态菜单生成。
func registerSimulationMenu() {
	menu := model.SysBaseMenu{
		ParentId:  0,
		Path:      "simulate",
		Name:      "simulate",
		Component: "plugin/energy/view/simulate/index.vue",
		Sort:      190,
		Meta:      model.Meta{Title: "模拟数据", Icon: "magic-stick"},
	}
	utils.RegisterMenus(menu)

	// RegisterMenus 是 FirstOrCreate，已存在时不会更新字段；这里强制同步，
	// 保证后续改标题/组件/排序时重启即可生效。
	global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", "simulate").Updates(map[string]any{
		"parent_id":  0,
		"path":       "simulate",
		"component":  "plugin/energy/view/simulate/index.vue",
		"sort":       190,
		"title":      "模拟数据",
		"icon":       "magic-stick",
		"hidden":     false,
		"menu_level": 1,
	})
}

// ensureSimulationMenuOnlySuperAdmin 确保「模拟数据」只授权给角色 888。
//
// 需要显式清理：如果之前有人手工在菜单管理里把这个菜单授给别的角色，
// 只做“补授 888”是清不掉的。清理后只保留 888 一条关联。
func ensureSimulationMenuOnlySuperAdmin() {
	var menu model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", "simulate").First(&menu).Error; err != nil {
		zap.L().Error("查询模拟数据菜单失败", zap.Error(err))
		return
	}
	authorityID, err := strconv.ParseUint(superAdminAuthority, 10, 64)
	if err != nil {
		zap.L().Error("超级管理员角色 ID 非法", zap.Error(err))
		return
	}
	if err := global.GVA_DB.Exec(
		"DELETE FROM sys_authority_menus WHERE sys_base_menu_id = ? AND sys_authority_authority_id <> ?",
		menu.ID, authorityID).Error; err != nil {
		zap.L().Error("清理模拟数据菜单授权失败", zap.Error(err))
		return
	}
	var cnt int64
	if err := global.GVA_DB.Table("sys_authority_menus").
		Where("sys_base_menu_id = ? AND sys_authority_authority_id = ?", menu.ID, authorityID).
		Count(&cnt).Error; err != nil {
		zap.L().Error("查询模拟数据菜单授权失败", zap.Error(err))
		return
	}
	if cnt == 0 {
		if err := global.GVA_DB.Table("sys_authority_menus").Create(map[string]any{
			"sys_base_menu_id":           menu.ID,
			"sys_authority_authority_id": authorityID,
		}).Error; err != nil {
			zap.L().Error("授予模拟数据菜单失败", zap.Error(err))
		}
	}
}

// grantMenusToSuperAdmin 把能碳平台的菜单挂到超级管理员角色上。
//
// 与接口权限（initialize/api.go 的 grantToSuperAdmin）是同一类时序问题：
// GVA 的 sys_authority_menus 关联是在「系统初始化」时按当时的菜单写好的，
// 而插件是在数据库就绪之后才注册菜单 —— 菜单进了 sys_base_menus，
// 却没有挂到任何角色，侧边栏因此根本看不到「能碳管理平台」。
//
// 已存在的关系会跳过，重复启动不会重复插入。
func grantMenusToSuperAdmin() {
	// 约定：本插件注册的所有菜单 name 都以 energy 开头
	var menus []model.SysBaseMenu
	// chem% 是化工 MES 的菜单。漏掉它会导致侧边栏看不到整套化工模块——
	// 菜单建出来了但没授权给任何角色，前端按权限过滤后就是空的。
	if err := global.GVA_DB.Select("id").
		Where("name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name LIKE ? OR name = ?",
			"energy%", "mfg%", "dev%", "qa%", "bi%", "chem%", "simulate").
		Find(&menus).Error; err != nil {
		zap.L().Error("查询能碳菜单失败", zap.Error(err))
		return
	}
	if len(menus) == 0 {
		return
	}
	authorityID, err := strconv.ParseUint(superAdminAuthority, 10, 64)
	if err != nil {
		zap.L().Error("超级管理员角色 ID 非法", zap.Error(err))
		return
	}

	type link struct {
		MenuID      uint `gorm:"column:sys_base_menu_id"`
		AuthorityID uint `gorm:"column:sys_authority_authority_id"`
	}
	var existing []link
	if err = global.GVA_DB.Table("sys_authority_menus").
		Where("sys_authority_authority_id = ?", authorityID).Find(&existing).Error; err != nil {
		zap.L().Error("查询角色菜单关联失败", zap.Error(err))
		return
	}
	has := make(map[uint]bool, len(existing))
	for _, e := range existing {
		has[e.MenuID] = true
	}

	rows := make([]link, 0, len(menus))
	for _, m := range menus {
		if has[m.ID] {
			continue
		}
		rows = append(rows, link{MenuID: m.ID, AuthorityID: uint(authorityID)})
	}
	if len(rows) == 0 {
		return
	}
	if err = global.GVA_DB.Table("sys_authority_menus").Create(&rows).Error; err != nil {
		zap.L().Error("能碳平台菜单授权失败", zap.Error(err))
		return
	}
	zap.L().Info("能碳平台菜单已授权给超级管理员", zap.Int("count", len(rows)))
}

// registerChemMenus 化工 MES/ERP 菜单。
//
// 分五组：主数据 / 采购 / 生产 / 销售 / 仓储 / 成本。
// 二级菜单都是空壳容器（没有 Component），三级才是页面。
// 容器不建 Component 是 GVA 的约定：有子菜单的节点不渲染自己。
func registerChemMenus() {
	// ---- 主数据 ----
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemMdm", Name: "chemMdm", Sort: 20, Meta: model.Meta{Title: "主数据", Icon: "coin"}},
		model.SysBaseMenu{Path: "chemMaterial", Name: "chemMaterial", Component: "plugin/energy/view/chem/material.vue", Sort: 1, Meta: model.Meta{Title: "物料主数据", Icon: "goods"}},
		model.SysBaseMenu{Path: "chemBom", Name: "chemBom", Component: "plugin/energy/view/chem/bom.vue", Sort: 2, Meta: model.Meta{Title: "配方管理", Icon: "collection"}},
		model.SysBaseMenu{Path: "chemRoute", Name: "chemRoute", Component: "plugin/energy/view/chem/route.vue", Sort: 3, Meta: model.Meta{Title: "工艺路线", Icon: "guide"}},
		model.SysBaseMenu{Path: "chemSupplier", Name: "chemSupplier", Component: "plugin/energy/view/chem/supplier.vue", Sort: 4, Meta: model.Meta{Title: "供应商", Icon: "shop"}},
		model.SysBaseMenu{Path: "chemCustomer", Name: "chemCustomer", Component: "plugin/energy/view/chem/customer.vue", Sort: 5, Meta: model.Meta{Title: "客户", Icon: "user"}},
		model.SysBaseMenu{Path: "chemWarehouse", Name: "chemWarehouse", Component: "plugin/energy/view/chem/warehouse.vue", Sort: 6, Meta: model.Meta{Title: "仓库", Icon: "house"}},
		model.SysBaseMenu{Path: "chemLocation", Name: "chemLocation", Component: "plugin/energy/view/chem/location.vue", Sort: 7, Meta: model.Meta{Title: "仓位/罐区", Icon: "place"}},
		// 班组：生产订单原来手填班组名，改成主数据选单，产量和能耗才能按班组汇总
		model.SysBaseMenu{Path: "chemTeam", Name: "chemTeam", Component: "plugin/energy/view/chem/team.vue", Sort: 8, Meta: model.Meta{Title: "班组管理", Icon: "user-filled"}},
		// 计量单位：金蝶口径的「单位组 + 基本单位 + 换算率」，解决吨/千克换算
		model.SysBaseMenu{Path: "chemUnit", Name: "chemUnit", Component: "plugin/energy/view/chem/unit.vue", Sort: 9, Meta: model.Meta{Title: "计量单位配置", Icon: "scale-to-original"}},
	)

	// ---- 采购管理 ----
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemPur", Name: "chemPur", Sort: 21, Meta: model.Meta{Title: "采购管理", Icon: "shopping-cart"}},
		model.SysBaseMenu{Path: "chemPurOrder", Name: "chemPurOrder", Component: "plugin/energy/view/chem/purOrder.vue", Sort: 1, Meta: model.Meta{Title: "采购订单", Icon: "document"}},
		model.SysBaseMenu{Path: "chemPurNotice", Name: "chemPurNotice", Component: "plugin/energy/view/chem/purNotice.vue", Sort: 2, Meta: model.Meta{Title: "收料通知单", Icon: "document-checked"}},
		model.SysBaseMenu{Path: "chemPurInbound", Name: "chemPurInbound", Component: "plugin/energy/view/chem/purInbound.vue", Sort: 3, Meta: model.Meta{Title: "采购入库单", Icon: "box"}},
		model.SysBaseMenu{Path: "chemPurReturn", Name: "chemPurReturn", Component: "plugin/energy/view/chem/purReturn.vue", Sort: 4, Meta: model.Meta{Title: "采购退货单", Icon: "refresh-left"}},
	)

	// ---- 生产管理（化工批次）----
	// 「生产批次」改名为「生产管理」，补齐金蝶那边的完整生产模块：
	// 生产计划 → 生产工单 → 领料/退料 → 报工 → 送检 → 入库
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemMfg", Name: "chemMfg", Sort: 22, Meta: model.Meta{Title: "生产管理", Icon: "operation"}},
		model.SysBaseMenu{Path: "chemMfgPlan", Name: "chemMfgPlan", Component: "plugin/energy/view/chem/mfgPlan.vue", Sort: 1, Meta: model.Meta{Title: "生产计划", Icon: "calendar"}},
		model.SysBaseMenu{Path: "chemMfgOrder", Name: "chemMfgOrder", Component: "plugin/energy/view/chem/mfgWorkOrder.vue", Sort: 2, Meta: model.Meta{Title: "生产工单", Icon: "tickets"}},
		model.SysBaseMenu{Path: "chemRequisition", Name: "chemRequisition", Component: "plugin/energy/view/chem/requisition.vue", Sort: 3, Meta: model.Meta{Title: "领料单", Icon: "document"}},
		model.SysBaseMenu{Path: "chemFeeding", Name: "chemFeeding", Component: "plugin/energy/view/chem/feeding.vue", Sort: 4, Meta: model.Meta{Title: "投料单", Icon: "sort"}},
		model.SysBaseMenu{Path: "chemMfgReturn", Name: "chemMfgReturn", Component: "plugin/energy/view/chem/mfgReturn.vue", Sort: 5, Meta: model.Meta{Title: "退料单", Icon: "refresh-left"}},
		model.SysBaseMenu{Path: "chemMfgReport", Name: "chemMfgReport", Component: "plugin/energy/view/chem/mfgReport.vue", Sort: 6, Meta: model.Meta{Title: "工单报工", Icon: "edit"}},
		model.SysBaseMenu{Path: "chemMfgInbound", Name: "chemMfgInbound", Component: "plugin/energy/view/chem/mfgInbound.vue", Sort: 7, Meta: model.Meta{Title: "生产入库单", Icon: "box"}},
		model.SysBaseMenu{Path: "chemByproduct", Name: "chemByproduct", Component: "plugin/energy/view/chem/byproduct.vue", Sort: 8, Meta: model.Meta{Title: "联副产品", Icon: "share"}},
	)

	// ---- 销售管理 ----
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemSal", Name: "chemSal", Sort: 23, Meta: model.Meta{Title: "销售管理", Icon: "sell"}},
		model.SysBaseMenu{Path: "chemSalOrder", Name: "chemSalOrder", Component: "plugin/energy/view/chem/salOrder.vue", Sort: 1, Meta: model.Meta{Title: "销售订单", Icon: "document"}},
		model.SysBaseMenu{Path: "chemSalNotice", Name: "chemSalNotice", Component: "plugin/energy/view/chem/salNotice.vue", Sort: 2, Meta: model.Meta{Title: "发货通知单", Icon: "van"}},
		model.SysBaseMenu{Path: "chemSalOutbound", Name: "chemSalOutbound", Component: "plugin/energy/view/chem/salOutbound.vue", Sort: 3, Meta: model.Meta{Title: "销售出库单", Icon: "box"}},
		model.SysBaseMenu{Path: "chemSalReturn", Name: "chemSalReturn", Component: "plugin/energy/view/chem/salReturn.vue", Sort: 4, Meta: model.Meta{Title: "销售退货单", Icon: "refresh-left"}},
	)

	// ---- 仓储管理 ----
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemWms", Name: "chemWms", Sort: 24, Meta: model.Meta{Title: "仓储管理", Icon: "files"}},
		model.SysBaseMenu{Path: "chemStock", Name: "chemStock", Component: "plugin/energy/view/chem/stock.vue", Sort: 1, Meta: model.Meta{Title: "库存台账", Icon: "coin"}},
		model.SysBaseMenu{Path: "chemStockLog", Name: "chemStockLog", Component: "plugin/energy/view/chem/stockLog.vue", Sort: 2, Meta: model.Meta{Title: "库存流水", Icon: "list"}},
		model.SysBaseMenu{Path: "chemWeighbridge", Name: "chemWeighbridge", Component: "plugin/energy/view/chem/weighbridge.vue", Sort: 3, Meta: model.Meta{Title: "过磅管理", Icon: "scale-to-original"}},
	)

	// ---- 成本核算 ----
	utils.RegisterMenus(
		model.SysBaseMenu{Path: "chemCost", Name: "chemCost", Component: "plugin/energy/view/chem/cost.vue", Sort: 25, Meta: model.Meta{Title: "成本核算", Icon: "money"}},
	)

}

// consolidateMenus 菜单收敛。
//
// 目标结构：
//
//	仪表盘 / 主数据 / 采购管理 / 生产批次 / 销售管理 / 仓储管理 /
//	质量管理 / 成本核算 / 能源与设备 / 系统管理
//
// 幂等：每次启动重跑，RegisterMenus 会重建被删的容器，这里再收一次。
func consolidateMenus() {
	// ① 建「能源与设备」容器
	parent := model.SysBaseMenu{
		ParentId: 0,
		Path:     "energyDev",
		Name:     "energyDev",
		Sort:     20,
		Meta:     model.Meta{Title: "能源与设备", Icon: "monitor"},
	}
	global.GVA_DB.Where(model.SysBaseMenu{Name: "energyDev"}).FirstOrCreate(&parent)
	// 上面 FirstOrCreate 用结构体条件只会匹配 name，补一次标题和排序
	global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", "energyDev").
		Updates(map[string]any{"title": "能源与设备", "sort": 20, "parent_id": 0, "hidden": false})

	// ② 能源域菜单挂到「能源与设备」下
	//    设备管理/能源数据/分析报表/提醒中心/系统配置 本身是容器，保留它们的子项
	//    驾驶舱类本身是页面，直接挂
	energyChildren := map[string]int{
		"dev":            1, // 设备管理
		"energyData":     2, // 能源数据
		"energyAnalysis": 3, // 分析报表
		"energyAlarm":    4, // 提醒中心
		"energyScreen":   5, // 能碳驾驶舱
		"energyScreen3d": 6, // 3D 厂区
		"biScreen":       7, // BI 驾驶舱
		"energyReport":   8, // 报表中心
		"energyConfig":   9, // 系统配置
	}
	for name, sort := range energyChildren {
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", name).
			Updates(map[string]any{"parent_id": parent.ID, "sort": sort, "menu_level": 2})
	}

	// ③ 「基础数据」的子项并进「主数据」，然后删掉空容器
	var mdm model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", "chemMdm").First(&mdm).Error; err == nil {
		var master model.SysBaseMenu
		if err := global.GVA_DB.Select("id").Where("name = ?", "energyMaster").First(&master).Error; err == nil {
			// 基础数据的页面排到化工主数据之后（sort 从 20 起）
			var children []model.SysBaseMenu
			global.GVA_DB.Select("id", "name").Where("parent_id = ?", master.ID).Find(&children)
			for i, c := range children {
				global.GVA_DB.Model(&model.SysBaseMenu{}).Where("id = ?", c.ID).
					Updates(map[string]any{"parent_id": mdm.ID, "sort": 20 + i, "menu_level": 2})
			}
			// 删容器本身和它的角色关联，否则侧边栏会留一个空壳
			global.GVA_DB.Exec("DELETE FROM sys_authority_menus WHERE sys_base_menu_id = ?", master.ID)
			global.GVA_DB.Unscoped().Where("id = ?", master.ID).Delete(&model.SysBaseMenu{})
		}
	}

	// ④ 删掉被「生产批次」取代的旧「生产管理」。
	//    旧模块是离散制造模型（产品/计划/工单/报工），化工场景已由
	//    生产订单 + 投料单 + 生产入库单 承担，留着两套只会让人不知道该点哪个。
	var oldMfg model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", "mfg").First(&oldMfg).Error; err == nil {
		var ids []uint
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("parent_id = ?", oldMfg.ID).Pluck("id", &ids)
		ids = append(ids, oldMfg.ID)
		for _, id := range ids {
			global.GVA_DB.Exec("DELETE FROM sys_authority_menus WHERE sys_base_menu_id = ?", id)
			global.GVA_DB.Unscoped().Where("id = ?", id).Delete(&model.SysBaseMenu{})
		}
	}

	// ⑤ 一级菜单排序：让业务顺序读起来顺
	topSort := map[string]int{
		"dashboard":   1,
		"chemMdm":     10,
		"chemPur":     20,
		"chemMfg":     30,
		"chemSal":     40,
		"chemWms":     50,
		"qa":          60,
		"chemCost":    70,
		"energyDev":   80,
		"superAdmin":  200,
		"person":      210,
		"about":       300,
		"state":       400,
		"example":     410,
		"systemTools": 420,
		"plugin":      430,
		"AutoRoot":    440,
	}
	for name, sort := range topSort {
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", name).Update("sort", sort)
	}

	// ⑥ 生产管理菜单的标题/组件强制同步。
	//
	// utils.RegisterMenus 是 FirstOrCreate（按 name 匹配），已存在的菜单
	// 不会被更新——所以「生产批次→生产管理」「生产订单→生产工单」
	// 这类改名不会自动生效，必须在这里显式覆盖。
	syncMfgMenus()

	// ⑦ 质量菜单：删掉被「来料/过程/成品」三个独立菜单取代的通用「检验单」，
	//    并强制同步标题和排序（RegisterMenus 是 FirstOrCreate，不会更新已存在的记录）
	syncQaMenus()

	// ⑧ 把新建/移动过的菜单补授权给超管（1000 由运维手工配）
	grantMenusToSuperAdmin()
}

// syncQaMenus 对齐质量菜单。
func syncQaMenus() {
	// 通用「检验单」页面已被三个阶段页取代，留着会让人不知道点哪个
	var old model.SysBaseMenu
	if err := global.GVA_DB.Select("id").Where("name = ?", "qaInspection").First(&old).Error; err == nil {
		global.GVA_DB.Exec("DELETE FROM sys_authority_menus WHERE sys_base_menu_id = ?", old.ID)
		global.GVA_DB.Unscoped().Where("id = ?", old.ID).Delete(&model.SysBaseMenu{})
	}

	for _, d := range []struct {
		name, title string
		sort        int
	}{
		{"qaIncoming", "来料检验", 1},
		{"qaInprocess", "过程检验", 2},
		{"qaFinal", "成品检验", 3},
		{"qaItem", "检验项配置", 4},
		{"qaSpc", "SPC 分析", 5},
		{"qaSample", "留样管理", 6},
	} {
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", d.name).
			Updates(map[string]any{"title": d.title, "sort": d.sort})
	}
}

// syncMfgMenus 强制对齐生产管理下的菜单定义。
// 改了标题、组件路径或排序，都在这里覆盖，启动一次即生效。
func syncMfgMenus() {
	type def struct {
		name, title, component string
		sort                   int
	}
	for _, d := range []def{
		{"chemMfg", "生产管理", "", 22},
		{"chemMfgPlan", "生产计划", "plugin/energy/view/chem/mfgPlan.vue", 1},
		{"chemMfgOrder", "生产工单", "plugin/energy/view/chem/mfgWorkOrder.vue", 2},
		{"chemRequisition", "领料单", "plugin/energy/view/chem/requisition.vue", 3},
		{"chemFeeding", "投料单", "plugin/energy/view/chem/feeding.vue", 4},
		{"chemMfgReturn", "退料单", "plugin/energy/view/chem/mfgReturn.vue", 5},
		{"chemMfgReport", "工单报工", "plugin/energy/view/chem/mfgReport.vue", 6},
		{"chemMfgInbound", "生产入库单", "plugin/energy/view/chem/mfgInbound.vue", 7},
		{"chemByproduct", "联副产品", "plugin/energy/view/chem/byproduct.vue", 8},
	} {
		updates := map[string]any{"title": d.title, "sort": d.sort}
		if d.component != "" {
			updates["component"] = d.component
		}
		global.GVA_DB.Model(&model.SysBaseMenu{}).Where("name = ?", d.name).Updates(updates)
	}
}
