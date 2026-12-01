package service

import "gorm.io/gorm"

// isNotFound 统一判断 gorm 的未找到错误
func isNotFound(err error) bool {
	return err != nil && err == gorm.ErrRecordNotFound
}
