package api

import (
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"github.com/flipped-aurora/gin-vue-admin/server/utils"
	"github.com/gin-gonic/gin"
)

var Api = new(api)

type api struct{}

func getUserID(c *gin.Context) uint { return utils.GetUserID(c) }

func getUserName(c *gin.Context) string { return utils.GetUserName(c) }

// scopeOf 取当前用户可见部门范围：nil = 不限部门
func scopeOf(c *gin.Context) ([]uint, error) {
	return service.GetScopeDeptIDs(getUserID(c))
}
