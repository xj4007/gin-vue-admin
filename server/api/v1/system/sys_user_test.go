package system

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/model/common/response"
	sysModel "github.com/flipped-aurora/gin-vue-admin/server/model/system"
	systemReq "github.com/flipped-aurora/gin-vue-admin/server/model/system/request"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 接口层回归：用户管理列表必须按操作者过滤超管账号，
// 编辑超管账号必须返回明确拒绝，而不是静默成功。

func setupAPIUserDB(t *testing.T) (adminID, adminTestID uint) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	global.GVA_LOG = zap.NewNop()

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

	db.Create(&sysModel.SysAuthority{AuthorityId: 888, AuthorityName: "管理员"})
	db.Create(&sysModel.SysAuthority{AuthorityId: 1000, AuthorityName: "能源系统管理员"})
	users := []*sysModel.SysUser{
		{UUID: uuid.New(), Username: sysModel.SuperAdminUsername, Password: "x", NickName: "超管", AuthorityId: 888, Enable: 1},
		{UUID: uuid.New(), Username: "admin_test", Password: "x", NickName: "测试管理员", AuthorityId: 1000, Enable: 1},
		{UUID: uuid.New(), Username: "normal_user", Password: "x", NickName: "普通用户", AuthorityId: 1000, Enable: 1},
	}
	for _, u := range users {
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("创建用户失败: %v", err)
		}
	}
	return users[0].ID, users[1].ID
}

func callUserAPI(t *testing.T, handler gin.HandlerFunc, method, path string, operatorID uint, body any) response.Response {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("序列化请求失败: %v", err)
	}
	c.Request = httptest.NewRequest(method, path, bytes.NewReader(payload))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("claims", &systemReq.CustomClaims{BaseClaims: systemReq.BaseClaims{ID: operatorID}})
	handler(c)

	var resp response.Response
	if err = json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v，body=%s", err, w.Body.String())
	}
	return resp
}

func TestAPIUserListHidesSuperAdmin(t *testing.T) {
	adminID, adminTestID := setupAPIUserDB(t)

	resp := callUserAPI(t, (&BaseApi{}).GetUserList, http.MethodPost, "/user/getUserList", adminTestID, map[string]any{
		"page": 1, "pageSize": 10,
	})
	if resp.Code != response.SUCCESS {
		t.Fatalf("获取用户列表失败: code=%d msg=%s", resp.Code, resp.Msg)
	}
	data, ok := resp.Data.(map[string]any)
	if !ok {
		t.Fatalf("响应 data 类型异常: %T", resp.Data)
	}
	if total, _ := data["total"].(float64); total != 2 {
		t.Errorf("admin_test 应只看到 2 个账号，实际 %v", data["total"])
	}
	list, ok := data["list"].([]any)
	if !ok {
		t.Fatalf("响应 list 类型异常: %T", data["list"])
	}
	for _, item := range list {
		user, _ := item.(map[string]any)
		if id, _ := user["ID"].(float64); uint(id) == adminID {
			t.Fatalf("admin_test 的用户列表不应包含 admin 账号")
		}
	}
}

func TestAPIEditSuperAdminRejected(t *testing.T) {
	adminID, adminTestID := setupAPIUserDB(t)

	resp := callUserAPI(t, (&BaseApi{}).SetUserInfo, http.MethodPut, "/user/setUserInfo", adminTestID, map[string]any{
		"ID": adminID, "nickName": "被篡改", "enable": 2,
	})
	if resp.Code != response.ERROR {
		t.Fatalf("admin_test 编辑 admin 应失败，实际 code=%d msg=%s", resp.Code, resp.Msg)
	}
	if resp.Msg != "超级管理员账号仅允许本人操作" {
		t.Errorf("拒绝提示不明确: %q", resp.Msg)
	}

	var admin sysModel.SysUser
	if err := global.GVA_DB.First(&admin, "id = ?", adminID).Error; err != nil {
		t.Fatalf("读取 admin 失败: %v", err)
	}
	if admin.NickName != "超管" || admin.Enable != 1 {
		t.Errorf("admin 资料被改动了：nick=%q enable=%d", admin.NickName, admin.Enable)
	}
}

func TestAPIResetSuperAdminPasswordRejected(t *testing.T) {
	adminID, adminTestID := setupAPIUserDB(t)

	resp := callUserAPI(t, (&BaseApi{}).ResetPassword, http.MethodPost, "/user/resetPassword", adminTestID, map[string]any{
		"ID": adminID, "password": "hacked-pwd",
	})
	if resp.Code != response.ERROR {
		t.Fatalf("admin_test 重置 admin 密码应失败，实际 code=%d msg=%s", resp.Code, resp.Msg)
	}
	if resp.Msg != "超级管理员账号仅允许本人操作" {
		t.Errorf("拒绝提示不明确: %q", resp.Msg)
	}
}
