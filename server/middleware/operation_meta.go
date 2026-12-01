package middleware

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// 操作日志的业务语义推导。
//
// GVA 原生只记 method + path，翻日志看到的是
//   POST /energy/purOrder/audit?ID=12
// 对运维和审计都不友好。这里补三个字段，把一条日志变成
//   「张三 | 2026-11-05 10:23 | 采购管理 | 审核 | CGDD20261104025 | 10.0.0.8 | 成功」

// moduleByPrefix API 路径前缀 → 业务模块名。
// 按业务域分组，和左侧菜单的顺序基本一致。
var moduleByPrefix = map[string]string{
	// 采购
	"purOrder": "采购订单", "purReceiptNotice": "收料通知单",
	"purInbound": "采购入库单", "purReturn": "采购退货单",
	// 生产
	"mfgPlan": "生产计划", "mfgWorkOrder": "生产工单",
	"mfgFeeding": "领料单", "mfgReturn": "退料单",
	"mfgInbound": "生产入库单", "mfgByproduct": "联副产品",
	"mfgReport": "工单报工",
	// 销售
	"salOrder": "销售订单", "salDeliveryNotice": "发货通知单",
	"salOutbound": "销售出库单", "salReturn": "销售退货单",
	// 仓储
	"stock": "库存台账", "weighbridge": "过磅管理",
	// 质量
	"qaItem": "检验项配置", "qaInspection": "检验单",
	"qaInspectionDetail": "检验明细", "qaSample": "留样管理",
	"qa": "质量统计", "spc": "SPC 分析",
	// 主数据
	"material": "物料主数据", "bom": "配方管理", "route": "工艺路线",
	"supplier": "供应商", "customer": "客户", "warehouse": "仓库",
	"location": "仓位/罐区", "team": "班组管理", "unit": "计量单位",
	"enterprise": "企业档案", "department": "部门管理", "area": "区域建筑",
	"device": "设备台账", "meter": "计量仪表", "pvDevice": "光伏设备",
	// 成本与能源
	"cost": "成本核算", "usage": "用量录入", "pvDaily": "光伏发电量",
	"analysis": "能耗分析", "report": "报表中心", "import": "数据导入",
	"alarmRule": "报警规则", "alarmRecord": "报警记录", "alarm": "报警引擎",
	"dashboard": "驾驶舱", "kpiTarget": "KPI 目标",
	// 设备
	"devStatusLog": "设备状态", "devMaintainPlan": "维保计划",
	"devMaintainRecord": "维保记录", "devRepair": "设备维修",
	"devPredictRule": "预测性维护", "devPredict": "预测扫描", "dev": "设备管理",
	// 系统
	"user": "用户管理", "menu": "菜单管理", "authority": "角色管理",
	"authorityBtn": "角色按钮", "api": "API 管理", "casbin": "权限策略",
	"sysDictionary": "字典管理", "sysDictionaryDetail": "字典详情",
	"sysParams": "参数管理", "sysOperationRecord": "操作日志",
	"sysLoginLog": "登录日志", "sysError": "错误日志", "sysVersion": "版本管理",
	"jwt": "令牌", "base": "登录", "init": "初始化",
	"fileUploadAndDownload": "文件管理", "sysOperationRecordApi": "操作日志",
	"autocodeTemplate": "代码模板", "autoCode": "代码生成器",
	"sysExportTemplate": "导出模板", "skills": "技能配置",
}

// actionByLastSeg 路径末段 → 动作名。命中就用，没命中退回按 HTTP 方法判断。
var actionByLastSeg = map[string]string{
	"create": "新增", "update": "修改", "delete": "删除",
	"deleteByIds": "批量删除", "list": "查询", "find": "查询", "all": "查询",
	"audit": "审核", "unaudit": "弃审",
	"batch": "批量录入", "import": "导入", "export": "导出",
	"genOrders": "下达工单", "genInspection": "送检",
	"pushNotice": "下推收料", "pushInbound": "下推入库",
	"pushOutbound": "下推出库", "start": "启动",
	"recalc": "重算", "recalcFeed": "重算领料",
	"handle": "处理", "scan": "扫描",
	"transfer": "调拨", "check": "盘点",
	"coa": "生成 COA", "confirmCoa": "出具 COA",
	"saveLines": "保存明细", "saveSteps": "保存步骤",
	"saveLinks": "保存父子关系", "calcByBom": "按配方算料",
	"convert": "单位换算", "groups": "查询", "demand": "查询",
	"login": "登录", "logout": "登出", "captcha": "获取验证码",
	"setUserAuthorities": "分配角色", "setUserAuthority": "分配角色",
	"resetPassword": "重置密码", "changePassword": "修改密码",
	"admin_register": "新增用户", "setSelfInfo": "修改个人信息",
	"getMenu": "查询菜单", "setMenuAuthority": "配置菜单权限",
	"updateCasbin": "配置接口权限", "getPolicyPathByAuthorityId": "查询接口权限",
}

// ParseModule 从请求路径推导业务模块。
// /energy/purOrder/audit → 采购订单
func ParseModule(path string) string {
	segs := splitPath(path)
	if len(segs) == 0 {
		return "其他"
	}
	// /energy/{resource}/... 或 /{resource}/...
	start := 0
	if segs[0] == "energy" {
		start = 1
	}
	if start >= len(segs) {
		return "其他"
	}
	if m, ok := moduleByPrefix[segs[start]]; ok {
		return m
	}
	return segs[start]
}

// ParseAction 推导动作名。优先看路径末段，否则按 HTTP 方法。
func ParseAction(path, method string) string {
	segs := splitPath(path)
	if len(segs) > 0 {
		if a, ok := actionByLastSeg[segs[len(segs)-1]]; ok {
			return a
		}
	}
	switch method {
	case http.MethodPost:
		return "新增"
	case http.MethodPut:
		return "修改"
	case http.MethodDelete:
		return "删除"
	case http.MethodGet:
		return "查询"
	}
	return method
}

// ParseTarget 从请求体或查询串里提取「操作对象」，优先取单据号/批号。
//
// 取到 code（单据号）最有价值——审计时直接能查到是哪张单。
// 退而求其次取 batchNo、name，最后取 ID。
func ParseTarget(body string, path, rawQuery string) string {
	// ① 单据号 / 批号 / 名称
	if body != "" {
		m := map[string]any{}
		if err := json.Unmarshal([]byte(body), &m); err == nil {
			// 单据类请求体是 {header:{...}, lines:[...]}，要往里钻一层
			if h, ok := m["header"].(map[string]any); ok {
				if v := pickStr(h, "code", "batchNo", "name"); v != "" {
					return v
				}
			}
			if v := pickStr(m, "code", "batchNo", "username", "name"); v != "" {
				return v
			}
			if v := pickID(m, "ID", "id"); v != "" {
				return v
			}
		}
	}

	// ② 查询串里的 ID（含 GVA 的 ?ID=12 和 ?id=12）
	if rawQuery != "" {
		if q, err := url.ParseQuery(rawQuery); err == nil {
			for _, k := range []string{"ID", "id", "orderId", "workOrderId", "batchNo", "code"} {
				if v := q.Get(k); v != "" {
					return v
				}
			}
		}
	}

	// 取不到就留空。界面上会显示「—」——
	// 把接口路径塞进「操作对象」没有意义，「接口」列已经记了路径。
	_ = path
	return ""
}

// ParseResult 判断这次操作成功还是失败。
//
// GVA 业务失败时 HTTP 仍是 200，真正的结果在响应 JSON 的 code 字段里，
// 所以不能只看 status。
func ParseResult(httpStatus int, resp string) string {
	if httpStatus >= 400 {
		return "失败"
	}
	if resp == "" {
		return "成功"
	}
	m := map[string]any{}
	if err := json.Unmarshal([]byte(resp), &m); err != nil {
		// 响应不是 JSON（比如导出文件），按 HTTP 状态算
		return "成功"
	}
	if c, ok := m["code"].(float64); ok && c != 0 {
		return "失败"
	}
	return "成功"
}

// ---- 内部小工具 ----

func splitPath(path string) []string {
	out := make([]string, 0, 4)
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func pickStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

func pickID(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k].(float64); ok && v > 0 {
			return strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return ""
}
