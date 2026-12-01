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
            :clearable="false"
            style="width: 250px"
            @change="preset = ''"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" @click="load">查询</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
      <template #title>
        单位产品能耗 = 期间能耗 ÷ 期间合格产量。原料按库存移动平均价；能源按工单设备实际耗电 × 电价。
        人工费率未配置，暂不计入。
      </template>
    </el-alert>

    <el-row :gutter="12">
      <el-col :span="14">
        <el-card shadow="never">
          <template #header>
            <span class="card-title">单位产品能耗</span>
            <span class="card-tip">吨产品耗电 / 综合能耗</span>
          </template>
          <el-table :data="unitEnergy" border size="small" empty-text="该区间没有生产入库记录">
            <el-table-column prop="code" label="物料编码" width="120" />
            <el-table-column prop="name" label="产品" min-width="130" />
            <el-table-column label="合格产量" width="110" align="right">
              <template #default="{ row }">{{ num(row.outputQty, 2) }}</template>
            </el-table-column>
            <el-table-column label="耗电(kWh)" width="120" align="right">
              <template #default="{ row }">{{ num(row.electricity, 0) }}</template>
            </el-table-column>
            <el-table-column label="吨耗电" width="110" align="right">
              <template #default="{ row }"><b>{{ num(row.kwhPerTon, 1) }}</b></template>
            </el-table-column>
            <el-table-column label="折标煤(tce)" width="120" align="right">
              <template #default="{ row }">{{ num(row.tce, 3) }}</template>
            </el-table-column>
            <el-table-column label="单位能耗(kgce)" width="130" align="right">
              <template #default="{ row }"><b>{{ num(row.tcePerTon, 1) }}</b></template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>

      <el-col :span="10">
        <el-card shadow="never">
          <template #header>
            <span class="card-title">批次成本</span>
            <span class="card-tip">最近 {{ costList.length }} 个批次</span>
          </template>
          <el-table :data="costList" border size="small" max-height="420" empty-text="还没有核算过批次成本">
            <el-table-column prop="batchNo" label="批号" width="150" />
            <el-table-column prop="productName" label="产品" min-width="110" />
            <el-table-column label="原料" width="90" align="right">
              <template #default="{ row }">{{ num(row.materialCost, 0) }}</template>
            </el-table-column>
            <el-table-column label="能源" width="90" align="right">
              <template #default="{ row }">{{ num(row.energyCost, 0) }}</template>
            </el-table-column>
            <el-table-column label="单位成本" width="100" align="right">
              <template #default="{ row }"><b>{{ num(row.unitCost, 2) }}</b></template>
            </el-table-column>
          </el-table>
        </el-card>
      </el-col>
    </el-row>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>
        <span class="card-title">批次成本核算</span>
        <span class="card-tip">选一个生产订单试算，确认无误再保存</span>
      </template>
      <el-form :inline="true">
        <el-form-item label="生产订单">
          <el-select v-model="calcOrderId" filterable placeholder="选择订单" style="width: 280px">
            <el-option
              v-for="o in orders"
              :key="o.ID"
              :label="`${o.code}${o.batchNo ? ' / ' + o.batchNo : ''}`"
              :value="o.ID"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button :loading="calcBusy" @click="doCalc">试算</el-button>
          <el-button type="primary" :loading="calcBusy" @click="doSave">核算并保存</el-button>
        </el-form-item>
      </el-form>

      <div v-if="calcResult" class="calc-box">
        <div class="calc-row">
          <span class="calc-label">批号</span>
          <span class="calc-val">{{ calcResult.batchNo || '未填' }}</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">产品</span>
          <span class="calc-val">{{ calcResult.productCode }} {{ calcResult.productName }}</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">合格产出</span>
          <span class="calc-val">{{ num(calcResult.outputQty, 4) }} {{ calcResult.unit }}</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">投料总量</span>
          <span class="calc-val">{{ num(calcResult.feedTotal, 4) }}</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">收率</span>
          <span class="calc-val">{{ pct(calcResult.yieldRate) }}</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">原料成本</span>
          <span class="calc-val">{{ num(calcResult.materialCost, 2) }} 元</span>
        </div>
        <div class="calc-row">
          <span class="calc-label">能源成本</span>
          <span class="calc-val">
            {{ num(calcResult.energyCost, 2) }} 元
            <span class="calc-dim">（{{ num(calcResult.energyKwh, 0) }} kWh）</span>
          </span>
        </div>
        <div class="calc-row total">
          <span class="calc-label">总成本</span>
          <span class="calc-val">{{ num(calcResult.totalCost, 2) }} 元</span>
        </div>
        <div class="calc-row total">
          <span class="calc-label">单位成本</span>
          <span class="calc-val">{{ num(calcResult.unitCost, 4) }} 元/{{ calcResult.unit || '单位' }}</span>
        </div>
        <div class="calc-note">{{ calcResult.note }}</div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
  import { onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { loadOption } from '@/plugin/energy/components/options'

  defineOptions({ name: 'ChemCost' })

  const loading = ref(false)
  const preset = ref('month')
  const range = ref([])
  const unitEnergy = ref([])
  const costList = ref([])
  const orders = ref([])

  const calcOrderId = ref(0)
  const calcBusy = ref(false)
  const calcResult = ref(null)

  const num = (v, d = 2) =>
    v === null || v === undefined ? '—' : Number(v).toLocaleString('zh-CN', {
      minimumFractionDigits: d,
      maximumFractionDigits: d
    })
  const pct = (v) => (v === null || v === undefined ? '—' : (Number(v) * 100).toFixed(2) + '%')

  const fmtDate = (d) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

  const applyPreset = () => {
    const now = new Date()
    if (preset.value === 'month') {
      range.value = [
        fmtDate(new Date(now.getFullYear(), now.getMonth(), 1)),
        fmtDate(now)
      ]
    } else if (preset.value === 'lastMonth') {
      const s = new Date(now.getFullYear(), now.getMonth() - 1, 1)
      const e = new Date(now.getFullYear(), now.getMonth(), 0)
      range.value = [fmtDate(s), fmtDate(e)]
    } else {
      range.value = [fmtDate(new Date(now.getFullYear(), 0, 1)), fmtDate(now)]
    }
  }

  const load = async () => {
    loading.value = true
    try {
      const params = { startDate: range.value[0], endDate: range.value[1] }
      const [ue, cl] = await Promise.all([
        service({ url: '/energy/cost/unitEnergy', method: 'get', params }),
        service({ url: '/energy/cost/list', method: 'get', params: { ...params, limit: 30 } })
      ])
      if (ue.code === 0) unitEnergy.value = ue.data.list || []
      if (cl.code === 0) costList.value = cl.data.list || []
    } finally {
      loading.value = false
    }
  }

  const doCalc = async () => {
    if (!calcOrderId.value) {
      ElMessage.warning('请先选择生产订单')
      return
    }
    calcBusy.value = true
    try {
      const res = await service({
        url: '/energy/cost/calc',
        method: 'get',
        params: { orderId: calcOrderId.value }
      })
      if (res.code === 0) {
        calcResult.value = res.data
      } else {
        ElMessage.error(res.msg || '试算失败')
      }
    } finally {
      calcBusy.value = false
    }
  }

  const doSave = async () => {
    if (!calcOrderId.value) {
      ElMessage.warning('请先选择生产订单')
      return
    }
    calcBusy.value = true
    try {
      const res = await service({
        url: '/energy/cost/save',
        method: 'post',
        data: { orderId: calcOrderId.value }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已保存')
        calcResult.value = res.data
        load()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      calcBusy.value = false
    }
  }

  onMounted(async () => {
    applyPreset()
    orders.value = await loadOption('mfgWorkOrder')
    await load()
  })
</script>

<style scoped>
  .card-title {
    font-weight: 600;
    font-size: 14px;
  }
  .card-tip {
    margin-left: 8px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .calc-box {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    padding: 14px 18px;
    background: var(--el-fill-color-lighter);
    max-width: 620px;
  }
  .calc-row {
    display: flex;
    justify-content: space-between;
    padding: 5px 0;
    font-size: 13px;
  }
  .calc-row.total {
    border-top: 1px dashed var(--el-border-color);
    margin-top: 6px;
    padding-top: 8px;
    font-size: 15px;
  }
  .calc-label {
    color: var(--el-text-color-secondary);
  }
  .calc-val {
    font-variant-numeric: tabular-nums;
    font-weight: 500;
  }
  .calc-dim {
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }
  .calc-note {
    margin-top: 10px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
    background: var(--el-bg-color);
    border-radius: 6px;
    padding: 8px 12px;
    line-height: 1.7;
  }
</style>
