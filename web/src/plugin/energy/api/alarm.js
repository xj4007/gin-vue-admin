import service from '@/utils/request'
import { makeCrudApi } from './crud'

export const alarmRuleApi = makeCrudApi('alarmRule')

export const alarmRecordApi = {
  list: (params) => service({ url: '/energy/alarmRecord/list', method: 'get', params }),
  handle: (ID, data) => service({ url: '/energy/alarmRecord/handle', method: 'put', params: { ID }, data }),
  pendingCount: () => service({ url: '/energy/alarmRecord/pendingCount', method: 'get' }),
  scan: (params) => service({ url: '/energy/alarm/scan', method: 'post', params })
}
