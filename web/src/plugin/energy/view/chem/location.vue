<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions } from '@/plugin/energy/components/options'
  import { LOCATION_TYPES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemLocation' })

  // 甲方的仓位是罐（高沸物罐I），所以带容量和当前液位。
  // 液位靠人工录入——没有硬件对接，别指望自动读。
  const config = {
    title: '仓位',
    api: makeCrudApi('location'),
    actionWidth: 150,
    columns: [
      { prop: 'code', label: '仓位编码', width: 130 },
      { prop: 'name', label: '仓位名称', minWidth: 160 },
      { prop: 'warehouseId', label: '所属仓库', type: 'remote', source: 'mdmWarehouse', width: 130 },
      { prop: 'type', label: '类型', width: 90 },
      { prop: 'capacityM3', label: '容量(m³)', width: 110, align: 'right' },
      { prop: 'currentM3', label: '当前液位(m³)', width: 130, align: 'right' },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称' },
      { prop: 'type', label: '类型', type: 'select', options: toOptions(LOCATION_TYPES) }
    ],
    fields: [
      { prop: 'code', label: '仓位编码', required: true, span: 12, placeholder: '如 LOC01' },
      { prop: 'name', label: '仓位名称', required: true, span: 12, placeholder: '如 高沸物罐I' },
      { prop: 'warehouseId', label: '所属仓库', type: 'remote', source: 'mdmWarehouse', required: true, span: 12 },
      { prop: 'type', label: '仓位类型', type: 'select', options: toOptions(LOCATION_TYPES), default: '罐区', span: 12 },
      { prop: 'capacityM3', label: '容量(m³)', type: 'number', span: 12 },
      {
        prop: 'currentM3',
        label: '当前液位(m³)',
        type: 'number',
        span: 12,
        tip: '人工录入的参考值，实际库存以「库存台账」为准'
      },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onSaved: () => invalidateOptions('location')
  }
</script>
