package system

import (
	"errors"
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	commonReq "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"
	sysModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 超管账号 admin 只允许本人查看和操作：
// 1) 其他管理员在用户管理列表/搜索里看不到该账号；
// 2) 即使绕过页面直接调接口，也不能编辑、改角色、删除或重置该账号的密码。

func setupUserDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err = db.AutoMigrate(&sysModel.SysAuthority{}, &sysModel.SysUser{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	global.GVA_DB = db
	return db
}

type userFixture struct {
	admin     sysModel.SysUser
	adminTest sysModel.SysUser
	normal    sysModel.SysUser
}

func seedUsers(t *testing.T, db *gorm.DB) userFixture {
	t.Helper()
	db.Create(&sysModel.SysAuthority{AuthorityId: 888, AuthorityName: "管理员"})
	db.Create(&sysModel.SysAuthority{AuthorityId: 1000, AuthorityName: "能源系统管理员", ParentId: pointerOf[uint](888)})
	db.Create(&sysModel.SysAuthority{AuthorityId: 1001, AuthorityName: "生产主管", ParentId: pointerOf[uint](1000)})

	f := userFixture{
		admin: sysModel.SysUser{
			UUID: uuid.New(), Username: sysModel.SuperAdminUsername, Password: "admin-pwd",
			NickName: "超管", AuthorityId: 888, Enable: 1,
		},
		adminTest: sysModel.SysUser{
			UUID: uuid.New(), Username: "admin_test", Password: "test-pwd",
			NickName: "测试管理员", AuthorityId: 1000, Enable: 1,
		},
		normal: sysModel.SysUser{
			UUID: uuid.New(), Username: "normal_user", Password: "normal-pwd",
			NickName: "普通用户", AuthorityId: 1001, Enable: 1,
		},
	}
	for _, u := range []*sysModel.SysUser{&f.admin, &f.adminTest, &f.normal} {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("创建用户失败: %v", err)
		}
	}
	return f
}

func pointerOf[T any](v T) *T {
	return &v
}

func listUserIDs(t *testing.T, list interface{}) []uint {
	t.Helper()
	users, ok := list.([]sysModel.SysUser)
	if !ok {
		t.Fatalf("用户列表类型异常: %T", list)
	}
	ids := make([]uint, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	return ids
}

func TestGetUserInfoListHidesSuperAdmin(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	page := systemReq.GetUserList{PageInfo: commonReq.PageInfo{Page: 1, PageSize: 10}}

	list, total, err := UserServiceApp.GetUserInfoList(page, f.adminTest.ID)
	if err != nil {
		t.Fatalf("管理员获取用户列表失败: %v", err)
	}
	if total != 2 {
		t.Errorf("非超管应只看到 2 个账号，实际 %d", total)
	}
	for _, id := range listUserIDs(t, list) {
		if id == f.admin.ID {
			t.Fatalf("非超管不应在用户列表中看到 admin 账号")
		}
	}

	_, total, err = UserServiceApp.GetUserInfoList(page, f.normal.ID)
	if err != nil {
		t.Fatalf("普通用户获取用户列表失败: %v", err)
	}
	if total != 2 {
		t.Errorf("普通用户也应只看到 2 个账号，实际 %d", total)
	}

	list, total, err = UserServiceApp.GetUserInfoList(page, f.admin.ID)
	if err != nil {
		t.Fatalf("超管获取用户列表失败: %v", err)
	}
	if total != 3 {
		t.Errorf("超管应看到全部 3 个账号，实际 %d", total)
	}
	foundAdmin := false
	for _, id := range listUserIDs(t, list) {
		if id == f.admin.ID {
			foundAdmin = true
		}
	}
	if !foundAdmin {
		t.Errorf("超管应能在用户列表中看到自己的账号")
	}
}

func TestGetUserInfoListSearchCannotLeakSuperAdmin(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	page := systemReq.GetUserList{
		PageInfo: commonReq.PageInfo{Page: 1, PageSize: 10},
		Username: "admin",
	}
	list, total, err := UserServiceApp.GetUserInfoList(page, f.adminTest.ID)
	if err != nil {
		t.Fatalf("按用户名搜索失败: %v", err)
	}
	if total != 1 {
		t.Errorf("非超管搜索 admin 只应命中 admin_test，实际 %d 条", total)
	}
	for _, id := range listUserIDs(t, list) {
		if id == f.admin.ID {
			t.Fatalf("搜索不应把 admin 账号返回给非超管")
		}
	}

	_, total, err = UserServiceApp.GetUserInfoList(page, f.admin.ID)
	if err != nil {
		t.Fatalf("超管按用户名搜索失败: %v", err)
	}
	// admin + admin_test 都命中 %admin%
	if total != 2 {
		t.Errorf("超管搜索 admin 应命中 2 条，实际 %d", total)
	}
}

// 判定依据必须是「账号是 admin」，不能退化成「角色是 888」：
// 线上曾存在持有角色 888 但不是 admin 的探测账号，这类账号同样不能查看/操作 admin。
func TestNonAdminWithSuperAdminRoleCannotSeeOrEditAdmin(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)
	probe := sysModel.SysUser{
		UUID: uuid.New(), Username: "perm_probe", Password: "x",
		NickName: "权限探针", AuthorityId: 888, Enable: 1,
	}
	if err := db.Create(&probe).Error; err != nil {
		t.Fatalf("创建角色 888 探测账号失败: %v", err)
	}

	page := systemReq.GetUserList{PageInfo: commonReq.PageInfo{Page: 1, PageSize: 10}}
	list, total, err := UserServiceApp.GetUserInfoList(page, probe.ID)
	if err != nil {
		t.Fatalf("角色 888 探测账号获取用户列表失败: %v", err)
	}
	if total != 3 {
		t.Errorf("角色 888 探测账号应只看到 3 个账号，实际 %d", total)
	}
	for _, id := range listUserIDs(t, list) {
		if id == f.admin.ID {
			t.Fatalf("持有角色 888 但不是 admin 的账号也不应看到 admin")
		}
	}

	if err := UserServiceApp.SetUserInfo(probe.ID, sysModel.SysUser{
		GVA_MODEL: global.GVA_MODEL{ID: f.admin.ID},
		NickName:  "被篡改",
	}); !errors.Is(err, ErrSuperAdminProtected) {
		t.Errorf("持有角色 888 但不是 admin 的账号编辑 admin 应被拒绝，实际 err=%v", err)
	}
}

func TestCheckUserManageable(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	if err := UserServiceApp.CheckUserManageable(f.adminTest.ID, f.admin.ID); !errors.Is(err, ErrSuperAdminProtected) {
		t.Errorf("admin_test 操作 admin 应被拒绝，实际 err=%v", err)
	}
	if err := UserServiceApp.CheckUserManageable(f.normal.ID, f.admin.ID); !errors.Is(err, ErrSuperAdminProtected) {
		t.Errorf("普通用户操作 admin 应被拒绝，实际 err=%v", err)
	}
	if err := UserServiceApp.CheckUserManageable(f.admin.ID, f.admin.ID); err != nil {
		t.Errorf("admin 操作自己应允许，实际 err=%v", err)
	}
	if err := UserServiceApp.CheckUserManageable(f.adminTest.ID, f.normal.ID); err != nil {
		t.Errorf("管理员操作普通用户应允许，实际 err=%v", err)
	}
}

func TestMutatingSuperAdminBlocked(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	// 编辑资料
	err := UserServiceApp.SetUserInfo(f.adminTest.ID, sysModel.SysUser{
		GVA_MODEL: global.GVA_MODEL{ID: f.admin.ID},
		NickName:  "被篡改",
		Enable:    2,
	})
	if !errors.Is(err, ErrSuperAdminProtected) {
		t.Fatalf("admin_test 编辑 admin 应被拒绝，实际 err=%v", err)
	}
	var admin sysModel.SysUser
	if err = db.First(&admin, "id = ?", f.admin.ID).Error; err != nil {
		t.Fatalf("重新读取 admin 失败: %v", err)
	}
	if admin.NickName != "超管" || admin.Enable != 1 {
		t.Errorf("admin 资料被改动了：nick=%q enable=%d", admin.NickName, admin.Enable)
	}

	// 修改角色
	err = UserServiceApp.SetUserAuthorities(f.adminTest.ID, f.adminTest.AuthorityId, f.admin.ID, []uint{1000})
	if !errors.Is(err, ErrSuperAdminProtected) {
		t.Fatalf("admin_test 修改 admin 角色应被拒绝，实际 err=%v", err)
	}
	var bindCount int64
	db.Model(&sysModel.SysUserAuthority{}).Where("sys_user_id = ?", f.admin.ID).Count(&bindCount)
	if bindCount != 0 {
		t.Errorf("admin 的角色绑定不应被改动，实际 %d 条", bindCount)
	}

	// 重置密码
	err = UserServiceApp.ResetPassword(f.adminTest.ID, f.admin.ID, "hacked-pwd")
	if !errors.Is(err, ErrSuperAdminProtected) {
		t.Fatalf("admin_test 重置 admin 密码应被拒绝，实际 err=%v", err)
	}
	if err = db.First(&admin, "id = ?", f.admin.ID).Error; err != nil {
		t.Fatalf("重新读取 admin 失败: %v", err)
	}
	if admin.Password != "admin-pwd" {
		t.Errorf("admin 密码被改动了")
	}

	// 删除
	err = UserServiceApp.DeleteUser(f.adminTest.ID, int(f.admin.ID))
	if !errors.Is(err, ErrSuperAdminProtected) {
		t.Fatalf("admin_test 删除 admin 应被拒绝，实际 err=%v", err)
	}
	if err = db.First(&admin, "id = ?", f.admin.ID).Error; err != nil {
		t.Errorf("admin 账号不应被删除：%v", err)
	}
}

func TestSuperAdminCanOperateSelf(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	if err := UserServiceApp.SetUserInfo(f.admin.ID, sysModel.SysUser{
		GVA_MODEL: global.GVA_MODEL{ID: f.admin.ID},
		NickName:  "超管本人",
		Enable:    1,
	}); err != nil {
		t.Fatalf("admin 编辑自己应成功: %v", err)
	}
	var admin sysModel.SysUser
	if err := db.First(&admin, "id = ?", f.admin.ID).Error; err != nil {
		t.Fatalf("读取 admin 失败: %v", err)
	}
	if admin.NickName != "超管本人" {
		t.Errorf("admin 自己编辑未生效，nick=%q", admin.NickName)
	}

	if err := UserServiceApp.ResetPassword(f.admin.ID, f.admin.ID, "new-pwd"); err != nil {
		t.Fatalf("admin 重置自己密码应成功: %v", err)
	}
}

func TestNonSuperAdminCanStillBeManaged(t *testing.T) {
	db := setupUserDB(t)
	f := seedUsers(t, db)

	if err := UserServiceApp.SetUserInfo(f.adminTest.ID, sysModel.SysUser{
		GVA_MODEL: global.GVA_MODEL{ID: f.normal.ID},
		NickName:  "改名成功",
		Enable:    1,
	}); err != nil {
		t.Fatalf("管理员编辑普通用户应成功: %v", err)
	}
	var normal sysModel.SysUser
	if err := db.First(&normal, "id = ?", f.normal.ID).Error; err != nil {
		t.Fatalf("读取普通用户失败: %v", err)
	}
	if normal.NickName != "改名成功" {
		t.Errorf("普通用户编辑未生效，nick=%q", normal.NickName)
	}

	if err := UserServiceApp.DeleteUser(f.adminTest.ID, int(f.normal.ID)); err != nil {
		t.Fatalf("管理员删除普通用户应成功: %v", err)
	}
}
