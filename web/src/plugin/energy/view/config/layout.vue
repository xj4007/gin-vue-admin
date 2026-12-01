<template>
  <div>
    <div class="gva-search-box">
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="点左侧区域选中，再点右侧格子放下；点已占用的格子可取消。坐标只影响 3D 厂区的摆放，不影响任何统计数字。"
        style="margin-bottom: 12px"
      />
    </div>

    <div class="gva-table-box layout">
      <div class="pool">
        <div class="pool-title">未放置的区域</div>
        <div
          v-for="a in unplaced"
          :key="a.ID"
          class="chip"
          :class="{ on: selectedId === a.ID }"
          @click="selectedId = selectedId === a.ID ? 0 : a.ID"
        >
          {{ a.name }}
        </div>
        <div v-if="!unplaced.length" class="pool-empty">全部已放置</div>
      </div>

      <div class="grid-wrap">
        <div class="grid" :style="gridStyle">
          <div
            v-for="cell in cells"
            :key="cell.key"
            class="cell"
            :class="{ filled: !!ownerOf(cell.x, cell.y), sel: !!ownerOf(cell.x, cell.y) && ownerOf(cell.x, cell.y).ID === selectedId }"
            @click="onCell(cell.x, cell.y)"
          >
            <span v-if="ownerOf(cell.x, cell.y)">{{ ownerOf(cell.x, cell.y).name }}</span>
          </div>
        </div>

        <div class="ops">
          <el-button type="primary" :loading="saving" @click="save">保存布局</el-button>
          <el-button @click="clearAll">清空全部</el-button>
          <el-button @click="autoFill">自动排列</el-button>
          <span class="hint">共 {{ areas.length }} 个区域，已放置 {{ areas.length - unplaced.length }} 个</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { makeCrudApi } from '@/plugin/energy/api/crud'

  defineOptions({ name: 'EnergyLayout' })

  const SIZE = 10

  const areas = ref([])
  const positions = reactive({}) // "x,y" -> areaId
  const selectedId = ref(0)
  const saving = ref(false)

  const byId = computed(() => {
    const m = {}
    areas.value.forEach((a) => {
      m[a.ID] = a
    })
    return m
  })

  const cells = computed(() => {
    const out = []
    for (let y = 1; y <= SIZE; y++) {
      for (let x = 1; x <= SIZE; x++) out.push({ key: `${x},${y}`, x, y })
    }
    return out
  })

  const gridStyle = { gridTemplateColumns: `repeat(${SIZE}, 1fr)` }

  const ownerOf = (x, y) => {
    const id = positions[`${x},${y}`]
    return id ? byId.value[id] : null
  }

  const unplaced = computed(() => areas.value.filter((a) => !a.posX && !a.posY))

  const load = async () => {
    const res = await makeCrudApi('area').list({ page: 1, pageSize: 200 })
    if (res.code !== 0) {
      ElMessage.error(res.msg || '获取区域失败')
      return
    }
    areas.value = res.data.list || []
    Object.keys(positions).forEach((k) => delete positions[k])
    areas.value.forEach((a) => {
      if (a.posX > 0 && a.posY > 0) positions[`${a.posX},${a.posY}`] = a.ID
    })
  }

  const onCell = (x, y) => {
    const key = `${x},${y}`
    const occupied = positions[key]
    // 点已占用的格子：取消放置
    if (occupied) {
      delete positions[key]
      return
    }
    if (!selectedId.value) {
      ElMessage.warning('请先在左侧选中一个区域')
      return
    }
    // 同一区域搬到新位置，先清掉旧坐标
    Object.keys(positions).forEach((k) => {
      if (positions[k] === selectedId.value) delete positions[k]
    })
    positions[key] = selectedId.value
    selectedId.value = 0
  }

  const clearAll = () => {
    Object.keys(positions).forEach((k) => delete positions[k])
  }

  const autoFill = () => {
    clearAll()
    areas.value.forEach((a, i) => {
      const x = (i % SIZE) + 1
      const y = Math.floor(i / SIZE) + 1
      if (y <= SIZE) positions[`${x},${y}`] = a.ID
    })
  }

  const save = async () => {
    const list = areas.value.map((a) => {
      let posX = 0
      let posY = 0
      Object.keys(positions).forEach((k) => {
        if (positions[k] === a.ID) {
          const [x, y] = k.split(',').map(Number)
          posX = x
          posY = y
        }
      })
      return { id: a.ID, posX, posY }
    })
    saving.value = true
    try {
      const res = await service({ url: '/energy/area/saveLayout', method: 'post', data: { list } })
      if (res.code === 0) {
        ElMessage.success('布局已保存')
        await load()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }

  onMounted(load)
</script>

<style scoped>
  .layout {
    display: flex;
    gap: 20px;
    align-items: flex-start;
  }
  .pool {
    flex: 0 0 200px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .pool-title {
    font-size: 13px;
    color: #606266;
    margin-bottom: 4px;
  }
  .chip {
    padding: 7px 10px;
    border: 1px solid #dcdfe6;
    border-radius: 4px;
    cursor: pointer;
    font-size: 13px;
    background: #fff;
  }
  .chip:hover {
    border-color: #409eff;
  }
  .chip.on {
    border-color: #409eff;
    background: #ecf5ff;
    color: #409eff;
  }
  .pool-empty {
    font-size: 12px;
    color: #909399;
  }
  .grid-wrap {
    flex: 1;
  }
  .grid {
    display: grid;
    gap: 4px;
    max-width: 620px;
  }
  .cell {
    aspect-ratio: 1;
    border: 1px dashed #dcdfe6;
    border-radius: 3px;
    display: flex;
    align-items: center;
    justify-content: center;
    font-size: 11px;
    color: #fff;
    cursor: pointer;
    background: #fafafa;
    overflow: hidden;
    padding: 2px;
    text-align: center;
  }
  .cell:hover {
    border-color: #409eff;
  }
  .cell.filled {
    border-style: solid;
    border-color: #409eff;
    background: #409eff;
  }
  .cell.sel {
    background: #67c23a;
    border-color: #67c23a;
  }
  .ops {
    margin-top: 16px;
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .hint {
    font-size: 12px;
    color: #909399;
    margin-left: 8px;
  }
</style>
