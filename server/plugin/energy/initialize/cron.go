package initialize

import (
	"sync"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/service"
	"go.uber.org/zap"
)

var cronOnce sync.Once

// Cron 注册报警扫描定时任务：每天 00:10 扫前一天。
// 用 sync.Once 是因为插件注册可能在数据库就绪事件里被触发多次，
// 不拦一下会挂上多个相同的 cron。
func Cron() {
	cronOnce.Do(func() {
		if global.GVA_Timer == nil {
			zap.L().Warn("定时器未初始化，跳过能碳报警扫描任务")
			return
		}
		_, err := global.GVA_Timer.AddTaskByFunc(
			"energyAlarm",
			"10 0 * * *", // 每天 00:10
			func() {
				date := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
				res, e := service.ScanAlarms(date)
				if e != nil {
					zap.L().Error("能碳报警扫描失败", zap.Error(e))
					return
				}
				zap.L().Info("能碳报警扫描完成",
					zap.String("date", res.Date),
					zap.Int("rules", res.Rules),
					zap.Int("created", res.Created))
			},
			"能碳平台用能超标报警扫描",
		)
		if err != nil {
			zap.L().Error("注册能碳报警定时任务失败", zap.Error(err))
		}
	})
}
