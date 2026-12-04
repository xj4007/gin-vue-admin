// 内置兜底值。实际下拉以「字典管理 → energy_type」为准（见 composables/useEnergyTypes.js），
// 字典接口不可用时才退回这里的常用值。
export const ENERGY_TYPES = ['电', '水', '天然气', '蒸汽', '生物质', '柴油', '汽油', '原煤']

export const ENERGY_UNITS = {
  电: 'kWh',
  水: '吨',
  天然气: 'm³',
  蒸汽: '吨',
  生物质: '吨',
  柴油: 'kg',
  汽油: 'kg',
  原煤: 'kg'
}

export const AREA_TYPES = ['生产车间', '办公', '仓储', '动力', '实验', '后勤']

export const DEVICE_TYPES = ['生产设备', '检测设备', '动力设备', '暖通设备', '照明设备', '光伏设备']

export const METER_TYPES = ['电表', '水表', '气表', '蒸汽表']

export const KPI_TARGET_TYPES = ['总能耗', '用电量', '用水量', '单位面积能耗']

export const PRICE_PERIOD_TYPES = ['尖峰', '高峰', '平段', '谷段']

export const ENTERPRISE_SCALES = ['大型', '中型', '小型', '微型']

export const ALARM_LEVELS = ['紧急', '重要', '主要', '一般']

// 数组转 el-select 选项
export const toOptions = (arr) => arr.map((v) => ({ label: v, value: v }))

// ================= 化工 MES/ERP =================

// 物料类别（与后端 model/masterdata.go 一致）
export const MATERIAL_CATEGORIES = ['原料', '半成品', '成品', '副产品', '辅料']

// 配方里可以投料的物料类别（与后端 model.BomInputCategories 一致）。
// 成品和副产品是产出物，不能当投料。
export const BOM_INPUT_CATEGORIES = ['原料', '辅料', '半成品']

export const SUPPLIER_STATUS = ['启用', '停用']

export const WAREHOUSE_TYPES = ['原料仓', '成品仓', '半成品仓', '辅料仓']

export const LOCATION_TYPES = ['罐区', '货架', '堆场']

// 设备分类的内置兜底值。实际下拉以「字典管理 → 设备分类(device_class)」为准
// （见 composables/useDeviceClasses.js），字典接口不可用时才退回这里。
export const DEVICE_CLASSES = [
  '反应釜', '精馏塔', '储罐', '换热器', '泵', '压缩机', '冷凝器', '过滤器', '包装机', '其他'
]

// 单据状态
export const DOC_STATES = ['待审核', '已审核', '已作废']

// 生产工单入库状态（与后端 model.MfgInboundNone/Partial/All 一致）。
// 由生产入库单审核/弃审自动回算，不在页面上手工维护。
export const MFG_INBOUND_STATES = ['未入库', '部分入库', '完全入库']

// 采购入库单据类型
export const PUR_INBOUND_TYPES = ['标准采购入库', '委外入库', '其他入库']

// 交货方式
export const DELIVERY_WAYS = ['自提', '送货上门', '物流代运', '管道输送']

// 库存流水的业务类型
export const STOCK_BIZ_TYPES = [
  '采购入库', '采购退货', '生产入库', '生产投料',
  '销售出库', '销售退货', '调拨', '盘点调整', '期初库存'
]

// 班组班次
export const SHIFTS = ['甲班', '乙班', '丙班', '白班', '夜班', '常白班']

export const TEAM_STATUS = ['启用', '停用']

// 物料角色（对齐金蝶：父项=产出物，子项=被消耗的原料）
export const MATERIAL_ROLES = ['父项', '子项', '双向']

// 常用计量单位组预设，新增单位时可直接选
export const UNIT_GROUP_PRESETS = [
  { groupCode: 'WEIGHT', groupName: '重量组', base: '千克', units: ['吨', '克', '毫克'] },
  { groupCode: 'VOLUME', groupName: '体积组', base: '升', units: ['立方米', '毫升'] },
  { groupCode: 'QUANTITY', groupName: '数量组', base: '个', units: ['件', '箱', '袋'] },
  { groupCode: 'TIME', groupName: '时间组', base: '小时', units: ['分钟', '天'] }
]
