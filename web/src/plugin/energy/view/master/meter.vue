<template>
  <master-crud :config="config" />
</template>

<script setup>
  import { computed } from 'vue'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { METER_TYPES, toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'

  defineOptions({ name: 'EnergyMeter' })

  const { energyTypeOptions } = useEnergyTypes()

  const config = computed(() => ({
    title: '仪表',
    api: makeCrudApi('meter'),
    columns: [
      { prop: 'code', label: '仪表编号', width: 130 },
      { prop: 'name', label: '仪表名称', minWidth: 150 },
      { prop: 'meterType', label: '仪表类型', width: 100 },
      { prop: 'energyType', label: '能源类型', width: 100 },
      { prop: 'deptId', label: '所属部门', type: 'dept', width: 140 },
      { prop: 'areaId', label: '所属区域', type: 'area', width: 130 },
      { prop: 'deviceId', label: '关联设备', type: 'device', width: 140 },
      { prop: 'installLocation', label: '安装位置', minWidth: 160 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '名称 / 编号 / 位置' },
      { prop: 'meterType', label: '仪表类型', type: 'select', options: toOptions(METER_TYPES) },
      { prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value }
    ],
    fields: [
      { prop: 'code', label: '仪表编号', required: true, span: 12, placeholder: '如 #M-2022001' },
      { prop: 'name', label: '仪表名称', required: true, span: 12 },
      { prop: 'meterType', label: '仪表类型', type: 'select', options: toOptions(METER_TYPES), span: 12 },
      { prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value, required: true, span: 12 },
      { prop: 'deptId', label: '所属部门', type: 'dept', span: 12 },
      { prop: 'areaId', label: '所属区域', type: 'area', span: 12 },
      { prop: 'deviceId', label: '关联设备', type: 'device', span: 12 },
      { prop: 'installLocation', label: '安装位置', span: 12 }
    ]
  }))
</script>
