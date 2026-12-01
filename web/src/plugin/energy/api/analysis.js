import service from '@/utils/request'

export const overviewApi = (params) =>
  service({ url: '/energy/analysis/overview', method: 'get', params })

export const trendApi = (params) =>
  service({ url: '/energy/analysis/trend', method: 'get', params })

export const rankingApi = (params) =>
  service({ url: '/energy/analysis/ranking', method: 'get', params })

export const costApi = (params) => service({ url: '/energy/analysis/cost', method: 'get', params })

export const targetApi = (params) =>
  service({ url: '/energy/analysis/target', method: 'get', params })

// 计算口径：公式、系数、每台设备明细、校准系数
export const calcBasisApi = (params) =>
  service({ url: '/energy/analysis/basis', method: 'get', params })

// 重算设备日能耗（改了功率/负载系数/班制后调一次）
export const recalcApi = (data) =>
  service({ url: '/energy/analysis/recalc', method: 'post', data })

// 单耗趋势：折标煤 ÷ 完工良品数（kgce/件）
export const unitApi = (params) =>
  service({ url: '/energy/analysis/unit', method: 'get', params })

// 工单能耗成本：按工时分摊期间能源费用
export const orderCostApi = (params) =>
  service({ url: '/energy/analysis/orderCost', method: 'get', params })

// 首页工作台：待办 + 本月实绩
export const workbenchApi = () =>
  service({ url: '/energy/dashboard/workbench', method: 'get' })
