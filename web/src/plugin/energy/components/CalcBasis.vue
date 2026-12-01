<template>
  <div class="calc-basis">
    <el-button link type="primary" @click="open">
      <el-icon class="mr-1"><QuestionFilled /></el-icon>
      计算口径
    </el-button>

    <el-drawer
      v-model="visible"
      title="能耗是怎么算出来的"
      size="720px"
      :destroy-on-close="true"
    >
      <div v-loading="loading" class="space-y-5">
        <!-- 参数 -->
        <div class="cb-card">
          <div class="cb-card-title">本次统计</div>
          <div class="cb-grid">
            <div><span class="cb-k">周期</span>{{ data.start }} ~ {{ data.end }}</div>
            <div><span class="cb-k">天数</span>{{ data.days }} 天</div>
            <div><span class="cb-k">能量类型</span>{{ data.energyType }}</div>
            <div>
              <span class="cb-k">折标煤系数</span>
              {{ data.factor || '—' }} {{ data.factorUnit }}
              <span v-if="data.factorFrom" class="cb-dim">（{{ data.factorFrom }}）</span>
            </div>
          </div>
        </div>

        <!-- 校准 -->
        <div class="cb-card">
          <div class="cb-card-title">
            与总表校准
            <el-tag :type="conf.tag" size="small" effect="dark" class="ml-2">
              {{ conf.label }}
            </el-tag>
          </div>
          <div class="cb-calib">
            <div class="cb-calib-item">
              <div class="cb-calib-num">{{ num(data.modelTotal) }}</div>
              <div class="cb-calib-label">模型核算（kWh）</div>
            </div>
            <div class="cb-calib-op">÷</div>
            <div class="cb-calib-item">
              <div class="cb-calib-num">{{ num(data.meterTotal) }}</div>
              <div class="cb-calib-label">总表实测（kWh）</div>
            </div>
            <div class="cb-calib-op">=</div>
            <div class="cb-calib-item">
              <div class="cb-calib-num" :class="conf.cls">
                {{ data.calibration || '—' }}
              </div>
              <div class="cb-calib-label">校准系数 K</div>
            </div>
          </div>
          <div class="cb-note">
            {{
              conf.note
            }}
          </div>

          <div class="cb-mix">
            <span class="cb-mix-label">运行时长来源</span>
            <span class="cb-mix-item is-status">状态流水 {{ data.sourceMix?.byStatus || 0 }}</span>
            <span class="cb-mix-item is-report">报工工时 {{ data.sourceMix?.byReport || 0 }}</span>
            <span class="cb-mix-item is-duty">默认班制 {{ data.sourceMix?.byDuty || 0 }}</span>
            <span v-if="data.sourceMix?.none" class="cb-mix-item is-none">
              无依据 {{ data.sourceMix.none }}
            </span>
          </div>
        </div>

        <!-- 公式 -->
        <div class="cb-card">
          <div class="cb-card-title">计算过程</div>
          <ol class="cb-formula">
            <li v-for="(f, i) in data.formula || []" :key="i">{{ f }}</li>
          </ol>
        </div>

        <!-- 区域明细 -->
        <div class="cb-card">
          <div class="cb-card-title">区域核算明细</div>
          <el-table :data="data.areas || []" size="small" border>
            <el-table-column prop="areaName" label="区域" min-width="110" />
            <el-table-column prop="areaType" label="类型" width="88" />
            <el-table-column label="设备能耗" width="110" align="right">
              <template #default="{ row }">{{ num(row.deviceKwh) }}</template>
            </el-table-column>
            <el-table-column label="基础负荷" width="110" align="right">
              <template #default="{ row }">
                {{ num(row.baseKwh) }}
                <el-tooltip
                  :content="`${row.areaM2} m² × ${row.loadDensity} W/m²`"
                  placement="top"
                >
                  <el-icon class="cb-info"><InfoFilled /></el-icon>
                </el-tooltip>
              </template>
            </el-table-column>
            <el-table-column label="合计" width="110" align="right">
              <template #default="{ row }"><b>{{ num(row.modelKwh) }}</b></template>
            </el-table-column>
            <el-table-column label="分摊占比" width="100" align="right">
              <template #default="{ row }">{{ pct(row.share) }}</template>
            </el-table-column>
          </el-table>
        </div>

        <!-- 设备明细 -->
        <div class="cb-card">
          <div class="cb-card-title">
            设备明细
            <span class="cb-dim ml-2">（{{ (data.devices || []).length }} 台）</span>
          </div>
          <el-table :data="data.devices || []" size="small" border max-height="360">
            <el-table-column prop="code" label="编号" width="88" />
            <el-table-column prop="name" label="设备名称" min-width="110" />
            <el-table-column prop="areaName" label="区域" width="92" />
            <el-table-column label="功率kW" width="82" align="right">
              <template #default="{ row }">{{ row.ratedPower }}</template>
            </el-table-column>
            <el-table-column label="运行h" width="80" align="right">
              <template #default="{ row }">{{ row.runHours }}</template>
            </el-table-column>
            <el-table-column label="负载系数" width="88" align="right">
              <template #default="{ row }">{{ row.loadFactor }}</template>
            </el-table-column>
            <el-table-column label="能耗kWh" width="100" align="right">
              <template #default="{ row }"><b>{{ num(row.amount) }}</b></template>
            </el-table-column>
            <el-table-column prop="mainSource" label="时长来源" width="92" />
          </el-table>
          <div class="cb-note mt-2">
            设备能耗 = 功率 × 运行小时 × 负载系数。额定功率本身就是输入功率，
            效率已含在铭牌值里，不再重复乘系数。
          </div>
        </div>
      </div>

      <template #footer>
        <el-button v-if="canRecalc" :loading="recalcing" @click="doRecalc">
          重算本期
        </el-button>
        <el-button type="primary" @click="visible = false">关闭</el-button>
      </template>
    </el-drawer>
  </div>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { InfoFilled, QuestionFilled } from '@element-plus/icons-vue'
  import { calcBasisApi, recalcApi } from '@/plugin/energy/api/analysis'

  const props = defineProps({
    startDate: { type: String, default: '' },
    endDate: { type: String, default: '' },
    energyType: { type: String, default: '电' },
    // 只有能改设备台账的人才给重算按钮，避免普通查看者误触
    canRecalc: { type: Boolean, default: false }
  })

  const visible = ref(false)
  const loading = ref(false)
  const recalcing = ref(false)
  const data = ref({})

  const conf = computed(() => {
    const k = data.value.calibration
    switch (data.value.confidence) {
      case 'good':
        return {
          tag: 'success', cls: 'is-good', label: '模型可信',
          note: `校准系数 ${k}，模型与实际偏差在 10% 以内，区域分摊结果可直接使用。`
        }
      case 'warn':
        return {
          tag: 'warning', cls: 'is-warn', label: '建议校准',
          note: `校准系数 ${k}，偏差 10%~25%。通常是设备运行时长或负载系数与现场不符，建议核对设备状态流水或调整负载系数。`
        }
      case 'bad':
        return {
          tag: 'danger', cls: 'is-bad', label: '数据异常',
          note: `校准系数 ${k}，偏差超过 25%。请检查设备台账的额定功率、负载系数、日运行小时是否正确，或该期总表读数是否录入完整。`
        }
      default:
        return {
          tag: 'info', cls: '', label: '无法校准',
          note: '缺少模型能耗或总表实测数据，无法比对。请先在「设备台账」维护功率，或在「用量录入」录入总表读数。'
        }
    }
  })

  const open = async () => {
    visible.value = true
    loading.value = true
    try {
      const res = await calcBasisApi({
        startDate: props.startDate,
        endDate: props.endDate,
        energyType: props.energyType
      })
      if (res.code === 0) {
        data.value = res.data || {}
      } else {
        ElMessage.error(res.msg || '查询失败')
      }
    } finally {
      loading.value = false
    }
  }

  const doRecalc = async () => {
    recalcing.value = true
    try {
      const res = await recalcApi({
        startDate: props.startDate,
        endDate: props.endDate
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '重算完成')
        await open()
      } else {
        ElMessage.error(res.msg || '重算失败')
      }
    } finally {
      recalcing.value = false
    }
  }

  const num = (v) =>
    v === undefined || v === null ? '—' : Number(v).toLocaleString('zh-CN')
  const pct = (v) => {
    if (v === undefined || v === null) return '—'
    return (Number(v) * 100).toFixed(2) + '%'
  }
</script>

<style scoped>
  .cb-card {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    padding: 14px 16px;
    background: var(--el-bg-color);
  }
  .cb-card-title {
    font-weight: 600;
    font-size: 14px;
    margin-bottom: 12px;
    color: var(--el-text-color-primary);
  }
  .cb-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px 20px;
    font-size: 13px;
    color: var(--el-text-color-regular);
  }
  .cb-k {
    display: inline-block;
    min-width: 76px;
    color: var(--el-text-color-secondary);
  }
  .cb-dim {
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }
  .cb-calib {
    display: flex;
    align-items: center;
    justify-content: space-around;
    padding: 8px 0 14px;
  }
  .cb-calib-item {
    text-align: center;
    flex: 1;
  }
  .cb-calib-num {
    font-size: 22px;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }
  .cb-calib-op {
    font-size: 20px;
    color: var(--el-text-color-secondary);
    padding: 0 6px;
  }
  .cb-calib-label {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-top: 4px;
  }
  .is-good {
    color: var(--el-color-success);
  }
  .is-warn {
    color: var(--el-color-warning);
  }
  .is-bad {
    color: var(--el-color-danger);
  }
  .cb-note {
    font-size: 12px;
    line-height: 1.7;
    color: var(--el-text-color-secondary);
    background: var(--el-fill-color-light);
    border-radius: 6px;
    padding: 8px 12px;
  }
  .cb-mix {
    margin-top: 10px;
    font-size: 12px;
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    align-items: center;
  }
  .cb-mix-label {
    color: var(--el-text-color-secondary);
  }
  .cb-mix-item {
    padding: 1px 8px;
    border-radius: 10px;
    background: var(--el-fill-color);
    color: var(--el-text-color-regular);
  }
  .is-status {
    color: var(--el-color-success);
  }
  .is-report {
    color: var(--el-color-primary);
  }
  .is-duty {
    color: var(--el-color-warning);
  }
  .is-none {
    color: var(--el-color-danger);
  }
  .cb-formula {
    margin: 0;
    padding-left: 20px;
    font-size: 13px;
    line-height: 2;
    color: var(--el-text-color-regular);
  }
  .cb-info {
    color: var(--el-text-color-secondary);
    margin-left: 2px;
    cursor: help;
  }
</style>
