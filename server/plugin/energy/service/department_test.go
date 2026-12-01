package service

import (
	"fmt"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model/request"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// setupDB 每个用例一个独立的内存库，避免共享缓存串数据
func setupDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err = db.AutoMigrate(
		&model.Department{}, &model.Area{}, &model.UserDept{}, &model.Device{}, &model.Meter{},
	); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	global.GVA_DB = db
	return db
}

func mustCreateDept(t *testing.T, code, name string, parentID uint) model.Department {
	t.Helper()
	d := model.Department{Code: code, Name: name, ParentID: parentID, Sort: 1}
	if err := Department.CreateDepartment(&d); err != nil {
		t.Fatalf("创建部门 %s 失败: %v", code, err)
	}
	return d
}

func TestDepartmentTreeNestedThreeLevels(t *testing.T) {
	setupDB(t)

	root := mustCreateDept(t, "D1", "生产部", 0)
	mid := mustCreateDept(t, "D2", "生产车间A", root.ID)
	leaf := mustCreateDept(t, "D3", "A号厂房班组", mid.ID)

	tree, err := Department.GetDepartmentTree(nil)
	if err != nil {
		t.Fatalf("取部门树失败: %v", err)
	}
	if len(tree) != 1 {
		t.Fatalf("期望 1 个根节点，实际 %d", len(tree))
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].ID != mid.ID {
		t.Fatalf("第二层不正确: %+v", tree[0].Children)
	}
	if len(tree[0].Children[0].Children) != 1 || tree[0].Children[0].Children[0].ID != leaf.ID {
		t.Fatalf("第三层丢失: %+v", tree[0].Children[0].Children)
	}
}

func TestDepartmentTreeScoped(t *testing.T) {
	setupDB(t)

	root := mustCreateDept(t, "D1", "生产部", 0)
	mid := mustCreateDept(t, "D2", "生产车间A", root.ID)
	other := mustCreateDept(t, "D9", "行政部", 0)

	tree, err := Department.GetDepartmentTree([]uint{root.ID, mid.ID})
	if err != nil {
		t.Fatalf("取部门树失败: %v", err)
	}
	if len(tree) != 1 || tree[0].ID != root.ID {
		t.Fatalf("数据权限过滤后应只剩生产部，实际 %+v", tree)
	}
	if tree[0].Children[0].ID != mid.ID {
		t.Fatalf("子部门丢失")
	}
	if other.ID == tree[0].ID {
		t.Fatalf("不应包含行政部")
	}

	empty, err := Department.GetDepartmentTree([]uint{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("空权限应返回空树，实际 %v / %v", empty, err)
	}
}

func TestDeleteDepartmentGuards(t *testing.T) {
	setupDB(t)

	root := mustCreateDept(t, "D1", "生产部", 0)
	mustCreateDept(t, "D2", "生产车间A", root.ID)

	if err := Department.DeleteDepartment(root.ID); err == nil {
		t.Fatalf("有子部门时不应删除成功")
	}

	leaf := mustCreateDept(t, "D3", "独立部门", 0)
	if err := global.GVA_DB.Create(&model.Area{Code: "A1", Name: "A号厂房", DeptID: leaf.ID, AreaM2: 100}).Error; err != nil {
		t.Fatalf("造区域失败: %v", err)
	}
	if err := Department.DeleteDepartment(leaf.ID); err == nil {
		t.Fatalf("有区域挂靠时不应删除成功")
	}

	clean := mustCreateDept(t, "D4", "空部门", 0)
	if err := Department.DeleteDepartment(clean.ID); err != nil {
		t.Fatalf("空部门应可删除: %v", err)
	}
}

func TestUpdateDepartmentRejectsCycle(t *testing.T) {
	setupDB(t)

	root := mustCreateDept(t, "D1", "生产部", 0)
	mid := mustCreateDept(t, "D2", "生产车间A", root.ID)
	leaf := mustCreateDept(t, "D3", "班组", mid.ID)

	// 把根部门的上级设成自己的孙子，必须被拒绝
	root.ParentID = leaf.ID
	if err := Department.UpdateDepartment(root); err == nil {
		t.Fatalf("形成环的更新不应成功")
	}

	// 自己当自己的上级
	root.ParentID = root.ID
	if err := Department.UpdateDepartment(root); err == nil {
		t.Fatalf("上级=自己不应成功")
	}
}

func TestScopeDeptIDs(t *testing.T) {
	setupDB(t)

	root := mustCreateDept(t, "D1", "生产部", 0)
	mid := mustCreateDept(t, "D2", "生产车间A", root.ID)
	mustCreateDept(t, "D9", "行政部", 0)

	if err := global.GVA_DB.Create(&model.UserDept{UserID: 7, DeptID: mid.ID, Position: "车间主任"}).Error; err != nil {
		t.Fatalf("造用户归属失败: %v", err)
	}

	ids, err := GetScopeDeptIDs(7)
	if err != nil {
		t.Fatalf("取数据权限失败: %v", err)
	}
	if len(ids) != 1 || ids[0] != mid.ID {
		t.Fatalf("期望只看到本部门，实际 %v", ids)
	}

	ids, err = GetScopeDeptIDs(99)
	if err != nil || ids != nil {
		t.Fatalf("无归属记录应为 nil（不限部门），实际 %v / %v", ids, err)
	}
	_ = request.DepartmentTree{}
}
