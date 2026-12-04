package service

import (
	"fmt"
	"os"
	"testing"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// 甲方真实模板，放在仓库 business/ 下
const masterTemplate = "../../../../business/2026--能碳管理平台_基础数据模板_v2(2).xlsx"

func setupImportDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err = db.AutoMigrate(
		&model.Enterprise{}, &model.Department{}, &model.Area{}, &model.UserDept{},
		&model.Device{}, &model.DeviceEnergy{}, &model.Meter{}, &model.EnergyPrice{}, &model.PricePeriod{},
		&model.Factor{}, &model.EnergyDaily{}, &model.PvDevice{}, &model.PvDaily{},
		&model.AlarmRule{}, &model.AlarmRecord{}, &model.KpiTarget{},
		&model.Material{}, &model.MfgProduct{}, &model.MfgPlan{}, &model.MfgWorkOrder{}, &model.MfgReport{},
		&model.MfgFeeding{}, &model.MfgFeedingLine{}, &model.MfgInbound{}, &model.MfgInboundLine{},
		&model.MfgInbound{}, &model.MfgInboundLine{},
		&model.DevStatusLog{}, &model.DevMaintainPlan{}, &model.DevMaintainRecord{},
		&model.DevRepairOrder{}, &model.DevPredictRule{},
		&model.QaItem{}, &model.QaInspection{}, &model.QaInspectionDetail{},
	); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	// 只用到这几列，建个最小 sys_users 供人员匹配
	if err = db.Exec(`CREATE TABLE sys_users (
		id INTEGER PRIMARY KEY, username TEXT, nick_name TEXT, deleted_at DATETIME
	)`).Error; err != nil {
		t.Fatalf("建 sys_users 失败: %v", err)
	}
	global.GVA_DB = db
	return db
}

func countOf(t *testing.T, db *gorm.DB, m any) int64 {
	t.Helper()
	var n int64
	if err := db.Model(m).Count(&n).Error; err != nil {
		t.Fatalf("统计失败: %v", err)
	}
	return n
}

func TestImportMasterRealTemplate(t *testing.T) {
	db := setupImportDB(t)

	f, err := os.Open(masterTemplate)
	if err != nil {
		t.Skipf("找不到甲方模板文件，跳过: %v", err)
	}
	defer f.Close()

	res, err := ImportMaster(f, false)
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	t.Logf("总计 成功=%d 跳过=%d", res.Total, res.Failed)
	for _, s := range res.Sheets {
		t.Logf("%-20s 成功=%-3d 跳过=%-3d", s.Sheet, s.Success, s.Skipped)
		for _, e := range s.Errors {
			t.Logf("    ! %s", e)
		}
	}

	// 模板里的行数：部门 12 / 区域 10 / 设备 14 / 仪表 9 / 因子 8 / 报警 10（碳排 3 条按设计跳过）/ 光伏 6
	// 企业基本信息不在内：甲方模板的「填写值」列是空的，示例写在最后一列，不应当成数据导入
	checks := []struct {
		name string
		got  int64
		want int64
	}{
		{"企业档案", countOf(t, db, &model.Enterprise{}), 0},
		{"部门", countOf(t, db, &model.Department{}), 12},
		{"区域", countOf(t, db, &model.Area{}), 10},
		{"设备", countOf(t, db, &model.Device{}), 14},
		{"仪表", countOf(t, db, &model.Meter{}), 9},
		{"排放因子", countOf(t, db, &model.Factor{}), 8},
		{"报警规则", countOf(t, db, &model.AlarmRule{}), 10},
		{"光伏设备", countOf(t, db, &model.PvDevice{}), 6},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s 数量不对：期望 %d，实际 %d", c.name, c.want, c.got)
		}
	}

	// 价格方案：1 条复费率 + 5 条其他能源
	if n := countOf(t, db, &model.EnergyPrice{}); n < 6 {
		t.Errorf("价格方案数量不足：期望 >=6，实际 %d", n)
	}
	// 电价时段：尖峰2 + 高峰3 + 平段2 + 谷段1 = 8
	if n := countOf(t, db, &model.PricePeriod{}); n != 8 {
		t.Errorf("电价时段数量不对：期望 8，实际 %d", n)
	}
	// 每日用量：10 天 × 4 类能源
	if n := countOf(t, db, &model.EnergyDaily{}); n != 40 {
		t.Errorf("每日用量数量不对：期望 40，实际 %d", n)
	}

	// 人员全部匹配不到（测试库没有 sys_users 数据），应全部跳过并给出可读提示
	var staffSheet *SheetResult
	for i := range res.Sheets {
		if res.Sheets[i].Sheet == "4.人员信息" {
			staffSheet = &res.Sheets[i]
		}
	}
	if staffSheet == nil || staffSheet.Skipped != 8 {
		t.Errorf("人员信息应全部跳过并提示先建账号，实际 %+v", staffSheet)
	}
}

func TestImportMasterRelationsResolved(t *testing.T) {
	db := setupImportDB(t)

	f, err := os.Open(masterTemplate)
	if err != nil {
		t.Skipf("找不到甲方模板文件，跳过: %v", err)
	}
	defer f.Close()
	if _, err = ImportMaster(f, false); err != nil {
		t.Fatalf("导入失败: %v", err)
	}

	// 区域必须挂到部门上
	var area model.Area
	if err = db.Where("name = ?", "A号厂房").First(&area).Error; err != nil {
		t.Fatalf("没导到 A号厂房: %v", err)
	}
	if area.DeptID == 0 {
		t.Errorf("A号厂房的所属部门没解析出来")
	}
	if area.AreaM2 != 15000 {
		t.Errorf("A号厂房面积应为 15000，实际 %v", area.AreaM2)
	}

	// 设备必须挂到部门 + 区域
	var dev model.Device
	if err = db.Where("name = ?", "定子绕线机").First(&dev).Error; err != nil {
		t.Fatalf("没导到定子绕线机: %v", err)
	}
	if dev.DeptID == 0 || dev.AreaID == 0 {
		t.Errorf("设备的部门/区域没解析出来: deptId=%d areaId=%d", dev.DeptID, dev.AreaID)
	}
	if dev.RatedPower != 45 {
		t.Errorf("定子绕线机额定功率应为 45，实际 %v", dev.RatedPower)
	}

	// 仪表必须绑定到能源类型，气表不能默认成电
	var gasMeter model.Meter
	if err = db.Where("code = ?", "#M-2022008").First(&gasMeter).Error; err != nil {
		t.Fatalf("没导到 #001号气表: %v", err)
	}
	if gasMeter.EnergyType != model.EnergyGas {
		t.Errorf("气表的能源类型应为「天然气」，实际 %q", gasMeter.EnergyType)
	}

	// 部门层级：生产车间A 的上级应是 生产部
	var prod, workshop model.Department
	db.Where("name = ?", "生产部").First(&prod)
	workshop = deptByName(t, db, "生产车间A")
	if workshop.ParentID != prod.ID {
		t.Errorf("生产车间A 的上级部门应为生产部(id=%d)，实际 %d", prod.ID, workshop.ParentID)
	}

	// 每日用量：日期解析正确，能源单位正确
	var d model.EnergyDaily
	if err = db.Where("stat_date = ? AND energy_type = ?", "2025-04-01", model.EnergyElectricity).First(&d).Error; err != nil {
		t.Fatalf("没导到 2025-04-01 的用电量: %v", err)
	}
	if d.UsageAmount != 5200 || d.Unit != "kWh" {
		t.Errorf("2025-04-01 用电量应为 5200 kWh，实际 %v %s", d.UsageAmount, d.Unit)
	}

	// 设备类报警规则默认停用（无数据源）
	var devRules int64
	db.Model(&model.AlarmRule{}).Where("rule_type = ? AND enabled = ?", model.AlarmDevice, true).Count(&devRules)
	if devRules != 0 {
		t.Errorf("设备异常规则应默认停用，实际有 %d 条启用", devRules)
	}
}

func deptByName(t *testing.T, db *gorm.DB, name string) model.Department {
	t.Helper()
	var d model.Department
	if err := db.Where("name = ?", name).First(&d).Error; err != nil {
		t.Fatalf("没导到部门 %s: %v", name, err)
	}
	return d
}
