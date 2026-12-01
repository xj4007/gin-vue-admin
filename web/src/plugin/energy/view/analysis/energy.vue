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
        <el-form-item label="粒度">
          <el-select v-model="granularity" style="width: 90px">
            <el-option label="日" value="day" />
            <el-option label="月" value="month" />
            <el-option label="年" value="year" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" :loading="loading" @click="load">查询</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-alert
      v-if="overview.estimated"
      type="warning"
      :closable="false"
      show-icon
      title="当前账号只看本部门及下级部门，数字按设备功率模型占比折算"
      style="margin-bottom: 12px"
    />

    <el-row :gutter="12">
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">综合能耗</div>
          <div class="kpi-value">{{ fmt(overview.totalTce, 2) }}<span class="kpi-unit">tce</span></div>
          <div class="kpi-delta">
            <span>环比 <b :class="cls(overview.tceQoQ)">{{ pct(overview.tceQoQ) }}</b></span>
            <span style="margin-left: 10px">同比 <b :class="cls(overview.tceYoY)">{{ pct(overview.tceYoY) }}</b></span>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">能源费用</div>
          <div class="kpi-value">{{ fmt(overview.totalCost, 0) }}<span class="kpi-unit">元</span></div>
          <div class="kpi-delta">
            <span>环比 <b :class="cls(overview.costQoQ)">{{ pct(overview.costQoQ) }}</b></span>
            <span style="margin-left: 10px">同比 <b :class="cls(overview.costYoY)">{{ pct(overview.costYoY) }}</b></span>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">单位面积能耗</div>
          <div class="kpi-value">{{ fmt(overview.areaIntensity, 3) }}<span class="kpi-unit">kgce/m²</span></div>
          <div class="kpi-delta">统计 {{ overview.days }} 天</div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">人均能耗</div>
          <div class="kpi-value">{{ fmt(overview.personIntensity, 1) }}<span class="kpi-unit">kgce/人</span></div>
          <div class="kpi-delta">统计 {{ overview.days }} 天</div>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>能耗与费用趋势</template>
      <e-chart :option="trendOption" height="320px" />
    </el-card>

    <el-row :gutter="12" style="margin-top: 12px">
      <el-col :span="10">
        <el-card shadow="never">
          <template #header>能源构成（按折标煤）</template>
          <e-chart :option="pieOption" height="320px" />
        </el-card>
      </el-col>
      <el-col :span="14">
        <el-card shadow="never">
          <template #header>
            <span>能耗排名</span>
            <el-radio-group v-model="dim" size="small" style="margin-left: 12px" @change="loadRanking">
              <el-radio-button label="dept">部门</el-radio-button>
              <el-radio-button label="area">区域</el-radio-button>
            </el-radio-group>
            <calc-basis
              class="ml-2"
              :start-date="range[0]"
              :end-date="range[1]"
            />
            <span v-if="estimated" class="est-tip">按设备功率模型分摊</span>
          </template>
          <e-chart :option="rankOption" height="320px" />
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>能源明细</template>
      <el-table :data="overview.energies" border size="small">
        <el-table-column prop="energyType" label="能源类型" width="110" />
        <el-table-column prop="amount" label="用量" width="140" align="right">
          <template #default="{ row }">{{ fmt(row.amount, 2) }} {{ row.unit }}</template>
        </el-table-column>
        <el-table-column label="折标煤系数" width="180">
          <template #default="{ row }">
            {{ row.coalFactor ? `${row.coalFactor} ${row.unit === '吨' ? 'kgce/kg' : 'kgce/' + row.unit}` : '未配置' }}
          </template>
        </el-table-column>
        <el-table-column prop="tce" label="折标煤(tce)" width="130" align="right">
          <template #default="{ row }">{{ fmt(row.tce, 3) }}</template>
        </el-table-column>
        <el-table-column prop="price" label="单价" width="110" align="right">
          <template #default="{ row }">{{ row.price ? fmt(row.price, 4) : '未配置' }}</template>
        </el-table-column>
        <el-table-column prop="cost" label="费用(元)" width="130" align="right">
          <template #default="{ row }">{{ fmt(row.cost, 2) }}</template>
        </el-table-column>
        <el-table-column prop="share" label="占比" min-width="110" align="right">
          <template #default="{ row }">{{ (row.share * 100).toFixed(1) }}%</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import EChart from '@/plugin/energy/components/EChart.vue'
  import CalcBasis from '@/plugin/energy/components/CalcBasis.vue'
  import { overviewApi, trendApi, rankingApi } from '@/plugin/energy/api/analysis'

  defineOptions({ name: 'EnergyAnalysisEnergy' })

  const loading = ref(false)
  const preset = ref('month')
  const range = ref([])
  const granularity = ref('day')
  const dim = ref('dept')
  const overview = ref({ energies: [] })
  const points = ref([])
  const rankItems = ref([])
  const estimated = ref(false)

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

  const presetRange = (p) => {
    const now = new Date()
    if (p === 'lastMonth') {
      const first = new Date(now.getFullYear(), now.getMonth() - 1, 1)
      const last = new Date(now.getFullYear(), now.getMonth(), 0)
      return [ymd(first), ymd(last)]
    }
    if (p === 'year') {
      return [ymd(new Date(now.getFullYear(), 0, 1)), ymd(now)]
    }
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

  const pct = (v) => {
    if (v === null || v === undefined) return '—'
    return `${v >= 0 ? '+' : ''}${(v * 100).toFixed(1)}%`
  }
  // 能耗上升是坏事，费用上升也是坏事，所以正数标红
  const cls = (v) => (v === null || v === undefined ? '' : v > 0 ? 'up' : 'down')

  const loadRanking = async () => {
    const [start, end] = range.value
    const res = await rankingApi({ startDate: start, endDate: end, dim: dim.value })
    if (res.code === 0) {
      rankItems.value = res.data.items || []
      estimated.value = !!res.data.estimated
    }
  }

  const load = async () => {
    if (!range.value || range.value.length !== 2) {
      ElMessage.warning('请选择日期区间')
      return
    }
    const [start, end] = range.value
    loading.value = true
    try {
      const [ov, tr] = await Promise.all([
        overviewApi({ startDate: start, endDate: end }),
        trendApi({ startDate: start, endDate: end, granularity: granularity.value })
      ])
      if (ov.code === 0) {
        overview.value = ov.data
        estimated.value = !!ov.data.estimated
      }
      if (tr.code === 0) points.value = tr.data.points || []
      await loadRanking()
    } finally {
      loading.value = false
    }
  }

  const trendOption = computed(() => ({
    tooltip: { trigger: 'axis' },
    legend: { data: ['综合能耗(tce)', '费用(元)'] },
    grid: { left: 70, right: 70, top: 40, bottom: 40 },
    xAxis: { type: 'category', data: points.value.map((p) => p.period) },
    yAxis: [
      { type: 'value', name: 'tce', axisLabel: { formatter: (v) => Number(v).toFixed(1) } },
      { type: 'value', name: '元', axisLabel: { formatter: (v) => (v >= 10000 ? `${v / 10000}万` : v) } }
    ],
    series: [
      {
        name: '综合能耗(tce)',
        type: 'line',
        smooth: true,
        areaStyle: { opacity: 0.15 },
        data: points.value.map((p) => Number((p.tce || 0).toFixed(3)))
      },
      {
        name: '费用(元)',
        type: 'line',
        smooth: true,
        yAxisIndex: 1,
        data: points.value.map((p) => Math.round(p.cost || 0))
      }
    ]
  }))

  const pieOption = computed(() => ({
    tooltip: { trigger: 'item', formatter: '{b}<br/>{c} tce（{d}%）' },
    legend: { bottom: 0 },
    series: [
      {
        type: 'pie',
        radius: ['45%', '70%'],
        avoidLabelOverlap: true,
        label: { formatter: '{b}\n{d}%' },
        data: (overview.value.energies || [])
          .filter((e) => e.tce > 0)
          .map((e) => ({ name: e.energyType, value: Number(e.tce.toFixed(3)) }))
      }
    ]
  }))

  const rankOption = computed(() => {
    const items = [...rankItems.value].sort((a, b) => a.tce - b.tce).slice(-15)
    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        formatter: (p) => {
          const item = items[p[0].dataIndex]
          return `${item.name}<br/>折标煤 ${fmt(item.tce, 2)} tce<br/>费用 ${fmt(item.cost, 0)} 元<br/>占比 ${(
            item.share * 100
          ).toFixed(1)}%`
        }
      },
      grid: { left: 110, right: 40, top: 20, bottom: 30 },
      xAxis: { type: 'value', name: 'tce' },
      yAxis: { type: 'category', data: items.map((i) => i.name) },
      series: [
        {
          type: 'bar',
          barMaxWidth: 18,
          itemStyle: { borderRadius: [0, 4, 4, 0] },
          data: items.map((i) => Number(i.tce.toFixed(3)))
        }
      ]
    }
  })

  onMounted(applyPreset)
</script>

<style scoped>
  .kpi-label {
    color: #909399;
    font-size: 13px;
  }
  .kpi-value {
    font-size: 26px;
    font-weight: 600;
    margin: 6px 0;
    color: #303133;
  }
  .kpi-unit {
    font-size: 13px;
    font-weight: 400;
    color: #909399;
    margin-left: 4px;
  }
  .kpi-delta {
    font-size: 12px;
    color: #909399;
  }
  .kpi-delta .up {
    color: #f56c6c;
  }
  .kpi-delta .down {
    color: #67c23a;
  }
  .est-tip {
    margin-left: 10px;
    font-size: 12px;
    color: #e6a23c;
  }
</style>
