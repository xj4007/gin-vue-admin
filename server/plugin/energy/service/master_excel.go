package service

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/flipped-aurora/gin-vue-admin/server/global"
	"github.com/flipped-aurora/gin-vue-admin/server/plugin/energy/model"
	"github.com/go-sql-driver/mysql"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const MaxMasterImportRows = 5000

// 与物料主数据、设备台账列表中的列名和顺序一致。模板和导出共用这两组表头。
var materialExcelHeaders = []string{
	"物料编码", "物料名称", "物料角色", "类别", "规格型号", "单位", "纯度%", "pH", "水分%", "安全库存", "辅助属性", "状态",
}

var deviceExcelHeaders = []string{
	"设备编号", "设备名称", "设备分类", "设备类型", "状态", "厂商", "型号", "所属部门", "所属区域",
	"额定功率(kW)", "能耗类型", "负载系数", "日运行(h)", "备注",
}

type MasterExcelIssue struct {
	Row     int    `json:"row"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type MasterExcelResult struct {
	Total    int                `json:"total"`
	Imported int                `json:"imported"`
	Issues   []MasterExcelIssue `json:"issues"`
}

// MasterExcelInputError 表示可提示给用户的工作簿错误。
type MasterExcelInputError string

func (e MasterExcelInputError) Error() string { return string(e) }

func MaterialExcelTemplate() (*excelize.File, error) {
	return newMasterExcel("物料主数据", materialExcelHeaders)
}

func DeviceExcelTemplate() (*excelize.File, error) {
	return newMasterExcel("设备台账", deviceExcelHeaders)
}

func ExportMaterialExcel(list []model.Material) (*excelize.File, error) {
	return exportMasterExcel("物料主数据", materialExcelHeaders, list, func(m model.Material) []any {
		return []any{m.Code, m.Name, m.MaterialRole, m.Category, m.Spec, m.Unit, m.Purity, m.Ph, m.Moisture,
			m.SafetyStock, m.AuxAttr, m.Status}
	})
}

func ExportDeviceExcel(list []model.Device) (*excelize.File, error) {
	deptIDs, areaIDs := make([]uint, 0, len(list)), make([]uint, 0, len(list))
	for _, d := range list {
		if d.DeptID != 0 {
			deptIDs = append(deptIDs, d.DeptID)
		}
		if d.AreaID != 0 {
			areaIDs = append(areaIDs, d.AreaID)
		}
	}
	departments, err := excelRefNames[model.Department](deptIDs)
	if err != nil {
		return nil, err
	}
	areas, err := excelRefNames[model.Area](areaIDs)
	if err != nil {
		return nil, err
	}
	return exportMasterExcel("设备台账", deviceExcelHeaders, list, func(d model.Device) []any {
		return []any{d.Code, d.Name, d.DeviceClass, d.DeviceType, d.Status, d.Vendor, d.Model,
			departments[d.DeptID], areas[d.AreaID], d.RatedPower, d.EnergyType, d.LoadFactor, d.DutyHours, d.Remark}
	})
}

func newMasterExcel(sheet string, headers []string) (file *excelize.File, err error) {
	file = excelize.NewFile()
	f := file
	defer func() {
		if err != nil {
			_ = f.Close()
		}
	}()
	if err = f.SetSheetName(f.GetSheetName(0), sheet); err != nil {
		return nil, err
	}
	if err = f.SetSheetRow(sheet, "A1", &headers); err != nil {
		return nil, err
	}
	headerStyle, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E8EEF7"}}})
	if err != nil {
		return nil, err
	}
	codeStyle, err := f.NewStyle(&excelize.Style{NumFmt: 49}) // 文本格式保留编号的前导零
	if err != nil {
		return nil, err
	}
	if err = f.SetColStyle(sheet, "A", codeStyle); err != nil {
		return nil, err
	}
	for i, header := range headers {
		col, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		if err := f.SetColWidth(sheet, col, col, max(16, float64(utf8.RuneCountInString(header))*2.2)); err != nil {
			return nil, err
		}
	}
	lastCol, _ := excelize.ColumnNumberToName(len(headers))
	if err = f.SetCellStyle(sheet, "A1", lastCol+"1", headerStyle); err != nil {
		return nil, err
	}
	if err = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	return f, nil
}

func exportMasterExcel[T any](sheet string, headers []string, list []T, cells func(T) []any) (*excelize.File, error) {
	f, err := newMasterExcel(sheet, headers)
	if err != nil {
		return nil, err
	}
	for i, item := range list {
		row := cells(item)
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &row); err != nil {
			_ = f.Close()
			return nil, err
		}
	}
	return f, nil
}

func ImportMaterialExcel(r io.Reader) (MasterExcelResult, error) {
	return importMasterExcel(r, materialExcelHeaders, parseMaterialExcelRow, func(tx *gorm.DB, m *model.Material) error {
		return tx.Create(m).Error
	})
}

func ImportDeviceExcel(r io.Reader, scope []uint) (MasterExcelResult, error) {
	return importMasterExcel(r, deviceExcelHeaders, func(tx *gorm.DB, row *masterExcelRow) (model.Device, error) {
		return parseDeviceExcelRow(tx, row, scope)
	}, func(tx *gorm.DB, d *model.Device) error {
		// GORM 的结构体 Create 会用模型默认值替换零值。表格明确填 0 时保留该值。
		zeros := map[string]any{}
		if d.LoadFactor == 0 {
			zeros["load_factor"] = 0
		}
		if d.DutyHours == 0 {
			zeros["duty_hours"] = 0
		}
		if err := tx.Create(d).Error; err != nil {
			return err
		}
		if len(zeros) != 0 {
			return tx.Model(d).UpdateColumns(zeros).Error
		}
		return nil
	})
}

type masterExcelRow struct {
	numberInSheet int
	values        map[string]string
	problems      []string
}

func (r *masterExcelRow) text(col string, required bool, maxLen int) string {
	v := r.values[col]
	switch {
	case required && v == "":
		r.problems = append(r.problems, col+"不能为空")
	case maxLen > 0 && utf8.RuneCountInString(v) > maxLen:
		r.problems = append(r.problems, fmt.Sprintf("%s不能超过 %d 个字符", col, maxLen))
	}
	return v
}

func (r *masterExcelRow) choice(col, fallback string, options []string) string {
	v := r.values[col]
	if v == "" && fallback != "" {
		return fallback
	}
	if !slices.Contains(options, v) {
		r.problems = append(r.problems, fmt.Sprintf("%s须填写%s", col, strings.Join(options, "、")))
	}
	return v
}

func (r *masterExcelRow) number(col string, fallback, maxValue float64, scale int) float64 {
	s := r.values[col]
	if s == "" {
		return fallback
	}
	if strings.HasSuffix(col, "%") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "%"))
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		r.problems = append(r.problems, col+"须填写数字")
		return 0
	}
	if v < 0 || v > maxValue {
		r.problems = append(r.problems, fmt.Sprintf("%s须在 0 到 %g 之间", col, maxValue))
	} else if math.Abs(v-roundN(v, scale)) > 1e-9 {
		r.problems = append(r.problems, fmt.Sprintf("%s最多保留 %d 位小数", col, scale))
	}
	return v
}

func readMasterExcel(r io.Reader, headers []string) ([]masterExcelRow, error) {
	f, err := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return nil, MasterExcelInputError("无法读取 Excel，请上传有效的 .xlsx 文件")
	}
	defer f.Close()
	sheet := f.GetSheetName(0)
	iter, err := f.Rows(sheet)
	if err != nil {
		return nil, MasterExcelInputError("无法读取第一个工作表")
	}
	defer iter.Close()
	if !iter.Next() {
		return nil, MasterExcelInputError("第一个工作表缺少表头，请使用本菜单的导入模板")
	}
	header, err := iter.Columns()
	if err != nil {
		return nil, MasterExcelInputError("无法读取 Excel 表头")
	}
	indexes := make(map[string]int, len(headers))
	for i, cell := range header {
		col := strings.TrimSpace(cell)
		if col == "" {
			continue
		}
		if _, exists := indexes[col]; exists {
			return nil, MasterExcelInputError(fmt.Sprintf("Excel 第 1 行有重复的「%s」列", col))
		}
		if !slices.Contains(headers, col) {
			return nil, MasterExcelInputError(fmt.Sprintf("Excel 第 1 行有未知列「%s」，请使用本菜单的导入模板", col))
		}
		indexes[col] = i
	}
	var missing []string
	for _, col := range headers {
		if _, exists := indexes[col]; !exists {
			missing = append(missing, col)
		}
	}
	if len(missing) > 0 {
		return nil, MasterExcelInputError("Excel 第 1 行缺少列：" + strings.Join(missing, "、"))
	}

	var rows []masterExcelRow
	for line := 2; iter.Next(); line++ {
		if line > MaxMasterImportRows+1 {
			return nil, MasterExcelInputError(fmt.Sprintf("一次最多导入 %d 行数据，请拆分文件", MaxMasterImportRows))
		}
		cells, err := iter.Columns()
		if err != nil {
			return nil, MasterExcelInputError(fmt.Sprintf("无法读取 Excel 第 %d 行", line))
		}
		if isBlank(cells) {
			continue
		}
		row := masterExcelRow{numberInSheet: line, values: make(map[string]string, len(headers))}
		for col, i := range indexes {
			row.values[col] = get(cells, i)
		}
		for i, value := range cells {
			if get(header, i) == "" && strings.TrimSpace(value) != "" {
				row.problems = append(row.problems, "有内容填在无表头的列中")
				break
			}
		}
		rows = append(rows, row)
	}
	if iter.Error() != nil {
		return nil, MasterExcelInputError("读取 Excel 行失败，请检查文件后重试")
	}
	if len(rows) == 0 {
		return nil, MasterExcelInputError("Excel 没有可导入的数据，请从第 2 行开始填写")
	}
	return rows, nil
}

func importMasterExcel[T any](r io.Reader, headers []string, parse func(*gorm.DB, *masterExcelRow) (T, error), create func(*gorm.DB, *T) error) (MasterExcelResult, error) {
	rows, err := readMasterExcel(r, headers)
	if err != nil {
		return MasterExcelResult{}, err
	}
	result := MasterExcelResult{Total: len(rows), Issues: []MasterExcelIssue{}}
	invalid := errors.New("invalid rows")
	err = global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		seen := make(map[string]int, len(rows))
		items := make([]T, len(rows))
		for i := range rows {
			row := &rows[i]
			code := row.values[headers[0]]
			item, err := parse(tx, row)
			if err != nil {
				return err
			}
			items[i] = item
			if code != "" {
				key := strings.ToLower(code)
				if previous, exists := seen[key]; exists {
					row.problems = append(row.problems, fmt.Sprintf("%s与第 %d 行重复", headers[0], previous))
				} else {
					seen[key] = row.numberInSheet
					var count int64
					// 唯一索引也会匹配软删除记录。
					if err := tx.Unscoped().Model(new(T)).Where("code = ?", code).Count(&count).Error; err != nil {
						return err
					}
					if count != 0 {
						row.problems = append(row.problems, headers[0]+"已存在")
					}
				}
			}
			if len(row.problems) > 0 {
				result.Issues = append(result.Issues, MasterExcelIssue{row.numberInSheet, code, strings.Join(row.problems, "；")})
			}
		}
		if len(result.Issues) != 0 {
			return invalid
		}
		for i := range items {
			if err := create(tx, &items[i]); err != nil {
				var mysqlErr *mysql.MySQLError
				if errors.Is(err, gorm.ErrDuplicatedKey) || errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
					result.Issues = append(result.Issues, MasterExcelIssue{
						rows[i].numberInSheet, rows[i].values[headers[0]], headers[0] + "已存在",
					})
					return invalid
				}
				return fmt.Errorf("保存 Excel 第 %d 行: %w", rows[i].numberInSheet, err)
			}
		}
		return nil
	})
	if errors.Is(err, invalid) {
		return result, nil
	}
	if err != nil {
		return MasterExcelResult{}, err
	}
	result.Imported = result.Total
	return result, nil
}

// 查编码和名称。遇到重名时提示使用编码，避免导入到错误的单位、部门或区域。
func resolveExcelRef[T any](tx *gorm.DB, row *masterExcelRow, col string, required bool) (T, error) {
	var ref T
	value := row.text(col, required, 100)
	if value == "" || utf8.RuneCountInString(value) > 100 {
		return ref, nil
	}
	if err := tx.Where("code = ?", value).Take(&ref).Error; !errors.Is(err, gorm.ErrRecordNotFound) {
		return ref, err
	}
	var matches []T
	if err := tx.Where("name = ?", value).Limit(2).Find(&matches).Error; err != nil {
		return ref, err
	}
	switch len(matches) {
	case 0:
		row.problems = append(row.problems, fmt.Sprintf("%s「%s」不存在", col, value))
	case 1:
		return matches[0], nil
	default:
		row.problems = append(row.problems, fmt.Sprintf("%s「%s」有重名，请填写编码", col, value))
	}
	return ref, nil
}

func excelRefNames[T model.Department | model.Area](ids []uint) (map[uint]string, error) {
	names := make(map[uint]string)
	if len(ids) == 0 {
		return names, nil
	}
	// 去重后分批查名称，避免导出行数较多时超出数据库占位符限制。
	slices.Sort(ids)
	for batch := range slices.Chunk(slices.Compact(ids), 1000) {
		var rows []struct {
			ID   uint
			Name string
		}
		if err := global.GVA_DB.Model(new(T)).Select("id", "name").Where("id IN ?", batch).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			names[row.ID] = row.Name
		}
	}
	return names, nil
}

func parseMaterialExcelRow(tx *gorm.DB, row *masterExcelRow) (model.Material, error) {
	m := model.Material{
		Code:         row.text("物料编码", true, 50),
		Name:         row.text("物料名称", true, 120),
		MaterialRole: row.choice("物料角色", model.MatRoleParent, model.MaterialRoles()),
		Category:     row.choice("类别", "", model.MaterialCategories()),
		Spec:         row.text("规格型号", false, 120),
		Purity:       row.number("纯度%", 0, 100, 3),
		Ph:           row.number("pH", 0, 14, 3),
		Moisture:     row.number("水分%", 0, 100, 3),
		SafetyStock:  row.number("安全库存", 0, 9999999999.9999, 4),
		AuxAttr:      row.text("辅助属性", false, 500),
		Status:       row.choice("状态", "启用", []string{"启用", "停用"}),
	}
	unit, err := resolveExcelRef[model.Unit](tx, row, "单位", true)
	if err != nil {
		return m, err
	}
	m.UnitCode, m.Unit = unit.Code, unit.Name
	if unit.ID != 0 && (unit.Name == "" || utf8.RuneCountInString(unit.Name) > 20) {
		row.problems = append(row.problems, "计量单位名称为空或超过 20 个字符，请检查计量单位配置")
	}
	return m, nil
}

func parseDeviceExcelRow(tx *gorm.DB, row *masterExcelRow, scope []uint) (model.Device, error) {
	d := model.Device{
		Code:        row.text("设备编号", true, 50),
		Name:        row.text("设备名称", true, 100),
		DeviceClass: row.choice("设备分类", "", append(model.DeviceClasses(), "")),
		DeviceType:  row.text("设备类型", false, 50), // 旧台账可存自定义设备类型，导入保留原值
		Status:      row.choice("状态", model.DevStatusIdle, model.DevStatuses()),
		Vendor:      row.text("厂商", false, 100),
		Model:       row.text("型号", false, 100),
		RatedPower:  row.number("额定功率(kW)", 0, 9999999999.99, 2),
		EnergyType:  row.choice("能耗类型", model.EnergyElectricity, energyTypeValues()),
		LoadFactor:  row.number("负载系数", 0.75, 1, 3),
		DutyHours:   row.number("日运行(h)", 8, 24, 2),
		Remark:      row.text("备注", false, 255),
	}
	dept, err := resolveExcelRef[model.Department](tx, row, "所属部门", false)
	if err != nil {
		return d, err
	}
	area, err := resolveExcelRef[model.Area](tx, row, "所属区域", false)
	if err != nil {
		return d, err
	}
	d.DeptID, d.AreaID = dept.ID, area.ID
	if scope != nil {
		if dept.ID == 0 && row.values["所属部门"] == "" {
			row.problems = append(row.problems, "请填写所属部门")
		}
		if dept.ID != 0 && !slices.Contains(scope, dept.ID) {
			row.problems = append(row.problems, "所属部门超出数据权限")
		}
		if area.ID != 0 && area.DeptID != 0 && !slices.Contains(scope, area.DeptID) {
			row.problems = append(row.problems, "所属区域超出数据权限")
		}
	}
	return d, nil
}
