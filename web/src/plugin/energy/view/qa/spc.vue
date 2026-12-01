<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="检验项">
          <el-select v-model="itemId" filterable clearable placeholder="选择检验项" style="width: 240px">
            <el-option
              v-for="it in items"
              :key="it.ID"
              :label="`${it.code} ${it.name}`"
              :value="it.ID"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="控制图">
          <el-select v-model="chart" style="width: 160px">
            <el-option label="X̄-R 均值极差" value="xbar-r" />
            <el-option label="X̄-S 均值标准差" value="xbar-s" />
            <el-option label="I-MR 单值移动极差" value="i-mr" />
            <el-option label="P 不良率" value="p" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="chart !== 'i-mr' && chart !== 'p'" label="子组大小">
          <el-input-number v-model="subgroup" :min="2" :max="10" :controls="false" style="width: 80px" />
        </el-form-item>
        <el-form-item label="区间">
          <el-date-picker
            v-model="range"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            :clearable="false"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" :loading="loading" @click="load">分析</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-alert
      v-if="errorMsg"
      type="warning"
      :closable="false"
      show-icon
      :title="errorMsg"
      style="margin-bottom: 12px"
    />

    <template v-if="res">
      <el-row :gutter="12">
        <el-col :span="6">
          <el-card shadow="hover">
            <div class="kpi-label">样本数</div>
            <div class="kpi-value">{{ res.sampleCount }}<span class="kpi-unit">{{ res.chartType === 'p' ? '件' : '个值' }}</span></div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card shadow="hover">
            <div class="kpi-label">Cpk</div>
            <div class="kpi-value" :class="capClass(res.cpk)">{{ res.cpk || '—' }}</div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card shadow="hover">
            <div class="kpi-label">Cp / Pp</div>
            <div class="kpi-value small">{{ res.cp || '—' }} / {{ res.pp || '—' }}</div>
          </el-card>
        </el-col>
        <el-col :span="6">
          <el-card shadow="hover">
            <div class="kpi-label">超控制限点数</div>
            <div class="kpi-value" :class="{ warn: res.outOfControl > 0 }">{{ res.outOfControl }}</div>
          </el-card>
        </el-col>
      </el-row>

      <el-card shadow="never" style="margin-top: 12px">
        <template #header>
          <span>{{ res.chartName }}</span>
          <span class="hint">{{ res.itemName }} {{ res.unit ? `(${res.unit})` : '' }}</span>
        </template>
        <e-chart :option="mainOption" height="340px" />
      </el-card>

      <el-card v-if="res.secName" shadow="never" style="margin-top: 12px">
        <template #header>{{ res.secName }} 控制图</template>
        <e-chart :option="secOption" height="240px" />
      </el-card>

      <el-row :gutter="12" style="margin-top: 12px">
        <el-col :span="12">
          <el-card shadow="never">
            <template #header>过程能力</template>
            <el-descriptions :column="2" border size="small">
              <el-descriptions-item label="CL">{{ res.cl }}</el-descriptions-item>
              <el-descriptions-item label="UCL / LCL">{{ res.ucl }} / {{ res.lcl }}</el-descriptions-item>
              <el-descriptions-item label="USL / LSL">{{ res.usl || '—' }} / {{ res.lsl || '—' }}</el-descriptions-item>
              <el-descriptions-item label="目标值">{{ res.target || '—' }}</el-descriptions-item>
              <el-descriptions-item label="σ(组内)">{{ res.sigmaWithin }}</el-descriptions-item>
              <el-descriptions-item label="σ(整体)">{{ res.sigmaOver }}</el-descriptions-item>
              <el-descriptions-item label="Cpk / Ppk">{{ res.cpk || '—' }} / {{ res.ppk || '—' }}</el-descriptions-item>
              <el-descriptions-item label="子组大小">{{ res.subgroupSize || '—' }}</el-descriptions-item>
            </el-descriptions>
            <p class="note">{{ res.note }}</p>
          </el-card>
        </el-col>
        <el-col :span="12">
          <el-card shadow="never">
            <template #header>判异结果</template>
            <div v-if="!res.violations || !res.violations.length" class="ok">未发现异常模式</div>
            <ul v-else class="vio">
              <li v-for="(v, i) in res.violations" :key="i">{{ v }}</li>
            </ul>
            <p class="note">
              判异规则：① 点超出控制限 ② 连续 7 点在中心线同一侧 ③ 连续 7 点单调上升或下降
            </p>
          </el-card>
        </el-col>
      </el-row>
    </template>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import EChart from '@/plugin/energy/components/EChart.vue'
  import service from '@/utils/request'
  import { makeCrudApi } from '@/plugin/energy/api/crud'

  defineOptions({ name: 'QaSpc' })

  const itemId = ref('')
  const chart = ref('xbar-r')
  const subgroup = ref(5)
  const loading = ref(false)
  const res = ref(null)
  const errorMsg = ref('')
  const items = ref([])

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const now = new Date()
  const range = ref([ymd(new Date(now.getTime() - 90 * 86400000)), ymd(now)])

  const capClass = (cpk) => {
    if (!cpk) return ''
    return cpk >= 1.33 ? 'good' : cpk >= 1.0 ? 'mid' : 'bad'
  }

  const load = async () => {
    errorMsg.value = ''
    if (chart.value !== 'p' && !itemId.value) {
      ElMessage.warning('请选择检验项（P 图按检验批次，不需要选）')
      return
    }
    loading.value = true
    try {
      const r = await service({
        url: '/energy/qa/spc',
        method: 'get',
        params: {
          itemId: itemId.value || 0,
          chart: chart.value,
          subgroup: subgroup.value,
          startDate: range.value[0],
          endDate: range.value[1]
        }
      })
      if (r.code === 0) {
        res.value = r.data
      } else {
        res.value = null
        errorMsg.value = r.msg || '分析失败'
      }
    } finally {
      loading.value = false
    }
  }

  // 主线：数值 + 中心线/控制限 + 规格线 + 超限点高亮
  const seriesOption = (pts, cl, ucl, lcl, name) => {
    if (!pts || !pts.length) return {}
    const labels = pts.map((p) => p.label)
    const values = pts.map((p) => p.value)
    // P 图每个点控制限不同，用逐点数组；其它图用一条水平线
    const uclSeries = pts.every((p) => p.ucl === pts[0].ucl) ? ucl : pts.map((p) => p.ucl)
    const lclSeries = pts.every((p) => p.lcl === pts[0].lcl) ? lcl : pts.map((p) => p.lcl)
    const ooc = pts.map((p) => (p.ooc ? p.value : null))

    return {
      tooltip: { trigger: 'axis' },
      legend: { data: [name, 'CL', 'UCL', 'LCL', '超限点'], top: 0, textStyle: { fontSize: 12 } },
      grid: { left: 66, right: 30, top: 38, bottom: 34 },
      xAxis: { type: 'category', data: labels, axisLabel: { fontSize: 11 } },
      yAxis: { type: 'value', scale: true },
      series: [
        { name, type: 'line', symbol: 'circle', symbolSize: 5, data: values, lineStyle: { width: 2 } },
        { name: 'CL', type: 'line', data: Array(values.length).fill(cl), symbol: 'none', lineStyle: { type: 'dashed', width: 1 } },
        { name: 'UCL', type: 'line', data: uclSeries, symbol: 'none', lineStyle: { type: 'dashed', color: '#f56c6c' } },
        { name: 'LCL', type: 'line', data: lclSeries, symbol: 'none', lineStyle: { type: 'dashed', color: '#f56c6c' } },
        {
          name: '超限点',
          type: 'scatter',
          data: ooc,
          symbolSize: 11,
          itemStyle: { color: '#f56c6c' }
        }
      ]
    }
  }

  const mainOption = computed(() => {
    if (!res.value) return {}
    return seriesOption(res.value.points, res.value.cl, res.value.ucl, res.value.lcl, '子组值')
  })

  const secOption = computed(() => {
    if (!res.value || !res.value.sec || !res.value.sec.length) return {}
    return seriesOption(res.value.sec, res.value.secCl, res.value.secUcl, res.value.secLcl, res.value.secName)
  })

  onMounted(async () => {
    const r = await makeCrudApi('qaItem').all()
    if (r.code === 0) {
      items.value = r.data.list || []
      if (items.value.length) itemId.value = items.value[0].ID
    }
  })
</script>

<style scoped>
  .kpi-label {
    color: #909399;
    font-size: 13px;
  }
  .kpi-value {
    font-size: 26px;
    font-weight: 600;
    margin-top: 6px;
    color: #303133;
  }
  .kpi-value.small {
    font-size: 20px;
    font-family: 'Consolas', monospace;
  }
  .kpi-value.good {
    color: #67c23a;
  }
  .kpi-value.mid {
    color: #e6a23c;
  }
  .kpi-value.bad,
  .kpi-value.warn {
    color: #f56c6c;
  }
  .kpi-unit {
    font-size: 13px;
    font-weight: 400;
    color: #909399;
    margin-left: 4px;
  }
  .hint {
    margin-left: 10px;
    font-size: 12px;
    color: #909399;
  }
  .note {
    margin: 10px 0 0;
    font-size: 12px;
    color: #909399;
    line-height: 1.6;
  }
  .ok {
    color: #67c23a;
    font-size: 14px;
    padding: 8px 0;
  }
  .vio {
    margin: 0;
    padding-left: 20px;
    color: #f56c6c;
    font-size: 13px;
    line-height: 1.9;
  }
</style>
