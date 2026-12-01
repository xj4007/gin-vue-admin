<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="报表类型">
          <el-radio-group v-model="type" @change="onTypeChange">
            <el-radio-button label="month">月度能耗</el-radio-button>
            <el-radio-button label="year">年度能耗</el-radio-button>
            <el-radio-button label="audit">能源审计</el-radio-button>
            <el-radio-button label="production">生产批次</el-radio-button>
            <el-radio-button label="supplierQuality">供应商质量</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <el-form-item v-if="type === 'month'" label="月份">
          <el-date-picker
            v-model="month"
            type="month"
            value-format="YYYY-MM"
            :clearable="false"
            style="width: 150px"
          />
        </el-form-item>

        <el-form-item v-if="type === 'month'" label="维度">
          <el-select v-model="dim" style="width: 110px" @change="load">
            <el-option label="按部门" value="dept" />
            <el-option label="按区域" value="area" />
          </el-select>
        </el-form-item>

        <el-form-item v-if="type === 'year'" label="年份">
          <el-date-picker
            v-model="year"
            type="year"
            value-format="YYYY"
            :clearable="false"
            style="width: 120px"
          />
        </el-form-item>

        <el-form-item v-if="isBizRange" label="区间">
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

        <el-form-item v-if="type === 'stock'" label="截止日">
          <el-date-picker
            v-model="asOf"
            type="date"
            value-format="YYYY-MM-DD"
            :clearable="false"
            style="width: 160px"
          />
        </el-form-item>

        <el-form-item>
          <el-button type="primary" icon="search" :loading="loading" @click="load">生成</el-button>
          <el-button type="success" icon="download" :loading="exporting" @click="doExport">
            导出 Excel
          </el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <h3 class="report-title">{{ table.title }}</h3>
      <p class="report-sub">{{ table.subtitle }}</p>

      <el-table v-loading="loading" :data="table.rows" border size="small" show-summary :summary-method="summary">
        <el-table-column
          v-for="(col, i) in table.columns"
          :key="i"
          :label="col"
          :align="i === 0 ? 'left' : 'right'"
          :min-width="colWidth(col)"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            {{ cellText(row[i], i) }}
          </template>
        </el-table-column>
      </el-table>
    </div>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'

  defineOptions({ name: 'EnergyReport' })

  const type = ref('month')
  const dim = ref('dept')
  const loading = ref(false)
  const exporting = ref(false)
  const table = ref({ title: '', subtitle: '', columns: [], rows: [], footer: [] })

  const pad = (n) => String(n).padStart(2, '0')
  const now = new Date()
  const month = ref(`${now.getFullYear()}-${pad(now.getMonth() + 1)}`)
  const year = ref(String(now.getFullYear()))
  const range = ref([`${now.getFullYear()}-01-01`, `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`])

  // 化工业务报表都是区间制；能源报表里只有审计表是区间制
  const BIZ_TYPES = ['audit', 'purchase', 'production', 'sales', 'supplierQuality']
  const isBizRange = computed(() => BIZ_TYPES.includes(type.value))
  const asOf = ref(`${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`)

  // 月报/年报走老的 report/export，其余走各自接口的 ?export=xlsx
  const isBiz = computed(() => type.value !== 'month' && type.value !== 'year')

  const params = () => {
    if (type.value === 'month') return { type: 'month', month: month.value, dim: dim.value }
    if (type.value === 'year') return { type: 'year', year: year.value }
    if (type.value === 'stock') return { asOf: asOf.value }
    return { startDate: range.value[0], endDate: range.value[1] }
  }

  const onTypeChange = () => {
    // 切到库存报表时补默认截止日，否则参数是空的
    if (type.value === 'stock' && !asOf.value) {
      asOf.value = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
    }
    load()
  }

  const cellText = (v, i) => {
    if (v === null || v === undefined || v === '') return '—'
    if (typeof v === 'number' && i > 0) {
      return Number(v).toLocaleString('zh-CN', { maximumFractionDigits: 3 })
    }
    return v
  }

  const colWidth = (col) => (col.length > 8 ? 150 : 110)

  // 合计行直接用后端算好的 footer，避免前端再算一遍导致两边不一致
  const summary = ({ columns }) => table.value.footer?.length ? table.value.footer.map((v) => cellText(v, 1)) : columns.map(() => '')

  const load = async () => {
    loading.value = true
    try {
      const res = await service({ url: '/energy/report/' + type.value, method: 'get', params: params() })
      if (res.code === 0) {
        table.value = res.data
      } else {
        ElMessage.error(res.msg || '生成失败')
      }
    } finally {
      loading.value = false
    }
  }

  const doExport = async () => {
    exporting.value = true
    try {
      const apiUrl = isBiz.value
        ? `/energy/report/${type.value}`
        : '/energy/report/export'
      const p = isBiz.value ? { ...params(), export: 'xlsx' } : params()
      const res = await service({
        url: apiUrl,
        method: 'get',
        params: p,
        responseType: 'blob',
        donNotShowLoading: true
      })
      // responseType=blob 时 axios 拦截器返回的是完整 response 对象（不是 data）。
      // 之前直接 new Blob([res]) 会把整个响应对象 stringify 成 "[object Object]"，
      // 打开 Excel 就只剩一行。这里统一取真正的 Blob。
      const payload = res instanceof Blob ? res : res?.data
      if (!(payload instanceof Blob)) {
        ElMessage.error('导出失败：返回内容不是 Excel 文件')
        return
      }
      // 后端校验失败时会返回 JSON（也被包成 blob），读出来展示具体原因
      if (payload.type && payload.type.includes('json')) {
        let msg = '导出失败'
        try {
          const text = await payload.text()
          msg = JSON.parse(text)?.msg || msg
        } catch {
          // 不是合法 JSON 就用默认提示
        }
        ElMessage.error(msg)
        return
      }
      const url = window.URL.createObjectURL(payload)
      const a = document.createElement('a')
      a.href = url
      a.download = `${table.value.title || '报表'}.xlsx`
      document.body.appendChild(a)
      a.click()
      document.body.removeChild(a)
      window.URL.revokeObjectURL(url)
      ElMessage.success('已导出')
    } catch (e) {
      ElMessage.error(e?.message || '导出失败')
    } finally {
      exporting.value = false
    }
  }

  onMounted(load)
</script>

<style scoped>
  .report-title {
    margin: 0 0 6px;
    text-align: center;
    font-size: 18px;
  }
  .report-sub {
    margin: 0 0 16px;
    text-align: center;
    font-size: 12px;
    color: #909399;
  }
</style>
