package initialize

import (
	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"go.uber.org/zap"
)

// 历史库里残留的「报警」统一改成「提醒」。
//
// 只改用户可见的文案字段，不改 API 路径、权限标识、表名/字段名：
//   - sys_apis 的 api_group 必须先改：RegisterApis 以 path+method+api_group
//     做 FirstOrCreate，先改旧行，新代码注册时才能命中，不会多出一套重复接口。
//   - 业务数据里的规则名/处理说明/维修描述，属于历史快照，也一起改，保证页面一致。
//
// 这些 SQL 是幂等的：改完之后 LIKE '%报警%' 命中 0 行，重启不会反复写。

func renameAlarmAPIGroups() {
	runAlarmWordingSQL([]string{
		"UPDATE sys_apis SET api_group = REPLACE(api_group, '报警', '提醒'), description = REPLACE(description, '报警', '提醒') WHERE api_group LIKE '%报警%' OR description LIKE '%报警%'",
	})
}

func renameAlarmWording() {
	runAlarmWordingSQL([]string{
		"UPDATE sys_base_menus SET title = REPLACE(title, '报警', '提醒') WHERE title LIKE '%报警%'",
		"UPDATE sys_apis SET api_group = REPLACE(api_group, '报警', '提醒'), description = REPLACE(description, '报警', '提醒') WHERE api_group LIKE '%报警%' OR description LIKE '%报警%'",
		"UPDATE sys_dictionaries SET name = REPLACE(name, '报警', '提醒'), `desc` = REPLACE(`desc`, '报警', '提醒') WHERE name LIKE '%报警%' OR `desc` LIKE '%报警%'",
		"UPDATE sys_operation_records SET module = REPLACE(module, '报警', '提醒'), target = REPLACE(target, '报警', '提醒'), action = REPLACE(action, '报警', '提醒') WHERE module LIKE '%报警%' OR target LIKE '%报警%' OR action LIKE '%报警%'",
		"UPDATE ent_alarm_rule SET name = REPLACE(name, '报警', '提醒'), remark = REPLACE(remark, '报警', '提醒') WHERE name LIKE '%报警%' OR remark LIKE '%报警%'",
		"UPDATE ent_alarm_record SET rule_name = REPLACE(rule_name, '报警', '提醒'), handle_remark = REPLACE(handle_remark, '报警', '提醒') WHERE rule_name LIKE '%报警%' OR handle_remark LIKE '%报警%'",
		"UPDATE dev_status_log SET remark = REPLACE(remark, '报警', '提醒') WHERE remark LIKE '%报警%'",
		"UPDATE dev_repair_order SET fault_desc = REPLACE(fault_desc, '报警', '提醒'), fault_cause = REPLACE(fault_cause, '报警', '提醒'), solution = REPLACE(solution, '报警', '提醒'), remark = REPLACE(remark, '报警', '提醒') WHERE fault_desc LIKE '%报警%' OR fault_cause LIKE '%报警%' OR solution LIKE '%报警%' OR remark LIKE '%报警%'",
	})
}

func runAlarmWordingSQL(statements []string) {
	for _, statement := range statements {
		if err := global.GVA_DB.Exec(statement).Error; err != nil {
			zap.L().Error("统一「提醒」文案失败", zap.String("sql", statement), zap.Error(err))
		}
	}
}
