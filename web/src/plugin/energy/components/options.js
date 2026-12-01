import service from '@/utils/request'
import { BOM_INPUT_CATEGORIES } from '@/plugin/energy/constants'

// 主数据选项缓存。
//
// 单据页面里到处都是「选物料」「选仓库」「选仓位」的下拉，
// 每个页面各自去拉一遍会闪，且切页面就重拉。
// 这里做一层进程内缓存，切页面复用，新增主数据后调 invalidate() 即可。

const cache = {}

// 每个 key 对应的接口。都是 /all 后缀的轻量接口，只返回选项需要的字段。
const LOADERS = {
  area: () => service({ url: '/energy/area/all', method: 'get' }),
  device: () => service({ url: '/energy/device/all', method: 'get' }),
  team: () => service({ url: '/energy/team/all', method: 'get' }),
  unit: () => service({ url: '/energy/unit/all', method: 'get' }),
  material: () => service({ url: '/energy/material/all', method: 'get' }),
  materialRaw: () =>
    service({ url: '/energy/material/rawOptions', method: 'get', params: { category: '原料' } }),
  materialProduct: () =>
    service({ url: '/energy/material/rawOptions', method: 'get', params: { category: '成品' } }),
  // 配方投料：原料、辅料、半成品都能选（成品/副产品是产出物，不在这里）
  materialInput: () =>
    service({
      url: '/energy/material/rawOptions',
      method: 'get',
      params: { categories: BOM_INPUT_CATEGORIES.join(',') }
    }),
  supplier: () => service({ url: '/energy/supplier/all', method: 'get' }),
  customer: () => service({ url: '/energy/customer/all', method: 'get' }),
  warehouse: () => service({ url: '/energy/warehouse/all', method: 'get' }),
  location: () => service({ url: '/energy/location/all', method: 'get' }),
  mfgWorkOrder: () => service({ url: '/energy/mfgWorkOrder/all', method: 'get' }),
  bom: () => service({ url: '/energy/bom/all', method: 'get' }),
  route: () => service({ url: '/energy/route/all', method: 'get' })
}

// 进行中的请求：同一个 key 被多个组件同时要时只发一次
const inflight = {}

export const loadOption = async (key, force = false) => {
  if (!LOADERS[key]) return []
  if (cache[key] && !force) return cache[key]
  if (inflight[key]) return inflight[key]
  inflight[key] = LOADERS[key]()
    .then((res) => {
      const list = res.code === 0 ? res.data?.list || [] : []
      cache[key] = list
      return list
    })
    .catch(() => {
      cache[key] = []
      return []
    })
    .finally(() => {
      delete inflight[key]
    })
  return inflight[key]
}

// 清缓存：主数据增删改之后调，保证下拉能立刻刷出新数据
export const invalidateOptions = (key) => {
  if (key) delete cache[key]
  else Object.keys(cache).forEach((k) => delete cache[k])
}

// 统一的选项文案：物料显示「编码 名称」，供应商显示名称
const labelers = {
  area: (r) => r.name,
  device: (r) => `${r.code} ${r.name}`,
  team: (r) => `${r.code} ${r.name}`,
  unit: (r) => `${r.name}（${r.groupName || r.groupCode}）`,
  material: (r) => `${r.code} ${r.name}`,
  materialRaw: (r) => `${r.code} ${r.name}`,
  materialProduct: (r) => `${r.code} ${r.name}`,
  materialInput: (r) => `${r.code} ${r.name}`,
  supplier: (r) => `${r.code || ''} ${r.name}`.trim(),
  customer: (r) => `${r.code || ''} ${r.name}`.trim(),
  warehouse: (r) => r.name,
  location: (r) => r.name,
  mfgWorkOrder: (r) => `${r.code}${r.batchNo ? ' / ' + r.batchNo : ''}`,
  bom: (r) => `${r.code} ${r.name}`,
  route: (r) => `${r.code} ${r.name}`
}

export const optionLabel = (key, row) => {
  const fn = labelers[key]
  if (!fn || !row) return ''
  return fn(row)
}

// 按 ID 找选项
export const findByID = (list, id) => (list || []).find((r) => r.ID === id)
