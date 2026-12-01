<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="快捷区间">
          <el-radio-group v-model="preset" @change="applyPreset">
            <el-radio-button label="month">本月</el-radio-button>
            <el-radio-button label="lastMonth">上月</el-radio-button>
            <el-radio-button label="year">本年</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="日期">
          <el-date-picker
            v-model="range"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            :clearable="false"
            style="width: 250px"
            @change="preset = ''"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" :loading="loading" @click="load">查询</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-alert type="info" :closable="false" show-icon :title="data.note" style="margin-bottom: 12px" />

    <el-row :gutter="12">
      <el-col :span="8">
        <el-card shadow="hover">
          <div class="kpi-label">费用合计</div>
          <div class="kpi-value">{{ fmt(data.totalCost, 2) }}<span class="kpi-unit">元</span></div>
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card shadow="hover">
          <div class="kpi-label">电费加权均价</div>
          <div class="kpi-value">{{ data.electricityPrice ? fmt(data.electricityPrice, 4) : '—' }}<span class="kpi-unit">元/kWh</span></div>
        </el-card>
      </el-col>
      <el-col :span="8">
        <el-card shadow="hover">
          <div class="kpi-label">最高费用能源</div>
          <div class="kpi-value">{{ topEnergy ? topEnergy.energyType : '—' }}<span class="kpi-unit">{{ topEnergy ? fmt(topEnergy.cost, 0) + ' 元' : '' }}</span></div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="12" style="margin-top: 12px">
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>各能源费用</template>
          <e-chart :option="barOption" height="320px" />
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>费用构成</template>
          <e-chart :option="pieOption" height="320px" />
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>费用明细</template>
      <el-table :data="data.items" border size="small">
        <el-table-column prop="energyType" label="能源类型" width="110" />
        <el-table-column prop="amount" label="用量" width="150" align="right">
          <template #default="{ row }">{{ fmt(row.amount, 2) }} {{ row.unit }}</template>
        </el-table-column>
        <el-table-column prop="price" label="单价(元)" width="130" align="right">
          <template #default="{ row }">{{ row.price ? fmt(row.price, 4) : '未配置' }}</template>
        </el-table-column>
        <el-table-column prop="cost" label="费用(元)" width="150" align="right">
          <template #default="{ row }">{{ fmt(row.cost, 2) }}</template>
        </el-table-column>
        <el-table-column label="费用占比" min-width="120" align="right">
          <template #default="{ row }">
            {{ data.totalCost ? ((row.cost / data.totalCost) * 100).toFixed(1) + '%' : '—' }}
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card v-if="data.electricityPeriods && data.electricityPeriods.length" shadow="never" style="margin-top: 12px">
      <template #header>
        <span>电价时段结构</span>
        <span class="hint">电费 = 电量 × 加权均价；真实复费率结算需要分时电量，当前只有日总量</span>
      </template>
      <el-table :data="data.electricityPeriods" border size="small">
        <el-table-column prop="periodType" label="时段" width="100" />
        <el-table-column label="时间" width="180">
          <template #default="{ row }">{{ row.startTime }} — {{ row.endTime }}</template>
        </el-table-column>
        <el-table-column label="时长" width="120" align="right">
          <template #default="{ row }">{{ (row.minutes / 60).toFixed(1) }} 小时</template>
        </el-table-column>
        <el-table-column prop="price" label="单价(元/kWh)" width="150" align="right">
          <template #default="{ row }">{{ fmt(row.price, 4) }}</template>
        </el-table-column>
        <el-table-column label="占日均时长" min-width="130" align="right">
          <template #default="{ row }">{{ ((row.minutes / 1440) * 100).toFixed(1) }}%</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import EChart from '@/plugin/energy/components/EChart.vue'
  import { costApi } from '@/plugin/energy/api/analysis'

  defineOptions({ name: 'EnergyAnalysisCost' })

  const loading = ref(false)
  const preset = ref('month')
  const range = ref([])
  const data = ref({ items: [], totalCost: 0, electricityPeriods: [], note: '' })

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

  const presetRange = (p) => {
    const now = new Date()
    if (p === 'lastMonth') {
      return [ymd(new Date(now.getFullYear(), now.getMonth() - 1, 1)), ymd(new Date(now.getFullYear(), now.getMonth(), 0))]
    }
    if (p === 'year') return [ymd(new Date(now.getFullYear(), 0, 1)), ymd(now)]
    return [ymd(new Date(now.getFullYear(), now.getMonth(), 1)), ymd(now)]
  }

  const applyPreset = () => {
    range.value = presetRange(preset.value)
    load()
  }

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }

  const topEnergy = computed(() => {
    const items = [...(data.value.items || [])].sort((a, b) => b.cost - a.cost)
    return items.length ? items[0] : null
  })

  const load = async () => {
    if (!range.value || range.value.length !== 2) {
      ElMessage.warning('请选择日期区间')
      return
    }
    const [start, end] = range.value
    loading.value = true
    try {
      const res = await costApi({ startDate: start, endDate: end })
      if (res.code === 0) data.value = res.data
    } finally {
      loading.value = false
    }
  }

  const barOption = computed(() => {
    const items = [...(data.value.items || [])].sort((a, b) => b.cost - a.cost)
    return {
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (v) => `${fmt(v, 0)} 元` },
      grid: { left: 80, right: 40, top: 20, bottom: 40 },
      xAxis: { type: 'category', data: items.map((i) => i.energyType) },
      yAxis: { type: 'value', axisLabel: { formatter: (v) => (v >= 10000 ? `${v / 10000}万` : v) } },
      series: [
        {
          type: 'bar',
          barMaxWidth: 40,
          itemStyle: { borderRadius: [4, 4, 0, 0] },
          data: items.map((i) => Math.round(i.cost))
        }
      ]
    }
  })

  const pieOption = computed(() => ({
    tooltip: { trigger: 'item', formatter: (p) => `${p.name}<br/>${fmt(p.value, 0)} 元（${p.percent}%）` },
    legend: { bottom: 0 },
    series: [
      {
        type: 'pie',
        radius: ['45%', '70%'],
        label: { formatter: '{b}\n{d}%' },
        data: (data.value.items || [])
          .filter((i) => i.cost > 0)
          .map((i) => ({ name: i.energyType, value: Math.round(i.cost) }))
      }
    ]
  }))

  onMounted(applyPreset)
</script>

<style scoped>
  .kpi-label {
    color: #909399;
    font-size: 13px;
  }
  .kpi-value {
    font-size: 24px;
    font-weight: 600;
    margin-top: 6px;
    color: #303133;
  }
  .kpi-unit {
    font-size: 13px;
    font-weight: 400;
    color: #909399;
    margin-left: 4px;
  }
  .hint {
    margin-left: 12px;
    font-size: 12px;
    color: #909399;
    font-weight: 400;
  }
</style>
