<template>
  <div class="home">
    <!-- 顶部：企业信息 + 日期 -->
    <div class="hero">
      <div class="hero-left">
        <div class="hero-title">{{ corp || '隆桥硅材料工业互联网平台' }}</div>
        <div class="hero-sub">
          <el-icon><calendar /></el-icon>
          {{ today }} {{ weekDay }} · 数据区间 {{ range[0] }} ~ {{ range[1] }}
        </div>
      </div>
      <div class="hero-right">
        <el-button :loading="loading" icon="refresh" @click="load">刷新</el-button>
        <el-button type="primary" icon="data-board" @click="go('biScreen')">进入 BI 驾驶舱</el-button>
      </div>
    </div>

    <!-- 今日待办：驱动式首页，先看要做什么，再看数字 -->
    <div class="todo-bar" :class="{ 'is-clear': !(wb.todo || []).length }">
      <div class="todo-left">
        <span class="todo-title">
          <el-icon><Bell /></el-icon>
          今日待办
        </span>
        <template v-if="(wb.todo || []).length">
          <el-tooltip
            v-for="t in wb.todo"
            :key="t.key"
            :content="t.desc"
            placement="bottom"
          >
            <span class="todo-chip" :class="'lv-' + t.level" @click="go(t.route)">
              {{ t.title }}
              <b>{{ t.count }}</b>
            </span>
          </el-tooltip>
        </template>
        <span v-else class="todo-clear">
          <el-icon><CircleCheck /></el-icon> 当前没有待处理事项
        </span>
      </div>
      <div class="todo-right">
        <span v-if="wb.unitTce" class="todo-stat">
          本月单位产品能耗
          <el-tooltip placement="bottom" effect="dark">
            <template #content>
              <div class="tip-box">
                本月折标煤总量 ÷ 完工良品数，即生产一件产品平均消耗多少标准煤。<br />
                单位 <b>kgce/件</b>（千克标准煤/件）。下降是好事，上升说明同样产量耗能更多。<br />
                当前：{{ fmt(wb.month?.tce, 2) }} tce ÷ {{ fmt(wb.month?.outputQty, 0) }} 件
              </div>
            </template>
            <span class="q">?</span>
          </el-tooltip>
          <b>{{ fmt(wb.unitTce, 2) }}</b><span class="todo-unit">kgce/件</span>
          <i
            v-if="wb.unitQoQ !== null && wb.unitQoQ !== undefined"
            :class="deltaCls(wb.unitQoQ, true)"
          >
            {{ deltaText(wb.unitQoQ) }}
          </i>
        </span>
        <span v-if="wb.calibration" class="todo-stat">
          数据可信度
          <el-tooltip placement="bottom" effect="dark">
            <template #content>
              <div class="tip-box">
                总表实测用电量 ÷ 设备功率模型计算量（功率×运行时长×负载系数）。<br />
                接近 1 表示模型算的和电表读的一致；<br />
                0.9~1.1 <b>可信</b>，0.75~1.25 <b>建议校准</b>，超出范围说明设备功率或运行时长录得不准。
              </div>
            </template>
            <span class="q">?</span>
          </el-tooltip>
          <b>{{ wb.calibration }}</b>
          <el-tag size="small" :type="confTag(wb.confidence)" effect="plain">
            {{ confLabel(wb.confidence) }}
          </el-tag>
        </span>
      </div>
    </div>

    <!-- 关键指标 -->
    <el-row :gutter="14">
      <el-col v-for="k in kpis" :key="k.label" :span="6">
        <el-card shadow="hover" class="kpi-card">
          <div class="kpi-icon" :style="{ background: k.bg, color: k.color }">
            <el-icon :size="20"><component :is="k.icon" /></el-icon>
          </div>
          <div class="kpi-body">
            <div class="kpi-label">{{ k.label }}</div>
            <div class="kpi-value">
              {{ k.value }}<span class="kpi-unit">{{ k.unit }}</span>
            </div>
            <div class="kpi-foot">{{ k.foot }}</div>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 生产进度 + 待处理提醒 -->
    <el-row :gutter="14" style="margin-top: 14px">
      <el-col :span="14">
        <el-card shadow="never" class="panel">
          <template #header>
            <span class="p-title">生产工单进度</span>
            <el-button link type="primary" class="p-more" @click="go(['chemMfgOrder', 'mfgWorkOrder'])">
              全部工单
            </el-button>
          </template>
          <el-table :data="orders" size="small" :show-header="true" empty-text="暂无在产工单">
            <el-table-column prop="code" label="工单号" width="130" />
            <el-table-column label="产品" min-width="130">
              <template #default="{ row }">{{ productName(row.productId) }}</template>
            </el-table-column>
            <el-table-column label="进度" min-width="180">
              <template #default="{ row }">
                <el-progress
                  :percentage="progressOf(row)"
                  :stroke-width="12"
                  :color="progressColor(progressOf(row))"
                  :format="() => `${row.doneQty || 0}/${row.planQty || 0}`"
                />
              </template>
            </el-table-column>
            <el-table-column label="状态" width="90">
              <template #default="{ row }">
                <el-tag size="small" :type="orderTag(row.status)">{{ row.status }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="dueDate" label="交期" width="105" />
          </el-table>
        </el-card>
      </el-col>

      <el-col :span="10">
        <el-card shadow="never" class="panel">
          <template #header>
            <span class="p-title">待处理提醒</span>
            <el-tag v-if="pendingAlarm > 0" type="danger" size="small" class="p-more">{{ pendingAlarm }} 条</el-tag>
            <el-button v-else link type="success" class="p-more" @click="go('energyAlarmRecord')">全部正常</el-button>
          </template>
          <div v-if="!alarms.length" class="empty">
            <el-icon :size="28" color="#67c23a"><circle-check /></el-icon>
            <p>当前没有待处理提醒</p>
          </div>
          <div v-for="a in alarms" :key="a.ID" class="alarm-row" @click="go('energyAlarmRecord')">
            <el-tag size="small" :type="levelTag(a.level)">{{ a.level || '一般' }}</el-tag>
            <span class="alarm-name">{{ a.ruleName }}</span>
            <span class="alarm-val">{{ a.actualValue }} / {{ a.thresholdValue }} {{ a.unit }}</span>
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 快捷入口 -->
    <el-card shadow="never" class="panel" style="margin-top: 14px">
      <template #header><span class="p-title">常用功能</span></template>
      <div class="entries">
        <div v-for="e in entries" :key="e.label" class="entry" @click="go(e.name)">
          <el-icon :size="22" :style="{ color: e.color }"><component :is="e.icon" /></el-icon>
          <span>{{ e.label }}</span>
        </div>
      </div>
    </el-card>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { ElMessage } from 'element-plus'
  // Element Plus 图标已在 core/global.js 全局注册，这里直接用字符串名
  import service from '@/utils/request'

  defineOptions({ name: 'Dashboard' })

  const router = useRouter()

  const loading = ref(false)
  const corp = ref('')
  const today = ref('')
  const weekDay = ref('')
  const kpi = ref({ overview: {}, pv: {}, alarms: {} })
  const prod = ref({})
  const dev = ref({})
  const qa = ref({})
  const orders = ref([])
  const wb = ref({ todo: [] })
  const alarms = ref([])
  // 工单的 productId 指向 mdm_material（化工改造后产品主数据已并入物料主数据），
  // 旧接口 /energy/mfgProduct/all 对应的是空的 mfg_product 表，只会拿到空列表。
  const materials = ref([])

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  const now = new Date()
  // 首页默认看最近 30 天，与 BI 驾驶舱一致
  const range = ref([ymd(new Date(now.getTime() - 29 * 86400000)), ymd(now)])

  const pendingAlarm = computed(() => kpi.value.alarms?.pending || 0)

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '0'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }
  const pct = (v) => `${((v || 0) * 100).toFixed(1)}`

  const kpis = computed(() => {
    const ov = kpi.value.overview || {}
    const pv = kpi.value.pv || {}
    return [
      {
        label: '本月综合能耗',
        value: fmt(ov.totalTce, 2),
        unit: 'tce',
        foot: `费用 ${fmt(ov.totalCost, 0)} 元 绿电占比 ${pct(pv.greenRatio)}%`,
        icon: 'Odometer',
        bg: '#e8f1ff',
        color: '#2f6fd0'
      },
      {
        label: '生产计划达成率',
        value: pct(prod.value.achieveRate),
        unit: '%',
        foot: `在产 ${prod.value.orderRunning || 0} 张 已完工 ${prod.value.orderFinished || 0} 张 · 达成 ${fmt(prod.value.achieveQty, 0)} / 计划 ${fmt(prod.value.planQty, 0)}`,
        icon: 'TrendCharts',
        bg: '#e9f7ef',
        color: '#2fa84f'
      },
      {
        label: '设备运开率',
        value: pct(dev.value.runningRate),
        unit: '%',
        foot: `设备 ${dev.value.totalDevices || 0} 台 待维保 ${(dev.value.maintainDue || []).length} 项`,
        icon: 'Cpu',
        bg: '#fdf1e6',
        color: '#e0642f'
      },
      {
        label: '完工检验合格率',
        value: qa.value.finalTotal ? pct(qa.value.finalPassRate) : '—',
        unit: qa.value.finalTotal ? '%' : '',
        foot: `完工 ${qa.value.finalTotal || 0} 批 来料 ${qa.value.incomingTotal || 0} 批`,
        icon: 'Stamp',
        bg: '#f3ecfd',
        color: '#7a5cd6'
      }
    ]
  })

  // 快捷入口的 name 必须和动态菜单里的 name 一致，否则 router.hasRoute 找不到。
  // 化工改造后菜单名变成了 chemMfgPlan / chemMfgOrder / qaFinal，
  // 这里保留旧名作为兜底，避免以后再改菜单时又点不动。
  const entries = [
    { name: ['chemMfgPlan', 'mfgPlan'], label: '生产计划', icon: 'Document', color: '#2f6fd0' },
    { name: ['chemMfgOrder', 'mfgWorkOrder'], label: '生产工单', icon: 'Document', color: '#2f6fd0' },
    { name: 'devStatus', label: '设备状态', icon: 'SetUp', color: '#e0642f' },
    { name: 'devDashboard', label: '设备驾驶舱', icon: 'Monitor', color: '#e0642f' },
    { name: ['qaFinal', 'qaIncoming', 'qaInprocess', 'qaInspection'], label: '检验单', icon: 'Stamp', color: '#7a5cd6' },
    { name: 'qaSpc', label: 'SPC 分析', icon: 'DataAnalysis', color: '#7a5cd6' },
    { name: 'energyScreen', label: '能碳驾驶舱', icon: 'Monitor', color: '#2f6fd0' },
    { name: 'energyAnalysisEnergy', label: '能耗分析', icon: 'TrendCharts', color: '#2fa84f' },
    { name: 'energyReport', label: '报表中心', icon: 'Document', color: '#8a8f3d' },
    { name: 'biScreen', label: 'BI 驾驶舱', icon: 'DataBoard', color: '#2f6fd0' }
  ]

  const productName = (id) => {
    const m = materials.value.find((x) => x.ID === id)
    if (!m) return '—'
    return m.name || m.code || '—'
  }
  const progressOf = (row) => {
    const plan = Number(row.planQty || 0)
    if (plan <= 0) return 0
    return Math.min(100, Math.round((Number(row.doneQty || 0) / plan) * 100))
  }
  const progressColor = (p) => (p >= 100 ? '#67c23a' : p > 0 ? '#409eff' : '#dcdfe6')
  const orderTag = (s) =>
    ({ 待生产: 'info', 进行中: 'primary', 已完成: 'success', 已关闭: 'danger' })[s] || 'info'
  const levelTag = (l) => ({ 紧急: 'danger', 重要: 'warning', 主要: 'primary' })[l] || 'info'

  const deltaCls = (v, upIsBad) => {
    if (v === null || v === undefined) return ''
    if (v === 0) return 'is-flat'
    const bad = upIsBad ? v > 0 : v < 0
    return bad ? 'is-bad' : 'is-good'
  }
  const deltaText = (v) => {
    if (v === null || v === undefined) return ''
    return (v > 0 ? '↑' : v < 0 ? '↓' : '') + Math.abs(v * 100).toFixed(1) + '%'
  }
  const confTag = (c) => ({ good: 'success', warn: 'warning', bad: 'danger' })[c] || 'info'
  const confLabel = (c) =>
    ({
      good: '模型与实测吻合',
      warn: '建议校准',
      bad: '数据异常',
      none: '无法校准'
    })[c] || '—'

  // 旧菜单名 → 当前菜单名的映射。工作台待办里的 route 由后端下发，
  // 后端如果还留着旧名字（mfgWorkOrder / qaInspection），这里兜一层。
  const ROUTE_ALIASES = {
    mfgPlan: ['chemMfgPlan', 'mfgPlan'],
    mfgWorkOrder: ['chemMfgOrder', 'mfgWorkOrder'],
    qaInspection: ['qaFinal', 'qaIncoming', 'qaInprocess', 'qaInspection']
  }

  // 支持传单个路由名或候选数组：按顺序找当前账号真正有权限的那一个。
  // 之前写死旧菜单名（mfgPlan / mfgWorkOrder / qaInspection），
  // 菜单改名后 router.hasRoute 为 false，点击就被 catch 静默跳回首页。
  const go = (target) => {
    const requested = Array.isArray(target) ? target : [target]
    const names = requested.flatMap((n) => ROUTE_ALIASES[n] || [n])
    const name = names.find((n) => router.hasRoute(n))
    if (!name) {
      ElMessage.warning('没有访问该页面的权限，请联系管理员')
      return
    }
    router.push({ name }).catch(() => {})
  }

  const load = async () => {
    loading.value = true
    const params = { startDate: range.value[0], endDate: range.value[1] }
    try {
      const [k, p, d, q, o, a, mat, w] = await Promise.all([
        service({ url: '/energy/dashboard/kpi', method: 'get' }),
        service({ url: '/energy/dashboard/production', method: 'get', params }),
        service({ url: '/energy/dashboard/device', method: 'get', params }),
        service({ url: '/energy/qa/statistics', method: 'get', params }),
        service({ url: '/energy/mfgWorkOrder/list', method: 'get', params: { page: 1, pageSize: 5, status: '进行中' } }),
        service({ url: '/energy/alarmRecord/list', method: 'get', params: { page: 1, pageSize: 5, status: '待确认' } }),
        // 产品名只影响工单表一列，单独兜底：物料接口失败不能拖垮整页
        service({ url: '/energy/material/all', method: 'get' }).catch(() => ({ code: -1 })),
        service({ url: '/energy/dashboard/workbench', method: 'get' })
      ])
      if (w && w.code === 0) wb.value = w.data || { todo: [] }
      if (k.code === 0) {
        kpi.value = k.data
        corp.value = k.data.enterpriseName || ''
      }
      if (p.code === 0) prod.value = p.data
      if (d.code === 0) dev.value = d.data
      if (q.code === 0) qa.value = q.data
      if (o.code === 0) orders.value = o.data.list || []
      if (a.code === 0) alarms.value = a.data.list || []
      if (mat.code === 0) materials.value = mat.data.list || []
    } catch (e) {
      // 首页部分接口失败不影响其它区块展示
    } finally {
      loading.value = false
    }
  }

  onMounted(() => {
    const d = new Date()
    today.value = ymd(d)
    weekDay.value = '星期' + '日一二三四五六'[d.getDay()]
    load()
  })
</script>

<style scoped>
  .home {
    padding: 4px;
  }
  .hero {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 16px 20px;
    border-radius: 8px;
    margin-bottom: 14px;
    background: linear-gradient(120deg, #1e3a8a 0%, #2563eb 55%, #3b82f6 100%);
    color: #fff;
  }
  .hero-title {
    font-size: 22px;
    font-weight: 600;
    letter-spacing: 1px;
  }
  .hero-sub {
    font-size: 12px;
    opacity: 0.86;
    margin-top: 6px;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .hero-right :deep(.el-button) {
    border: none;
  }

  .kpi-card :deep(.el-card__body) {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 16px;
  }
  .kpi-icon {
    width: 44px;
    height: 44px;
    border-radius: 10px;
    display: flex;
    align-items: center;
    justify-content: center;
    flex: 0 0 44px;
  }
  .kpi-body {
    min-width: 0;
  }
  .kpi-label {
    font-size: 12px;
    color: #909399;
  }
  .kpi-value {
    font-size: 24px;
    font-weight: 600;
    color: #303133;
    line-height: 1.25;
  }
  .kpi-unit {
    font-size: 12px;
    font-weight: 400;
    color: #909399;
    margin-left: 3px;
  }
  .kpi-foot {
    font-size: 11px;
    color: #a0a4ab;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  .panel :deep(.el-card__header) {
    padding: 10px 16px;
  }
  .p-title {
    font-size: 14px;
    font-weight: 600;
    color: #303133;
    padding-left: 9px;
    border-left: 3px solid #409eff;
  }
  .p-more {
    float: right;
    font-size: 12px;
  }

  .alarm-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 4px;
    font-size: 12px;
    border-bottom: 1px dashed #ebeef5;
    cursor: pointer;
  }
  .alarm-row:hover {
    background: #f5f7fa;
  }
  .alarm-name {
    flex: 1;
    color: #303133;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .alarm-val {
    font-family: 'Consolas', monospace;
    color: #f56c6c;
    flex: 0 0 auto;
  }
  .empty {
    text-align: center;
    padding: 28px 0;
    color: #909399;
    font-size: 13px;
  }

  .entries {
    display: grid;
    grid-template-columns: repeat(5, 1fr);
    gap: 12px;
  }
  .entry {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 6px;
    padding: 14px 6px;
    border-radius: 8px;
    border: 1px solid #ebeef5;
    font-size: 12px;
    color: #606266;
    cursor: pointer;
    transition: all 0.2s;
  }
  .entry:hover {
    border-color: #409eff;
    background: #f2f8ff;
    transform: translateY(-2px);
  }
  /* 今日待办条 */
  .todo-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
    background: var(--el-bg-color);
    border: 1px solid var(--el-border-color-lighter);
    border-left: 3px solid var(--el-color-primary);
    border-radius: 6px;
    padding: 10px 14px;
    margin-bottom: 14px;
  }
  .todo-bar.is-clear {
    border-left-color: var(--el-color-success);
  }
  .todo-left,
  .todo-right {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
  }
  .todo-title {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-weight: 600;
    font-size: 13px;
    color: var(--el-text-color-primary);
  }
  .todo-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 3px 10px;
    border-radius: 12px;
    font-size: 12px;
    cursor: pointer;
    background: var(--el-fill-color-light);
    color: var(--el-text-color-regular);
    transition: all 0.15s;
  }
  .todo-chip b {
    font-variant-numeric: tabular-nums;
  }
  .todo-chip:hover {
    filter: brightness(0.95);
  }
  .todo-chip.lv-danger {
    background: var(--el-color-danger-light-9);
    color: var(--el-color-danger);
  }
  .todo-chip.lv-warning {
    background: var(--el-color-warning-light-9);
    color: var(--el-color-warning);
  }
  .todo-chip.lv-info {
    background: var(--el-color-primary-light-9);
    color: var(--el-color-primary);
  }
  .todo-clear {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--el-color-success);
  }
  .todo-stat {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .todo-stat b {
    color: var(--el-text-color-primary);
    font-variant-numeric: tabular-nums;
  }
  .tip-box {
    max-width: 340px;
    line-height: 1.65;
    font-size: 12px;
  }
  .todo-stat .q {
    display: inline-flex; align-items: center; justify-content: center;
    width: 12px; height: 12px; border: 1px solid var(--el-text-color-placeholder);
    border-radius: 50%; font-size: 9px; line-height: 1; color: var(--el-text-color-secondary);
    cursor: help;
  }
  .todo-stat .todo-unit {
    color: var(--el-text-color-secondary); font-size: 11px;
  }
  .todo-stat i {
    font-style: normal;
  }
  .todo-stat i.is-good {
    color: var(--el-color-success);
  }
  .todo-stat i.is-bad {
    color: var(--el-color-danger);
  }
  .todo-stat i.is-flat {
    color: var(--el-text-color-secondary);
  }
</style>
