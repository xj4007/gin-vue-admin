package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// 主数据补充：班组、计量单位、物料父子关系。
//
// 这三块都是对齐金蝶 ERP 的操作习惯加进来的：
//   - 班组：生产订单原来手填班组名，金蝶里是主数据选单
//   - 计量单位：金蝶用「单位组 + 基本单位 + 换算率」，不是自由手填
//   - 父项/子项物料：金蝶的物料主数据能双向看父子关系

// ---- 班组 ----

// Team 班组。
// 生产订单、投料单、报工都按班组归属，用于产量和能耗的班组维度分析。
type Team struct {
	global.GVA_MODEL
	Code        string `json:"code" form:"code" gorm:"column:code;comment:班组编码;size:50;uniqueIndex"`
	Name        string `json:"name" form:"name" gorm:"column:name;comment:班组名称;size:100"`
	DeptID      uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属车间/部门;index"`
	Shift       string `json:"shift" form:"shift" gorm:"column:shift;comment:班次(白班/夜班/甲班/乙班);size:20"`
	Leader      string `json:"leader" form:"leader" gorm:"column:leader;comment:班组长;size:50"`
	MemberCount int    `json:"memberCount" form:"memberCount" gorm:"column:member_count;comment:人数;default:0"`
	Phone       string `json:"phone" form:"phone" gorm:"column:phone;comment:联系电话;size:30"`
	Status      string `json:"status" form:"status" gorm:"column:status;comment:状态(启用/停用);size:20;default:'启用'"`
	Remark      string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Team) TableName() string { return "mdm_team" }

// ---- 计量单位 ----

// Unit 计量单位。
//
// 金蝶的做法是「单位组」：同组内可以互相换算，跨组不能。
//
//	重量组：千克(基本, 换算率 1) / 吨(换算率 1000) / 克(换算率 0.001)
//	体积组：升(基本, 1) / 立方米(1000)
//
// 换算率统一按「1 个基本单位 = N 个本单位」还是反过来？
// 这里取「1 个本单位 = 换算率 个基本单位」：
//
//	吨 = 1000 千克 → 换算率 1000
//	克 = 0.001 千克 → 换算率 0.001
//
// 这样「数量 × 换算率」直接得到基本单位数量，换算只做乘法。
type Unit struct {
	global.GVA_MODEL
	Code      string  `json:"code" form:"code" gorm:"column:code;comment:单位编码;size:50;uniqueIndex"`
	Name      string  `json:"name" form:"name" gorm:"column:name;comment:单位名称;size:50"`
	GroupCode string  `json:"groupCode" form:"groupCode" gorm:"column:group_code;comment:单位组编码;size:50;index"`
	GroupName string  `json:"groupName" form:"groupName" gorm:"column:group_name;comment:单位组名称;size:50"`
	IsBase    bool    `json:"isBase" form:"isBase" gorm:"column:is_base;comment:是否基本单位"`
	Rate      float64 `json:"rate" form:"rate" gorm:"column:rate;comment:换算率(1本单位=N基本单位);type:decimal(18,6);default:1"`
	Precision int     `json:"precision" form:"precision" gorm:"column:precision;comment:小数位数;default:4"`
	Status    string  `json:"status" form:"status" gorm:"column:status;comment:状态;size:20;default:'启用'"`
	Remark    string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Unit) TableName() string { return "mdm_unit" }

// 物料角色。金蝶里物料会标明它是父项（被生产出来的）还是子项（被消耗的）。
const (
	MatRoleParent = "父项" // 可被生产/采购入库的产出物
	MatRoleChild  = "子项" // 作为原料被投料消耗
	MatRoleBoth   = "双向" // 既可能是产出也可能是原料（半成品常见）
)

// MaterialRoles 全部物料角色
func MaterialRoles() []string { return []string{MatRoleParent, MatRoleChild, MatRoleBoth} }

// MaterialLink 物料父子关系。
//
// 和金蝶一致：一个父项可以挂多个子项，同时能看到某物料「被谁用到」。
// 和配方的区别：
//
//	配方 (mdm_bom)     带配比、损耗率、版本，是生产指令的依据
//	MaterialLink       只表达「谁由谁组成」，是主数据层面的结构关系
//
// 之所以分开：配方要版本管理（V1/V2 可能配比不同），
// 而物料结构关系是稳定的，不该被配方改版冲掉。
type MaterialLink struct {
	global.GVA_MODEL
	ParentID uint    `json:"parentId" form:"parentId" gorm:"column:parent_id;comment:父项物料ID;index"`
	ChildID  uint    `json:"childId" form:"childId" gorm:"column:child_id;comment:子项物料ID;index"`
	Qty      float64 `json:"qty" form:"qty" gorm:"column:qty;comment:用量(参考);type:decimal(14,4)"`
	Unit     string  `json:"unit" form:"unit" gorm:"column:unit;comment:单位;size:20"`
	Remark   string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (MaterialLink) TableName() string { return "mdm_material_link" }
