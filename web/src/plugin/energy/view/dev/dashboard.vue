<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="统计区间">
          <el-date-picker
            v-model="range"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            :clearable="false"
            style="width: 250px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" :loading="loading" @click="load">查询</el-button>
        </el-form-item>
        <el-form-item>
          <span class="hint">运开率 = 区间内「运行」状态时长 ÷ 区间总时长（按状态流水计算）</span>
        </el-form-item>
      </el-form>
    </div>

    <el-row :gutter="12">
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">设备总数</div>
          <div class="kpi-value">{{ data.totalDevices || 0 }}<span class="kpi-unit">台</span></div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">运开率</div>
          <div class="kpi-value">{{ ((data.runningRate || 0) * 100).toFixed(1) }}<span class="kpi-unit">%</span></div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">待维保（30 天内 / 已逾期）</div>
          <div class="kpi-value" :class="{ warn: (data.maintainDue || []).length > 0 }">
            {{ (data.maintainDue || []).length }}<span class="kpi-unit">项</span>
          </div>
        </el-card>
      </el-col>
      <el-col :span="6">
        <el-card shadow="hover">
          <div class="kpi-label">区间报修</div>
          <div class="kpi-value">
            {{ (data.faultTop || []).reduce((s, f) => s + f.faultCount, 0) }}<span class="kpi-unit">次</span>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="12" style="margin-top: 12px">
      <el-col :span="8">
        <el-card shadow="never">
          <template #header>当前状态分布</template>
          <e-chart :option="pieOption" height="280px" />
        </el-card>
      </el-col>
      <el-col :span="16">
        <el-card shadow="never">
          <template #header>各设备运开率（区间）</template>
          <e-chart :option="barOption" height="280px" />
        </el-card>
      </el-col>
    </el-row>

    <el-row :gutter="12" style="margin-top: 12px">
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>维保到期提醒</template>
          <el-table :data="data.maintainDue" border size="small" max-height="300">
            <el-table-column prop="planCode" label="计划号" width="130" />
            <el-table-column prop="deviceName" label="设备" min-width="140" />
            <el-table-column prop="nextDate" label="到期日" width="110" />
            <el-table-column label="状态" width="120">
              <template #default="{ row }">
                <el-tag :type="row.daysLeft < 0 ? 'danger' : 'warning'" size="small">
                  {{ row.daysLeft < 0 ? `已逾期 ${-row.daysLeft} 天` : `还剩 ${row.daysLeft} 天` }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
      <el-col :span="12">
        <el-card shadow="never">
          <template #header>故障统计 TOP</template>
          <el-table :data="data.faultTop" border size="small" max-height="300">
            <el-table-column prop="deviceName" label="设备" min-width="140" />
            <el-table-column prop="faultCount" label="报修次数" width="100" align="right" />
            <el-table-column prop="downHours" label="停机(小时)" width="110" align="right" />
            <el-table-column prop="cost" label="费用(元)" width="110" align="right" />
          </el-table>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>
        <span>预测性维护提醒</span>
        <span class="hint">
          基于「周期 / 故障次数 / 累计运行」的规则提醒，不是机器学习预测
        </span>
      </template>
      <div v-if="!(data.predictHits || []).length" class="empty">暂无命中规则</div>
      <el-table v-else :data="data.predictHits" border size="small" max-height="320">
        <el-table-column label="级别" width="90">
          <template #default="{ row }">
            <el-tag :type="levelType(row.level)" size="small">{{ row.level }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="ruleName" label="规则" min-width="150" />
        <el-table-column prop="ruleType" label="类型" width="110" />
        <el-table-column label="设备" min-width="150">
          <template #default="{ row }">{{ row.deviceCode }} {{ row.deviceName }}</template>
        </el-table-column>
        <el-table-column prop="actual" label="命中情况" min-width="200" />
        <el-table-column prop="advice" label="建议措施" min-width="180" />
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import EChart from '@/plugin/energy/components/EChart.vue'
  import service from '@/utils/request'

  defineOptions({ name: 'DevDashboard' })

  const loading = ref(false)
  const data = ref({})
  const range = ref([])

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const now = new Date()
  range.value = [ymd(new Date(now.getTime() - 29 * 86400000)), ymd(now)]

  const levelType = (l) => ({ 紧急: 'danger', 重要: 'warning', 主要: 'primary' })[l] || 'info'

  const load = async () => {
    if (!range.value || range.value.length !== 2) {
      ElMessage.warning('请选择统计区间')
      return
    }
    loading.value = true
    try {
      const res = await service({
        url: '/energy/dashboard/device',
        method: 'get',
        params: { startDate: range.value[0], endDate: range.value[1] }
      })
      if (res.code === 0) data.value = res.data
      else ElMessage.error(res.msg || '获取失败')
    } finally {
      loading.value = false
    }
  }

  const COLORS = { 运行: '#4ade80', 待机: '#7fa8cf', 故障: '#ff6b6b', 维保: '#ffb74d', 停用: '#6b7280' }

  const pieOption = computed(() => ({
    tooltip: { trigger: 'item', formatter: '{b}：{c} 台（{d}%）' },
    legend: { bottom: 0, textStyle: { fontSize: 12 } },
    series: [
      {
        type: 'pie',
        radius: ['42%', '68%'],
        label: { formatter: '{b}\n{c}' },
        data: Object.entries(data.value.statusCount || {})
          .filter(([, v]) => v > 0)
          .map(([k, v]) => ({ name: k, value: v, itemStyle: { color: COLORS[k] } }))
      }
    ]
  }))

  const barOption = computed(() => {
    const list = [...(data.value.devices || [])]
      .sort((a, b) => a.runningRate - b.runningRate)
      .slice(0, 15)
    return {
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        formatter: (p) => {
          const d = list[p[0].dataIndex]
          return `${d.name}<br/>运开率 ${(d.runningRate * 100).toFixed(1)}%<br/>故障时长 ${d.faultHours} 小时`
        }
      },
      grid: { left: 110, right: 60, top: 20, bottom: 30 },
      xAxis: { type: 'value', max: 100, axisLabel: { formatter: '{value}%' } },
      yAxis: { type: 'category', data: list.map((d) => d.name) },
      series: [
        {
          type: 'bar',
          barMaxWidth: 16,
          label: { show: true, position: 'right', formatter: (p) => `${p.value}%` },
          data: list.map((d) => Number((d.runningRate * 100).toFixed(1))),
          itemStyle: {
            borderRadius: [0, 4, 4, 0],
            color: (p) => (p.value < 50 ? '#ff6b6b' : p.value < 80 ? '#ffb74d' : '#4ade80')
          }
        }
      ]
    }
  })

  onMounted(load)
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
  .kpi-value.warn {
    color: #e6a23c;
  }
  .kpi-unit {
    font-size: 13px;
    font-weight: 400;
    color: #909399;
    margin-left: 4px;
  }
  .hint {
    font-size: 12px;
    color: #909399;
    margin-left: 8px;
  }
  .empty {
    color: #909399;
    font-size: 13px;
    padding: 20px 0;
    text-align: center;
  }
</style>
