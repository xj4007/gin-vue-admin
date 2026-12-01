package initialize

import (
	"errors"
	"fmt"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	model "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	// viewButtonName / viewButtonDesc 是前端 useBtnAuth().view 读取的按钮权限点，
	// 页面据此决定是否显示只读【查看】按钮。
	viewButtonName = "view"
	viewButtonDesc = "查看"
)

// viewDetailMenuNames 是「需要查看详情」的菜单清单，来源为
// docs/view-detail-menu-analysis.md 第 5.8 节（清单 A，共 10 个）。
//
// 判定为「不需要」的菜单一律不得创建 view 按钮或角色授权，
// 因此这里是一份白名单：不在清单内的菜单永远不会被写入按钮权限。
var viewDetailMenuNames = []string{
	"energyDevice",      // 设备台账
	"energyAlarmRecord", // 报警记录
	"devMaintainPlan",   // 维保计划
	"devRepair",         // 设备维修
	"chemMfgPlan",       // 生产计划
	"chemMfgOrder",      // 生产工单
	"chemRequisition",   // 领料单
	"chemFeeding",       // 投料单
	"chemMfgReturn",     // 退料单
	"chemMfgInbound",    // 生产入库单
}

// ensureViewButtons 为「需要查看详情」的菜单幂等创建 view/查看 按钮权限点，
// 并按菜单当前的角色授权（sys_authority_menus）补齐 sys_authority_btns。
//
// 必须放在 Menu(ctx) 的菜单注册与角色授权之后调用：此时菜单已存在、
// sys_authority_menus 已建立，才能正确推导出「该菜单该授给哪些角色」。
//
// 幂等：重复启动不会重复插入 sys_base_menu_btns / sys_authority_btns。
func ensureViewButtons() {
	if err := syncViewButtons(global.GVA_DB); err != nil {
		zap.L().Error("「查看」按钮权限初始化失败", zap.Error(err))
	}
}

// syncViewButtons 是 ensureViewButtons 的可测试实现：整体一个事务，
// 中途出错全部回滚，下次启动重跑即可补齐。
func syncViewButtons(db *gorm.DB) error {
	if db == nil {
		return errors.New("数据库未就绪")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, name := range viewDetailMenuNames {
			if err := syncViewButtonForMenu(tx, name); err != nil {
				return fmt.Errorf("菜单 %s: %w", name, err)
			}
		}
		return nil
	})
}

// syncViewButtonForMenu 处理单个菜单：菜单不存在时静默跳过（不报错），
// 存在则保证有且仅有一条有效的 view 按钮，并同步角色授权。
//
// 用 Find 而不是 First：菜单不存在属于正常情况（精简部署可能没注册该模块），
// Find 不会产生 gorm.ErrRecordNotFound，避免每次启动刷错误日志。
func syncViewButtonForMenu(tx *gorm.DB, menuName string) error {
	var menus []model.SysBaseMenu
	if err := tx.Select("id").Where("name = ?", menuName).Limit(1).Find(&menus).Error; err != nil {
		return err
	}
	if len(menus) == 0 {
		// 菜单还没注册（例如精简部署去掉了该模块）时跳过，不影响启动。
		return nil
	}
	menuID := menus[0].ID
	btn, err := ensureViewButton(tx, menuID)
	if err != nil {
		return err
	}
	return grantViewButtonToMenuRoles(tx, menuID, btn.ID)
}

// ensureViewButton 返回该菜单唯一有效的 view 按钮，必要时创建/恢复/纠正。
//
// 处理历史脏数据：
//   - 没有记录 → 新建 name=view、desc=查看；
//   - 只有软删记录 → 恢复（deleted_at 置空）并纠正 desc，而不是重复新建；
//   - 存在多条重复 → 保留 id 最小的一条，其余硬删并清掉指向它们的角色授权，
//     保证「有且仅有一条」有效按钮。
func ensureViewButton(tx *gorm.DB, menuID uint) (model.SysBaseMenuBtn, error) {
	var btns []model.SysBaseMenuBtn
	if err := tx.Unscoped().
		Where("sys_base_menu_id = ? AND name = ?", menuID, viewButtonName).
		Order("id ASC").Find(&btns).Error; err != nil {
		return model.SysBaseMenuBtn{}, err
	}

	if len(btns) == 0 {
		btn := model.SysBaseMenuBtn{
			Name:          viewButtonName,
			Desc:          viewButtonDesc,
			SysBaseMenuID: menuID,
		}
		if err := tx.Create(&btn).Error; err != nil {
			return model.SysBaseMenuBtn{}, err
		}
		return btn, nil
	}

	keep := btns[0]
	updates := map[string]any{}
	if keep.Desc != viewButtonDesc {
		updates["desc"] = viewButtonDesc
	}
	if keep.DeletedAt.Valid {
		updates["deleted_at"] = nil
	}
	if len(updates) > 0 {
		if err := tx.Unscoped().Model(&model.SysBaseMenuBtn{}).
			Where("id = ?", keep.ID).Updates(updates).Error; err != nil {
			return model.SysBaseMenuBtn{}, err
		}
		keep.Desc = viewButtonDesc
		keep.DeletedAt = gorm.DeletedAt{}
	}

	for _, dup := range btns[1:] {
		if err := tx.Where("sys_base_menu_btn_id = ?", dup.ID).
			Delete(&model.SysAuthorityBtn{}).Error; err != nil {
			return model.SysBaseMenuBtn{}, err
		}
		if err := tx.Unscoped().Delete(&model.SysBaseMenuBtn{}, dup.ID).Error; err != nil {
			return model.SysBaseMenuBtn{}, err
		}
	}
	return keep, nil
}

// grantViewButtonToMenuRoles 把按钮授给该菜单当前在 sys_authority_menus 中的全部角色。
// 已存在的三元组 (authority_id, sys_menu_id, sys_base_menu_btn_id) 会跳过，重复启动幂等。
func grantViewButtonToMenuRoles(tx *gorm.DB, menuID, btnID uint) error {
	type roleRow struct {
		AuthorityID uint `gorm:"column:sys_authority_authority_id"`
	}
	var roles []roleRow
	if err := tx.Table("sys_authority_menus").
		Where("sys_base_menu_id = ?", menuID).Find(&roles).Error; err != nil {
		return err
	}
	if len(roles) == 0 {
		return nil
	}

	var existing []model.SysAuthorityBtn
	if err := tx.Where("sys_menu_id = ? AND sys_base_menu_btn_id = ?", menuID, btnID).
		Find(&existing).Error; err != nil {
		return err
	}
	has := make(map[uint]bool, len(existing))
	for _, e := range existing {
		has[e.AuthorityId] = true
	}

	rows := make([]model.SysAuthorityBtn, 0, len(roles))
	for _, r := range roles {
		if r.AuthorityID == 0 || has[r.AuthorityID] {
			continue
		}
		has[r.AuthorityID] = true
		rows = append(rows, model.SysAuthorityBtn{
			AuthorityId:      r.AuthorityID,
			SysMenuID:        menuID,
			SysBaseMenuBtnID: btnID,
		})
	}
	if len(rows) == 0 {
		return nil
	}
	// SysAuthorityBtn 上挂着 belongs-to 关联字段，Create 时显式忽略，避免误写按钮表。
	return tx.Omit("SysBaseMenuBtn").Create(&rows).Error
}
