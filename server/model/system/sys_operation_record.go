// 自动生成模板SysOperationRecord
package system

import (
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
)

// 如果含有time.Time 请自行import time包
type SysOperationRecord struct {
	global.GVA_MODEL
	Ip           string        `json:"ip" form:"ip" gorm:"column:ip;comment:请求ip"`                                   // 请求ip
	Method       string        `json:"method" form:"method" gorm:"column:method;comment:请求方法"`                       // 请求方法
	Path         string        `json:"path" form:"path" gorm:"column:path;comment:请求路径"`                             // 请求路径
	Status       int           `json:"status" form:"status" gorm:"column:status;comment:请求状态"`                       // 请求状态
	Latency      time.Duration `json:"latency" form:"latency" gorm:"column:latency;comment:延迟" swaggertype:"string"` // 延迟
	Agent        string        `json:"agent" form:"agent" gorm:"type:text;column:agent;comment:代理"`                  // 代理
	ErrorMessage string        `json:"error_message" form:"error_message" gorm:"column:error_message;comment:错误信息"`  // 错误信息

	// 下面是给「操作日志」用的业务语义字段。
	// GVA 原来只记 method/path，翻日志时看不出「谁在哪个模块干了什么」，
	// 所以从 path、method、body 里推导出人话版的模块名、动作、操作对象。
	Module string `json:"module" form:"module" gorm:"column:module;comment:业务模块;size:50;index"`   // 如「采购订单」
	Action string `json:"action" form:"action" gorm:"column:action;comment:动作;size:20;index"`         // 如「新增」「审核」
	Target string `json:"target" form:"target" gorm:"column:target;comment:操作对象;size:120"`          // 如「CGDD20261104025」
	Result string `json:"result" form:"result" gorm:"column:result;comment:业务结果;size:10;index"`     // 成功 / 失败
	Body         string        `json:"body" form:"body" gorm:"type:text;column:body;comment:请求Body"`                 // 请求Body
	Resp         string        `json:"resp" form:"resp" gorm:"type:text;column:resp;comment:响应Body"`                 // 响应Body
	UserID       int           `json:"user_id" form:"user_id" gorm:"column:user_id;comment:用户id"`                    // 用户id
	User         SysUser       `json:"user"`
}
