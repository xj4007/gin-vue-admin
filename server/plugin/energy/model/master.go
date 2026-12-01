package model

import "github.com/flipped-aurora/gin-vue-admin/server/global"

// Enterprise 企业档案，全库仅一行（id = 1）
type Enterprise struct {
	global.GVA_MODEL
	Name              string  `json:"name" form:"name" gorm:"column:name;comment:企业名称;size:200"`
	Industry          string  `json:"industry" form:"industry" gorm:"column:industry;comment:所属行业;size:100"`
	Scale             string  `json:"scale" form:"scale" gorm:"column:scale;comment:企业规模;size:20"`
	EmployeeCount     int     `json:"employeeCount" form:"employeeCount" gorm:"column:employee_count;comment:员工人数"`
	ContactName       string  `json:"contactName" form:"contactName" gorm:"column:contact_name;comment:联系人姓名;size:50"`
	ContactTitle      string  `json:"contactTitle" form:"contactTitle" gorm:"column:contact_title;comment:联系人职务;size:50"`
	ContactPhone      string  `json:"contactPhone" form:"contactPhone" gorm:"column:contact_phone;comment:联系电话;size:30"`
	ContactEmail      string  `json:"contactEmail" form:"contactEmail" gorm:"column:contact_email;comment:联系邮箱;size:100"`
	VoltageLevel      float64 `json:"voltageLevel" form:"voltageLevel" gorm:"column:voltage_level;comment:电压等级kV;type:decimal(10,2)"`
	TransformerCount  int     `json:"transformerCount" form:"transformerCount" gorm:"column:transformer_count;comment:变压器台数"`
	InstalledCapacity float64 `json:"installedCapacity" form:"installedCapacity" gorm:"column:installed_capacity;comment:装机容量kW;type:decimal(12,2)"`
	RunningCapacity   float64 `json:"runningCapacity" form:"runningCapacity" gorm:"column:running_capacity;comment:运行容量kW;type:decimal(12,2)"`
	TotalArea         float64 `json:"totalArea" form:"totalArea" gorm:"column:total_area;comment:总建筑面积m2;type:decimal(12,2)"`
	WorkshopArea      float64 `json:"workshopArea" form:"workshopArea" gorm:"column:workshop_area;comment:生产车间面积m2;type:decimal(12,2)"`
	OfficeArea        float64 `json:"officeArea" form:"officeArea" gorm:"column:office_area;comment:办公面积m2;type:decimal(12,2)"`
	StorageArea       float64 `json:"storageArea" form:"storageArea" gorm:"column:storage_area;comment:仓储面积m2;type:decimal(12,2)"`
}

func (Enterprise) TableName() string { return "ent_enterprise" }

// Department 部门
type Department struct {
	global.GVA_MODEL
	Code       string `json:"code" form:"code" gorm:"column:code;comment:部门编号;size:50;uniqueIndex"`
	Name       string `json:"name" form:"name" gorm:"column:name;comment:部门名称;size:100"`
	ShortCode  string `json:"shortCode" form:"shortCode" gorm:"column:short_code;comment:部门代码;size:50"`
	ParentID   uint   `json:"parentId" form:"parentId" gorm:"column:parent_id;comment:上级部门ID;index"`
	LeaderName string `json:"leaderName" form:"leaderName" gorm:"column:leader_name;comment:负责人;size:50"`
	Sort       int    `json:"sort" form:"sort" gorm:"column:sort;comment:排序"`
}

func (Department) TableName() string { return "ent_department" }

// Area 区域/建筑
type Area struct {
	global.GVA_MODEL
	Code        string  `json:"code" form:"code" gorm:"column:code;comment:区域编号;size:50;uniqueIndex"`
	Name        string  `json:"name" form:"name" gorm:"column:name;comment:区域名称;size:100"`
	DeptID      uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属部门ID;index"`
	AreaM2      float64 `json:"areaM2" form:"areaM2" gorm:"column:area_m2;comment:面积m2;type:decimal(12,2)"`
	AreaType    string  `json:"areaType" form:"areaType" gorm:"column:area_type;comment:区域类型;size:50"`
	LoadDensity float64 `json:"loadDensity" form:"loadDensity" gorm:"column:load_density;comment:基础负荷功率密度W/m2;type:decimal(8,2);default:0"`
	Floors      int     `json:"floors" form:"floors" gorm:"column:floors;comment:楼层数(3D场景用);default:1"`
	PosX        int     `json:"posX" form:"posX" gorm:"column:pos_x;comment:3D场景X坐标(布局页写入)"`
	PosY        int     `json:"posY" form:"posY" gorm:"column:pos_y;comment:3D场景Y坐标(布局页写入)"`
	Remark      string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Area) TableName() string { return "ent_area" }

// UserDept 系统用户的部门归属。
// 人员本身用 GVA 自带的 sys_users（账号/密码/角色/手机/邮箱都在那里），
// 本表只补 GVA 没有的两件事：这个人属于哪个业务部门、担任什么职务。
type UserDept struct {
	global.GVA_MODEL
	UserID   uint   `json:"userId" form:"userId" gorm:"column:user_id;comment:系统用户ID;uniqueIndex"`
	DeptID   uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属部门ID;index"`
	Position string `json:"position" form:"position" gorm:"column:position;comment:职务;size:50"`
	Remark   string `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (UserDept) TableName() string { return "ent_user_dept" }

// Device 设备台账
//
// 设备状态（Status）只由人工在「设备状态」页切换，不从工单/维修单自动推断。
// 每次切换都会落到 dev_status_log，驾驶舱的运开率按状态时长算。
//
// 能耗核算所需的三个参数（能耗类型/负载系数/日运行小时）也在这里，
// 计算过程见 service/energy_calc.go，公式会原样展示在「计算口径」抽屉里。
type Device struct {
	global.GVA_MODEL
	Code           string  `json:"code" form:"code" gorm:"column:code;comment:设备编号;size:50;uniqueIndex"`
	Name           string  `json:"name" form:"name" gorm:"column:name;comment:设备名称;size:100"`
	DeviceType     string  `json:"deviceType" form:"deviceType" gorm:"column:device_type;comment:设备类型;size:50"`
	// DeviceClass 化工设备分类（反应釜/精馏塔/储罐…），和能源侧的 DeviceType（生产/动力/暖通）区分开
	DeviceClass    string  `json:"deviceClass" form:"deviceClass" gorm:"column:device_class;comment:化工设备分类;size:40;index"`
	DeptID         uint    `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属部门ID;index"`
	AreaID         uint    `json:"areaId" form:"areaId" gorm:"column:area_id;comment:所属区域ID;index"`
	RatedPower     float64 `json:"ratedPower" form:"ratedPower" gorm:"column:rated_power;comment:额定功率kW;type:decimal(12,2)"`
	EnergyType     string  `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:能耗类型;size:20;default:'电'"`
	LoadFactor     float64 `json:"loadFactor" form:"loadFactor" gorm:"column:load_factor;comment:负载系数0-1;type:decimal(5,3);default:0.750"`
	DutyHours      float64 `json:"dutyHours" form:"dutyHours" gorm:"column:duty_hours;comment:日运行小时(无状态流水时兜底);type:decimal(5,2);default:8.00"`
	Status         string  `json:"status" form:"status" gorm:"column:status;comment:设备状态(运行/待机/故障/维保/停用);size:20;index"`
	Vendor         string  `json:"vendor" form:"vendor" gorm:"column:vendor;comment:厂商;size:100"`
	Model          string  `json:"model" form:"model" gorm:"column:model;comment:型号;size:100"`
	SerialNo       string  `json:"serialNo" form:"serialNo" gorm:"column:serial_no;comment:出厂/资产编号;size:100"`
	CommissionDate string  `json:"commissionDate" form:"commissionDate" gorm:"column:commission_date;comment:投运日期YYYY-MM-DD;size:10"`
	Location       string  `json:"location" form:"location" gorm:"column:location;comment:安装位置;size:200"`
	MaintainCycle  int     `json:"maintainCycle" form:"maintainCycle" gorm:"column:maintain_cycle;comment:默认维保周期天数;default:0"`
	Remark         string  `json:"remark" form:"remark" gorm:"column:remark;comment:备注;size:255"`
}

func (Device) TableName() string { return "ent_device" }

// Meter 计量仪表
type Meter struct {
	global.GVA_MODEL
	Code            string `json:"code" form:"code" gorm:"column:code;comment:仪表编号;size:50;uniqueIndex"`
	Name            string `json:"name" form:"name" gorm:"column:name;comment:仪表名称;size:100"`
	MeterType       string `json:"meterType" form:"meterType" gorm:"column:meter_type;comment:仪表类型(电表/水表/气表);size:20"`
	EnergyType      string `json:"energyType" form:"energyType" gorm:"column:energy_type;comment:对应能源类型;size:20"`
	DeptID          uint   `json:"deptId" form:"deptId" gorm:"column:dept_id;comment:所属部门ID;index"`
	AreaID          uint   `json:"areaId" form:"areaId" gorm:"column:area_id;comment:所属区域ID;index"`
	DeviceID        uint   `json:"deviceId" form:"deviceId" gorm:"column:device_id;comment:关联设备ID,0表示未绑定;index"`
	InstallLocation string `json:"installLocation" form:"installLocation" gorm:"column:install_location;comment:安装位置;size:200"`
}

func (Meter) TableName() string { return "ent_meter" }
