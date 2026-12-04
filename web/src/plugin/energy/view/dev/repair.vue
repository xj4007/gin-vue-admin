<template>
  <master-crud :config="config" />
</template>

<script setup>
  import { computed } from 'vue'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'
  import { useDeviceTypes } from '@/plugin/energy/composables/useDeviceTypes'

  defineOptions({ name: 'DevRepair' })

  const STATUSES = ['待处理', '维修中', '已修复', '已关闭']
  const FAULT_TYPES = ['磨损老化', '电气仪表', '操作原因', '工艺原因', '设备腐蚀', '维护保养']
  // 设备类型取字典表 device_type，和设备台账同一份来源
  const { deviceTypeOptions } = useDeviceTypes()

  const config = computed(() => ({
    title: '维修单',
    api: makeCrudApi('devRepair'),
    dialogWidth: '720px',
    columns: [
      { prop: 'code', label: '维修单号', width: 140 },
      { prop: 'deviceId', label: '设备', type: 'device', width: 150 },
      { prop: 'deviceType', label: '设备类型', type: 'deviceType', width: 100 },
      { prop: 'reportAt', label: '报修时间', width: 140 },
      { prop: 'faultType', label: '故障类别', width: 110 },
      { prop: 'faultDesc', label: '故障现象', minWidth: 180 },
      { prop: 'repairer', label: '维修人', width: 100 },
      { prop: 'downMinutes', label: '停机(分钟)', width: 110, align: 'right' },
      { prop: 'cost', label: '费用(元)', width: 110, align: 'right' },
      {
        prop: 'status',
        label: '状态',
        width: 100,
        tagMap: { 待处理: 'danger', 维修中: 'warning', 已修复: 'success', 已关闭: 'info' }
      }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单号 / 故障现象' },
      { prop: 'deviceId', label: '设备', type: 'device' },
      { prop: 'deviceType', label: '设备类型', type: 'select', options: deviceTypeOptions.value },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES) },
      { prop: 'dateRange', label: '报修日期', type: 'daterange' }
    ],
    fields: [
      { prop: 'code', label: '维修单号', required: true, span: 12, placeholder: '如 WX-2026-001' },
      { prop: 'deviceId', label: '设备', type: 'device', required: true, span: 12 },
      { prop: 'reportAt', label: '报修时间', required: true, span: 12, placeholder: '2026-10-26 09:30' },
      { prop: 'reporter', label: '报修人', span: 12 },
      { prop: 'faultType', label: '故障类别', type: 'select', options: toOptions(FAULT_TYPES), allowCreate: true, span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES), default: '待处理', span: 12 },
      { prop: 'faultDesc', label: '故障现象', type: 'textarea' },
      { prop: 'faultCause', label: '故障原因', type: 'textarea' },
      { prop: 'solution', label: '处理措施', type: 'textarea' },
      { prop: 'repairer', label: '维修人', span: 12 },
      { prop: 'fixedAt', label: '修复时间', span: 12, placeholder: '2026-10-26 15:00' },
      { prop: 'downMinutes', label: '停机时长(分钟)', type: 'number', precision: 0, span: 12 },
      { prop: 'cost', label: '维修费用(元)', type: 'number', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }))
</script>
