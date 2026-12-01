package service

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"gorm.io/gorm"
)

// 基础数据模块的公共增删改查。各业务模块只写自己的校验与查询条件，
// 不重复写 SQL。

func CrudCreate[T any](d *T) error {
	return global.GVA_DB.Create(d).Error
}

// CrudUpdate 全字段更新（含零值）。
// 用 Select("*") 是因为 gorm 的 Updates(结构体) 会跳过零值字段，
// 导致「清空备注」「部门改回顶级」这类操作静默失效。
func CrudUpdate[T any](id uint, d *T) error {
	return global.GVA_DB.Model(new(T)).
		Where("id = ?", id).
		Select("*").
		Omit("id", "created_at", "deleted_at").
		Updates(d).Error
}

func CrudDelete[T any](id uint) error {
	return global.GVA_DB.Where("id = ?", id).Delete(new(T)).Error
}

func CrudDeleteByIds[T any](ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	return global.GVA_DB.Where("id IN ?", ids).Delete(new(T)).Error
}

func CrudFind[T any](id uint) (T, error) {
	var out T
	err := global.GVA_DB.Where("id = ?", id).First(&out).Error
	return out, err
}

// CrudExists 判断某条件下是否已有记录，用于唯一性校验与关联引用校验。
func CrudExists[T any](where string, args ...any) (bool, error) {
	var cnt int64
	err := global.GVA_DB.Model(new(T)).Where(where, args...).Count(&cnt).Error
	return cnt > 0, err
}

// CrudList 分页查询。filter 拼搜索条件，scoped 套数据权限，两者都可为 nil。
// 默认按 id 倒序（录入顺序）；业务单据要按业务日期展示时用 CrudListOrdered。
func CrudList[T any](page, pageSize int, filter, scoped func(*gorm.DB) *gorm.DB) (list []T, total int64, err error) {
	return CrudListOrdered[T](page, pageSize, filter, scoped, "")
}

// CrudListOrdered 分页查询并指定排序。
// order 只由调用方以常量传入（如 "req_date desc, id desc"），不接收用户输入；
// 传空字符串时回到默认的 id 倒序。
func CrudListOrdered[T any](page, pageSize int, filter, scoped func(*gorm.DB) *gorm.DB, order string) (list []T, total int64, err error) {
	list = []T{}
	db := global.GVA_DB.Model(new(T))
	if scoped != nil {
		db = scoped(db)
	}
	if filter != nil {
		db = filter(db)
	}
	if err = db.Count(&total).Error; err != nil {
		return
	}
	if pageSize > 0 {
		if page <= 0 {
			page = 1
		}
		// 上限放宽到 1000：批量录入的表格需要一次拉回整段区间的数据，不能只拿前 100 条
		if pageSize > 1000 {
			pageSize = 1000
		}
		db = db.Offset((page - 1) * pageSize).Limit(pageSize)
	}
	if order == "" {
		order = "id desc"
	}
	err = db.Order(order).Find(&list).Error
	return
}

// CrudListAll 不分页，用于下拉选项等场景。
func CrudListAll[T any](filter func(*gorm.DB) *gorm.DB, order string) (list []T, err error) {
	list = []T{}
	db := global.GVA_DB.Model(new(T))
	if filter != nil {
		db = filter(db)
	}
	if order != "" {
		db = db.Order(order)
	}
	err = db.Find(&list).Error
	return
}
