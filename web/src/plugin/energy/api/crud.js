import service from '@/utils/request'

// 基础数据模块的接口形状完全一致（create/update/delete/deleteByIds/find/list/all），
// 所以用工厂生成，8 个模块共用一个文件。
export const makeCrudApi = (path) => {
  const base = `/energy/${path}`
  return {
    create: (data) => service({ url: `${base}/create`, method: 'post', data }),
    update: ({ ID, ...data }) =>
      service({ url: `${base}/update`, method: 'put', params: { ID }, data }),
    remove: (params) => service({ url: `${base}/delete`, method: 'delete', params }),
    removeByIds: (ids) =>
      service({ url: `${base}/deleteByIds`, method: 'delete', params: { 'IDs[]': ids } }),
    find: (params) => service({ url: `${base}/find`, method: 'get', params }),
    list: (params) => service({ url: `${base}/list`, method: 'get', params }),
    all: (params) => service({ url: `${base}/all`, method: 'get', params })
  }
}

export const makeMasterExcelApi = (path) => {
  const base = `/energy/${path}`
  const download = (action, params) => service({
    url: `${base}/${action}`,
    method: 'get',
    params,
    responseType: 'blob',
    donNotShowLoading: true
  })
  return {
    template: () => download('importTemplate'),
    export: (params) => download('export', params),
    import: (file) => {
      const data = new FormData()
      data.append('file', file)
      return service({
        url: `${base}/import`,
        method: 'post',
        data,
        headers: { 'Content-Type': 'multipart/form-data' },
        timeout: 120000,
        donNotShowLoading: true
      })
    }
  }
}

export const enterpriseApi = {
  find: () => service({ url: '/energy/enterprise/find', method: 'get' }),
  update: (data) => service({ url: '/energy/enterprise/update', method: 'put', data })
}

export const departmentApi = {
  create: (data) => service({ url: '/energy/department/create', method: 'post', data }),
  update: ({ ID, ...data }) =>
    service({ url: '/energy/department/update', method: 'put', params: { ID }, data }),
  remove: (params) => service({ url: '/energy/department/delete', method: 'delete', params }),
  find: (params) => service({ url: '/energy/department/find', method: 'get', params }),
  list: (params) => service({ url: '/energy/department/list', method: 'get', params }),
  tree: () => service({ url: '/energy/department/tree', method: 'get' }),
  members: (params) => service({ url: '/energy/department/members', method: 'get', params }),
  addMember: (data) => service({ url: '/energy/department/addMember', method: 'post', data }),
  removeMember: (params) =>
    service({ url: '/energy/department/removeMember', method: 'delete', params })
}

export const usageApi = {
  ...makeCrudApi('usage'),
  batch: (list) => service({ url: '/energy/usage/batch', method: 'post', data: { list } })
}

export const pvDailyApi = {
  ...makeCrudApi('pvDaily'),
  batch: (list) => service({ url: '/energy/pvDaily/batch', method: 'post', data: { list } })
}

export const priceApi = {
  ...makeCrudApi('price'),
  periods: (params) => service({ url: '/energy/price/periods', method: 'get', params }),
  savePeriods: (data) => service({ url: '/energy/price/savePeriods', method: 'post', data })
}
