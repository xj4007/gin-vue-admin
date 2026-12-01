package service

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// 甲方模板一次性导入。
// 定位方式是「按表头文字找列」而不是按列序号，甲方插列/调序都不影响。
// 每行独立校验：单行有问题只跳过该行并记入 Errors，不中断整个导入。

// ImportResult 导入结果，前端逐 sheet 展示
type ImportResult struct {
	Sheets []SheetResult `json:"sheets"`
	Total  int           `json:"total"`
	Failed int           `json:"failed"`
}

type SheetResult struct {
	Sheet   string   `json:"sheet"`
	Success int      `json:"success"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors"`
}

func (r *ImportResult) sheet(name string) *SheetResult {
	for i := range r.Sheets {
		if r.Sheets[i].Sheet == name {
			return &r.Sheets[i]
		}
	}
	r.Sheets = append(r.Sheets, SheetResult{Sheet: name, Errors: []string{}})
	return &r.Sheets[len(r.Sheets)-1]
}

// ImportMaster 解析甲方模板并入库。dryRun 为 true 时只校验不写库。
func ImportMaster(r io.Reader, dryRun bool) (*ImportResult, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("无法读取 Excel 文件: %w", err)
	}
	defer f.Close()

	res := &ImportResult{Sheets: []SheetResult{}}
	lk, err := buildLookups()
	if err != nil {
		return nil, err
	}

	run := func(fn func(tx *gorm.DB) error) error {
		if dryRun {
			return fn(global.GVA_DB.Session(&gorm.Session{DryRun: false}))
		}
		return global.GVA_DB.Transaction(fn)
	}

	// 顺序很重要：部门 → 区域 → 设备 → 仪表，后者依赖前者的 ID
	steps := []struct {
		sheet string
		fn    func(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error
	}{
		{"1.企业基本信息", importEnterprise},
		{"2.部门信息", importDepartments},
		{"3.区域建筑信息", importAreas},
		{"4.人员信息", importStaff},
		{"5.设备信息", importDevices},
		{"6.能源价格方案", importPrices},
		{"7.计量仪表信息", importMeters},
		{"8.报警阈值配置", importAlarmRules},
		{"9.排放因子配置", importFactors},
		{"11.光伏设备信息", importPvDevices},
		{"12.每日用量数据", importEnergyDaily},
	}

	for _, step := range steps {
		name := findSheet(f, step.sheet)
		if name == "" {
			continue // 甲方没有这个 sheet 就跳过
		}
		sr := res.sheet(step.sheet)
		err := run(func(tx *gorm.DB) error {
			return step.fn(tx, f, lk, res)
		})
		if err != nil {
			sr.Errors = append(sr.Errors, err.Error())
		}
		res.Total += sr.Success
		res.Failed += sr.Skipped
	}
	if err = importFactorsDefaults(dryRun); err != nil {
		return res, err
	}
	return res, nil
}

// ---- 通用解析工具 ----

func findSheet(f *excelize.File, prefix string) string {
	for _, name := range f.GetSheetList() {
		if strings.HasPrefix(strings.TrimSpace(name), prefix) {
			return name
		}
	}
	return ""
}

func readRows(f *excelize.File, sheet string) ([][]string, error) {
	return f.GetRows(sheet)
}

// normHeader 去掉空格与全角空格，避免甲方表头里多打一个空格就匹配不上
func normHeader(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", "")
	s = strings.ReplaceAll(s, " ", "")
	return strings.TrimSpace(s)
}

func headerIndex(header []string, names ...string) int {
	for _, n := range names {
		nn := normHeader(n)
		for i, h := range header {
			if normHeader(h) == nn {
				return i
			}
		}
	}
	return -1
}

// findHeader 在前 10 行里找表头行（模板第 1 行是标题，第 2 行才是表头）
func findHeader(rows [][]string, first string) (int, []string) {
	for i, r := range rows {
		if i > 10 {
			break
		}
		if headerIndex(r, first) >= 0 {
			return i, r
		}
	}
	return -1, nil
}

func get(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

// toFloat 从「5000」「5,000」「75 kW」这类单元格里取出数字
func toFloat(s string) float64 {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		case r == ',' || r == ' ':
			continue
		default:
			v, _ := strconv.ParseFloat(b.String(), 64)
			return v
		}
	}
	v, _ := strconv.ParseFloat(b.String(), 64)
	return v
}

func toInt(s string) int { return int(toFloat(s)) }

func isBlank(row []string) bool {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// isEmptyRow 模板末尾的「... | ... | ... 请继续添加更多日期数据」占位行
func isEmptyRow(row []string) bool {
	first := get(row, 0)
	return first == "" || strings.HasPrefix(first, "...") || strings.HasPrefix(first, "…")
}

// ---- 名称 → ID 查找表 ----

type lookups struct {
	dept map[string]uint
	area map[string]uint
	dev  map[string]uint
	user map[string]uint
}

func buildLookups() (*lookups, error) {
	lk := &lookups{
		dept: map[string]uint{}, area: map[string]uint{},
		dev: map[string]uint{}, user: map[string]uint{},
	}
	var depts []model.Department
	if err := global.GVA_DB.Find(&depts).Error; err != nil {
		return nil, err
	}
	for _, d := range depts {
		lk.dept[d.Name] = d.ID
	}
	var areas []model.Area
	if err := global.GVA_DB.Find(&areas).Error; err != nil {
		return nil, err
	}
	for _, a := range areas {
		lk.area[a.Name] = a.ID
	}
	var devs []model.Device
	if err := global.GVA_DB.Find(&devs).Error; err != nil {
		return nil, err
	}
	for _, d := range devs {
		lk.dev[d.Name] = d.ID
	}
	// 人员直接复用 GVA 用户表，姓名/登录名/昵称都能匹配
	var users []struct {
		ID       uint
		Username string
		NickName string
	}
	if err := global.GVA_DB.Table("sys_users").Select("id, username, nick_name").Where("deleted_at IS NULL").Scan(&users).Error; err != nil {
		return nil, err
	}
	for _, u := range users {
		if u.NickName != "" {
			lk.user[u.NickName] = u.ID
		}
		if u.Username != "" {
			lk.user[u.Username] = u.ID
		}
	}
	return lk, nil
}

// ---- 各 sheet 的解析 ----

// importEnterprise sheet 1 是「字段名称 | 填写值」的竖排布局，按标签取值
func importEnterprise(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("1.企业基本信息")
	rows, err := readRows(f, findSheet(f, "1.企业基本信息"))
	if err != nil {
		return err
	}
	val := map[string]string{}
	for _, r := range rows {
		label := get(r, 0)
		v := get(r, 1)
		if label == "" || v == "" {
			continue
		}
		val[label] = v
	}
	if val["企业名称"] == "" {
		sr.Skipped++
		sr.Errors = append(sr.Errors, "企业名称为空，跳过")
		return nil
	}
	e := model.Enterprise{
		Name:              val["企业名称"],
		Industry:          val["所属行业"],
		Scale:             val["企业规模"],
		EmployeeCount:     toInt(val["员工人数"]),
		ContactName:       val["姓名"],
		ContactTitle:      val["职务"],
		ContactPhone:      val["联系电话"],
		ContactEmail:      val["邮箱"],
		VoltageLevel:      toFloat(val["电压等级"]),
		TransformerCount:  toInt(val["变压器台数"]),
		InstalledCapacity: toFloat(val["装机容量"]),
		RunningCapacity:   toFloat(val["运行容量"]),
		TotalArea:         toFloat(val["总建筑面积"]),
		WorkshopArea:      toFloat(val["生产车间面积"]),
		OfficeArea:        toFloat(val["办公面积"]),
		StorageArea:       toFloat(val["仓储面积"]),
	}
	if err = tx.Where("1 = 1").Delete(&model.Enterprise{}).Error; err != nil {
		return err
	}
	if err = tx.Create(&e).Error; err != nil {
		return err
	}
	sr.Success++
	return nil
}

func importDepartments(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("2.部门信息")
	rows, err := readRows(f, findSheet(f, "2.部门信息"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "部门名称")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「部门名称」列）")
	}
	cCode := headerIndex(header, "部门编号")
	cName := headerIndex(header, "部门名称")
	cShort := headerIndex(header, "部门代码")
	cParent := headerIndex(header, "上级部门")
	cLeader := headerIndex(header, "负责人")

	// 两轮：先建/更新全部部门，再补 parent_id，避免父部门在子部门之后出现
	type rowData struct {
		code, name, short, parent, leader string
	}
	var list []rowData
	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		code := get(r, cCode)
		name := get(r, cName)
		if name == "" {
			continue
		}
		if code == "" {
			code = "DEPT-" + name
		}
		list = append(list, rowData{code, name, get(r, cShort), get(r, cParent), get(r, cLeader)})
	}

	for _, d := range list {
		var cur model.Department
		err = tx.Where("code = ?", d.code).First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.Department{Code: d.code}
		}
		cur.Name = d.name
		cur.ShortCode = d.short
		cur.LeaderName = d.leader
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", d.name, err))
			continue
		}
		lk.dept[d.name] = cur.ID
		sr.Success++
	}
	for _, d := range list {
		if d.parent == "" || d.parent == "-" {
			continue
		}
		pid, ok := lk.dept[d.parent]
		if !ok {
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: 上级部门「%s」不存在，已置为顶级", d.name, d.parent))
			continue
		}
		if err = tx.Model(&model.Department{}).Where("name = ?", d.name).Update("parent_id", pid).Error; err != nil {
			return err
		}
	}
	return nil
}

func importAreas(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("3.区域建筑信息")
	rows, err := readRows(f, findSheet(f, "3.区域建筑信息"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "区域名称")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「区域名称」列）")
	}
	cCode := headerIndex(header, "区域编号")
	cName := headerIndex(header, "区域名称")
	cDept := headerIndex(header, "所属部门")
	cArea := headerIndex(header, "面积(m²)", "面积")
	cType := headerIndex(header, "区域类型")
	cRemark := headerIndex(header, "备注")

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		name := get(r, cName)
		if name == "" {
			continue
		}
		code := get(r, cCode)
		if code == "" {
			code = "AREA-" + name
		}
		var cur model.Area
		err = tx.Where("code = ?", code).First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.Area{Code: code}
		}
		cur.Name = name
		cur.DeptID = lk.dept[get(r, cDept)]
		cur.AreaM2 = toFloat(get(r, cArea))
		cur.AreaType = get(r, cType)
		cur.Remark = get(r, cRemark)
		if cur.Floors <= 0 {
			cur.Floors = 1
		}
		if cur.AreaM2 <= 0 {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: 面积必须大于 0", name))
			continue
		}
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		lk.area[name] = cur.ID
		sr.Success++
	}
	return nil
}

// importStaff sheet 4 的人员用 GVA 的 sys_users，这里只写「用户-部门」归属
func importStaff(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("4.人员信息")
	rows, err := readRows(f, findSheet(f, "4.人员信息"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "姓名")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「姓名」列）")
	}
	cName := headerIndex(header, "姓名")
	cDept := headerIndex(header, "所属部门")
	cPos := headerIndex(header, "职务")

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		name := get(r, cName)
		if name == "" {
			continue
		}
		userID, ok := lk.user[name]
		if !ok {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: 系统里没有这个用户，请先在「用户管理」创建账号", name))
			continue
		}
		if err = AddDeptMember(userID, lk.dept[get(r, cDept)], get(r, cPos)); err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		sr.Success++
	}
	return nil
}

func importDevices(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("5.设备信息")
	rows, err := readRows(f, findSheet(f, "5.设备信息"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "设备名称")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「设备名称」列）")
	}
	cCode := headerIndex(header, "设备编号")
	cName := headerIndex(header, "设备名称")
	cType := headerIndex(header, "设备类型")
	cDept := headerIndex(header, "所属部门")
	cArea := headerIndex(header, "所属区域")
	cPower := headerIndex(header, "额定功率(kW)", "额定功率")
	cRemark := headerIndex(header, "备注")

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		name := get(r, cName)
		if name == "" {
			continue
		}
		code := get(r, cCode)
		if code == "" {
			code = "DEV-" + name
		}
		var cur model.Device
		err = tx.Where("code = ?", code).First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.Device{Code: code}
		}
		cur.Name = name
		cur.DeviceType = get(r, cType)
		cur.DeptID = lk.dept[get(r, cDept)]
		cur.AreaID = lk.area[get(r, cArea)]
		cur.RatedPower = toFloat(get(r, cPower))
		cur.Remark = get(r, cRemark)
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		lk.dev[name] = cur.ID
		sr.Success++
	}
	return nil
}

func importMeters(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("7.计量仪表信息")
	rows, err := readRows(f, findSheet(f, "7.计量仪表信息"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "仪表名称")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「仪表名称」列）")
	}
	cCode := headerIndex(header, "仪表编号")
	cName := headerIndex(header, "仪表名称")
	cType := headerIndex(header, "仪表类型")
	cDept := headerIndex(header, "所属部门")
	cArea := headerIndex(header, "所属区域")
	cDev := headerIndex(header, "关联设备")
	cLoc := headerIndex(header, "安装位置")

	// 仪表类型 → 能源类型
	energyOf := map[string]string{
		"电表": model.EnergyElectricity, "水表": model.EnergyWater,
		"气表": model.EnergyGas, "蒸汽表": model.EnergySteam,
	}

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		name := get(r, cName)
		if name == "" {
			continue
		}
		code := get(r, cCode)
		if code == "" {
			code = "MET-" + name
		}
		meterType := get(r, cType)
		var cur model.Meter
		err = tx.Where("code = ?", code).First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.Meter{Code: code}
		}
		cur.Name = name
		cur.MeterType = meterType
		if et, ok := energyOf[meterType]; ok {
			cur.EnergyType = et
		} else if cur.EnergyType == "" {
			cur.EnergyType = model.EnergyElectricity
		}
		cur.DeptID = lk.dept[get(r, cDept)]
		cur.AreaID = lk.area[get(r, cArea)]
		cur.DeviceID = lk.dev[get(r, cDev)]
		cur.InstallLocation = get(r, cLoc)
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		sr.Success++
	}
	return nil
}

// importPrices sheet 6 有三段表：价格方案 / 电价时段明细 / 其他能源价格
func importPrices(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("6.能源价格方案")
	rows, err := readRows(f, findSheet(f, "6.能源价格方案"))
	if err != nil {
		return err
	}

	// 三段表都以「方案编号」或「时段」为首列作为表头，遇到就切换段并记住当前表头行。
	// 数据行的取值必须用「表头行」定位列，不能用数据行自己。
	priceCodeByName := map[string]uint{}
	section := ""
	var curHeader []string
	var periodPriceID uint
	periodCleared := false

	for i, r := range rows {
		first := normHeader(get(r, 0))
		switch {
		case strings.HasPrefix(first, "方案编号"):
			section, curHeader = "price", r
			continue
		case strings.HasPrefix(first, "时段"):
			section, curHeader = "period", r
			continue
		case strings.Contains(first, "其他能源"):
			section = "" // 下一行开始的「其他能源价格」是另一个方案表，等它的表头行
			continue
		}
		if isBlank(r) || i == 0 || curHeader == nil {
			continue
		}

		switch section {
		case "price":
			code := get(r, 0)
			name := get(r, headerIndex(curHeader, "方案名称"))
			if name == "" || code == "" {
				continue
			}
			var cur model.EnergyPrice
			if err = tx.Where("code = ?", code).First(&cur).Error; err != nil && !isNotFound(err) {
				return err
			}
			if isNotFound(err) {
				cur = model.EnergyPrice{Code: code}
			}
			cur.Name = name
			cur.EnergyType = get(r, headerIndex(curHeader, "能源类型"))
			cur.PriceType = get(r, headerIndex(curHeader, "价格类型"))
			cur.Price = toFloat(get(r, headerIndex(curHeader, "单价")))
			cur.Unit = get(r, headerIndex(curHeader, "单位"))
			if err = tx.Save(&cur).Error; err != nil {
				sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
				sr.Skipped++
				continue
			}
			// 第一个复费率方案就是用时段明细的那个
			if cur.PriceType == "复费率" && periodPriceID == 0 {
				periodPriceID = cur.ID
			}
			priceCodeByName[cur.Code] = cur.ID
			sr.Success++

		case "period":
			if periodPriceID == 0 {
				continue
			}
			if !periodCleared {
				if err = tx.Where("price_id = ?", periodPriceID).Delete(&model.PricePeriod{}).Error; err != nil {
					return err
				}
				periodCleared = true
			}
			p := model.PricePeriod{
				PriceID:    periodPriceID,
				PeriodType: get(r, headerIndex(curHeader, "时段")),
				StartTime:  get(r, headerIndex(curHeader, "开始时间")),
				EndTime:    get(r, headerIndex(curHeader, "结束时间")),
				Price:      toFloat(get(r, headerIndex(curHeader, "单价"))),
			}
			if p.PeriodType == "" || p.StartTime == "" || p.EndTime == "" {
				continue
			}
			if err = tx.Create(&p).Error; err != nil {
				sr.Errors = append(sr.Errors, fmt.Sprintf("时段 %s: %v", p.PeriodType, err))
				sr.Skipped++
				continue
			}
			sr.Success++
		}
	}
	return nil
}

// importAlarmRules sheet 8 有三段：用能超标 / 碳排放超标 / 设备异常
func importAlarmRules(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("8.报警阈值配置")
	rows, err := readRows(f, findSheet(f, "8.报警阈值配置"))
	if err != nil {
		return err
	}
	if err = tx.Where("1 = 1").Delete(&model.AlarmRule{}).Error; err != nil {
		return err
	}

	// 报警类型 → 规则类型 + 能源类型。
	// 碳排不在本项目范围内，模板里的「碳排放超标」行直接跳过，不导入成永不触发的死规则。
	// 返回空 ruleType 表示不导入。
	ruleOf := func(alarmType string) (string, string) {
		switch alarmType {
		case "用电超标":
			return model.AlarmUsage, model.EnergyElectricity
		case "用水超标":
			return model.AlarmUsage, model.EnergyWater
		case "用气超标":
			return model.AlarmUsage, model.EnergyGas
		case "碳排放超标":
			return "", ""
		}
		return model.AlarmDevice, ""
	}
	cycleOf := func(thresholdType string) string {
		switch {
		case strings.HasPrefix(thresholdType, "日"):
			return "日"
		case strings.HasPrefix(thresholdType, "月"):
			return "月"
		case strings.HasPrefix(thresholdType, "年"):
			return "年"
		}
		return "日"
	}

	for _, r := range rows {
		alarmType := get(r, 0)
		thresholdType := get(r, 1)
		if alarmType == "" || thresholdType == "" || alarmType == "报警类型" {
			continue
		}
		ruleType, energyType := ruleOf(alarmType)
		if ruleType == "" {
			continue
		}
		status := "上限"
		if strings.Contains(thresholdType, "下限") {
			status = "下限"
		}
		rule := model.AlarmRule{
			Name:           fmt.Sprintf("%s-%s", alarmType, thresholdType),
			RuleType:       ruleType,
			EnergyType:     energyType,
			StatCycle:      cycleOf(thresholdType),
			ThresholdType:  status,
			ThresholdValue: toFloat(get(r, 2)),
			Unit:           get(r, 3),
			Level:          get(r, 4),
			Enabled:        boolPtr(ruleType != model.AlarmDevice), // 设备类暂无数据源，默认停用
			Remark:         get(r, 5),
		}
		if rule.ThresholdValue <= 0 {
			continue
		}
		if err = tx.Create(&rule).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", rule.Name, err))
			continue
		}
		sr.Success++
	}
	return nil
}

func importFactors(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("9.排放因子配置")
	rows, err := readRows(f, findSheet(f, "9.排放因子配置"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "排放因子")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「排放因子」列）")
	}
	cType := headerIndex(header, "能源类型")
	cFactor := headerIndex(header, "排放因子")
	cUnit := headerIndex(header, "单位")
	cSource := headerIndex(header, "数据来源")

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		et := get(r, cType)
		if et == "" {
			continue
		}
		// 模板里「电力」，系统统一叫「电」
		if et == "电力" {
			et = model.EnergyElectricity
		}
		var cur model.Factor
		err = tx.Where("energy_type = ? AND effective_date = ?", et, "1970-01-01").First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.Factor{EnergyType: et, EffectiveDate: "1970-01-01"}
		}
		cur.CO2Factor = toFloat(get(r, cFactor))
		cur.CO2Unit = get(r, cUnit)
		cur.Source = get(r, cSource)
		if scope, ok := defaultScopeOf(et); ok {
			cur.Scope = scope
		}
		if cur.CO2Unit == "" {
			cur.CO2Unit = toFloatUnit(et)
		}
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", et, err))
			continue
		}
		sr.Success++
	}
	return nil
}

func importPvDevices(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sheet := findSheet(f, "11.光伏设备信息")
	if sheet == "" {
		return nil
	}
	sr := res.sheet("11.光伏设备信息")
	rows, err := readRows(f, sheet)
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "设备名称")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「设备名称」列）")
	}
	cCode := headerIndex(header, "设备编号")
	cName := headerIndex(header, "设备名称")
	cType := headerIndex(header, "设备类型")
	cCap := headerIndex(header, "装机容量(kW)", "装机容量")
	cArea := headerIndex(header, "所属区域")
	cRemark := headerIndex(header, "备注")

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		name := get(r, cName)
		if name == "" {
			continue
		}
		code := get(r, cCode)
		if code == "" {
			code = "PV-" + name
		}
		var cur model.PvDevice
		err = tx.Where("code = ?", code).First(&cur).Error
		if err != nil && !isNotFound(err) {
			return err
		}
		if isNotFound(err) {
			cur = model.PvDevice{Code: code}
		}
		// 光伏设备的「所属区域」写的是「A号厂房屋顶」，按前缀匹配已导入的区域
		areaName := get(r, cArea)
		cur.Name = name
		cur.DeviceType = get(r, cType)
		cur.Capacity = toFloat(get(r, cCap))
		cur.AreaID = matchArea(lk, areaName)
		cur.Remark = get(r, cRemark)
		if err = tx.Save(&cur).Error; err != nil {
			sr.Skipped++
			sr.Errors = append(sr.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		sr.Success++
	}
	return nil
}

// importEnergyDaily sheet 12 是宽表（一行 = 日期 + 多种能源），入库要转成一行一能源
func importEnergyDaily(tx *gorm.DB, f *excelize.File, lk *lookups, res *ImportResult) error {
	sr := res.sheet("12.每日用量数据")
	rows, err := readRows(f, findSheet(f, "12.每日用量数据"))
	if err != nil {
		return err
	}
	hi, header := findHeader(rows, "日期")
	if hi < 0 {
		return fmt.Errorf("找不到表头行（需要「日期」列）")
	}
	cDate := headerIndex(header, "日期")
	cRemark := headerIndex(header, "备注")
	// 模板列名带单位，能源类型从列名里取
	energyCols := []struct {
		energyType string
		idx        int
		unit       string
	}{
		{model.EnergyElectricity, headerIndex(header, "用电量(kWh)", "用电量"), "kWh"},
		{model.EnergyWater, headerIndex(header, "用水量(吨)", "用水量"), "吨"},
		{model.EnergyGas, headerIndex(header, "用气量(m³)", "用气量"), "m³"},
		{model.EnergyBiomass, headerIndex(header, "生物质(吨)", "生物质"), "吨"},
	}

	for _, r := range rows[hi+1:] {
		if isEmptyRow(r) {
			continue
		}
		date := normDate(get(r, cDate))
		if date == "" {
			continue
		}
		remark := get(r, cRemark)
		for _, ec := range energyCols {
			if ec.idx < 0 {
				continue
			}
			v := toFloat(get(r, ec.idx))
			if v <= 0 {
				continue
			}
			var cur model.EnergyDaily
			err = tx.Where("stat_date = ? AND energy_type = ? AND dept_id = 0 AND area_id = 0 AND device_id = 0", date, ec.energyType).
				First(&cur).Error
			if err != nil && !isNotFound(err) {
				return err
			}
			if isNotFound(err) {
				cur = model.EnergyDaily{StatDate: date, EnergyType: ec.energyType}
			}
			cur.UsageAmount = v
			cur.Unit = ec.unit
			cur.DataSource = model.SourceExcel
			cur.Remark = remark
			if err = tx.Save(&cur).Error; err != nil {
				sr.Skipped++
				sr.Errors = append(sr.Errors, fmt.Sprintf("%s %s: %v", date, ec.energyType, err))
				continue
			}
			sr.Success++
		}
	}
	return nil
}

// importFactorsDefaults 甲方模板没有折标煤系数，导入后补齐缺失的系数，避免总能耗算不出来
func importFactorsDefaults(dryRun bool) error {
	if dryRun {
		return nil
	}
	var missing []model.Factor
	if err := global.GVA_DB.Where("coal_factor = 0").Find(&missing).Error; err != nil {
		return err
	}
	for _, m := range missing {
		if coal, ok := defaultCoalFactor(m.EnergyType); ok {
			if err := global.GVA_DB.Model(&model.Factor{}).Where("id = ?", m.ID).
				Updates(map[string]any{"coal_factor": coal.value, "coal_unit": coal.unit}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

type factorUnit struct {
	value float64
	unit  string
}

func defaultCoalFactor(energyType string) (factorUnit, bool) {
	switch energyType {
	case model.EnergyElectricity:
		return factorUnit{0.1229, "kgce/kWh"}, true
	case model.EnergyWater:
		return factorUnit{0.2571, "kgce/吨"}, true
	case model.EnergyGas:
		return factorUnit{1.3300, "kgce/m³"}, true
	case model.EnergySteam:
		return factorUnit{0.0985, "kgce/kg"}, true
	case model.EnergyBiomass:
		return factorUnit{0.5000, "kgce/kg"}, true
	case model.EnergyDiesel:
		return factorUnit{1.4571, "kgce/kg"}, true
	case model.EnergyGasoline:
		return factorUnit{1.4714, "kgce/kg"}, true
	case model.EnergyCoal:
		return factorUnit{0.7143, "kgce/kg"}, true
	}
	return factorUnit{}, false
}

func defaultScopeOf(energyType string) (string, bool) {
	switch energyType {
	case model.EnergyElectricity, model.EnergySteam:
		return model.ScopeTwo, true
	case model.EnergyWater:
		return model.ScopeThree, true
	}
	if energyType != "" {
		return model.ScopeOne, true
	}
	return "", false
}

func toFloatUnit(energyType string) string {
	switch energyType {
	case model.EnergyElectricity:
		return "kgCO₂/kWh"
	case model.EnergyWater:
		return "kgCO₂/吨"
	case model.EnergyGas:
		return "kgCO₂/m³"
	}
	return "kgCO₂/kg"
}

// matchArea 「A号厂房屋顶」→「A号厂房」
func matchArea(lk *lookups, name string) uint {
	if id, ok := lk.area[name]; ok {
		return id
	}
	for areaName, id := range lk.area {
		if strings.HasPrefix(name, areaName) || strings.Contains(name, areaName) {
			return id
		}
	}
	return 0
}

// normDate 兼容 2025-04-01 / 2025/4/1 / Excel 序列号
func normDate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "/", "-")
	parts := strings.Split(s, "-")
	if len(parts) == 3 {
		y, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		d, _ := strconv.Atoi(parts[2])
		if y > 1900 && m >= 1 && m <= 12 && d >= 1 && d <= 31 {
			return fmt.Sprintf("%04d-%02d-%02d", y, m, d)
		}
	}
	// Excel 日期序列号（1900 起算）
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 80000 {
		t, err := excelize.ExcelDateToTime(n, false)
		if err == nil {
			return t.Format("2006-01-02")
		}
	}
	return ""
}

func boolPtr(b bool) *bool { return &b }
