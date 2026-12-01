<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <!-- 配方行没有独立页面，点「配比明细」在抽屉里维护 -->
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="openLines(row)">配比明细</el-button>
      </template>
    </master-crud>

    <el-drawer v-model="drawer" :title="`配比明细 — ${current?.name || ''}`" size="820px">
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="配方物料可选原料、辅料、半成品。一份配方的产出量对应下面的物料用量，投料单会按「实际产出 ÷ 标准产出」自动换算出理论投料量。"
        style="margin-bottom: 12px"
      />
      <div class="line-toolbar">
        <el-button type="primary" size="small" :loading="materialLoading" @click="openPicker">
          选择物料
        </el-button>
        <el-button size="small" plain @click="addLine">手工加一行</el-button>
        <span class="line-tip">支持一次勾选多个物料，已加入的物料不会重复添加</span>
      </div>
      <el-table
        :data="lines"
        border
        size="small"
        empty-text="还没有配比明细，点「选择物料」批量添加"
      >
        <el-table-column type="index" width="46" align="center" />
        <el-table-column label="物料" min-width="220">
          <template #default="{ row }">
            <el-select
              v-model="row.materialId"
              filterable
              size="small"
              placeholder="选择物料"
              style="width: 100%"
              @change="onMaterialChange(row)"
            >
              <el-option
                v-for="o in rowMaterialOptions(row)"
                :key="o.ID"
                :label="`${o.code} ${o.name}`"
                :value="o.ID"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="类别" width="84">
          <template #default="{ row }">
            <el-tag v-if="row.category" size="small" effect="plain" :type="categoryTagType(row.category)">
              {{ row.category }}
            </el-tag>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
        <el-table-column label="配比用量" width="130">
          <template #default="{ row }">
            <el-input-number
              v-model="row.qty"
              :min="0"
              :precision="4"
              :controls="false"
              size="small"
              style="width: 100%"
            />
          </template>
        </el-table-column>
        <el-table-column label="单位" width="90">
          <template #default="{ row }">
            <el-input v-model="row.unit" size="small" placeholder="吨" />
          </template>
        </el-table-column>
        <el-table-column label="损耗率" width="110">
          <template #default="{ row }">
            <el-input-number
              v-model="row.lossRate"
              :min="0"
              :max="0.99"
              :precision="3"
              :controls="false"
              size="small"
              style="width: 100%"
            />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="60" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="lines.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="drawer = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveLines">保存配比</el-button>
      </template>
    </el-drawer>

    <!-- 配方物料选择：列表 + 筛选 + 多选，替代逐个下拉查找 -->
    <el-dialog v-model="pickerVisible" title="选择配方物料" width="900px" append-to-body>
      <el-alert
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 12px"
        title="配方物料可选原料、辅料、半成品；成品和副产品是产出物，不在可选范围。勾选后点「确定」批量加入配比明细。"
      />
      <el-form :inline="true" @submit.prevent>
        <el-form-item label="关键字">
          <el-input
            v-model="pickerKeyword"
            clearable
            placeholder="物料编码 / 名称 / 规格"
            style="width: 220px"
          />
        </el-form-item>
        <el-form-item label="类别">
          <el-select v-model="pickerCategory" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="c in BOM_INPUT_CATEGORIES" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <span class="muted">共 {{ filteredMaterials.length }} 个物料</span>
        </el-form-item>
      </el-form>
      <el-table
        ref="pickerTableRef"
        :data="filteredMaterials"
        row-key="ID"
        border
        size="small"
        height="400"
        @selection-change="onPickerSelectionChange"
      >
        <el-table-column type="selection" width="46" reserve-selection :selectable="isPickerSelectable" />
        <el-table-column prop="code" label="物料编码" width="140" />
        <el-table-column prop="name" label="物料名称" min-width="160" />
        <el-table-column prop="category" label="类别" width="84" />
        <el-table-column prop="spec" label="规格型号" min-width="160" />
        <el-table-column prop="unit" label="单位" width="70" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag v-if="isOutputMaterial(row)" size="small" type="warning" effect="plain">
              产出物料
            </el-tag>
            <el-tag v-else-if="isPicked(row)" size="small" type="info" effect="plain">已添加</el-tag>
            <span v-else class="muted">—</span>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <span class="picker-tip">已选 {{ pickerSelection.length }} 个</span>
        <el-button @click="pickerVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!pickerSelection.length" @click="confirmPick">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, nextTick, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { loadOption } from '@/plugin/energy/components/options'
  import { BOM_INPUT_CATEGORIES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemBom' })

  const crudRef = ref(null)
  const drawer = ref(false)
  const saving = ref(false)
  const current = ref(null)
  const lines = ref([])
  // 配方可投料物料：原料 / 辅料 / 半成品
  const materialPool = ref([])
  const materialLoading = ref(false)

  // 物料选择弹框
  const pickerVisible = ref(false)
  const pickerKeyword = ref('')
  const pickerCategory = ref('')
  const pickerSelection = ref([])
  const pickerTableRef = ref(null)

  // 配方：一份产出 + 若干投料配比
  const config = {
    title: '配方',
    api: makeCrudApi('bom'),
    actionWidth: 200,
    columns: [
      { prop: 'code', label: '配方编码', width: 150 },
      { prop: 'name', label: '配方名称', minWidth: 180 },
      { prop: 'materialId', label: '产出物料', type: 'remote', source: 'mdmMaterial', minWidth: 180 },
      { prop: 'version', label: '版本', width: 80 },
      { prop: 'outputQty', label: '标准产出', width: 110, align: 'right' },
      { prop: 'unit', label: '单位', width: 70 },
      { prop: 'status', label: '状态', width: 80 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '配方编码 / 名称' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']) }
    ],
    fields: [
      { prop: 'code', label: '配方编码', required: true, span: 12, placeholder: '如 BOM-LQ010801' },
      { prop: 'name', label: '配方名称', required: true, span: 12 },
      { prop: 'materialId', label: '产出物料', type: 'remote', source: 'mdmMaterial', required: true, span: 12 },
      { prop: 'version', label: '版本', span: 12, default: 'V1' },
      {
        prop: 'outputQty',
        label: '标准产出量',
        type: 'number',
        required: true,
        span: 12,
        tip: '下面的配比用量对应这个产出量。比如产出 1 吨配 1.15 吨高沸物'
      },
      { prop: 'unit', label: '单位', span: 12, placeholder: '吨' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']), default: '启用', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }

  const categoryTagType = (category) =>
    ({ 原料: 'success', 辅料: 'warning', 半成品: 'primary' })[category] || 'info'

  // 弹框里的物料：关键字 + 类别前端过滤，数据量不大，切换筛选不用再请求
  const filteredMaterials = computed(() => {
    const kw = pickerKeyword.value.trim().toLowerCase()
    const cat = pickerCategory.value
    return materialPool.value.filter((m) => {
      if (!BOM_INPUT_CATEGORIES.includes(m.category)) return false
      if (cat && m.category !== cat) return false
      if (!kw) return true
      return [m.code, m.name, m.spec].some((v) => (v || '').toLowerCase().includes(kw))
    })
  })

  const isOutputMaterial = (row) => Number(row.ID) === Number(current.value?.materialId || 0)

  const isPicked = (row) => lines.value.some((l) => Number(l.materialId) === Number(row.ID))

  const isPickerSelectable = (row) => !isOutputMaterial(row) && !isPicked(row)

  // 行内下拉：排除产出物料和已经用在其他行上的物料，避免重复
  const rowMaterialOptions = (row) => {
    const outputId = Number(current.value?.materialId || 0)
    const usedByOthers = new Set(
      lines.value
        .filter((l) => l !== row && l.materialId)
        .map((l) => Number(l.materialId))
    )
    const pool = materialPool.value.filter(
      (m) => Number(m.ID) !== outputId && !usedByOthers.has(Number(m.ID))
    )
    // 历史数据里的物料可能已停用/删除，补回当前行的值，否则下拉只显示一个 ID
    if (row.materialId && !pool.some((m) => Number(m.ID) === Number(row.materialId))) {
      return [
        {
          ID: row.materialId,
          code: row.code || '',
          name: row.name || '',
          category: row.category || '',
          unit: row.unit || ''
        },
        ...pool
      ]
    }
    return pool
  }

  const openLines = async (row) => {
    current.value = row
    // 先清空，避免上一个配方的明细闪一下
    lines.value = []
    drawer.value = true
    materialLoading.value = true
    try {
      const [mats, res] = await Promise.all([
        // 强制刷新，物料主数据刚加过辅料/半成品时也能立刻选到
        loadOption('materialInput', true),
        service({
          url: '/energy/bom/lines',
          method: 'get',
          params: { bomId: row.ID }
        })
      ])
      materialPool.value = mats
      const list = res.code === 0 ? res.data.list || [] : []
      lines.value = list.map((l) => {
        const m = materialPool.value.find((x) => Number(x.ID) === Number(l.materialId))
        return {
          materialId: l.materialId,
          code: l.code || m?.code || '',
          name: l.name || m?.name || '',
          category: l.category || m?.category || '',
          qty: l.qty,
          unit: l.unit,
          lossRate: l.lossRate
        }
      })
    } finally {
      materialLoading.value = false
    }
  }

  const addLine = () =>
    lines.value.push({
      materialId: 0,
      code: '',
      name: '',
      category: '',
      qty: 0,
      unit: '吨',
      lossRate: 0
    })

  // 换物料时把类别/单位带出来，省得再手填
  const onMaterialChange = (row) => {
    const m = materialPool.value.find((x) => Number(x.ID) === Number(row.materialId))
    if (!m) return
    row.code = m.code || ''
    row.name = m.name || ''
    row.category = m.category || ''
    if (m.unit) row.unit = m.unit
  }

  const openPicker = () => {
    pickerKeyword.value = ''
    pickerCategory.value = ''
    pickerSelection.value = []
    pickerVisible.value = true
    nextTick(() => pickerTableRef.value?.clearSelection())
  }

  const onPickerSelectionChange = (rows) => {
    pickerSelection.value = rows
  }

  const confirmPick = () => {
    if (!pickerSelection.value.length) {
      ElMessage.warning('请先勾选物料')
      return
    }
    const exists = new Set(lines.value.map((l) => Number(l.materialId)))
    let added = 0
    let skipped = 0
    pickerSelection.value.forEach((m) => {
      if (isOutputMaterial(m) || exists.has(Number(m.ID))) {
        skipped++
        return
      }
      exists.add(Number(m.ID))
      lines.value.push({
        materialId: m.ID,
        code: m.code || '',
        name: m.name || '',
        category: m.category || '',
        qty: 0,
        unit: m.unit || '吨',
        lossRate: 0
      })
      added++
    })
    pickerVisible.value = false
    pickerSelection.value = []
    pickerTableRef.value?.clearSelection()
    if (added) {
      ElMessage.success(`已添加 ${added} 个物料${skipped ? `，跳过 ${skipped} 个重复/产出物料` : ''}`)
    } else {
      ElMessage.info('所选物料已在配比明细中')
    }
  }

  const saveLines = async () => {
    for (let i = 0; i < lines.value.length; i++) {
      const l = lines.value[i]
      if (!l.materialId) {
        ElMessage.warning(`第 ${i + 1} 行：请选择物料`)
        return
      }
      if (!(Number(l.qty) > 0)) {
        ElMessage.warning(`第 ${i + 1} 行：配比用量必须大于 0`)
        return
      }
    }
    saving.value = true
    try {
      const res = await service({
        url: '/energy/bom/saveLines',
        method: 'post',
        data: {
          bomId: current.value.ID,
          lines: lines.value.map((l, i) => ({
            materialId: l.materialId,
            qty: l.qty,
            unit: l.unit,
            lossRate: l.lossRate,
            seq: i + 1
          }))
        }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        drawer.value = false
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }
</script>

<style scoped>
  .line-toolbar {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
    flex-wrap: wrap;
  }
  .line-tip,
  .muted {
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }
  .picker-tip {
    margin-right: 12px;
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }
</style>
