<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <!-- 金蝶式的父子关系：既能看这个物料由什么组成，也能看它被谁用到 -->
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="openLinks(row)">父子物料</el-button>
      </template>
    </master-crud>

    <el-drawer v-model="drawer" :title="drawerTitle" size="820px">
      <el-tabs v-model="tab">
        <!-- 子项：我由什么组成 -->
        <el-tab-pane name="children">
          <template #label>
            子项物料
            <el-badge v-if="children.length" :value="children.length" type="primary" class="tab-badge" />
          </template>

          <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
            <template #title>
              子项 = 组成这个物料的原料。手工维护的和配方里的会合并显示，配方来源的只读。
            </template>
          </el-alert>

          <el-table :data="children" border size="small" empty-text="还没有关联子项">
            <el-table-column prop="childCode" label="子项编码" width="130" />
            <el-table-column prop="childName" label="子项名称" min-width="140" />
            <el-table-column prop="childSpec" label="规格型号" min-width="130" />
            <el-table-column label="用量" width="110" align="right">
              <template #default="{ row }">
                <template v-if="row.fromBom">{{ row.qty }}</template>
                <el-input-number
                  v-else
                  v-model="row.qty"
                  :min="0"
                  :precision="4"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column prop="unit" label="单位" width="80" />
            <el-table-column label="来源" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="row.fromBom ? 'success' : 'primary'" effect="plain">
                  {{ row.fromBom ? '配方' : '手工' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="80" align="center">
              <template #default="{ row, $index }">
                <el-button
                  v-if="!row.fromBom"
                  link
                  type="danger"
                  size="small"
                  @click="removeChild($index)"
                >
                  移除
                </el-button>
                <span v-else class="readonly">—</span>
              </template>
            </el-table-column>
          </el-table>

          <div class="link-bar">
            <el-select
              v-model="newChild.childId"
              filterable
              clearable
              placeholder="选择子项物料"
              style="width: 240px"
            >
              <el-option
                v-for="m in candidateChildren"
                :key="m.ID"
                :label="`${m.code} ${m.name}`"
                :value="m.ID"
              />
            </el-select>
            <el-input-number
              v-model="newChild.qty"
              :min="0"
              :precision="4"
              :controls="false"
              placeholder="用量"
              style="width: 120px"
            />
            <el-input v-model="newChild.remark" placeholder="备注（可选）" style="width: 180px" />
            <el-button type="primary" plain @click="addChild">添加子项</el-button>
          </div>

          <div class="drawer-foot">
            <el-button @click="drawer = false">取消</el-button>
            <el-button type="primary" :loading="saving" @click="saveLinks">保存子项</el-button>
          </div>
        </el-tab-pane>

        <!-- 父项：我被谁用到 -->
        <el-tab-pane label="被谁用到" name="parents">
          <el-alert type="info" :closable="false" show-icon style="margin-bottom: 12px">
            <template #title>
              反查：这个物料作为原料，被哪些父项物料使用。改配方请去「配方管理」。
            </template>
          </el-alert>

          <el-table :data="parents" border size="small" empty-text="暂时没有被其他物料使用">
            <el-table-column prop="parentCode" label="父项编码" width="130" />
            <el-table-column prop="parentName" label="父项名称" min-width="160" />
            <el-table-column prop="qty" label="用量" width="110" align="right" />
            <el-table-column prop="unit" label="单位" width="80" />
            <el-table-column label="来源" width="100">
              <template #default="{ row }">
                <el-tag size="small" :type="row.fromBom ? 'success' : 'primary'" effect="plain">
                  {{ row.fromBom ? '配方' : '手工' }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>
      </el-tabs>
    </el-drawer>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions, loadOption } from '@/plugin/energy/components/options'
  import { MATERIAL_CATEGORIES, MATERIAL_ROLES, SUPPLIER_STATUS, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMaterial' })

  const crudRef = ref(null)
  const drawer = ref(false)
  const tab = ref('children')
  const saving = ref(false)
  const current = ref(null)
  const children = ref([])
  const parents = ref([])
  const allMaterials = ref([])

  const newChild = reactive({ childId: 0, qty: 0, remark: '' })

  // 化验指标（纯度/pH/水分）在库里是 decimal 列，历史数据未填时按 0 存。
  // 业务上 0 就代表“没化验”，列表和详情统一显示占位符，不再露出 0。
  const QUALITY_PROPS = ['purity', 'ph', 'moisture']
  const qualityText = (row, prop) => {
    const v = row[prop]
    if (v === null || v === undefined || v === '' || Number(v) === 0) return '—'
    return v
  }
  const blankQualityFields = (form) => {
    QUALITY_PROPS.forEach((prop) => {
      if (form[prop] === 0) form[prop] = null
    })
  }

  const drawerTitle = computed(
    () => `父子物料 — ${current.value?.code || ''} ${current.value?.name || ''}`
  )

  // 可选子项：排除自己和已经关联过的
  const candidateChildren = computed(() => {
    const used = new Set(children.value.map((c) => c.childId))
    if (current.value) used.add(current.value.ID)
    return allMaterials.value.filter((m) => !used.has(m.ID))
  })

  // 物料主数据。对齐金蝶：父项是被生产出来的，子项是被消耗的。
  const config = {
    title: '物料',
    api: makeCrudApi('material'),
    excel: { path: 'material', title: '物料主数据', referenceHint: '单位填写计量单位配置中的名称或编码。' },
    dialogWidth: '760px',
    actionWidth: 210,
    columns: [
      { prop: 'code', label: '物料编码', width: 130 },
      { prop: 'name', label: '物料名称', minWidth: 140 },
      {
        prop: 'materialRole',
        label: '物料角色',
        width: 100,
        tagMap: { 父项: 'success', 子项: 'info', 双向: 'warning' }
      },
      { prop: 'category', label: '类别', width: 90 },
      { prop: 'spec', label: '规格型号', minWidth: 150 },
      { prop: 'unit', label: '单位', width: 70 },
      {
        prop: 'purity',
        label: '纯度%',
        width: 90,
        align: 'right',
        formatter: (row) => qualityText(row, 'purity')
      },
      {
        prop: 'ph',
        label: 'pH',
        width: 80,
        align: 'right',
        formatter: (row) => qualityText(row, 'ph')
      },
      {
        prop: 'moisture',
        label: '水分%',
        width: 90,
        align: 'right',
        formatter: (row) => qualityText(row, 'moisture')
      },
      { prop: 'auxAttr', label: '辅助属性', minWidth: 200 },
      { prop: 'status', label: '状态', width: 80 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称 / 规格' },
      { prop: 'category', label: '类别', type: 'select', options: toOptions(MATERIAL_CATEGORIES) },
      { prop: 'materialRole', label: '角色', type: 'select', options: toOptions(MATERIAL_ROLES) },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(SUPPLIER_STATUS) }
    ],
    fields: [
      { prop: 'code', label: '物料编码', required: true, span: 12, placeholder: '如 LQ010801' },
      { prop: 'name', label: '物料名称', required: true, span: 12, placeholder: '如 精制硅油' },
      {
        prop: 'category',
        label: '物料类别',
        type: 'select',
        options: toOptions(MATERIAL_CATEGORIES),
        default: '原料',
        required: true,
        span: 12
      },
      {
        prop: 'materialRole',
        label: '物料角色',
        type: 'select',
        options: toOptions(MATERIAL_ROLES),
        default: '父项',
        span: 12,
        tip: '金蝶口径：父项是被生产出来的产出物，子项是被投料消耗的原料，半成品一般选双向'
      },
      { prop: 'spec', label: '规格型号', span: 12, placeholder: '可写供应商品牌，如 兴瑞高沸物' },
      {
        prop: 'unitCode',
        label: '基本单位',
        type: 'remote',
        source: 'unit',
        valueProp: 'code',
        required: true,
        span: 12,
        tip: '从「计量单位配置」里选。选了之后单据上显示单位名，换算用单位编码（吨=1000千克）'
      },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(SUPPLIER_STATUS), default: '启用', span: 12 },
      {
        prop: 'auxAttr',
        label: '辅助属性',
        type: 'textarea',
        placeholder: '化验员填写的原始描述，如：无色透明液体无机械杂质,//98.83'
      },
      {
        prop: 'appearance',
        label: '外观',
        span: 12,
        tip: '结构化指标，便于统计；和上面的自由文本二选一填即可'
      },
      {
        prop: 'purity',
        label: '纯度(%)',
        type: 'number',
        span: 12,
        default: null
      },
      { prop: 'ph', label: 'pH值', type: 'number', span: 12, default: null },
      {
        prop: 'moisture',
        label: '水分(%)',
        type: 'number',
        span: 12,
        default: null
      },
      {
        prop: 'shelfLifeDays',
        label: '保质期(天)',
        type: 'number',
        precision: 0,
        span: 12,
        tip: '0 表示不管保质期'
      },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    // 历史数据的「未填」是 0，编辑时回显成空，避免又看到 0
    onFormOpen: (form) => blankQualityFields(form),
    onSaved: () => invalidateOptions('material')
  }

  const loadLinks = async () => {
    const id = current.value.ID
    const [c, p] = await Promise.all([
      service({ url: '/energy/material/children', method: 'get', params: { materialId: id } }),
      service({ url: '/energy/material/parents', method: 'get', params: { materialId: id } })
    ])
    children.value = c.code === 0 ? c.data.list || [] : []
    parents.value = p.code === 0 ? p.data.list || [] : []
  }

  const openLinks = async (row) => {
    current.value = row
    tab.value = 'children'
    Object.assign(newChild, { childId: 0, qty: 0, remark: '' })
    allMaterials.value = await loadOption('material', true)
    drawer.value = true
    await loadLinks()
  }

  const addChild = () => {
    if (!newChild.childId) {
      ElMessage.warning('请选择子项物料')
      return
    }
    const m = allMaterials.value.find((x) => x.ID === newChild.childId)
    children.value.push({
      childId: newChild.childId,
      childCode: m?.code || '',
      childName: m?.name || '',
      childSpec: m?.spec || '',
      childUnit: m?.unit || '',
      qty: newChild.qty || 0,
      unit: m?.unit || '',
      remark: newChild.remark,
      fromBom: false
    })
    Object.assign(newChild, { childId: 0, qty: 0, remark: '' })
  }

  const removeChild = (index) => {
    children.value.splice(index, 1)
  }

  const saveLinks = async () => {
    // 配方来源的行由配方管理维护，这里只存手工关联的
    const links = children.value
      .filter((c) => !c.fromBom)
      .map((c) => ({
        childId: c.childId,
        qty: Number(c.qty) || 0,
        unit: c.unit,
        remark: c.remark
      }))
    saving.value = true
    try {
      const res = await service({
        url: '/energy/material/saveLinks',
        method: 'post',
        data: { parentId: current.value.ID, links }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已保存')
        await loadLinks()
        crudRef.value?.loadList?.()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }

  onMounted(() => {
    // 抽屉打开时才需要全量物料，这里不预加载
  })
</script>

<style scoped>
  .tab-badge {
    margin-left: 4px;
  }
  .readonly {
    color: var(--el-text-color-placeholder);
  }
  .link-bar {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 12px;
    flex-wrap: wrap;
  }
  .drawer-foot {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
</style>
