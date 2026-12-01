<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'EnergyPvDevice' })

  const PV_TYPES = ['逆变器', '箱变', '组件', '汇流箱']

  const config = {
    title: '光伏设备',
    api: makeCrudApi('pvDevice'),
    columns: [
      { prop: 'code', label: '设备编号', width: 130 },
      { prop: 'name', label: '设备名称', minWidth: 160 },
      { prop: 'deviceType', label: '设备类型', width: 110 },
      { prop: 'capacity', label: '装机容量(kW)', width: 130, align: 'right' },
      { prop: 'areaId', label: '所属区域', type: 'area', width: 150 },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '设备名称 / 编号' },
      { prop: 'deviceType', label: '类型', type: 'select', options: toOptions(PV_TYPES) }
    ],
    fields: [
      { prop: 'code', label: '设备编号', required: true, span: 12, placeholder: '如 PV001' },
      { prop: 'name', label: '设备名称', required: true, span: 12 },
      { prop: 'deviceType', label: '设备类型', type: 'select', options: toOptions(PV_TYPES), span: 12 },
      { prop: 'capacity', label: '装机容量(kW)', type: 'number', span: 12 },
      { prop: 'areaId', label: '所属区域', type: 'area', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
