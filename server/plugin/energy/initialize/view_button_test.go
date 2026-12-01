package initialize

import (
	"testing"

	system "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// viewButtonTestDB 复用 route_test.go 的 sqlite 内存库 + global.GVA_DB 替换，
// 只额外建按钮权限相关的系统表。
func viewButtonTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := routeTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&system.SysBaseMenu{},
		&system.SysBaseMenuBtn{},
		&system.SysAuthorityBtn{},
	))
	return db
}

// seedViewButtonMenu 建一个菜单，并按给定角色写 sys_authority_menus 关联。
func seedViewButtonMenu(t *testing.T, db *gorm.DB, name string, roles ...uint) uint {
	t.Helper()
	menu := system.SysBaseMenu{Name: name, Path: name, Meta: system.Meta{Title: name}}
	require.NoError(t, db.Create(&menu).Error)
	for _, role := range roles {
		require.NoError(t, db.Table("sys_authority_menus").Create(map[string]any{
			"sys_base_menu_id":           menu.ID,
			"sys_authority_authority_id": role,
		}).Error)
	}
	return menu.ID
}

func countActiveViewButtons(t *testing.T, db *gorm.DB, menuID uint) int64 {
	t.Helper()
	var cnt int64
	require.NoError(t, db.Model(&system.SysBaseMenuBtn{}).
		Where("sys_base_menu_id = ? AND name = ?", menuID, viewButtonName).
		Count(&cnt).Error)
	return cnt
}

func TestSyncViewButtonsCreatesButtonsAndGrantsMenuRoles(t *testing.T) {
	db := viewButtonTestDB(t)

	// 清单 A 的 10 个菜单，角色按 T1 文档 5.8 节：设备/生产类 2 个角色，
	// 报警记录 3 个，维保计划/设备维修 3 个。
	deviceID := seedViewButtonMenu(t, db, "energyDevice", 888, 1000)
	alarmID := seedViewButtonMenu(t, db, "energyAlarmRecord", 888, 1000, 1004)
	maintainID := seedViewButtonMenu(t, db, "devMaintainPlan", 888, 1000, 1002)
	repairID := seedViewButtonMenu(t, db, "devRepair", 888, 1000, 1002)
	planID := seedViewButtonMenu(t, db, "chemMfgPlan", 888, 1000)
	orderID := seedViewButtonMenu(t, db, "chemMfgOrder", 888, 1000)
	requisitionID := seedViewButtonMenu(t, db, "chemRequisition", 888, 1000)
	feedingID := seedViewButtonMenu(t, db, "chemFeeding", 888, 1000)
	returnID := seedViewButtonMenu(t, db, "chemMfgReturn", 888, 1000)
	inboundID := seedViewButtonMenu(t, db, "chemMfgInbound", 888, 1000)

	// 不在清单内的菜单（T1 判定「不需要」），不得创建按钮或授权。
	areaID := seedViewButtonMenu(t, db, "energyArea", 888, 1000)

	require.NoError(t, syncViewButtons(db))

	wantRoles := map[uint][]uint{
		deviceID:      {888, 1000},
		alarmID:       {888, 1000, 1004},
		maintainID:    {888, 1000, 1002},
		repairID:      {888, 1000, 1002},
		planID:        {888, 1000},
		orderID:       {888, 1000},
		requisitionID: {888, 1000},
		feedingID:     {888, 1000},
		returnID:      {888, 1000},
		inboundID:     {888, 1000},
	}
	totalGrants := 0
	for menuID, roles := range wantRoles {
		require.EqualValues(t, 1, countActiveViewButtons(t, db, menuID), "菜单 %d 应恰好一条 view 按钮", menuID)

		var btn system.SysBaseMenuBtn
		require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, viewButtonName).First(&btn).Error)
		require.Equal(t, viewButtonDesc, btn.Desc)

		var grants []system.SysAuthorityBtn
		require.NoError(t, db.Where("sys_menu_id = ? AND sys_base_menu_btn_id = ?", menuID, btn.ID).Find(&grants).Error)
		require.Len(t, grants, len(roles))
		gotRoles := make(map[uint]bool, len(grants))
		for _, g := range grants {
			require.EqualValues(t, menuID, g.SysMenuID)
			require.EqualValues(t, btn.ID, g.SysBaseMenuBtnID)
			gotRoles[g.AuthorityId] = true
		}
		for _, role := range roles {
			require.True(t, gotRoles[role], "菜单 %d 应授权角色 %d", menuID, role)
		}
		totalGrants += len(roles)
	}

	// 23 条 = 2+3+3+3+2×6，与 T1 文档预期一致
	var totalRows int64
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Count(&totalRows).Error)
	require.EqualValues(t, totalGrants, totalRows)
	require.Equal(t, 23, totalGrants)

	// 不需要改造的菜单不得出现 view 按钮
	require.EqualValues(t, 0, countActiveViewButtons(t, db, areaID))
	var areaGrants int64
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Where("sys_menu_id = ?", areaID).Count(&areaGrants).Error)
	require.EqualValues(t, 0, areaGrants)
}

func TestSyncViewButtonsIsIdempotent(t *testing.T) {
	db := viewButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "energyDevice", 888, 1000)

	require.NoError(t, syncViewButtons(db))
	require.NoError(t, syncViewButtons(db))
	// 走一次生产入口（读 global.GVA_DB），确认重复启动也不会重复插入
	ensureViewButtons()

	require.EqualValues(t, 1, countActiveViewButtons(t, db, menuID))
	var btn system.SysBaseMenuBtn
	require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, viewButtonName).First(&btn).Error)

	var btnRows, grantRows int64
	require.NoError(t, db.Unscoped().Model(&system.SysBaseMenuBtn{}).Count(&btnRows).Error)
	require.EqualValues(t, 1, btnRows)
	require.NoError(t, db.Model(&system.SysAuthorityBtn{}).Count(&grantRows).Error)
	require.EqualValues(t, 2, grantRows)
}

func TestSyncViewButtonsSkipsMissingMenu(t *testing.T) {
	db := viewButtonTestDB(t)
	// 只建其中一个菜单，其余 9 个在库里不存在。
	presentID := seedViewButtonMenu(t, db, "devRepair", 888, 1000, 1002)

	require.NoError(t, syncViewButtons(db))

	var btnRows int64
	require.NoError(t, db.Unscoped().Model(&system.SysBaseMenuBtn{}).Count(&btnRows).Error)
	require.EqualValues(t, 1, btnRows)
	require.EqualValues(t, 1, countActiveViewButtons(t, db, presentID))
}

func TestSyncViewButtonsRepairsSoftDeletedAndDuplicateButtons(t *testing.T) {
	db := viewButtonTestDB(t)
	menuID := seedViewButtonMenu(t, db, "chemMfgOrder", 888, 1000)

	// 历史脏数据：一条被软删的 view 按钮 + 一条重复的、desc 不正确的有效按钮。
	softDeleted := system.SysBaseMenuBtn{Name: viewButtonName, Desc: "旧查看", SysBaseMenuID: menuID}
	require.NoError(t, db.Create(&softDeleted).Error)
	require.NoError(t, db.Delete(&system.SysBaseMenuBtn{}, softDeleted.ID).Error)

	duplicate := system.SysBaseMenuBtn{Name: viewButtonName, Desc: "错误描述", SysBaseMenuID: menuID}
	require.NoError(t, db.Create(&duplicate).Error)
	require.NoError(t, db.Create(&system.SysAuthorityBtn{
		AuthorityId: 9528, SysMenuID: menuID, SysBaseMenuBtnID: duplicate.ID,
	}).Error)

	require.NoError(t, syncViewButtons(db))

	// 恢复 id 最小的那条并纠正 desc，重复行被清理，最终只有一条有效按钮。
	require.EqualValues(t, 1, countActiveViewButtons(t, db, menuID))
	var btn system.SysBaseMenuBtn
	require.NoError(t, db.Where("sys_base_menu_id = ? AND name = ?", menuID, viewButtonName).First(&btn).Error)
	require.Equal(t, softDeleted.ID, btn.ID)
	require.Equal(t, viewButtonDesc, btn.Desc)

	var allBtnRows int64
	require.NoError(t, db.Unscoped().Model(&system.SysBaseMenuBtn{}).Count(&allBtnRows).Error)
	require.EqualValues(t, 1, allBtnRows)

	// 指向被清理重复行的历史授权不保留，只保留菜单当前角色的授权。
	var grants []system.SysAuthorityBtn
	require.NoError(t, db.Where("sys_menu_id = ?", menuID).Find(&grants).Error)
	require.Len(t, grants, 2)
	for _, g := range grants {
		require.Equal(t, btn.ID, g.SysBaseMenuBtnID)
		require.NotEqualValues(t, 9528, g.AuthorityId)
	}
}

func TestSyncViewButtonsWithoutDatabase(t *testing.T) {
	require.Error(t, syncViewButtons(nil))
}
