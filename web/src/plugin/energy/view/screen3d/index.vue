<template>
  <div class="mask">
    <div class="root" :style="scaleStyle">
      <header class="hd">
        <div class="hd-left">
          <span class="corp">{{ map.enterpriseName || '' }}</span>
        </div>
        <div class="hd-center">
          <h1>3D 厂区能耗</h1>
          <span class="hd-sub">{{ map.month }}</span>
        </div>
        <div class="hd-right">
          <el-date-picker
            v-model="month"
            type="month"
            value-format="YYYY-MM"
            :clearable="false"
            size="small"
            style="width: 120px"
            @change="load"
          />
          <el-button link class="hd-btn" @click="toggleRotate">
            {{ autoRotate ? '停止旋转' : '自动旋转' }}
          </el-button>
          <el-button link class="hd-btn" @click="api?.resetView()">复位视角</el-button>
          <el-button link class="hd-btn" @click="toggleFull">{{ isFull ? '退出全屏' : '全屏' }}</el-button>
          <el-button link class="hd-btn" @click="exit">返回</el-button>
        </div>
      </header>

      <main class="body">
        <!-- 左：总览 -->
        <aside class="side">
          <div class="panel">
            <div class="p-title">本月总览</div>
            <div class="kv">
              <div><span>综合能耗</span><b>{{ fmt(map.totalTce, 2) }}<i>tce</i></b></div>
              <div><span>能源费用</span><b>{{ fmt(map.totalCost, 0) }}<i>元</i></b></div>
              <div><span>厂区区域</span><b>{{ (map.areas || []).length }}<i>个</i></b></div>
              <div><span>待处理报警</span><b :class="{ warn: pending > 0 }">{{ pending }}<i>条</i></b></div>
            </div>
          </div>

          <div class="panel">
            <div class="p-title">区域类型图例</div>
            <div class="legend-list">
              <div v-for="t in legendTypes" :key="t" class="lg-row">
                <i :style="{ background: colorOf(t) }" />
                <span class="lg-nm">{{ t }}</span>
              </div>
            </div>
          </div>

          <div class="panel">
            <div class="p-title">能耗排行</div>
            <div class="legend-list">
              <div v-for="a in topAreas" :key="a.id" class="lg-row" @click="select(a)">
                <i :style="{ background: colorOf(a.areaType) }" />
                <span class="lg-nm">{{ a.name }}</span>
                <span class="lg-v">{{ fmt(a.tce, 2) }} tce</span>
              </div>
            </div>
          </div>

          <div v-if="map.autoLayout" class="panel tip">
            <div class="p-title">提示</div>
            <p>当前是自动布局。想摆成真实厂区，请到「系统配置 → 厂区布局」拖动位置。</p>
          </div>
        </aside>

        <!-- 中：3D -->
        <section class="stage">
          <div ref="canvasBox" class="canvas-box" />
          <div v-if="failed" class="fallback">
            <p>当前设备不支持 WebGL，3D 场景无法显示。</p>
            <el-button type="primary" @click="exit">返回</el-button>
          </div>
          <div v-if="!failed && !loading && !(map.areas || []).length" class="fallback">
            <p>还没有区域数据，请先在「基础数据 → 区域建筑」维护。</p>
          </div>
        </section>

        <!-- 右：选中详情 -->
        <aside class="side">
          <div class="panel" v-if="picked">
            <div class="p-title">{{ picked.name }}</div>
            <div class="kv">
              <div><span>区域类型</span><b>{{ picked.areaType || '—' }}</b></div>
              <div><span>面积</span><b>{{ fmt(picked.areaM2, 0) }}<i>m²</i></b></div>
              <div><span>楼层</span><b>{{ picked.floors }}<i>层</i></b></div>
              <div><span>折标煤</span><b>{{ fmt(picked.tce, 3) }}<i>tce</i></b></div>
              <div><span>费用</span><b>{{ fmt(picked.cost, 0) }}<i>元</i></b></div>
              <div><span>能耗强度</span><b>{{ fmt(picked.intensity, 3) }}<i>kgce/m²</i></b></div>
              <div><span>屋顶光伏</span><b>{{ picked.hasPv ? fmt(picked.pvCapacity, 0) + ' kW' : '无' }}</b></div>
            </div>
            <p class="note">
              区域用量按设备功率模型（功率×运行时长+基础负荷）占比分摊，并用总表校准；不同区域类型的能耗强度不再相同。
              楼块颜色表示区域类型，不表示能耗高低。
            </p>
          </div>
          <div class="panel" v-else>
            <div class="p-title">区域详情</div>
            <div class="empty">点击厂区里的楼块查看该区域详情</div>
          </div>
        </aside>
      </main>
    </div>
  </div>
</template>

<script setup>
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import screenfull from 'screenfull'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'

  defineOptions({ name: 'EnergyScreen3d' })

  const router = useRouter()

  const W = 1920
  const H = 1080

  const canvasBox = ref(null)
  const scale = ref(1)
  const isFull = ref(false)
  const failed = ref(false)
  const loading = ref(false)
  const autoRotate = ref(false)
  const picked = ref(null)
  const pending = ref(0)
  const map = ref({ areas: [] })
  const api = ref(null)
  const month = ref(new Date().toISOString().slice(0, 7))

  const scaleStyle = computed(() => ({
    width: `${W}px`,
    height: `${H}px`,
    transform: `scale(${scale.value})`
  }))

  // 按折标煤排序。强度在面积分摊模型下是常数，按它排序没有意义。
  const topAreas = computed(() =>
    [...(map.value.areas || [])].sort((a, b) => b.tce - a.tce).slice(0, 6)
  )

  const legendTypes = ['生产车间', '动力', '办公', '仓储', '实验', '后勤']

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }

  // 必须与 plantScene.js 的 TYPE_COLORS 保持一致，否则图例与场景对不上
  const TYPE_COLORS = {
    生产车间: '#2f6fd0',
    动力: '#e0642f',
    办公: '#2fa8a0',
    仓储: '#7a5cd6',
    实验: '#c94f8b',
    后勤: '#8a8f3d'
  }
  const colorOf = (areaType) => TYPE_COLORS[areaType] || '#4a6fa5'

  const select = (area) => {
    picked.value = area
    if (area && api.value) api.value.focus(area.id)
  }

  const resize = () => {
    scale.value = Math.min(window.innerWidth / W, window.innerHeight / H)
  }

  const load = async () => {
    loading.value = true
    try {
      const [mapRes, kpiRes] = await Promise.all([
        service({ url: '/energy/dashboard/map3d', method: 'get', params: { month: month.value } }),
        service({ url: '/energy/dashboard/kpi', method: 'get', params: { month: month.value } })
      ])
      if (mapRes.code === 0) {
        map.value = mapRes.data
        if (api.value) api.value.setData(mapRes.data)
        if (picked.value) {
          picked.value = (mapRes.data.areas || []).find((a) => a.id === picked.value.id) || null
        }
      } else {
        ElMessage.error(mapRes.msg || '获取厂区数据失败')
      }
      if (kpiRes.code === 0) {
        pending.value = kpiRes.data.alarms?.pending || 0
        map.value.enterpriseName = kpiRes.data.enterpriseName || ''
      }
    } finally {
      loading.value = false
    }
  }

  const toggleRotate = () => {
    autoRotate.value = !autoRotate.value
    api.value?.setAutoRotate(autoRotate.value)
  }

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

  onMounted(async () => {
    resize()
    window.addEventListener('resize', resize)
    if (screenfull.isEnabled) screenfull.on('change', onFullChange)

    // 动态 import：three.js 不进主包，只有进这个页面才加载
    try {
      const mod = await import('@/plugin/energy/three/plantScene.js')
      api.value = mod.createPlantScene(canvasBox.value)
      api.value.onSelect(select)
    } catch (e) {
      failed.value = true
      console.error('3D 场景初始化失败', e)
    }
    await load()
  })

  onBeforeUnmount(() => {
    window.removeEventListener('resize', resize)
    if (screenfull.isEnabled) screenfull.off('change', onFullChange)
    api.value?.dispose()
    api.value = null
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
    display: flex;
    align-items: center;
    padding: 0 24px;
    border-bottom: 1px solid rgba(33, 212, 253, 0.18);
    background: linear-gradient(180deg, rgba(11, 30, 58, 0.95), rgba(6, 13, 28, 0));
  }
  .hd-left {
    flex: 0 0 380px;
    overflow: hidden;
  }
  .hd-center {
    flex: 1;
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
    flex: 0 0 380px;
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 10px;
  }
  .corp {
    font-size: 15px;
    color: #9cc4e8;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .hd-btn {
    color: #7fa8cf !important;
    font-size: 12px;
  }

  .body {
    flex: 1;
    display: grid;
    grid-template-columns: 320px 1fr 320px;
    gap: 14px;
    padding: 14px 18px 18px;
    min-height: 0;
  }
  .side {
    display: flex;
    flex-direction: column;
    gap: 14px;
    min-height: 0;
    overflow: hidden;
  }

  .panel {
    background: rgba(11, 30, 58, 0.72);
    border: 1px solid rgba(33, 212, 253, 0.18);
    border-radius: 6px;
    padding: 12px 14px;
  }
  .p-title {
    font-size: 14px;
    color: #cfe3ff;
    padding-left: 10px;
    border-left: 3px solid #21d4fd;
    margin-bottom: 10px;
  }

  .kv > div {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    padding: 6px 0;
    border-bottom: 1px dashed rgba(38, 69, 107, 0.6);
    font-size: 12px;
  }
  .kv > div:last-child {
    border-bottom: none;
  }
  .kv span {
    color: #7fa8cf;
  }
  .kv b {
    font-family: 'Consolas', monospace;
    font-size: 17px;
    color: #eaf6ff;
  }
  .kv b.warn {
    color: #ff8585;
  }
  .kv i {
    font-style: normal;
    font-size: 11px;
    color: #6f93b8;
    margin-left: 3px;
  }
  .note {
    margin: 10px 0 0;
    font-size: 11px;
    color: #e6a23c;
  }

  .legend-list {
    margin-top: 10px;
  }
  .lg-row {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 6px;
    border-radius: 4px;
    font-size: 12px;
    cursor: pointer;
  }
  .lg-row:hover {
    background: rgba(33, 212, 253, 0.1);
  }
  .lg-row i {
    width: 10px;
    height: 10px;
    border-radius: 2px;
    flex: 0 0 10px;
  }
  .lg-nm {
    flex: 1;
    color: #cfe3ff;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .lg-v {
    font-family: 'Consolas', monospace;
    color: #21d4fd;
    font-size: 11px;
  }

  .stage {
    position: relative;
    border: 1px solid rgba(33, 212, 253, 0.18);
    border-radius: 6px;
    background: rgba(6, 13, 28, 0.6);
    overflow: hidden;
    min-height: 0;
  }
  .canvas-box {
    position: absolute;
    inset: 0;
  }
  .fallback {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 14px;
    color: #7fa8cf;
    font-size: 14px;
    background: rgba(6, 13, 28, 0.9);
  }
  .tip p {
    margin: 0;
    font-size: 12px;
    color: #e6a23c;
    line-height: 1.6;
  }
  .empty {
    color: #4a6b8f;
    font-size: 12px;
    padding: 20px 0;
    text-align: center;
  }
</style>
