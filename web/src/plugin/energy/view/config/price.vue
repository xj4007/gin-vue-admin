<template>
  <master-crud :config="config">
    <template #rowActions="{ row }">
      <el-button v-if="row.priceType === '复费率'" link type="primary" @click="openPeriods(row)">
        分时时段
      </el-button>
    </template>
  </master-crud>

  <el-dialog v-model="periodVisible" :title="`分时时段 — ${currentPrice?.name || ''}`" width="720px">
    <el-alert
      type="info"
      :closable="false"
      show-icon
      title="尖峰平谷按时段加权均价估算电费；跨零点的时段（如 23:00-07:00）也支持。"
      style="margin-bottom: 12px"
    />
    <el-table :data="periods" border>
      <el-table-column label="时段类型" width="150">
        <template #default="{ row }">
          <el-select v-model="row.periodType" placeholder="选择">
            <el-option v-for="p in PRICE_PERIOD_TYPES" :key="p" :label="p" :value="p" />
          </el-select>
        </template>
      </el-table-column>
      <el-table-column label="开始时间" width="160">
        <template #default="{ row }">
          <el-time-select v-model="row.startTime" start="00:00" step="00:30" end="23:30" placeholder="开始" />
        </template>
      </el-table-column>
      <el-table-column label="结束时间" width="160">
        <template #default="{ row }">
          <el-time-select v-model="row.endTime" start="00:00" step="00:30" end="24:00" placeholder="结束" />
        </template>
      </el-table-column>
      <el-table-column label="单价(元)">
        <template #default="{ row }">
          <el-input-number v-model="row.price" :min="0" :precision="4" controls-position="right" style="width: 100%" />
        </template>
      </el-table-column>
      <el-table-column label="操作" width="80">
        <template #default="{ $index }">
          <el-button link type="danger" @click="periods.splice($index, 1)">删除</el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-button icon="plus" style="margin-top: 12px" @click="addPeriod">添加时段</el-button>
    <template #footer>
      <el-button @click="periodVisible = false">取消</el-button>
      <el-button type="primary" :loading="savingPeriods" @click="savePeriods">保存</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { priceApi } from '@/plugin/energy/api/crud'
  import { PRICE_PERIOD_TYPES, toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'

  defineOptions({ name: 'EnergyPrice' })

  const { energyTypeOptions } = useEnergyTypes()

  const config = computed(() => ({
    title: '价格方案',
    api: priceApi,
    actionWidth: 230,
    columns: [
      { prop: 'code', label: '方案编号', width: 120 },
      { prop: 'name', label: '方案名称', minWidth: 160 },
      { prop: 'energyType', label: '能源类型', width: 100 },
      { prop: 'priceType', label: '价格类型', width: 110 },
      {
        prop: 'price',
        label: '单价',
        width: 110,
        align: 'right',
        formatter: (row) => (row.priceType === '复费率' ? '按时段' : row.price)
      },
      { prop: 'unit', label: '单位', width: 100 },
      { prop: 'effectiveDate', label: '生效日期', width: 120 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '方案名称 / 编号' },
      { prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value }
    ],
    fields: [
      { prop: 'code', label: '方案编号', required: true, span: 12, placeholder: '如 PRICE001' },
      { prop: 'name', label: '方案名称', required: true, span: 12 },
      { prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value, required: true, span: 12 },
      {
        prop: 'priceType',
        label: '价格类型',
        type: 'select',
        options: toOptions(['单一费率', '复费率']),
        default: '单一费率',
        span: 12
      },
      { prop: 'price', label: '单价', type: 'number', precision: 4, span: 12 },
      { prop: 'unit', label: '单位', span: 12, placeholder: '如 元/kWh' },
      { prop: 'effectiveDate', label: '生效日期', type: 'date', span: 12 }
    ]
  }))

  const periodVisible = ref(false)
  const savingPeriods = ref(false)
  const periods = ref([])
  const currentPrice = ref(null)

  const addPeriod = () => {
    periods.value.push({ periodType: PRICE_PERIOD_TYPES[0], startTime: '', endTime: '', price: 0 })
  }

  const openPeriods = async (row) => {
    currentPrice.value = row
    periodVisible.value = true
    periods.value = []
    const res = await priceApi.periods({ priceId: row.ID })
    if (res.code === 0) periods.value = res.data.list || []
  }

  const savePeriods = async () => {
    savingPeriods.value = true
    try {
      const res = await priceApi.savePeriods({
        priceId: currentPrice.value.ID,
        list: periods.value
      })
      if (res.code === 0) {
        ElMessage.success('保存成功')
        periodVisible.value = false
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      savingPeriods.value = false
    }
  }
</script>
