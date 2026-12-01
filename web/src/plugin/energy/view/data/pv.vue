<template>
  <div>
    <el-tabs v-model="tab">
      <el-tab-pane label="批量录入" name="batch">
        <div class="gva-table-box">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            title="录入全厂光伏发电量。自发自用 + 余电上网不能超过发电量（允许 0.5% 舍入误差）。"
            style="margin-bottom: 16px"
          />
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
            <el-form-item>
              <el-button type="primary" icon="refresh" :loading="loading" @click="loadGrid">加载</el-button>
            </el-form-item>
          </el-form>

          <el-table v-loading="loading" :data="grid" border max-height="560" style="width: 100%">
            <el-table-column prop="date" label="日期" width="130" fixed />
            <el-table-column label="发电量(kWh)" min-width="160">
              <template #default="{ row }">
                <el-input-number v-model="row.generation" :min="0" :precision="2" :controls="false" placeholder="留空" style="width: 100%" />
              </template>
            </el-table-column>
            <el-table-column label="自发自用(kWh)" min-width="160">
              <template #default="{ row }">
                <el-input-number v-model="row.selfUse" :min="0" :precision="2" :controls="false" placeholder="留空" style="width: 100%" />
              </template>
            </el-table-column>
            <el-table-column label="余电上网(kWh)" min-width="160">
              <template #default="{ row }">
                <el-input-number v-model="row.exportAmount" :min="0" :precision="2" :controls="false" placeholder="留空" style="width: 100%" />
              </template>
            </el-table-column>
          </el-table>

          <div style="margin-top: 12px">
            <el-button type="primary" :loading="saving" :disabled="!grid.length" @click="save">保存</el-button>
            <span style="margin-left: 12px; color: #909399">共 {{ grid.length }} 天</span>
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
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { pvDailyApi } from '@/plugin/energy/api/crud'

  defineOptions({ name: 'EnergyPv' })

  const tab = ref('batch')
  const loading = ref(false)
  const saving = ref(false)
  const range = ref([])
  const grid = ref([])

  const MAX_DAYS = 92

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
    const dates = eachDate(range.value[0], range.value[1])
    if (!dates.length) {
      ElMessage.warning(`日期区间不合法，或超过 ${MAX_DAYS} 天`)
      return
    }
    loading.value = true
    try {
      const res = await pvDailyApi.list({
        startDate: range.value[0],
        endDate: range.value[1],
        pageSize: 1000
      })
      const map = {}
      const rows = res.code === 0 ? res.data.list || [] : []
      rows.forEach((r) => {
        map[r.statDate] = r
      })
      grid.value = dates.map((d) => ({
        date: d,
        generation: map[d]?.generation,
        selfUse: map[d]?.selfUse,
        exportAmount: map[d]?.exportAmount
      }))
    } finally {
      loading.value = false
    }
  }

  const save = async () => {
    const list = []
    grid.value.forEach((row) => {
      const gen = row.generation
      const self = row.selfUse
      const exp = row.exportAmount
      const filled = [gen, self, exp].some((v) => v !== null && v !== undefined && v !== '')
      if (!filled) return
      list.push({
        statDate: row.date,
        pvDeviceId: 0,
        generation: Number(gen || 0),
        selfUse: Number(self || 0),
        exportAmount: Number(exp || 0)
      })
    })
    if (!list.length) {
      ElMessage.warning('没有填写任何数据')
      return
    }
    saving.value = true
    try {
      const res = await pvDailyApi.batch(list)
      if (res.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        loadGrid()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }

  const listConfig = {
    title: '光伏发电量',
    api: pvDailyApi,
    columns: [
      { prop: 'statDate', label: '日期', width: 120 },
      { prop: 'generation', label: '发电量(kWh)', width: 140, align: 'right' },
      { prop: 'selfUse', label: '自发自用(kWh)', width: 140, align: 'right' },
      { prop: 'exportAmount', label: '余电上网(kWh)', width: 140, align: 'right' },
      { prop: 'remark', label: '备注', minWidth: 160 }
    ],
    searchFields: [{ prop: 'dateRange', label: '日期区间', type: 'daterange' }],
    fields: [
      { prop: 'statDate', label: '日期', type: 'date', required: true, span: 12 },
      { prop: 'generation', label: '发电量(kWh)', type: 'number', span: 12 },
      { prop: 'selfUse', label: '自发自用(kWh)', type: 'number', span: 12 },
      { prop: 'exportAmount', label: '余电上网(kWh)', type: 'number', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
