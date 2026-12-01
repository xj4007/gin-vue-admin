package request

import "github.com/flipped-aurora/gin-vue-admin/server/model/common/request"

// DepartmentSearch 部门查询条件
type DepartmentSearch struct {
	Keyword  string `json:"keyword" form:"keyword"`
	ParentID *uint  `json:"parentId" form:"parentId"`
	request.PageInfo
}

// DepartmentTree 部门树节点
type DepartmentTree struct {
	ID         uint             `json:"ID"`
	Code       string           `json:"code"`
	Name       string           `json:"name"`
	ShortCode  string           `json:"shortCode"`
	ParentID   uint             `json:"parentId"`
	LeaderName string           `json:"leaderName"`
	Sort       int              `json:"sort"`
	Children   []DepartmentTree `json:"children"`
}
