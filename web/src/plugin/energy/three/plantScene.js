import * as THREE from 'three'
import { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import { CSS2DObject, CSS2DRenderer } from 'three/examples/jsm/renderers/CSS2DRenderer.js'

// 3D 厂区场景。
//
// 全部是程序化几何体，没有任何外部模型/贴图，内网加载零等待。
// 楼块尺寸由「面积 + 楼层数」反推，颜色由「能耗强度」映射，
// 位置来自厂区布局页（pos_x / pos_y），没摆过时后端会给一版自动网格。

const UNIT_PER_METER = 1 / 22 // 122m 的厂房 ≈ 5.5 个场景单位，视觉上比较协调
const FLOOR_HEIGHT_M = 3.5
const GRID_STEP = 9 // 相邻格子的间距（场景单位）
const FPS_CAP = 30

// 按区域类型着色，不按能耗强度。
// 原因：当前数据是「全厂总量 + 面积占比分摊」，分摊后每个区域的
// 能耗强度必然等于 全厂能耗/总面积 —— 与区域无关。若按强度着色，
// 所有楼块会是同一个颜色（且都落在色阶最高端，全片红）。
// 区域类型是甲方模板里的真实字段，用它着色既真实又有辨识度。
const TYPE_COLORS = {
  生产车间: '#2f6fd0',
  动力: '#e0642f',
  办公: '#2fa8a0',
  仓储: '#7a5cd6',
  实验: '#c94f8b',
  后勤: '#8a8f3d'
}
const FALLBACK_COLOR = '#4a6fa5'

export function typeColor(areaType) {
  return new THREE.Color(TYPE_COLORS[areaType] || FALLBACK_COLOR)
}

/** 区域类型 → 十六进制色，图例用 */
export function typeColorHex(areaType) {
  return TYPE_COLORS[areaType] || FALLBACK_COLOR
}

function labelElement(area) {
  const el = document.createElement('div')
  // 内联样式：CSS2D 的 DOM 是 JS 建的，页面 scoped 样式作用不到它
  el.style.cssText = [
    'padding:2px 8px',
    'border-radius:4px',
    'background:rgba(6,13,28,.82)',
    'border:1px solid rgba(33,212,253,.45)',
    'color:#eaf6ff',
    'font-size:12px',
    'line-height:1.45',
    'white-space:nowrap',
    'pointer-events:none',
    'text-align:center',
    'box-shadow:0 0 12px rgba(33,212,253,.25)'
  ].join(';')
  const name = document.createElement('div')
  name.textContent = area.name
  name.style.fontWeight = '600'
  const val = document.createElement('div')
  val.textContent = `${area.tce} tce`
  val.style.color = '#21d4fd'
  val.style.fontFamily = 'Consolas, monospace'
  el.append(name)
  el.append(val)
  return el
}

/**
 * 创建厂区场景。
 * @param {HTMLElement} container 承载 canvas 的容器（需有确定尺寸）
 * @returns 控制器句柄
 */
export function createPlantScene(container) {
  if (!container) throw new Error('缺少容器元素')

  // ---- 渲染器 ----
  const renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true })
  renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))
  renderer.setClearColor(0x000000, 0)
  container.append(renderer.domElement)

  const labelRenderer = new CSS2DRenderer()
  labelRenderer.domElement.style.position = 'absolute'
  labelRenderer.domElement.style.top = '0'
  labelRenderer.domElement.style.left = '0'
  labelRenderer.domElement.style.pointerEvents = 'none'
  container.append(labelRenderer.domElement)

  // ---- 场景与相机 ----
  const scene = new THREE.Scene()
  scene.fog = new THREE.Fog(0x060d1c, 34, 78)

  const camera = new THREE.PerspectiveCamera(45, 1, 0.1, 500)
  camera.position.set(16, 15, 20)

  const controls = new OrbitControls(camera, renderer.domElement)
  controls.enableDamping = true
  controls.dampingFactor = 0.08
  controls.minDistance = 8
  controls.maxDistance = 60
  controls.maxPolarAngle = Math.PI / 2.15 // 不允许转到地面以下
  controls.autoRotateSpeed = 0.6

  // ---- 灯光 ----
  scene.add(new THREE.AmbientLight(0xffffff, 0.75))
  const key = new THREE.DirectionalLight(0x9fd8ff, 1.35)
  key.position.set(14, 24, 10)
  scene.add(key)
  const fill = new THREE.DirectionalLight(0xffd9a0, 0.45)
  fill.position.set(-12, 10, -14)
  scene.add(fill)

  // ---- 地面 ----
  const groundGeo = new THREE.PlaneGeometry(90, 90)
  const groundMat = new THREE.MeshStandardMaterial({
    color: 0x0a1a30, metalness: 0.4, roughness: 0.9, transparent: true, opacity: 0.92
  })
  const ground = new THREE.Mesh(groundGeo, groundMat)
  ground.rotation.x = -Math.PI / 2
  ground.position.y = -0.02
  scene.add(ground)

  const grid = new THREE.GridHelper(90, 30, 0x1b4a6e, 0x123349)
  grid.material.transparent = true
  grid.material.opacity = 0.55
  scene.add(grid)

  // ---- 动态内容 ----
  const plantGroup = new THREE.Group()
  scene.add(plantGroup)

  const disposables = []
  const buildings = []
  const roofPv = []
  const flows = []

  const raycaster = new THREE.Raycaster()
  const pointer = new THREE.Vector2()
  let hovered = null
  let onSelect = null
  let onHover = null

  function clearPlant() {
    while (plantGroup.children.length) {
      const child = plantGroup.children.pop()
      plantGroup.remove(child)
      child.traverse?.((n) => {
        if (n.geometry) n.geometry.dispose()
        if (n.material) {
          if (Array.isArray(n.material)) n.material.forEach((m) => m.dispose())
          else n.material.dispose()
        }
      })
    }
    buildings.length = 0
    roofPv.length = 0
    flows.length = 0
  }

  function buildBuilding(area, originX, originZ) {
    const floors = Math.max(1, area.floors || 1)
    const side = Math.sqrt(Math.max(area.areaM2, 1) / floors) * UNIT_PER_METER
    const w = Math.min(side, 6.5)
    const d = w
    const h = Math.max(floors * FLOOR_HEIGHT_M * UNIT_PER_METER, 0.6)

    const color = typeColor(area.areaType)
    const geo = new THREE.BoxGeometry(w, h, d)
    const mat = new THREE.MeshStandardMaterial({
      color, transparent: true, opacity: 0.9,
      emissive: color, emissiveIntensity: 0.4,
      metalness: 0.2, roughness: 0.45
    })
    const mesh = new THREE.Mesh(geo, mat)
    mesh.position.set(
      originX + (area.posX - 1) * GRID_STEP,
      h / 2,
      originZ + (area.posY - 1) * GRID_STEP
    )
    mesh.userData.area = area
    mesh.userData.baseEmissive = 0.4

    // 描边让方块更利落
    const edgeGeo = new THREE.EdgesGeometry(geo)
    const edgeMat = new THREE.LineBasicMaterial({ color: 0x8fe8ff, transparent: true, opacity: 0.45 })
    mesh.add(new THREE.LineSegments(edgeGeo, edgeMat))

    // 屋顶光伏
    if (area.hasPv) {
      const pvGeo = new THREE.BoxGeometry(w * 0.84, 0.07, d * 0.84)
      const pvMat = new THREE.MeshBasicMaterial({ color: 0x38bdf8, transparent: true, opacity: 0.55 })
      const pv = new THREE.Mesh(pvGeo, pvMat)
      pv.position.set(0, h / 2 + 0.05, 0)
      mesh.add(pv)
      roofPv.push(pv)
    }

    // 标签
    const label = new CSS2DObject(labelElement(area))
    label.position.set(0, h / 2 + 0.55, 0)
    mesh.add(label)

    plantGroup.add(mesh)
    buildings.push(mesh)
    return mesh
  }

  // 能源流向：从动力站到各楼块的发光粒子
  function buildFlow(from, to) {
    const start = from.clone()
    const end = to.clone()
    const mid = start.clone().lerp(end, 0.5)
    mid.y += start.distanceTo(end) * 0.4
    const curve = new THREE.QuadraticBezierCurve3(start, mid, end)

    const count = 5
    const pos = new Float32Array(count * 3)
    const geo = new THREE.BufferGeometry()
    geo.setAttribute('position', new THREE.BufferAttribute(pos, 3))
    const mat = new THREE.PointsMaterial({
      color: 0x21d4fd, size: 0.16, transparent: true, opacity: 0.95,
      depthWrite: false, blending: THREE.AdditiveBlending
    })
    const points = new THREE.Points(geo, mat)
    plantGroup.add(points)
    flows.push({ curve, geo, count, offset: Math.random() * 0.6 })
  }

  /** 载入数据（可重复调用，会先清空旧场景） */
  function setData(map) {
    clearPlant()
    const areas = map?.areas || []
    if (!areas.length) return

    const gridSize = Math.max(map.gridSize || 1, 1)
    // 以整体中心为原点摆放
    const originX = -((gridSize - 1) * GRID_STEP) / 2
    const originZ = -((gridSize - 1) * GRID_STEP) / 2

    areas.forEach((a) => buildBuilding(a, originX, originZ))

    // 流向：动力站 → 其它楼块
    const ps = map.powerStation
    if (ps && buildings.length > 1) {
      const src = buildings.find((b) => b.userData.area.id === ps.id)
      if (src) {
        const fromPoint = src.position.clone().setY(src.position.y * 2 + 0.2)
        buildings.forEach((b) => {
          if (b.userData.area.id === ps.id) return
          const toPoint = b.position.clone().setY(b.position.y * 2 + 0.2)
          buildFlow(fromPoint, toPoint)
        })
      }
    }

    // 让相机看着整个场景
    const span = Math.max(gridSize * GRID_STEP, 8)
    camera.position.set(span * 0.85, span * 0.8, span * 1.05)
    camera.far = span * 12
    camera.updateProjectionMatrix()
    controls.target.set(0, 0, 0)
    controls.maxDistance = span * 3.2
    controls.update()
  }

  // ---- 交互 ----
  let downX = 0
  let downY = 0

  const updatePointer = (ev) => {
    const rect = renderer.domElement.getBoundingClientRect()
    pointer.x = ((ev.clientX - rect.left) / rect.width) * 2 - 1
    pointer.y = -((ev.clientY - rect.top) / rect.height) * 2 + 1
  }

  const pick = () => {
    raycaster.setFromCamera(pointer, camera)
    const hit = raycaster.intersectObjects(buildings, false)
    return hit.length ? hit[0].object : null
  }

  function handleDown(ev) {
    downX = ev.clientX
    downY = ev.clientY
  }

  function handleUp(ev) {
    // 拖动超过阈值算旋转，不触发选中
    if (Math.abs(ev.clientX - downX) > 5 || Math.abs(ev.clientY - downY) > 5) return
    updatePointer(ev)
    const obj = pick()
    if (obj && onSelect) onSelect(obj.userData.area)
    else if (!obj && onSelect) onSelect(null)
  }

  function handleMove(ev) {
    updatePointer(ev)
    const obj = pick()
    if (obj === hovered) return
    if (hovered) hovered.material.emissiveIntensity = hovered.userData.baseEmissive
    hovered = obj
    if (hovered) hovered.material.emissiveIntensity = hovered.userData.baseEmissive * 2.4
    renderer.domElement.style.cursor = hovered ? 'pointer' : 'grab'
    if (onHover) onHover(obj ? obj.userData.area : null)
  }

  renderer.domElement.addEventListener('pointerdown', handleDown)
  renderer.domElement.addEventListener('pointerup', handleUp)
  renderer.domElement.addEventListener('pointermove', handleMove)

  // ---- 渲染循环 ----
  let raf = null
  let lastPaint = 0
  let elapsed = 0

  const tmpVec = new THREE.Vector3()

  function frame(now) {
    raf = requestAnimationFrame(frame)
    // 页面不可见时暂停，别在后台烧 GPU
    if (document.hidden) return
    if (now - lastPaint < 1000 / FPS_CAP) return
    lastPaint = now
    // 用 RAF 时间戳做动画时钟，避免 THREE.Clock（新版已 deprecated）
    elapsed = now / 1000

    // 光伏呼吸
    roofPv.forEach((pv, i) => {
      pv.material.opacity = 0.4 + 0.32 * Math.abs(Math.sin(elapsed * 1.6 + i))
    })

    // 流向粒子
    flows.forEach((f) => {
      const attr = f.geo.getAttribute('position')
      for (let i = 0; i < f.count; i++) {
        const t = (((elapsed * 0.22 + f.offset + i / f.count) % 1) + 1) % 1
        f.curve.getPoint(t, tmpVec)
        attr.setXYZ(i, tmpVec.x, tmpVec.y, tmpVec.z)
      }
      attr.needsUpdate = true
    })

    controls.update()
    renderer.render(scene, camera)
    labelRenderer.render(scene, camera)
  }

  function resize() {
    const w = container.clientWidth || 1
    const h = container.clientHeight || 1
    camera.aspect = w / h
    camera.updateProjectionMatrix()
    renderer.setSize(w, h, false)
    labelRenderer.setSize(w, h)
  }

  const ro = new ResizeObserver(resize)
  ro.observe(container)
  resize()
  raf = requestAnimationFrame(frame)

  return {
    setData,
    resize,
    /** 设置选中回调；点空白处会回调 null */
    onSelect(fn) { onSelect = fn },
    onHover(fn) { onHover = fn },
    setAutoRotate(v) { controls.autoRotate = !!v },
    /** 聚焦到某个楼块 */
    focus(areaId) {
      const b = buildings.find((x) => x.userData.area.id === areaId)
      if (!b) return
      controls.target.copy(b.position)
      camera.position.set(b.position.x + 9, b.position.y + 7, b.position.z + 9)
      controls.update()
    },
    resetView() {
      const span = Math.max(buildings.length, 4)
      camera.position.set(span * 0.85, span * 0.8, span * 1.05)
      controls.target.set(0, 0, 0)
      controls.update()
    },
    dispose() {
      cancelAnimationFrame(raf)
      ro.disconnect()
      renderer.domElement.removeEventListener('pointerdown', handleDown)
      renderer.domElement.removeEventListener('pointerup', handleUp)
      renderer.domElement.removeEventListener('pointermove', handleMove)
      controls.dispose()
      clearPlant()
      groundGeo.dispose()
      groundMat.dispose()
      grid.geometry.dispose()
      grid.material.dispose()
      labelRenderer.domElement.remove()
      renderer.dispose()
      if (renderer.domElement.parentNode) renderer.domElement.parentNode.removeChild(renderer.domElement)
      disposables.forEach((d) => d.dispose?.())
      disposables.length = 0
    }
  }
}
