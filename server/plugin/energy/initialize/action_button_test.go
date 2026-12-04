package initialize

import (
	"testing"

	system "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// actionButtonTestDB 复用 viewButtonTestDB 的系统表，并建 casbin_rule 表。
func actionButtonTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := viewButtonTestDB(t)
	require.NoError(t, db.Exec(`CREATE TABLE casbin_rule (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ptype TEXT, v0 TEXT, v1 TEXT, v2 TEXT, v3 TEXT, v4 TEXT, v5 TEXT
	)`).Error)
	return db
}

// seedAPIPolicy 写一条 casbin 策略，模拟角色在「接口权限」里被授权。
func seedAPIPolicy(t *testing.T, db *gorm.DB, role, path, method string) {
	t.Helper()
	require.NoError(t, db.Exec(
		"INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES (?, ?, ?, ?)",
		"p", role, path, method).Error)
}

func countSwitchStatusButtons(t *testing.T, db *gorm.DB, menuID uint) int64 {
	t.Helper()
	var cnt int64
	require.NoError(t, db.Model(&system.SysBaseMenuBtn{}).
		Where("sys_base_menu_id = ? AND name = ?", menuID, switchStatusButtonName).
		Count(&cnt).Error)
	return cnt
}

func switchStatusGrantRoles(t *testing.T, db *gorm.DB, menuID uint) map[uint]bool {
	t.Helper()
	var btn system.SysBaseMenuBtn
	require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, switchStatusButtonName).First(&btn).Error)
	var grants []system.SysAuthorityBtn
	require.NoError(t, db.Where("sys_menu_id = ? AND sys_base_menu_btn_id = ?", menuID, btn.ID).Find(&grants).Error)
	roles := make(map[uint]bool, len(grants))
	for _, g := range grants {
		roles[g.AuthorityId] = true
	}
	return roles
}

func TestSyncActionButtonsSeedsSwitchStatusFromAPIPolicy(t *testing.T) {
	db := actionButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "devStatus", 888, 1000, 1002)
	// 888 是超管、1002 保留接口权限；1000 对应「隆桥」账号，接口权限已在角色管理里取消。
	seedAPIPolicy(t, db, "888", switchStatusAPIPath, switchStatusAPIMethod)
	seedAPIPolicy(t, db, "1002", switchStatusAPIPath, switchStatusAPIMethod)
	// 其他接口策略不应被误认为是切换状态权限。
	seedAPIPolicy(t, db, "1000", "/energy/devStatusLog/list", "GET")

	require.NoError(t, syncActionButtons(db))

	require.EqualValues(t, 1, countSwitchStatusButtons(t, db, menuID))
	var btn system.SysBaseMenuBtn
	require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, switchStatusButtonName).First(&btn).Error)
	require.Equal(t, switchStatusButtonDesc, btn.Desc)

	roles := switchStatusGrantRoles(t, db, menuID)
	require.Equal(t, map[uint]bool{888: true, 1002: true}, roles)
	require.False(t, roles[1000], "接口权限已取消的角色不得再看到切换状态按钮")
}

func TestSyncActionButtonsDoesNotGrantRoleWithoutMenuAccess(t *testing.T) {
	db := actionButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "devStatus", 888, 1000)
	// 9528 有接口权限但没被授予设备状态菜单，不应产生按钮授权。
	seedAPIPolicy(t, db, "888", switchStatusAPIPath, switchStatusAPIMethod)
	seedAPIPolicy(t, db, "9528", switchStatusAPIPath, switchStatusAPIMethod)

	require.NoError(t, syncActionButtons(db))

	roles := switchStatusGrantRoles(t, db, menuID)
	require.Equal(t, map[uint]bool{888: true}, roles)
}

func TestSyncActionButtonsKeepsManualButtonChanges(t *testing.T) {
	db := actionButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "devStatus", 888, 1000, 1002)
	seedAPIPolicy(t, db, "888", switchStatusAPIPath, switchStatusAPIMethod)
	seedAPIPolicy(t, db, "1000", switchStatusAPIPath, switchStatusAPIMethod)
	seedAPIPolicy(t, db, "1002", switchStatusAPIPath, switchStatusAPIMethod)

	require.NoError(t, syncActionButtons(db))
	require.Equal(t, map[uint]bool{888: true, 1000: true, 1002: true}, switchStatusGrantRoles(t, db, menuID))

	// 管理员在角色管理里取消 1000 的按钮权限，重启后不得被重新播种。
	var btn system.SysBaseMenuBtn
	require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, switchStatusButtonName).First(&btn).Error)
	require.NoError(t, db.Where("sys_menu_id = ? AND sys_base_menu_btn_id = ? AND authority_id = ?",
		menuID, btn.ID, 1000).Delete(&system.SysAuthorityBtn{}).Error)

	require.NoError(t, syncActionButtons(db))
	require.Equal(t, map[uint]bool{888: true, 1002: true}, switchStatusGrantRoles(t, db, menuID))
}

func TestSyncActionButtonsIsIdempotent(t *testing.T) {
	db := actionButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "devStatus", 888, 1000, 1002)
	seedAPIPolicy(t, db, "888", switchStatusAPIPath, switchStatusAPIMethod)

	require.NoError(t, syncActionButtons(db))
	require.NoError(t, syncActionButtons(db))
	// 走一次生产入口（读 global.GVA_DB），确认重复启动不会重复插入
	ensureActionButtons()

	require.EqualValues(t, 1, countSwitchStatusButtons(t, db, menuID))
	var btnRows, grantRows int64
	require.NoError(t, db.Unscoped().Model(&system.SysBaseMenuBtn{}).
		Where("sys_base_menu_id = ? AND name = ?", menuID, switchStatusButtonName).Count(&btnRows).Error)
	require.EqualValues(t, 1, btnRows)
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Where("sys_menu_id = ?", menuID).Count(&grantRows).Error)
	require.EqualValues(t, 1, grantRows)
}

func TestSyncActionButtonsSkipsMissingMenu(t *testing.T) {
	db := actionButtonTestDB(t)
	// 只建别的菜单，devStatus 不存在。
	seedViewButtonMenu(t, db, "devRepair", 888, 1000)
	seedAPIPolicy(t, db, "888", switchStatusAPIPath, switchStatusAPIMethod)

	require.NoError(t, syncActionButtons(db))

	var btnRows int64
	require.NoError(t, db.Unscoped().Model(&system.SysBaseMenuBtn{}).Count(&btnRows).Error)
	require.EqualValues(t, 0, btnRows)
}

func TestSyncActionButtonsWithoutDatabase(t *testing.T) {
	require.Error(t, syncActionButtons(nil))
}
