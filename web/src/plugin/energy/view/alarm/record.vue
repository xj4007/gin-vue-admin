<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 130px">
            <el-option v-for="s in STATUSES" :key="s" :label="s" :value="s" />
          </el-select>
        </el-form-item>
        <el-form-item label="级别">
          <el-select v-model="query.level" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="l in ALARM_LEVELS" :key="l" :label="l" :value="l" />
          </el-select>
        </el-form-item>
        <el-form-item label="触发日期">
          <el-date-picker
            v-model="query.range"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSearch">查询</el-button>
          <el-button icon="refresh" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-tag v-if="pendingCount > 0" type="danger" size="large" effect="dark">
          待确认 {{ pendingCount }} 条
        </el-tag>
        <el-tag v-else type="success" size="large">暂无待确认提醒</el-tag>
        <span style="margin-left: 16px">
          <el-date-picker
            v-model="scanDate"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="扫描日期"
            style="width: 150px"
          />
          <el-button type="warning" icon="refresh" :loading="scanning" @click="doScan">
            执行扫描
          </el-button>
          <span class="hint">系统每天 00:10 自动扫前一天</span>
        </span>
      </div>

      <el-table v-loading="loading" :data="tableData" border row-key="ID">
        <el-table-column prop="periodDesc" label="周期" width="130" />
        <el-table-column prop="ruleName" label="规则" min-width="180" />
        <el-table-column prop="alarmType" label="类型" width="100" />
        <el-table-column label="级别" width="90">
          <template #default="{ row }">
            <el-tag :type="levelType(row.level)" size="small">{{ row.level || '—' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="实际值 / 阈值" width="190" align="right">
          <template #default="{ row }">
            <b class="over">{{ fmt(row.actualValue, 2) }}</b>
            <span class="sep">/</span>
            {{ fmt(row.thresholdValue, 2) }} {{ row.unit }}
          </template>
        </el-table-column>
        <el-table-column label="触发时间" width="170">
          <template #default="{ row }">{{ (row.TriggeredAt || '').replace('T', ' ').slice(0, 19) }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)" size="small">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="handleBy" label="处理人" width="110" />
        <el-table-column label="操作" :width="canView ? 150 : 110" fixed="right">
          <template #default="{ row }">
            <!-- 查看：只读快照，只受菜单按钮权限 view 控制；没有 view 授权的角色看不到 -->
            <el-button v-if="canView" link type="primary" @click="openDetail(row)">查看</el-button>
            <el-button link type="primary" @click="openHandle(row)">处理</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="gva-pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="load"
        />
      </div>
    </div>

    <el-dialog v-model="dialogVisible" title="处理提醒" width="520px">
      <el-descriptions :column="1" border size="small" style="margin-bottom: 16px">
        <el-descriptions-item label="规则">{{ current.ruleName }}</el-descriptions-item>
        <el-descriptions-item label="周期">{{ current.periodDesc }}</el-descriptions-item>
        <el-descriptions-item label="实际值">
          {{ fmt(current.actualValue, 2) }} {{ current.unit }}（阈值 {{ fmt(current.thresholdValue, 2) }}）
        </el-descriptions-item>
      </el-descriptions>
      <el-form label-width="90px">
        <el-form-item label="处理状态">
          <el-radio-group v-model="handle.status">
            <el-radio-button label="已确认" />
            <el-radio-button label="已处理" />
            <el-radio-button label="已关闭" />
          </el-radio-group>
        </el-form-item>
        <el-form-item label="处理说明">
          <el-input v-model="handle.remark" type="textarea" :rows="3" placeholder="如：已排查为产线试机，正常用能" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitHandle">确定</el-button>
      </template>
    </el-dialog>

    <!-- 查看提醒记录：只读快照 + 处理信息，只有「关闭」，不出现「处理」等写操作。
         列表只展示部分字段，处理时间/处理说明/规则快照只能在这里看到。 -->
    <el-dialog v-model="detailVisible" title="查看提醒记录" width="780px" top="6vh">
      <div v-if="detailRow" class="alarm-detail">
        <el-descriptions :column="2" border>
          <template #title>提醒快照</template>
          <el-descriptions-item label="规则名称">{{ text(detailRow.ruleName) }}</el-descriptions-item>
          <el-descriptions-item label="提醒类型">{{ text(detailRow.alarmType) }}</el-descriptions-item>
          <el-descriptions-item label="级别">
            <el-tag :type="levelType(detailRow.level)" size="small">{{ text(detailRow.level) }}</el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="周期">{{ text(detailRow.periodDesc) }}</el-descriptions-item>
          <el-descriptions-item label="实际值">
            {{ fmt(detailRow.actualValue, 2) }} {{ detailRow.unit || '' }}
          </el-descriptions-item>
          <el-descriptions-item label="阈值">
            {{ fmt(detailRow.thresholdValue, 2) }} {{ detailRow.unit || '' }}
          </el-descriptions-item>
          <el-descriptions-item label="触发时间">{{ timeText(detailRow.triggeredAt || detailRow.TriggeredAt) }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="statusType(detailRow.status)" size="small">{{ text(detailRow.status) }}</el-tag>
          </el-descriptions-item>
        </el-descriptions>

        <el-descriptions class="detail-block" :column="2" border>
          <template #title>处理信息</template>
          <el-descriptions-item label="处理人">{{ text(detailRow.handleBy) }}</el-descriptions-item>
          <el-descriptions-item label="处理时间">{{ timeText(detailRow.handleAt) }}</el-descriptions-item>
          <el-descriptions-item label="处理说明" :span="2">
            <span class="detail-text">{{ text(detailRow.handleRemark) }}</span>
          </el-descriptions-item>
        </el-descriptions>

        <el-descriptions class="detail-block" :column="2" border>
          <template #title>规则快照</template>
          <el-descriptions-item label="规则 ID">{{ detailRow.ruleId || '—' }}</el-descriptions-item>
          <el-descriptions-item label="说明">历史快照：规则后续修改不影响本条记录</el-descriptions-item>
        </el-descriptions>
      </div>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { alarmRecordApi } from '@/plugin/energy/api/alarm'
  import { ALARM_LEVELS } from '@/plugin/energy/constants'
  import { useBtnAuth } from '@/utils/btnAuth'

  defineOptions({ name: 'EnergyAlarmRecord' })

  const STATUSES = ['待确认', '已确认', '已处理', '已关闭']

  // 按钮权限：后端按角色把该菜单已授权的按钮挂到路由 meta.btns 上（形如 { view: 1000 }）。
  // 只有 T1 判定「需要查看详情」且后端建了 view 按钮并授权的菜单才显示「查看」。
  const btnAuth = useBtnAuth()
  const canView = computed(() => !!btnAuth?.view)

  const loading = ref(false)
  const scanning = ref(false)
  const submitting = ref(false)
  const dialogVisible = ref(false)
  const tableData = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const pendingCount = ref(0)
  const scanDate = ref('')
  const current = ref({})
  const handle = reactive({ status: '已处理', remark: '' })
  const query = reactive({ status: '', level: '', range: [] })

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const yesterday = new Date(Date.now() - 86400000)

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }

  const levelType = (l) => ({ 紧急: 'danger', 重要: 'warning', 主要: 'primary' })[l] || 'info'
  const statusType = (s) => ({ 待确认: 'danger', 已确认: 'warning', 已处理: 'success', 已关闭: 'info' })[s] || 'info'

  // ---- 查看（只读详情） ----
  const detailVisible = ref(false)
  const detailRow = ref({})

  const openDetail = (row) => {
    detailRow.value = row || {}
    detailVisible.value = true
  }

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)
  // 触发时间/处理时间是 time.Time（JSON 里是 ISO 串），统一按列表的 YYYY-MM-DD HH:mm:ss 展示
  const timeText = (v) => {
    const s = String(v || '').replace('T', ' ')
    return s ? s.slice(0, 19) : '—'
  }

  const load = async () => {
    loading.value = true
    try {
      const params = { page: page.value, pageSize: pageSize.value }
      if (query.status) params.status = query.status
      if (query.level) params.level = query.level
      if (query.range && query.range.length === 2) {
        params.startDate = query.range[0]
        params.endDate = query.range[1]
      }
      const res = await alarmRecordApi.list(params)
      if (res.code === 0) {
        tableData.value = res.data.list || []
        total.value = res.data.total || 0
      }
    } finally {
      loading.value = false
    }
  }

  const loadPending = async () => {
    const res = await alarmRecordApi.pendingCount()
    if (res.code === 0) pendingCount.value = res.data.count || 0
  }

  const onSearch = () => {
    page.value = 1
    load()
  }

  const onReset = () => {
    query.status = ''
    query.level = ''
    query.range = []
    onSearch()
  }

  const doScan = async () => {
    const date = scanDate.value || ymd(yesterday)
    scanning.value = true
    try {
      const res = await alarmRecordApi.scan({ date })
      if (res.code === 0) {
        const r = res.data
        ElMessage.success(`扫描 ${r.rules} 条规则，新增 ${r.created} 条提醒，跳过 ${r.skipped} 条`)
        load()
        loadPending()
      } else {
        ElMessage.error(res.msg || '扫描失败')
      }
    } finally {
      scanning.value = false
    }
  }

  const openHandle = (row) => {
    current.value = row
    handle.status = row.status === '待确认' ? '已处理' : row.status
    handle.remark = row.handleRemark || ''
    dialogVisible.value = true
  }

  const submitHandle = async () => {
    submitting.value = true
    try {
      const res = await alarmRecordApi.handle(current.value.ID, {
        status: handle.status,
        remark: handle.remark
      })
      if (res.code === 0) {
        ElMessage.success('处理成功')
        dialogVisible.value = false
        load()
        loadPending()
      } else {
        ElMessage.error(res.msg || '处理失败')
      }
    } finally {
      submitting.value = false
    }
  }

  onMounted(async () => {
    scanDate.value = ymd(yesterday)
    await Promise.all([load(), loadPending()])
  })
</script>

<style scoped>
  .hint {
    margin-left: 8px;
    font-size: 12px;
    color: #909399;
  }
  .over {
    color: #f56c6c;
  }
  .sep {
    margin: 0 4px;
    color: #c0c4cc;
  }
  /* 查看弹窗：处理信息/规则快照与提醒快照分开，长文本保留换行 */
  .detail-block {
    margin-top: 14px;
  }
  .detail-text {
    white-space: pre-wrap;
    word-break: break-word;
  }
</style>
