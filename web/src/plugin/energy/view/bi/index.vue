<template>
  <div class="mask">
    <div class="root" :style="scaleStyle">
      <header class="hd">
        <div class="hd-left"><span class="corp">{{ corp }}</span></div>
        <div class="hd-center">
          <h1>BI 数据驾驶舱</h1>
          <span class="hd-sub">{{ rangeLabel }}</span>
        </div>
        <div class="hd-right">
          <el-date-picker
            v-model="month"
            class="month-picker"
            popper-class="month-picker-popper"
            type="month"
            value-format="YYYY-MM"
            format="YYYY-MM"
            size="small"
            placeholder="数据月份"
            @change="onMonthChange"
          />
          <span class="clock">{{ clock }}</span>
          <el-button link class="hd-btn" @click="load">刷新</el-button>
          <el-button link class="hd-btn" @click="toggleFull">{{ isFull ? '退出全屏' : '全屏' }}</el-button>
          <el-button link class="hd-btn" @click="exit">返回</el-button>
        </div>
      </header>

      <main class="grid">
        <!-- 生产统计 -->
        <section class="panel">
          <div class="p-title">
            生产统计
            <span class="p-tip">平均收率 = 已完工批次合格产出 ÷ 投料总量；已完工批次 = 最后入库日在本月内的已完成工单</span>
          </div>
          <div class="kpis">
            <div class="kpi"><span>工单总数</span><b>{{ prod.orderTotal || 0 }}</b></div>
            <div class="kpi"><span>计划达成率</span><b class="accent">{{ pct(prod.achieveRate) }}</b></div>
            <div class="kpi">
              <span title="按区间内已完工批次汇总：合格产出 ÷ 投料总量，不是各批次收率的简单平均">平均收率</span>
              <b :class="prod.avgYield > 0.7 ? 'good' : 'bad'">{{ pct(prod.avgYield) }}</b>
            </div>
            <div class="kpi"><span title="最后一张已审核入库日期落在所选月份内的已完成工单数">已完工批次</span><b>{{ prod.orderFinished || 0 }}</b></div>
            <div class="kpi"><span>合格产出</span><b class="accent">{{ num(prod.outputQty) }}</b></div>
          </div>
          <e-chart :option="dailyOption" height="228px" />
        </section>

        <!-- 质量统计 -->
        <section class="panel">
          <div class="p-title">质量统计</div>
          <div class="kpis">
            <div class="kpi"><span>来料合格率</span><b :class="qa.incomingTotal ? 'good' : ''">{{ qa.incomingTotal ? pct(qa.incomingPassRate) : '—' }}</b></div>
            <div class="kpi"><span>成品合格率</span><b :class="qa.finalTotal ? 'good' : ''">{{ qa.finalTotal ? pct(qa.finalPassRate) : '—' }}</b></div>
            <div class="kpi"><span>来料批次</span><b>{{ qa.incomingTotal || 0 }}</b></div>
            <div class="kpi"><span>成品批次</span><b>{{ qa.finalTotal || 0 }}</b></div>
          </div>
          <e-chart :option="defectOption" height="228px" />
        </section>

        <!-- 设备状态 -->
        <section class="panel">
          <div class="p-title">设备状态</div>
          <div class="kpis">
            <div class="kpi"><span>设备总数</span><b>{{ dev.totalDevices || 0 }}</b></div>
            <div class="kpi"><span>运开率</span><b class="accent">{{ pct(dev.runningRate) }}</b></div>
            <div class="kpi"><span>待维保</span><b :class="(dev.maintainDue || []).length ? 'bad' : ''">{{ (dev.maintainDue || []).length }}</b></div>
            <div class="kpi"><span>区间报修</span><b>{{ faultTotal }}</b></div>
          </div>
          <div class="split">
            <e-chart :option="statusOption" height="228px" />
            <div class="mini-list">
              <div class="ml-title">故障 TOP</div>
              <div v-if="!(dev.faultTop || []).length" class="empty">无报修记录</div>
              <div v-for="f in (dev.faultTop || []).slice(0, 5)" :key="f.deviceId" class="ml-row">
                <span class="ml-nm">{{ f.deviceName || '—' }}</span>
                <span class="ml-v">{{ f.faultCount }} 次 / {{ f.downHours }}h</span>
              </div>
            </div>
          </div>
        </section>

        <!-- 能耗状态 -->
        <section class="panel">
          <div class="p-title">能耗状态（{{ month || '月度' }}）</div>
          <div class="kpis">
            <div class="kpi"><span>综合能耗</span><b class="accent">{{ fmt(kpi.overview?.totalTce, 2) }}<i>tce</i></b></div>
            <div class="kpi"><span>能源费用</span><b>{{ fmt(kpi.overview?.totalCost, 0) }}<i>元</i></b></div>
            <div class="kpi"><span>绿电占比</span><b>{{ pct(kpi.pv?.greenRatio) }}</b></div>
            <div class="kpi"><span>待处理提醒</span><b :class="kpi.alarms?.pending ? 'bad' : ''">{{ kpi.alarms?.pending || 0 }}</b></div>
          </div>
          <div class="split">
            <e-chart :option="energyPieOption" height="228px" />
            <e-chart :option="energyTrendOption" height="228px" />
          </div>
        </section>
      </main>
    </div>
  </div>
</template>

<script setup>
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import screenfull from 'screenfull'
  import EChart from '@/plugin/energy/components/EChart.vue'
  import service from '@/utils/request'

  defineOptions({ name: 'BiScreen' })

  const router = useRouter()
  const W = 1920
  const H = 1080

  const scale = ref(1)
  const isFull = ref(false)
  const clock = ref('')
  const corp = ref('')

  const prod = ref({})
  const qa = ref({})
  const dev = ref({})
  const kpi = ref({ overview: {}, pv: {}, alarms: {} })

  let clockTimer = null
  let refreshTimer = null

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  // 月度大屏：month 为空时由后端返回最近有数据的月份，避免月初当月未录入时全屏为空。
  const month = ref('')
  const monthRangeOf = (ym) => {
    const [y, m] = ym.split('-').map(Number)
    return [`${ym}-01`, ymd(new Date(y, m, 0))]
  }
  const range = computed(() => (month.value ? monthRangeOf(month.value) : ['', '']))
  const rangeLabel = computed(() => (month.value ? `${range.value[0]} ~ ${range.value[1]}` : '加载中…'))

  const scaleStyle = computed(() => ({ width: `${W}px`, height: `${H}px`, transform: `scale(${scale.value})` }))

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }
  const pct = (v) => (v === null || v === undefined ? '—' : `${(Number(v) * 100).toFixed(1)}%`)

  const faultTotal = computed(() => (dev.value.faultTop || []).reduce((s, f) => s + (f.faultCount || 0), 0))

  const resize = () => {
    scale.value = Math.min(window.innerWidth / W, window.innerHeight / H)
  }

  const tickClock = () => {
    const d = new Date()
    clock.value = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
  }

  const applyPanels = (p, q, d) => {
    if (p.code === 0) prod.value = p.data
    if (q.code === 0) qa.value = q.data
    if (d.code === 0) dev.value = d.data
  }

  const loadPanels = async () => {
    const params = { startDate: range.value[0], endDate: range.value[1] }
    const [p, q, d] = await Promise.all([
      service({ url: '/energy/dashboard/production', method: 'get', params }),
      service({ url: '/energy/qa/statistics', method: 'get', params }),
      service({ url: '/energy/dashboard/device', method: 'get', params })
    ])
    applyPanels(p, q, d)
  }

  const onMonthChange = (v) => {
    month.value = v || ''
    load()
  }

  const load = async () => {
    try {
      if (!month.value) {
        // 首次进入或清空月份：先让后端选最近有数据的月份，再按该月拉生产/质量/设备面板。
        const k = await service({ url: '/energy/dashboard/kpi', method: 'get', params: { latest: 1 } })
        if (k.code !== 0) return
        kpi.value = k.data
        corp.value = k.data.enterpriseName || ''
        month.value = k.data.month || ''
        if (!month.value) return
        await loadPanels()
        return
      }
      const params = { startDate: range.value[0], endDate: range.value[1] }
      const [p, q, d, k] = await Promise.all([
        service({ url: '/energy/dashboard/production', method: 'get', params }),
        service({ url: '/energy/qa/statistics', method: 'get', params }),
        service({ url: '/energy/dashboard/device', method: 'get', params }),
        service({ url: '/energy/dashboard/kpi', method: 'get', params: { month: month.value } })
      ])
      applyPanels(p, q, d)
      if (k.code === 0) {
        kpi.value = k.data
        corp.value = k.data.enterpriseName || ''
      }
    } catch (e) {
      // 大屏无人值守，单次失败等下一轮刷新
    }
  }

  const AXIS = { axisLine: { lineStyle: { color: '#26456b' } }, axisLabel: { color: '#7fa8cf', fontSize: 11 } }
  const GRID = { left: 46, right: 18, top: 28, bottom: 26 }
  const SPLIT = { lineStyle: { color: 'rgba(38,69,107,.45)' } }

  const dailyOption = computed(() => {
    const pts = prod.value.daily || []
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis' },
      legend: { data: ['日产出'], textStyle: { color: '#7fa8cf', fontSize: 11 }, top: 0 },
      grid: GRID,
      xAxis: { type: 'category', data: pts.map((p) => p.date.slice(5)), ...AXIS },
      yAxis: { type: 'value', ...AXIS, splitLine: SPLIT },
      series: [
        {
          name: '日产出',
          type: 'line',
          smooth: true,
          symbolSize: 5,
          lineStyle: { width: 2, color: '#21d4fd' },
          itemStyle: { color: '#21d4fd' },
          areaStyle: {
            color: {
              type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(33,212,253,0.35)' },
                { offset: 1, color: 'rgba(33,212,253,0.02)' }
              ]
            }
          },
          data: pts.map((p) => p.goodQty)
        }
      ]
    }
  })

  const defectOption = computed(() => {
    const items = [...(qa.value.defectByItem || [])].reverse()
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      grid: { left: 92, right: 40, top: 16, bottom: 24 },
      xAxis: { type: 'value', ...AXIS, splitLine: SPLIT },
      yAxis: { type: 'category', data: items.map((i) => i.itemName), ...AXIS },
      series: [
        {
          type: 'bar',
          barMaxWidth: 14,
          label: { show: true, position: 'right', color: '#ffb74d', fontSize: 11, formatter: (p) => `${p.value}%` },
          itemStyle: { color: '#ffb74d', borderRadius: [0, 4, 4, 0] },
          data: items.map((i) => Number((i.defectRate * 100).toFixed(1)))
        }
      ]
    }
  })

  const num = (v) =>
    v === null || v === undefined
      ? '—'
      : Number(v).toLocaleString('zh-CN', { maximumFractionDigits: 1 })

  const COLORS = { 运行: '#4ade80', 待机: '#7fa8cf', 故障: '#ff6b6b', 维保: '#ffb74d', 停用: '#6b7280' }
  const statusOption = computed(() => ({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'item', formatter: '{b}：{c} 台（{d}%）' },
    legend: { bottom: 0, textStyle: { color: '#7fa8cf', fontSize: 11 }, itemWidth: 10, itemHeight: 10 },
    series: [
      {
        type: 'pie',
        // 原 42% 圆心 + 64% 半径时，顶部「待机」的外部标签会超出 228px 画布上沿被裁掉；
        // 圆心略下移、半径略收小，给上方两行标签留出安全距离。
        radius: ['36%', '58%'],
        center: ['50%', '48%'],
        label: { color: '#e8f4ff', fontSize: 11, formatter: '{b}\n{c}' },
        labelLine: { length: 10, length2: 8 },
        data: Object.entries(dev.value.statusCount || {})
          .filter(([, v]) => v > 0)
          .map(([k, v]) => ({ name: k, value: v, itemStyle: { color: COLORS[k] } }))
      }
    ]
  }))

  const energyPieOption = computed(() => ({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'item', formatter: '{b}<br/>{c} tce（{d}%）' },
    legend: { bottom: 0, textStyle: { color: '#7fa8cf', fontSize: 11 }, itemWidth: 10, itemHeight: 10 },
    series: [
      {
        type: 'pie',
        radius: ['40%', '64%'],
        center: ['50%', '42%'],
        label: { color: '#e8f4ff', fontSize: 11, formatter: '{b}\n{d}%' },
        data: (kpi.value.overview?.energies || [])
          .filter((e) => e.tce > 0)
          .map((e) => ({ name: e.energyType, value: Number(e.tce.toFixed(3)) }))
      }
    ]
  }))

  const energyTrendOption = computed(() => {
    const pts = (kpi.value.trend || []).slice(-15)
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis' },
      grid: GRID,
      xAxis: { type: 'category', data: pts.map((p) => p.period.slice(5)), ...AXIS },
      yAxis: { type: 'value', name: 'tce', nameTextStyle: { color: '#7fa8cf', fontSize: 11 }, ...AXIS, splitLine: SPLIT },
      series: [
        {
          type: 'line',
          smooth: true,
          symbol: 'none',
          lineStyle: { width: 2, color: '#21d4fd' },
          areaStyle: {
            color: {
              type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(33,212,253,.35)' },
                { offset: 1, color: 'rgba(33,212,253,0)' }
              ]
            }
          },
          data: pts.map((p) => Number((p.tce || 0).toFixed(3)))
        }
      ]
    }
  })

  const toggleFull = async () => {
    if (!screenfull.isEnabled) return
    await screenfull.toggle()
    isFull.value = screenfull.isFullscreen
  }
  const exit = () => {
    if (window.history.length > 1) router.back()
    else router.push('/')
  }
  const onFullChange = () => {
    if (screenfull.isEnabled) isFull.value = screenfull.isFullscreen
  }

  onMounted(() => {
    resize()
    tickClock()
    load()
    window.addEventListener('resize', resize)
    if (screenfull.isEnabled) screenfull.on('change', onFullChange)
    clockTimer = setInterval(tickClock, 1000)
    refreshTimer = setInterval(load, 60000)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    if (screenfull.isEnabled) screenfull.off('change', onFullChange)
    clearInterval(clockTimer)
    clearInterval(refreshTimer)
  })
</script>

<style scoped>
  .mask {
    position: fixed;
    inset: 0;
    z-index: 2500;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    background: #050a15;
  }
  .root {
    transform-origin: center center;
    display: flex;
    flex-direction: column;
    background:
      radial-gradient(1200px 600px at 50% -10%, rgba(33, 212, 253, 0.12), transparent 70%),
      #060d1c;
    color: #cfe3ff;
    font-family: 'PingFang SC', 'Microsoft YaHei', sans-serif;
    overflow: hidden;
  }
  .hd {
    height: 64px;
    flex: 0 0 64px;
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    padding: 0 24px;
    border-bottom: 1px solid rgba(33, 212, 253, 0.18);
    background: linear-gradient(180deg, rgba(11, 30, 58, 0.95), rgba(6, 13, 28, 0));
  }
  .hd-left {
    justify-self: start;
    min-width: 0;
    overflow: hidden;
  }
  .hd-center {
    text-align: center;
  }
  .hd-center h1 {
    margin: 0;
    font-size: 24px;
    letter-spacing: 5px;
    font-weight: 600;
    color: #eaf6ff;
    text-shadow: 0 0 18px rgba(33, 212, 253, 0.55);
  }
  .hd-sub {
    font-size: 12px;
    color: #6f93b8;
  }
  .hd-right {
    justify-self: end;
    display: flex;
    align-items: center;
    gap: 10px;
  }
  :global(.month-picker) {
    width: 118px;
  }
  :global(.month-picker .el-input__wrapper) {
    background: rgba(11, 30, 58, 0.9);
    box-shadow: 0 0 0 1px rgba(33, 212, 253, 0.25) inset;
  }
  :global(.month-picker .el-input__inner) {
    color: #9cc4e8;
  }
  :global(.month-picker .el-input__prefix) {
    color: #7fa8cf;
  }
  /* 大屏遮罩 z-index 是 2500，Element Plus 弹层默认在它下面；
     不抬高层级的话月份面板会被整块大屏盖住，看得见输入框却选不了月份。 */
  :global(.month-picker-popper) {
    z-index: 3000 !important;
    --el-bg-color-overlay: #0b1e3a;
    --el-text-color-regular: #cfe3ff;
    --el-text-color-primary: #eaf6ff;
    --el-border-color-light: rgba(33, 212, 253, 0.18);
    --el-fill-color-light: rgba(33, 212, 253, 0.12);
    --el-color-primary: #21d4fd;
  }
  .corp {
    font-size: 15px;
    color: #9cc4e8;
  }
  .clock {
    font-family: 'Consolas', monospace;
    font-size: 13px;
    color: #9cc4e8;
  }
  .hd-btn {
    color: #7fa8cf !important;
    font-size: 12px;
  }

  .grid {
    flex: 1;
    display: grid;
    grid-template-columns: 1fr 1fr;
    grid-template-rows: 1fr 1fr;
    gap: 14px;
    padding: 14px 18px 18px;
    min-height: 0;
  }
  .panel {
    background: rgba(11, 30, 58, 0.72);
    border: 1px solid rgba(33, 212, 253, 0.18);
    border-radius: 6px;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
  }
  .p-title {
    font-size: 14px;
    color: #cfe3ff;
    padding-left: 10px;
    border-left: 3px solid #21d4fd;
    margin-bottom: 8px;
    flex: 0 0 auto;
  }
  .p-tip {
    margin-left: 8px;
    font-size: 11px;
    color: #e6a23c;
    font-weight: 400;
  }
  .kpis {
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 10px;
    flex: 0 0 auto;
    margin-bottom: 4px;
  }
  .kpi {
    background: rgba(6, 13, 28, 0.5);
    border-radius: 4px;
    padding: 6px 10px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .kpi span {
    font-size: 11px;
    color: #7fa8cf;
  }
  .kpi b {
    font-size: 20px;
    font-family: 'Consolas', monospace;
    color: #eaf6ff;
  }
  .kpi b i {
    font-size: 11px;
    font-style: normal;
    color: #6f93b8;
    margin-left: 3px;
  }
  .kpi b.accent {
    color: #21d4fd;
  }
  .kpi b.good {
    color: #4ade80;
  }
  .kpi b.bad {
    color: #ff6b6b;
  }
  .split {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
    flex: 1;
    min-height: 0;
  }
  .mini-list {
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow: hidden;
    padding-top: 4px;
  }
  .ml-title {
    font-size: 12px;
    color: #7fa8cf;
    margin-bottom: 6px;
  }
  .ml-row {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    padding: 5px 4px;
    border-bottom: 1px dashed rgba(38, 69, 107, 0.6);
  }
  .ml-nm {
    color: #cfe3ff;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ml-v {
    font-family: 'Consolas', monospace;
    color: #ff8585;
    flex: 0 0 auto;
    margin-left: 8px;
  }
  .empty {
    color: #4a6b8f;
    font-size: 12px;
    padding: 16px 0;
    text-align: center;
  }
</style>
