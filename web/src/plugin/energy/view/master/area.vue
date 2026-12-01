<template>
  <master-crud :config="config" />
</template>

<script setup>
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { AREA_TYPES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'EnergyArea' })

  const config = {
    title: '区域',
    api: makeCrudApi('area'),
    columns: [
      { prop: 'code', label: '区域编号', width: 120 },
      { prop: 'name', label: '区域名称', minWidth: 160 },
      { prop: 'deptId', label: '所属部门', type: 'dept', width: 140 },
      { prop: 'areaM2', label: '面积(m²)', width: 110, align: 'right' },
      { prop: 'areaType', label: '区域类型', width: 110 },
      { prop: 'loadDensity', label: '功率密度(W/m²)', width: 140, align: 'right' },
      { prop: 'floors', label: '楼层', width: 80, align: 'center' },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '区域名称 / 编号' },
      { prop: 'deptId', label: '部门', type: 'dept' },
      { prop: 'areaType', label: '类型', type: 'select', options: toOptions(AREA_TYPES) }
    ],
    fields: [
      { prop: 'code', label: '区域编号', required: true, span: 12, placeholder: '如 AREA001' },
      { prop: 'name', label: '区域名称', required: true, span: 12, placeholder: '如 A号厂房' },
      { prop: 'deptId', label: '所属部门', type: 'dept', span: 12 },
      { prop: 'areaType', label: '区域类型', type: 'select', options: toOptions(AREA_TYPES), span: 12 },
      { prop: 'areaM2', label: '面积(m²)', type: 'number', required: true, span: 12 },
      {
        prop: 'loadDensity',
        label: '基础负荷功率密度',
        type: 'number',
        precision: 1,
        span: 12,
        placeholder: '留空按区域类型默认值',
        tip: '照明/插座等基础用电的功率密度 W/m²，默认按区域类型取（生产车间6、办公10、仓储7、实验22、动力3）。区域基础负荷 = 面积×密度 ÷1000 ×12h/天。设备台账里已维护的设备不重复计入。'
      },
      { prop: 'floors', label: '楼层数', type: 'number', default: 1, precision: 0, span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
