package energy

import (
	"context"

	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/initialize"
	interfaces "github.com/flipped-aurora/gin-vue-admin/server/utils/plugin/v2"
	"github.com/gin-gonic/gin"
)

var _ interfaces.Plugin = (*plugin)(nil)

var Plugin = new(plugin)

type plugin struct{}

func init() {
	interfaces.Register(Plugin)
}

func (p *plugin) Register(group *gin.Engine) {
	ctx := context.Background()
	initialize.Gorm(ctx)       // 建表 + 默认数据
	initialize.Api(ctx)        // 注册接口权限
	initialize.Menu(ctx)       // 注册菜单
	initialize.Dictionary(ctx) // 注册字典
	initialize.Router(group)
	initialize.Cron() // 提醒扫描定时任务
}
