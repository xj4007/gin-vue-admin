<template>
  <!--
    大屏盖在整个 GVA 布局之上（position:fixed），这样不用改共享路由，
    也不影响菜单/权限。缩放靠 transform，任何分辨率下都保持 16:9 不变形。
  -->
  <div class="screen-mask">
    <div class="screen-root" :style="scaleStyle">
      <header class="hd">
        <div class="hd-left">
          <span class="corp">{{ data.enterpriseName || '能源管理平台' }}</span>
        </div>
        <div class="hd-center">
          <h1>能耗监控中心</h1>
          <span class="hd-sub">{{ data.month }} · 更新于 {{ data.updatedAt }}</span>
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
          <span class="alarm-badge" :class="{ on: pending > 0 }">
            待处理提醒 {{ pending }}
          </span>
          <el-button link class="hd-btn" @click="toggleFull">{{ isFull ? '退出全屏' : '全屏' }}</el-button>
          <el-button link class="hd-btn" @click="exit">返回</el-button>
        </div>
      </header>

      <main class="body">
        <!-- 左列 -->
        <section class="col">
          <div class="kpi-grid">
            <div class="kpi">
              <div class="kpi-t">综合能耗</div>
              <div class="kpi-v">{{ fmt(ov.totalTce, 2) }}<i>tce</i></div>
              <div class="kpi-d"><span>环比</span><b :class="trendCls(ov.tceQoQ)">{{ pct(ov.tceQoQ) }}</b></div>
            </div>
            <div class="kpi">
              <div class="kpi-t">能源费用</div>
              <div class="kpi-v">{{ fmt(ov.totalCost, 0) }}<i>元</i></div>
              <div class="kpi-d"><span>环比</span><b :class="trendCls(ov.costQoQ)">{{ pct(ov.costQoQ) }}</b></div>
            </div>
            <div class="kpi">
              <div class="kpi-t">单位面积能耗</div>
              <div class="kpi-v">{{ fmt(ov.areaIntensity, 3) }}<i>kgce/m²</i></div>
              <div class="kpi-d"><span>同比</span><b :class="trendCls(ov.tceYoY)">{{ pct(ov.tceYoY) }}</b></div>
            </div>
            <div class="kpi">
              <div class="kpi-t">人均能耗</div>
              <div class="kpi-v">{{ fmt(ov.personIntensity, 1) }}<i>kgce/人</i></div>
              <div class="kpi-d"><span>统计</span><b>{{ ov.days || 0 }} 天</b></div>
            </div>
          </div>

          <div class="panel" style="flex: 1">
            <div class="p-title">能源构成</div>
            <e-chart :option="pieOption" height="290px" />
          </div>

          <div class="panel" style="height: 168px">
            <div class="p-title">光伏发电</div>
            <div class="pv-row">
              <div><span>发电量</span><b>{{ fmt(pv.generation, 0) }}</b><i>kWh</i></div>
              <div><span>自发自用</span><b>{{ fmt(pv.selfUse, 0) }}</b><i>kWh</i></div>
              <div><span>绿电占比</span><b>{{ pct(pv.greenRatio) }}</b></div>
            </div>
          </div>
        </section>

        <!-- 中列 -->
        <section class="col">
          <div class="panel hero" style="height: 208px">
            <div class="hero-label">{{ data.month ? data.month + ' 综合能耗' : '综合能耗' }}</div>
            <div class="hero-value">
              {{ fmt(ov.totalTce, 2) }}<i>tce</i>
            </div>
            <div class="hero-sub">
              折合 {{ fmt(ov.totalCost, 0) }} 元 · {{ data.month }} 共 {{ ov.days || 0 }} 天
            </div>
          </div>

          <div class="panel" style="flex: 1">
            <div class="p-title">能耗与费用趋势</div>
            <e-chart :option="trendOption" height="360px" />
          </div>

          <div class="panel" style="height: 186px">
            <div class="p-title">目标完成进度</div>
            <div v-if="!targets.length" class="empty">未设置 KPI 目标（系统配置 → KPI 目标）</div>
            <div v-for="t in targets" :key="t.targetType" class="target">
              <div class="target-hd">
                <span>{{ t.targetType }}</span>
                <b>{{ fmt(t.actual, 2) }} / {{ fmt(t.target, 2) }} {{ t.unit }}</b>
              </div>
              <div class="bar"><div class="bar-in" :style="{ width: barWidth(t.progress), background: barColor(t.progress) }" /></div>
              <div class="target-ft">{{ (t.progress * 100).toFixed(1) }}%</div>
            </div>
          </div>
        </section>

        <!-- 右列 -->
        <section class="col">
          <div class="panel" style="flex: 1">
            <div class="p-title">部门能耗排名<span class="p-tip">按设备功率模型分摊</span></div>
            <e-chart :option="rankOption" height="420px" />
          </div>

          <div class="panel" style="height: 330px">
            <div class="p-title">提醒动态<span class="p-tip">按提醒规则自动生成 · 每日 00:10 扫描</span></div>
            <div v-if="!recent.length" class="empty">暂无触发的提醒记录</div>
            <ul class="alarm-list">
              <li
                v-for="(a, i) in recent"
                :key="a.id"
                :class="{ active: i === activeAlarm }"
              >
                <span class="lv" :class="'lv-' + levelKey(a.level)">{{ a.level || '—' }}</span>
                <span class="nm">{{ a.ruleName }}</span>
                <span class="vl">{{ fmt(a.actualValue, 2) }} / {{ fmt(a.threshold, 2) }} {{ a.unit }}</span>
                <span class="st">{{ a.status }}</span>
              </li>
            </ul>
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

  defineOptions({ name: 'EnergyScreen' })

  const router = useRouter()

  const data = ref({ overview: {}, trend: [], top: [], pv: {}, alarms: {}, targets: [] })
  const month = ref('') // YYYY-MM；空表示由后端取最近有数据的月份
  const monthTouched = ref(false)
  const clock = ref('')
  const scale = ref(1)
  const isFull = ref(false)
  const activeAlarm = ref(0)

  let refreshTimer = null
  let clockTimer = null
  let rotateTimer = null

  const ov = computed(() => data.value.overview || {})
  const pv = computed(() => data.value.pv || {})
  const pending = computed(() => data.value.alarms?.pending || 0)
  const recent = computed(() => data.value.alarms?.recent || [])
  const targets = computed(() => data.value.targets || [])

  const W = 1920
  const H = 1080

  const scaleStyle = computed(() => ({
    width: `${W}px`,
    height: `${H}px`,
    transform: `scale(${scale.value})`
  }))

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }
  const pct = (v) => (v === null || v === undefined ? '—' : `${v >= 0 ? '+' : ''}${(v * 100).toFixed(1)}%`)
  const trendCls = (v) => (v === null || v === undefined ? '' : v > 0 ? 'up' : 'down')
  const levelKey = (l) => ({ 紧急: 'danger', 重要: 'warn', 主要: 'primary' })[l] || 'info'
  const barWidth = (p) => `${Math.min(100, Math.max(0, p * 100)).toFixed(1)}%`
  const barColor = (p) => (p > 1 ? '#ff6b6b' : p > 0.85 ? '#ffb74d' : '#21d4fd')

  const pieOption = computed(() => ({
    backgroundColor: 'transparent',
    tooltip: { trigger: 'item', formatter: '{b}<br/>{c} tce（{d}%）' },
    legend: { bottom: 0, textStyle: { color: '#7fa8cf', fontSize: 12 }, itemWidth: 10, itemHeight: 10 },
    series: [
      {
        type: 'pie',
        radius: ['42%', '66%'],
        center: ['50%', '44%'],
        label: { color: '#e8f4ff', fontSize: 12, formatter: '{b}\n{d}%' },
        labelLine: { lineStyle: { color: '#2b4a72' } },
        data: (ov.value.energies || [])
          .filter((e) => e.tce > 0)
          .map((e) => ({ name: e.energyType, value: Number(e.tce.toFixed(3)) }))
      }
    ]
  }))

  const trendOption = computed(() => {
    const pts = data.value.trend || []
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis' },
      legend: { textStyle: { color: '#7fa8cf', fontSize: 12 }, top: 0, data: ['综合能耗(tce)', '费用(元)'] },
      grid: { left: 60, right: 66, top: 42, bottom: 30 },
      xAxis: {
        type: 'category',
        data: pts.map((p) => p.period.slice(5)),
        axisLine: { lineStyle: { color: '#26456b' } },
        axisLabel: { color: '#7fa8cf', fontSize: 11 }
      },
      yAxis: [
        { type: 'value', name: 'tce', nameTextStyle: { color: '#7fa8cf' }, axisLabel: { color: '#7fa8cf' }, splitLine: { lineStyle: { color: 'rgba(38,69,107,.45)' } } },
        { type: 'value', name: '元', nameTextStyle: { color: '#7fa8cf' }, axisLabel: { color: '#7fa8cf' }, splitLine: { show: false } }
      ],
      series: [
        {
          name: '综合能耗(tce)',
          type: 'line',
          smooth: true,
          symbol: 'none',
          lineStyle: { width: 2, color: '#21d4fd' },
          areaStyle: {
            color: {
              type: 'linear', x: 0, y: 0, x2: 0, y2: 1,
              colorStops: [
                { offset: 0, color: 'rgba(33,212,253,.38)' },
                { offset: 1, color: 'rgba(33,212,253,0)' }
              ]
            }
          },
          data: pts.map((p) => Number((p.tce || 0).toFixed(3)))
        },
        {
          name: '费用(元)',
          type: 'line',
          smooth: true,
          symbol: 'none',
          yAxisIndex: 1,
          lineStyle: { width: 2, color: '#ffb74d' },
          data: pts.map((p) => Math.round(p.cost || 0))
        }
      ]
    }
  })

  const rankOption = computed(() => {
    const items = [...(data.value.top || [])].sort((a, b) => a.tce - b.tce)
    return {
      backgroundColor: 'transparent',
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      // containLabel: true 让 grid 把坐标轴标签一起算进布局：
      // 部门名较长（如「湖北隆桥硅材料有限公司」）时不会被画布左边缘截断，
      // 底部 x 轴数字也不会因为 bottom 只有 16px 而只露半截。
      grid: { left: 8, right: 56, top: 16, bottom: 8, containLabel: true },
      xAxis: { type: 'value', axisLabel: { color: '#7fa8cf' }, splitLine: { lineStyle: { color: 'rgba(38,69,107,.45)' } } },
      yAxis: {
        type: 'category',
        data: items.map((i) => i.name),
        axisLine: { lineStyle: { color: '#26456b' } },
        axisLabel: { color: '#cfe3ff', fontSize: 12 }
      },
      series: [
        {
          type: 'bar',
          barMaxWidth: 16,
          label: { show: true, position: 'right', color: '#21d4fd', fontSize: 11, formatter: (p) => p.value },
          itemStyle: {
            borderRadius: [0, 4, 4, 0],
            color: {
              type: 'linear', x: 0, y: 0, x2: 1, y2: 0,
              colorStops: [
                { offset: 0, color: 'rgba(33,212,253,.25)' },
                { offset: 1, color: '#21d4fd' }
              ]
            }
          },
          data: items.map((i) => Number(i.tce.toFixed(3)))
        }
      ]
    }
  })

  const resize = () => {
    scale.value = Math.min(window.innerWidth / W, window.innerHeight / H)
  }

  const tickClock = () => {
    const d = new Date()
    const p = (n) => String(n).padStart(2, '0')
    clock.value = `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
  }

  const onMonthChange = (v) => {
    monthTouched.value = !!v
    month.value = v || ''
    load()
  }

  const load = async () => {
    try {
      // 没有手动选月份时带 latest=1，由后端返回最近有数据的月份，
      // 避免月初当月还没录数据时整块大屏全空；首页工作台不受此影响。
      const params = monthTouched.value && month.value ? { month: month.value } : { latest: 1 }
      const res = await service({ url: '/energy/dashboard/kpi', method: 'get', params })
      if (res.code === 0) {
        data.value = res.data
        if (!monthTouched.value) month.value = res.data.month || ''
      }
    } catch (e) {
      // 大屏无人值守，单次失败不弹窗，等下一轮刷新
    }
  }

  const rotateAlarm = () => {
    const n = recent.value.length
    if (n > 1) activeAlarm.value = (activeAlarm.value + 1) % n
  }

  const toggleFull = async () => {
    if (!screenfull.isEnabled) {
      isFull.value = !isFull.value
      return
    }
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
    refreshTimer = setInterval(load, 30000) // 30 秒自动刷新
    rotateTimer = setInterval(rotateAlarm, 4000)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    if (screenfull.isEnabled) screenfull.off('change', onFullChange)
    clearInterval(clockTimer)
    clearInterval(refreshTimer)
    clearInterval(rotateTimer)
  })
</script>

<style scoped>
  .screen-mask {
    position: fixed;
    inset: 0;
    z-index: 2500;
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    background: #050a15;
  }

  .screen-root {
    transform-origin: center center;
    background:
      radial-gradient(1200px 600px at 50% -10%, rgba(33, 212, 253, 0.12), transparent 70%),
      radial-gradient(900px 500px at 0% 110%, rgba(33, 120, 253, 0.1), transparent 70%),
      #060d1c;
    color: #cfe3ff;
    font-family: 'PingFang SC', 'Microsoft YaHei', sans-serif;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  /* ---- 头部 ---- */
  .hd {
    height: 64px;
    flex: 0 0 64px;
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    padding: 0 28px;
    background: linear-gradient(180deg, rgba(11, 30, 58, 0.95), rgba(6, 13, 28, 0));
    border-bottom: 1px solid rgba(33, 212, 253, 0.18);
  }
  .hd-left,
  .hd-right {
    display: flex;
    align-items: center;
    gap: 16px;
    min-width: 0;
  }
  .hd-left {
    justify-self: start;
  }
  .hd-right {
    justify-self: end;
  }
  .hd-center {
    text-align: center;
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
  .hd-center h1 {
    margin: 0;
    font-size: 26px;
    letter-spacing: 6px;
    font-weight: 600;
    color: #eaf6ff;
    text-shadow: 0 0 18px rgba(33, 212, 253, 0.55);
  }
  .hd-sub {
    font-size: 12px;
    color: #6f93b8;
  }
  .corp {
    font-size: 15px;
    color: #9cc4e8;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .clock {
    font-family: 'Consolas', monospace;
    font-size: 14px;
    color: #9cc4e8;
  }
  .alarm-badge {
    font-size: 13px;
    padding: 3px 12px;
    border-radius: 12px;
    border: 1px solid rgba(33, 212, 253, 0.3);
    color: #7fa8cf;
  }
  .alarm-badge.on {
    color: #ff8585;
    border-color: rgba(255, 107, 107, 0.6);
    background: rgba(255, 107, 107, 0.12);
  }
  .hd-btn {
    color: #7fa8cf !important;
    font-size: 13px;
  }

  /* ---- 主体三列 ---- */
  .body {
    flex: 1;
    display: grid;
    grid-template-columns: 480px 1fr 480px;
    gap: 16px;
    padding: 16px 20px 20px;
    min-height: 0;
  }
  .col {
    display: flex;
    flex-direction: column;
    gap: 16px;
    min-height: 0;
  }

  .panel {
    background: rgba(11, 30, 58, 0.72);
    border: 1px solid rgba(33, 212, 253, 0.18);
    border-radius: 6px;
    padding: 12px 14px;
    min-height: 0;
    overflow: hidden;
  }
  .p-title {
    font-size: 14px;
    color: #cfe3ff;
    padding-left: 10px;
    border-left: 3px solid #21d4fd;
    margin-bottom: 8px;
    display: flex;
    align-items: center;
  }
  .p-tip {
    margin-left: 8px;
    font-size: 11px;
    color: #e6a23c;
  }

  /* ---- KPI 2x2 ---- */
  .kpi-grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    /* 不要写死 190px：4 张卡的实际内容高度约 220px，写死会让第二行卡片
       溢出到下面的「能源构成」卡片上。让 grid 按内容自动撑高。 */
    height: auto;
    flex: 0 0 auto;
  }
  .kpi {
    background: rgba(11, 30, 58, 0.72);
    border: 1px solid rgba(33, 212, 253, 0.18);
    border-radius: 6px;
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    justify-content: center;
  }
  .kpi-t {
    font-size: 13px;
    color: #7fa8cf;
  }
  .kpi-v {
    font-size: 30px;
    font-weight: 600;
    color: #eaf6ff;
    font-family: 'Consolas', monospace;
    margin: 4px 0;
    line-height: 1.15;
  }
  .kpi-v i {
    font-size: 12px;
    font-style: normal;
    color: #6f93b8;
    margin-left: 4px;
  }
  .kpi-d {
    font-size: 12px;
    color: #6f93b8;
  }
  .kpi-d b {
    margin-left: 6px;
    color: #9cc4e8;
  }
  .kpi-d b.up {
    color: #ff8585;
  }
  .kpi-d b.down {
    color: #4ade80;
  }

  /* ---- 中间大数字 ---- */
  .hero {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    background:
      radial-gradient(600px 200px at 50% 0%, rgba(33, 212, 253, 0.16), transparent 70%),
      rgba(11, 30, 58, 0.72);
  }
  .hero-label {
    font-size: 15px;
    color: #7fa8cf;
    letter-spacing: 3px;
  }
  .hero-value {
    font-size: 76px;
    font-weight: 700;
    font-family: 'Consolas', monospace;
    color: #eaf6ff;
    text-shadow: 0 0 26px rgba(33, 212, 253, 0.6);
    line-height: 1.05;
  }
  .hero-value i {
    font-size: 18px;
    font-style: normal;
    color: #21d4fd;
    margin-left: 8px;
  }
  .hero-sub {
    font-size: 13px;
    color: #7fa8cf;
    margin-top: 6px;
  }

  /* ---- 光伏 ---- */
  .pv-row {
    display: flex;
    justify-content: space-around;
    padding-top: 10px;
    text-align: center;
  }
  .pv-row div {
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .pv-row span {
    font-size: 12px;
    color: #7fa8cf;
  }
  .pv-row b {
    font-size: 24px;
    font-family: 'Consolas', monospace;
    color: #ffd166;
  }
  .pv-row i {
    font-size: 11px;
    font-style: normal;
    color: #6f93b8;
  }

  /* ---- 目标进度 ---- */
  .target {
    margin-bottom: 10px;
  }
  .target-hd {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    color: #7fa8cf;
  }
  .target-hd b {
    color: #cfe3ff;
    font-family: 'Consolas', monospace;
  }
  .bar {
    height: 8px;
    background: rgba(38, 69, 107, 0.6);
    border-radius: 4px;
    overflow: hidden;
    margin: 5px 0 2px;
  }
  .bar-in {
    height: 100%;
    border-radius: 4px;
    transition: width 0.6s ease;
  }
  .target-ft {
    text-align: right;
    font-size: 11px;
    color: #21d4fd;
  }

  /* ---- 提醒列表 ---- */
  .alarm-list {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .alarm-list li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 8px;
    border-radius: 4px;
    font-size: 12px;
    color: #9cc4e8;
    border-left: 2px solid transparent;
    transition: background 0.3s;
  }
  .alarm-list li.active {
    background: rgba(33, 212, 253, 0.12);
    border-left-color: #21d4fd;
    color: #eaf6ff;
  }
  .lv {
    flex: 0 0 40px;
    text-align: center;
    border-radius: 3px;
    font-size: 11px;
    padding: 1px 0;
  }
  .lv-danger {
    background: rgba(255, 107, 107, 0.2);
    color: #ff8585;
  }
  .lv-warn {
    background: rgba(255, 183, 77, 0.2);
    color: #ffb74d;
  }
  .lv-primary {
    background: rgba(33, 212, 253, 0.18);
    color: #21d4fd;
  }
  .lv-info {
    background: rgba(127, 168, 207, 0.16);
    color: #7fa8cf;
  }
  .nm {
    flex: 1;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .vl {
    font-family: 'Consolas', monospace;
    color: #ff8585;
    flex: 0 0 auto;
  }
  .st {
    flex: 0 0 50px;
    text-align: right;
    color: #6f93b8;
  }
  .empty {
    color: #4a6b8f;
    font-size: 13px;
    padding: 24px 0;
    text-align: center;
  }
</style>
