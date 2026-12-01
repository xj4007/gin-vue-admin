<template>
  <div>
    <el-tabs v-model="tab">
      <el-tab-pane label="批量录入" name="batch">
        <div class="gva-table-box">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            style="margin-bottom: 16px"
          >
            <template #title>
              按日期区间整段录入。只保存填了数字的格子，同一日期 + 同一能源重复保存会覆盖。
            </template>
            <div style="margin-top: 4px; font-size: 12px; line-height: 1.8">
              <b>车间/区域留空 = 全厂总表读数</b>：总表是权威数据，区域数据由设备功率模型分摊。<br />
              <b>指定车间/区域 = 分表实录</b>：这一块的分摊会直接用你录的数，不再用模型估算。<br />
              有独立电表的车间（如硅油车间、动力站）建议按区域录，精度高于模型估算。
            </div>
          </el-alert>
          <el-form :inline="true">
            <el-form-item label="日期区间">
              <el-date-picker
                v-model="range"
                type="daterange"
                value-format="YYYY-MM-DD"
                start-placeholder="开始日期"
                end-placeholder="结束日期"
                :clearable="false"
                style="width: 260px"
              />
            </el-form-item>
            <el-form-item label="能源类型">
              <el-select v-model="types" multiple collapse-tags style="width: 320px">
                <el-option
                  v-for="o in energyTypeOptions"
                  :key="o.value"
                  :label="energyTypeOptionLabel(o)"
                  :value="o.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="车间/区域">
              <el-select v-model="areaId" clearable placeholder="全厂总表" style="width: 180px">
                <el-option v-for="a in areas" :key="a.ID" :label="a.name" :value="a.ID" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" icon="refresh" :loading="loading" @click="reload">加载</el-button>
            </el-form-item>
          </el-form>

          <el-table v-loading="loading" :data="grid" border max-height="560" style="width: 100%">
            <el-table-column prop="date" label="日期" width="130" fixed />
            <el-table-column
              v-for="t in types"
              :key="t"
              :label="energyTypeLabel(t)"
              min-width="160"
            >
              <template #default="{ row }">
                <el-input-number
                  v-model="row.values[t]"
                  :min="0"
                  :precision="2"
                  :controls="false"
                  placeholder="留空"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
          </el-table>

          <div style="margin-top: 12px">
            <el-button type="primary" :loading="saving" :disabled="!grid.length" @click="save">
              保存
            </el-button>
            <span style="margin-left: 12px; color: #909399">共 {{ grid.length }} 天</span>
            <el-tag
              v-if="unitInfo && unitInfo.tcePerTon"
              type="success"
              effect="plain"
              style="margin-left: 16px"
            >
              本区间 {{ unitInfo.name }} 单耗 {{ Number(unitInfo.tcePerTon).toFixed(1) }} kgce/单位量
              （吨耗电 {{ Number(unitInfo.kwhPerTon).toFixed(0) }} kWh）
            </el-tag>
          </div>
        </div>
      </el-tab-pane>

      <el-tab-pane label="数据明细" name="list">
        <master-crud :config="listConfig" />
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import service from '@/utils/request'
  import { usageApi } from '@/plugin/energy/api/crud'
  import { ENERGY_UNITS, toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'
  import { loadOption } from '@/plugin/energy/components/options'

  defineOptions({ name: 'EnergyUsage' })

  const { energyTypeOptions } = useEnergyTypes()

  // 字典里新增的能源类型没有内置单位，只显示名称，不强行编一个单位。
  const energyTypeLabel = (t) => (ENERGY_UNITS[t] ? `${t}（${ENERGY_UNITS[t]}）` : t)
  const energyTypeOptionLabel = (o) =>
    ENERGY_UNITS[o.value] ? `${o.label}（${ENERGY_UNITS[o.value]}）` : o.label

  const tab = ref('batch')
  const loading = ref(false)
  const saving = ref(false)
  const range = ref([])
  const types = ref(['电', '水', '天然气'])
  const grid = ref([])
  const areaId = ref('')
  const areas = ref([])
  // 录入后回显的单位产品能耗，让用户立刻知道这批数意味着什么
  const unitInfo = ref(null)

  const MAX_DAYS = 92 // 一个季度，避免一次拉几千行把页面拖死

  const eachDate = (start, end) => {
    const s = new Date(`${start}T00:00:00`)
    const e = new Date(`${end}T00:00:00`)
    if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime()) || e < s) return []
    const days = Math.floor((e - s) / 86400000) + 1
    if (days > MAX_DAYS) return []
    const out = []
    for (let i = 0; i < days; i++) {
      const d = new Date(s.getTime() + i * 86400000)
      out.push(
        `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
      )
    }
    return out
  }

  const loadGrid = async () => {
    if (!range.value || range.value.length !== 2) {
      ElMessage.warning('请选择日期区间')
      return
    }
    if (!types.value.length) {
      ElMessage.warning('请至少选择一种能源类型')
      return
    }
    const dates = eachDate(range.value[0], range.value[1])
    if (!dates.length) {
      ElMessage.warning(`日期区间不合法，或超过 ${MAX_DAYS} 天`)
      return
    }
    loading.value = true
    try {
      const res = await usageApi.list({
        startDate: range.value[0],
        endDate: range.value[1],
        pageSize: 1000
      })
      const map = {}
      const rows = res.code === 0 ? res.data.list || [] : []
      // 只取当前区域的数据：全厂总表和分表是两套数，混一起会互相覆盖
      const wantArea = Number(areaId.value || 0)
      rows.forEach((r) => {
        if (Number(r.areaId || 0) !== wantArea) return
        map[`${r.statDate}|${r.energyType}`] = r.usageAmount
      })
      grid.value = dates.map((d) => {
        const values = {}
        types.value.forEach((t) => {
          const v = map[`${d}|${t}`]
          values[t] = v === undefined ? undefined : v
        })
        return { date: d, values }
      })
    } finally {
      loading.value = false
    }
  }

  // 换区域或区间都要重新取数 + 刷新单位能耗
  const reload = async () => {
    await loadGrid()
    await loadUnitInfo()
  }

  const save = async () => {
    const list = []
    grid.value.forEach((row) => {
      types.value.forEach((t) => {
        const v = row.values[t]
        if (v === null || v === undefined || v === '') return
        list.push({
          statDate: row.date,
          energyType: t,
          usageAmount: Number(v),
          areaId: areaId.value || 0
        })
      })
    })
    if (!list.length) {
      ElMessage.warning('没有填写任何数据')
      return
    }
    saving.value = true
    try {
      const res = await usageApi.batch(list)
      if (res.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        loadGrid()
        loadUnitInfo()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }

  // 查单位产品能耗：录完能立刻看到「每吨产品耗多少电」
  const loadUnitInfo = async () => {
    if (!range.value[0] || !range.value[1]) return
    try {
      const res = await service({
        url: '/energy/cost/unitEnergy',
        method: 'get',
        params: { startDate: range.value[0], endDate: range.value[1] }
      })
      if (res.code === 0) {
        const list = res.data.list || []
        // 取产量最大的一条做代表，避免一堆产品铺满页面
        unitInfo.value = list.length
          ? list.reduce((a, b) => (a.outputQty > b.outputQty ? a : b))
          : null
      }
    } catch {
      unitInfo.value = null
    }
  }

  onMounted(async () => {
    areas.value = await loadOption('area').catch(() => [])
  })

  const listConfig = computed(() => ({
    title: '用量',
    api: usageApi,
    columns: [
      { prop: 'statDate', label: '日期', width: 120 },
      { prop: 'energyType', label: '能源类型', width: 110 },
      { prop: 'usageAmount', label: '用量', width: 130, align: 'right' },
      { prop: 'unit', label: '单位', width: 90 },
      { prop: 'dataSource', label: '数据来源', width: 100 },
      { prop: 'remark', label: '备注', minWidth: 160 }
    ],
    searchFields: [
      { prop: 'dateRange', label: '日期区间', type: 'daterange' },
      { prop: 'energyType', label: '能源类型', type: 'select', options: energyTypeOptions.value }
    ],
    fields: [
      { prop: 'statDate', label: '日期', type: 'date', required: true, span: 12 },
      {
        prop: 'energyType',
        label: '能源类型',
        type: 'select',
        options: energyTypeOptions.value,
        required: true,
        span: 12
      },
      { prop: 'usageAmount', label: '用量', type: 'number', required: true, span: 12 },
      // 提示文字较长，独占一行，避免被半宽输入框截断
      { prop: 'unit', label: '单位', span: 24, placeholder: '留空自动按能源类型填' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }))
</script>
