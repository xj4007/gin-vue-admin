package initialize

import (
	"errors"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// 操作类按钮权限点。
//
// 【查看】只控制界面上的只读详情入口，而【切换状态】对应一个真实写接口：
// 页面按钮是否显示必须和后端接口权限保持一致，否则角色被取消接口权限后
// 按钮仍然显示，点开表单再提交才报「权限不足」。因此这里为设备状态菜单
// 建一个 switchStatus 按钮权限点，并按 casbin 中 /energy/dev/switchStatus
// 的实际授权角色播种 sys_authority_btns：
//   - 首次创建按钮时，只授给「有菜单权限且接口权限仍在」的角色；
//   - 之后按钮授权完全由角色管理里的「分配按钮」维护，启动不再覆盖。
const (
	switchStatusMenuName   = "devStatus"
	switchStatusButtonName = "switchStatus"
	switchStatusButtonDesc = "切换状态"
	switchStatusAPIPath    = "/energy/dev/switchStatus"
	switchStatusAPIMethod  = "POST"
)

// ensureActionButtons 必须在 Menu(ctx) 的菜单注册、角色授权以及
// Api(ctx) 的 casbin 接口授权之后调用。
func ensureActionButtons() {
	if err := syncActionButtons(global.GVA_DB); err != nil {
		zap.L().Error("操作按钮权限初始化失败", zap.Error(err))
	}
}

// syncActionButtons 是 ensureActionButtons 的可测试实现：整体一个事务，
// 中途出错全部回滚，下次启动重跑即可补齐。
func syncActionButtons(db *gorm.DB) error {
	if db == nil {
		return errors.New("数据库未就绪")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return syncSwitchStatusButton(tx)
	})
}

// syncSwitchStatusButton 保证设备状态菜单有且仅有一条 switchStatus 按钮，
// 并在首次创建（或按钮没有任何授权）时按接口权限补齐角色授权。
func syncSwitchStatusButton(tx *gorm.DB) error {
	var menus []model.SysBaseMenu
	if err := tx.Select("id").
		Where("name = ?", switchStatusMenuName).
		Limit(1).Find(&menus).Error; err != nil {
		return err
	}
	if len(menus) == 0 {
		// 精简部署没有该菜单时跳过，不影响启动。
		return nil
	}
	menuID := menus[0].ID

	btn, created, err := ensureMenuButton(tx, menuID, switchStatusButtonName, switchStatusButtonDesc)
	if err != nil {
		return err
	}

	var grantCount int64
	if err := tx.Model(&model.SysAuthorityBtn{}).
		Where("sys_menu_id = ? AND sys_base_menu_btn_id = ?", menuID, btn.ID).
		Count(&grantCount).Error; err != nil {
		return err
	}
	// 已有授权说明按钮已经上线并被人工维护过，启动时不要覆盖管理员的选择。
	if !created && grantCount > 0 {
		return nil
	}

	apiRoles, err := rolesWithAPIPolicy(tx, switchStatusAPIPath, switchStatusAPIMethod)
	if err != nil {
		return err
	}
	if len(apiRoles) == 0 {
		return nil
	}
	menuRoles, err := rolesWithMenuAccess(tx, menuID)
	if err != nil {
		return err
	}
	granted := make([]uint, 0, len(apiRoles))
	for _, role := range apiRoles {
		if menuRoles[role] {
			granted = append(granted, role)
		}
	}
	return grantButtonToRoles(tx, menuID, btn.ID, granted)
}

// rolesWithAPIPolicy 返回在 casbin_rule 中拥有指定接口权限的角色。
//
// 用直接查表而不是 Casbin enforcer：初始化阶段 enforcer 可能来自内存模型，
// 而这里要的是已经落库、角色管理里可见的最终授权状态。
func rolesWithAPIPolicy(tx *gorm.DB, path, method string) ([]uint, error) {
	if !tx.Migrator().HasTable("casbin_rule") {
		return nil, nil
	}
	var roleIDs []string
	if err := tx.Table("casbin_rule").
		Where("ptype = ? AND v1 = ? AND v2 = ?", "p", path, method).
		Order("v0").
		Pluck("v0", &roleIDs).Error; err != nil {
		return nil, err
	}
	roles := make([]uint, 0, len(roleIDs))
	seen := make(map[uint]bool, len(roleIDs))
	for _, raw := range roleIDs {
		role, err := parseRoleID(raw)
		if err != nil || role == 0 || seen[role] {
			continue
		}
		seen[role] = true
		roles = append(roles, role)
	}
	return roles, nil
}

// rolesWithMenuAccess 返回在 sys_authority_menus 中拥有该菜单的角色集合。
func rolesWithMenuAccess(tx *gorm.DB, menuID uint) (map[uint]bool, error) {
	type roleRow struct {
		AuthorityID uint `gorm:"column:sys_authority_authority_id"`
	}
	var roles []roleRow
	if err := tx.Table("sys_authority_menus").
		Where("sys_base_menu_id = ?", menuID).Find(&roles).Error; err != nil {
		return nil, err
	}
	set := make(map[uint]bool, len(roles))
	for _, r := range roles {
		if r.AuthorityID != 0 {
			set[r.AuthorityID] = true
		}
	}
	return set, nil
}

// parseRoleID 把 casbin_rule.v0 解析成角色 ID；非法值直接忽略，避免启动失败。
func parseRoleID(raw string) (uint, error) {
	var role uint64
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, errors.New("非数字角色ID")
		}
		role = role*10 + uint64(raw[i]-'0')
	}
	return uint(role), nil
}
