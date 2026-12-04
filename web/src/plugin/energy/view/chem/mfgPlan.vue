<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <!-- 新增时的产品多选：按钮打开产品列表，勾选后逐行填计划数量。
           一张计划只挂一个产品，所以保存时按勾选行拆成多张计划。 -->
      <template #field-products="{ form }">
        <div class="plan-products">
          <div class="plan-products-bar">
            <el-button type="primary" plain size="small" @click="openProductPicker(form)">
              选择产品
            </el-button>
            <span class="plan-products-tip">
              支持多选；每个产品保存后单独生成一张计划，计划号按 JH-年月-流水 自动生成
            </span>
          </div>

          <el-table
            :data="form.products || []"
            border
            size="small"
            max-height="300"
            empty-text="还没有选择产品，点「选择产品」从列表勾选"
          >
            <el-table-column label="产品编码" width="130">
              <template #default="{ row }">{{ productOf(row.productId)?.code || '—' }}</template>
            </el-table-column>
            <el-table-column label="产品名称" min-width="150">
              <template #default="{ row }">{{ productOf(row.productId)?.name || '—' }}</template>
            </el-table-column>
            <el-table-column label="类别" width="80">
              <template #default="{ row }">
                <el-tag v-if="productOf(row.productId)?.category" size="small" effect="plain">
                  {{ productOf(row.productId).category }}
                </el-tag>
                <span v-else>—</span>
              </template>
            </el-table-column>
            <el-table-column label="规格型号" min-width="140">
              <template #default="{ row }">{{ productOf(row.productId)?.spec || '—' }}</template>
            </el-table-column>
            <el-table-column label="单位" width="70">
              <template #default="{ row }">{{ productOf(row.productId)?.unit || '—' }}</template>
            </el-table-column>
            <el-table-column label="计划数量" width="130">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.planQty"
                  :min="0"
                  :precision="2"
                  :controls="false"
                  size="small"
                  placeholder="必填"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeProduct(form, $index)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div v-if="form.products?.length" class="plan-products-foot">
            <span class="plan-products-count">已选 {{ form.products.length }} 个产品</span>
            <el-input-number
              v-model="bulkQty"
              :min="0"
              :precision="2"
              :controls="false"
              size="small"
              placeholder="统一数量"
              style="width: 120px"
            />
            <el-button size="small" plain @click="applyBulkQty(form)">应用到全部</el-button>
          </div>
        </div>
      </template>

      <!-- 计划 → 工单：批号按规则自动生成，只需选班组 -->
      <template #rowActions="{ row }">
        <el-button
          v-if="canRelease(row)"
          link
          type="primary"
          :loading="busy === row.ID"
          @click="openRelease(row)"
        >
          下达工单
        </el-button>
      </template>

      <!-- 查看详情：执行进度 + 关联工单（只读，不提供「下达工单」等写操作） -->
      <template #detailExtra="{ row }">
        <div :ref="(el) => onDetailRef(el, row)" v-loading="detailLoading" class="detail-related">
          <div class="detail-related-title">执行进度</div>
          <el-descriptions :column="3" border size="small">
            <el-descriptions-item label="计划数量">{{ num(row.planQty) }}</el-descriptions-item>
            <el-descriptions-item label="已下达">{{ num(detailProgress?.orderedQty) }}</el-descriptions-item>
            <el-descriptions-item label="剩余可下达">{{ num(detailProgress?.remainQty) }}</el-descriptions-item>
            <el-descriptions-item label="已生成工单">
              {{ detailProgress ? `${detailProgress.orderCount || 0} 张` : '—' }}
            </el-descriptions-item>
            <el-descriptions-item label="可继续下达">
              {{ detailProgress ? (detailProgress.canGenerate ? '是' : '否') : '—' }}
            </el-descriptions-item>
            <el-descriptions-item label="不可下达原因">{{ blockReasonText }}</el-descriptions-item>
          </el-descriptions>

          <div class="detail-related-title">关联工单</div>
          <el-table :data="detailOrders" border size="small" max-height="280" empty-text="该计划还没有下达工单">
            <el-table-column label="工单号" width="165">
              <template #default="{ row: r }">{{ text(r.code) }}</template>
            </el-table-column>
            <el-table-column label="生产批号" width="165">
              <template #default="{ row: r }">{{ text(r.batchNo) }}</template>
            </el-table-column>
            <el-table-column label="计划数量" width="110" align="right">
              <template #default="{ row: r }">{{ num(r.planQty) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="100">
              <template #default="{ row: r }">
                <el-tag :type="orderStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="入库状态" width="105">
              <template #default="{ row: r }">
                <el-tag :type="inboundStatusType(r.inboundStatus)" size="small">
                  {{ text(r.inboundStatus) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="开工日" min-width="110">
              <template #default="{ row: r }">{{ text(r.startDate) }}</template>
            </el-table-column>
          </el-table>
        </div>
      </template>
    </master-crud>

    <!-- 产品选择：列表 + 关键字/类别筛选 + 多选，替代难找的下拉 -->
    <el-dialog
      v-model="pickerVisible"
      title="选择产品"
      width="920px"
      append-to-body
      @opened="syncPickerSelection"
    >
      <el-alert
        type="info"
        :closable="false"
        show-icon
        style="margin-bottom: 12px"
        title="勾选一个或多个产品，确定后加入计划明细。每个产品保存后单独生成一张生产计划，计划号自动生成。"
      />
      <el-form :inline="true" @submit.prevent>
        <el-form-item label="关键字">
          <el-input
            v-model="pickerKeyword"
            clearable
            placeholder="产品编码 / 名称 / 规格"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item label="类别">
          <el-select v-model="pickerCategory" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="c in MATERIAL_CATEGORIES" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <span class="plan-products-tip">共 {{ filteredProducts.length }} 个产品</span>
        </el-form-item>
      </el-form>
      <el-table
        ref="pickerTableRef"
        :data="filteredProducts"
        row-key="ID"
        border
        size="small"
        height="420"
        @selection-change="onPickerSelectionChange"
      >
        <el-table-column type="selection" width="46" reserve-selection />
        <el-table-column prop="code" label="产品编码" width="140" />
        <el-table-column prop="name" label="产品名称" min-width="180" />
        <el-table-column prop="category" label="类别" width="90" />
        <el-table-column prop="spec" label="规格型号" min-width="160" />
        <el-table-column prop="unit" label="单位" width="80" />
        <el-table-column prop="status" label="状态" width="80" />
      </el-table>
      <template #footer>
        <span class="plan-products-tip" style="margin-right: 12px">
          已选 {{ pickerSelection.length }} 个产品
        </span>
        <el-button @click="pickerVisible = false">取消</el-button>
        <el-button type="primary" :disabled="!pickerSelection.length" @click="confirmProductPick">
          确定
        </el-button>
      </template>
    </el-dialog>

    <!-- 下达弹窗 -->
    <el-dialog v-model="visible" title="下达为生产工单" width="620px">
      <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px">
        <template #title>
          批号由系统按规则自动生成，不用手编
        </template>
        <div class="rule">
          <code>LQ + 车间序号(3位) + 年月(YYMM) + 流水(3位) + -班次</code><br />
          示例：<code>LQ0012611001-A</code> — 001 车间、26 年 11 月、第 001 张、甲班
        </div>
      </el-alert>

      <el-form label-width="110px">
        <el-form-item label="计划号">
          <span class="ro">{{ plan?.code }}（剩余可下达 {{ progress?.remainQty }}）</span>
        </el-form-item>
        <el-form-item label="下达数量" required>
          <el-input-number
            v-model="qty"
            :min="0.01"
            :max="Number(progress?.remainQty || 0)"
            :precision="2"
            :controls="false"
            style="width: 220px"
          />
          <span class="ro" style="margin-left: 10px">剩余可下达 {{ progress?.remainQty }}</span>
        </el-form-item>
        <el-form-item label="班组" required>
          <el-select
            v-model="teamId"
            filterable
            placeholder="请选择班组（决定批号班次后缀）"
            style="width: 100%"
          >
            <el-option
              v-for="t in teams"
              :key="t.ID"
              :label="`${t.name}（${t.shift}）`"
              :value="t.ID"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="主设备">
          <el-select v-model="deviceId" clearable filterable placeholder="可选，一般选反应釜" style="width: 100%">
            <el-option
              v-for="d in devices"
              :key="d.ID"
              :label="`${d.code} ${d.name}`"
              :value="d.ID"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="生产车间">
          <el-select v-model="deptId" clearable placeholder="留空取下计划上的车间" style="width: 100%">
            <el-option v-for="d in depts" :key="d.ID" :label="d.name" :value="d.ID" />
          </el-select>
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="doRelease">确认下达</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, nextTick, onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { loadOption } from '@/plugin/energy/components/options'
  import { MATERIAL_CATEGORIES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMfgPlan' })

  const crudRef = ref(null)
  const visible = ref(false)
  const submitting = ref(false)
  const busy = ref(0)

  const plan = ref(null)
  const progress = ref(null)
  const qty = ref(0)
  // 用空字符串而不是 0 表示“未选择”，否则 el-select 会把 0 当成选项值显示出来
  const teamId = ref('')
  const deviceId = ref('')
  const deptId = ref('')

  const teams = ref([])
  const devices = ref([])
  const depts = ref([])

  // ---- 新增时的产品多选 ----
  const editing = ref(false)
  const activeForm = ref(null)
  const productPool = ref([])
  const bulkQty = ref(null)
  const pickerVisible = ref(false)
  const pickerKeyword = ref('')
  const pickerCategory = ref('成品')
  const pickerSelection = ref([])
  const pickerTableRef = ref(null)

  const STATUSES = ['待下达', '已下达', '已完成', '已取消']

  const canRelease = (row) => row.status === '待下达' || row.status === '已下达'

  // ---- 查看详情：执行进度 + 关联工单（只读，和「下达工单」弹窗的状态完全隔离） ----
  const detailLoading = ref(false)
  const detailProgress = ref(null)
  const detailOrders = ref([])

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)
  const num = (v, d = 2) => {
    if (v === null || v === undefined || v === '' || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }
  const orderStatusType = (s) =>
    ({ 待生产: 'info', 进行中: 'primary', 已完成: 'success', 已关闭: 'danger' })[s] || 'info'
  const inboundStatusType = (s) =>
    ({ 未入库: 'info', 部分入库: 'warning', 完全入库: 'success' })[s] || 'info'
  const blockReasonText = computed(() => {
    const reasons = detailProgress.value?.blockReasons || []
    return reasons.length ? reasons.join('；') : '—'
  })

  const loadDetail = async (planId) => {
    if (!planId) return
    detailLoading.value = true
    try {
      // 进度接口和工单列表都是现有只读接口：progress 已存在，mfgWorkOrder/list 已支持 planId 过滤
      const [p, o] = await Promise.all([
        service({ url: '/energy/mfgPlan/progress', method: 'get', params: { id: planId } }),
        service({
          url: '/energy/mfgWorkOrder/list',
          method: 'get',
          params: { planId, page: 1, pageSize: 100 }
        })
      ])
      detailProgress.value = p.code === 0 ? p.data : null
      detailOrders.value = o.code === 0 ? o.data.list || [] : []
    } catch (e) {
      detailProgress.value = null
      detailOrders.value = []
      ElMessage.warning('计划执行情况加载失败')
    } finally {
      detailLoading.value = false
    }
  }

  // 共享组件的详情弹窗没有对外事件，页面用 ref 回调在弹窗内容挂载 / 切换到另一条记录时
  // 触发一次加载。函数 ref 在每次重渲染都会被调用，所以用「已加载的记录 ID」挡住重复请求。
  let detailForId = 0
  const onDetailRef = (el, row) => {
    if (!el) return
    const id = row?.ID
    if (!id || detailForId === id) return
    detailForId = id
    loadDetail(id)
  }

  // 产品主数据走统一的选项缓存，新增/修改物料后点开弹框会强制刷新
  const ensureProducts = async (force = false) => {
    if (productPool.value.length && !force) return
    const list = await loadOption('material', force)
    productPool.value = list || []
  }

  const productOf = (id) => productPool.value.find((m) => Number(m.ID) === Number(id))

  const productLabel = (id) => {
    const m = productOf(id)
    return m ? `${m.code} ${m.name}` : `#${id}`
  }

  // 详情里要把 productId 显示成产品名称，进页面就把产品选项预热好（loadOption 有进程内缓存，
  // 不会重复请求；失败也不影响列表和新增/编辑）。
  onMounted(() => {
    ensureProducts().catch(() => {})
  })

  const filteredProducts = computed(() => {
    const kw = pickerKeyword.value.trim().toLowerCase()
    const cat = pickerCategory.value
    return productPool.value
      .filter((m) => {
        if (cat && m.category !== cat) return false
        if (!kw) return true
        return [m.code, m.name, m.spec].some((v) => (v || '').toLowerCase().includes(kw))
      })
      .sort((a, b) => String(a.code || '').localeCompare(String(b.code || '')))
  })

  // 新增表单：计划号自动生成、数量按产品逐行填，所以隐藏单产品的三个字段
  const createFields = [
    { prop: 'code', label: '计划号', span: 12, hidden: true },
    {
      prop: 'products',
      label: '产品',
      type: 'custom',
      required: true,
      span: 24,
      default: [],
      // 只影响详情「更多信息」的展示：products 是新增表单里的多选行，详情里显示这张计划的产品
      formatter: (row) => (productOf(row.productId) ? productLabel(row.productId) : '—')
    },
    { prop: 'productId', label: '产品', type: 'remote', source: 'mdmMaterial', span: 12, hidden: true },
    { prop: 'planQty', label: '计划数量', type: 'number', span: 12, hidden: true },
    { prop: 'deptId', label: '负责车间', type: 'dept', span: 12 },
    { prop: 'startDate', label: '计划开始日', type: 'date', required: true, span: 12 },
    { prop: 'endDate', label: '计划完成日', type: 'date', span: 12 },
    {
      prop: 'status',
      label: '状态',
      type: 'select',
      options: toOptions(STATUSES),
      default: '待下达',
      span: 12,
      tip: '状态按工单执行情况自动维护：计划下的工单全部「已完成 + 完全入库」时自动变「已完成」；入库被弃审会自动退回「已下达」。只有「已取消」是人工终态'
    },
    { prop: 'remark', label: '备注', type: 'textarea' }
  ]

  // 编辑表单保持单产品：一张计划只挂一个产品，改产品走原下拉
  const editFields = [
    { prop: 'code', label: '计划号', required: true, span: 12, placeholder: '如 JH-202611-01' },
    { prop: 'productId', label: '产品', type: 'remote', source: 'mdmMaterial', required: true, span: 12 },
    { prop: 'planQty', label: '计划数量', type: 'number', required: true, span: 12 },
    { prop: 'deptId', label: '负责车间', type: 'dept', span: 12 },
    { prop: 'startDate', label: '计划开始日', type: 'date', required: true, span: 12 },
    { prop: 'endDate', label: '计划完成日', type: 'date', span: 12 },
    {
      prop: 'status',
      label: '状态',
      type: 'select',
      options: toOptions(STATUSES),
      default: '待下达',
      span: 12,
      tip: '状态按工单执行情况自动维护：计划下的工单全部「已完成 + 完全入库」时自动变「已完成」；入库被弃审会自动退回「已下达」。只有「已取消」是人工终态'
    },
    { prop: 'remark', label: '备注', type: 'textarea' }
  ]

  // 通用 create 一次只能写一张计划；新增弹框允许多选产品，所以换成批量接口。
  const planApi = {
    ...makeCrudApi('mfgPlan'),
    create: (payload) => {
      const products = (payload.products || []).map((p) => ({
        productId: Number(p.productId),
        planQty: Number(p.planQty)
      }))
      return service({
        url: '/energy/mfgPlan/batchCreate',
        method: 'post',
        data: {
          products,
          startDate: payload.startDate,
          endDate: payload.endDate,
          deptId: payload.deptId || 0,
          status: payload.status,
          remark: payload.remark
        }
      })
    }
  }

  // 弹框打开前把产品行准备好：新增是空列表，编辑回填当前产品一行
  const prepareForm = async (form, isEdit) => {
    editing.value = isEdit
    bulkQty.value = null
    if (isEdit) {
      form.products = form.productId
        ? [{ productId: Number(form.productId), planQty: Number(form.planQty || 0) }]
        : []
    } else {
      form.products = []
      form.productId = ''
      form.planQty = 0
    }
    await ensureProducts()
  }

  // 表单校验之外的业务校验：每行产品都要有数量，且不能重复
  const validateBeforeSubmit = (form) => {
    if (editing.value) return true
    const rows = form.products || []
    if (!rows.length) {
      ElMessage.warning('请至少选择一个产品')
      return false
    }
    const seen = new Set()
    for (let i = 0; i < rows.length; i++) {
      const row = rows[i]
      if (!row.productId) {
        ElMessage.warning(`第 ${i + 1} 行没有选择产品`)
        return false
      }
      const id = Number(row.productId)
      if (seen.has(id)) {
        ElMessage.warning('产品重复，请删除重复行')
        return false
      }
      seen.add(id)
      if (!(Number(row.planQty) > 0)) {
        ElMessage.warning(`请填写「${productLabel(id)}」的计划数量`)
        return false
      }
    }
    return true
  }

  const openProductPicker = async (form) => {
    activeForm.value = form
    pickerKeyword.value = ''
    const current = form.products || []
    const categories = current.map((p) => productOf(p.productId)?.category).filter(Boolean)
    // 已选产品里如果有非成品，先看全部类别，否则打开弹框看不到已选项
    pickerCategory.value = categories.some((c) => c !== '成品') ? '' : '成品'
    await ensureProducts(true)
    if (!productPool.value.length) {
      ElMessage.warning('没有可选的产品，请先在「物料主数据」维护产品')
      return
    }
    pickerSelection.value = []
    pickerVisible.value = true
  }

  // 弹框完全展开后再回显已选产品，否则表格还没渲染出来拿不到 selection
  const syncPickerSelection = async () => {
    await nextTick()
    const table = pickerTableRef.value
    if (!table) return
    const current = activeForm.value?.products || []
    table.clearSelection()
    current.forEach((p) => {
      const row = productPool.value.find((m) => Number(m.ID) === Number(p.productId))
      if (row) table.toggleRowSelection(row, true)
    })
    pickerSelection.value = table.getSelectionRows() || []
  }

  const onPickerSelectionChange = (rows) => {
    pickerSelection.value = rows
  }

  const confirmProductPick = () => {
    const form = activeForm.value
    if (!form) return
    const existing = new Map((form.products || []).map((p) => [Number(p.productId), p]))
    const next = (pickerSelection.value || []).map(
      (row) => existing.get(Number(row.ID)) || { productId: Number(row.ID), planQty: 0 }
    )
    // 物料主数据里已删除的产品不会出现在弹框里，保留原行，避免静默丢数据
    ;(form.products || []).forEach((p) => {
      if (!productPool.value.some((m) => Number(m.ID) === Number(p.productId))) next.push(p)
    })
    form.products = next
    form.productId = next.length ? Number(next[0].productId) : ''
    pickerVisible.value = false
    pickerSelection.value = []
  }

  const removeProduct = (form, index) => {
    form.products.splice(index, 1)
    form.productId = form.products.length ? Number(form.products[0].productId) : ''
  }

  const applyBulkQty = (form) => {
    const value = Number(bulkQty.value)
    if (!(value > 0)) {
      ElMessage.warning('请先填写要应用的统一数量')
      return
    }
    ;(form.products || []).forEach((p) => {
      p.planQty = value
    })
  }

  // 生产计划：月度/周度排产的载体，下达后拆成工单进车间
  const config = computed(() => ({
    title: '生产计划',
    api: planApi,
    dialogWidth: '940px',
    actionWidth: 230,
    // 详情里有执行进度 + 关联工单表，弹窗放宽一些
    detailWidth: '980px',
    columns: [
      { prop: 'code', label: '计划号', width: 150 },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mdmMaterial', minWidth: 190 },
      { prop: 'planQty', label: '计划数量', width: 110, align: 'right' },
      { prop: 'startDate', label: '开始日', width: 110 },
      { prop: 'endDate', label: '完成日', width: 110 },
      { prop: 'deptId', label: '负责车间', type: 'dept', width: 130 },
      {
        prop: 'status',
        label: '状态',
        width: 100,
        tagMap: { 待下达: 'info', 已下达: 'primary', 已完成: 'success', 已取消: 'danger' }
      },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '计划号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES) },
      { prop: 'dateRange', label: '开始日', type: 'daterange' }
    ],
    fields: editing.value ? editFields : createFields,
    beforeSubmit: validateBeforeSubmit,
    onFormOpen: prepareForm
  }))

  // ---- 下达 ----

  const openRelease = async (row) => {
    busy.value = row.ID
    try {
      const res = await service({
        url: '/energy/mfgPlan/progress',
        method: 'get',
        params: { id: row.ID }
      })
      if (res.code !== 0) {
        ElMessage.warning(res.msg || '查询计划执行情况失败')
        return
      }
      const p = res.data || {}
      if (!p.canGenerate) {
        ElMessage.warning((p.blockReasons || ['该计划无法再下达']).join('；'))
        return
      }
      plan.value = row
      progress.value = p
      qty.value = Number(p.remainQty || 0)
      teamId.value = ''
      deviceId.value = ''
      deptId.value = row.deptId || ''

      // 只拉一次选项，之后复用缓存
      if (!teams.value.length) {
        const [t, d] = await Promise.all([loadOption('team'), loadOption('device')])
        teams.value = t || []
        // 生产设备优先选反应釜；没有分类的老设备也放进来，避免下拉是空的
        devices.value = (d || []).filter((x) => x.deviceClass === '反应釜' || !x.deviceClass)
      }
      if (!depts.value.length) {
        const res2 = await service({ url: '/energy/department/tree', method: 'get' })
        if (res2.code === 0) {
          const flat = []
          const walk = (nodes) =>
            (nodes || []).forEach((n) => {
              flat.push({ ID: n.ID, name: n.name })
              walk(n.children)
            })
          walk(res2.data.list)
          depts.value = flat
        }
      }
      visible.value = true
    } finally {
      busy.value = 0
    }
  }

  const doRelease = async () => {
    if (!teamId.value) {
      ElMessage.warning('请选择班组——班组决定批号的班次后缀')
      return
    }
    const remain = Number(progress.value?.remainQty || 0)
    if (!qty.value || Number(qty.value) <= 0) {
      ElMessage.warning('下达数量必须大于 0')
      return
    }
    if (Number(qty.value) > remain + 1e-9) {
      ElMessage.warning(`下达数量不能超过剩余可下达量 ${remain}`)
      return
    }
    submitting.value = true
    try {
      const res = await service({
        url: '/energy/mfgPlan/genOrders',
        method: 'post',
        data: {
          id: plan.value.ID,
          qty: Number(qty.value),
          teamId: teamId.value,
          deviceId: deviceId.value || 0,
          deptId: deptId.value || 0
        }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已生成工单')
        visible.value = false
        crudRef.value?.loadList?.()
      } else {
        ElMessage.error(res.msg || '下达失败')
      }
    } finally {
      submitting.value = false
    }
  }
</script>

<style scoped>
  .rule {
    margin-top: 6px;
    font-size: 12px;
    line-height: 1.8;
  }
  .rule code {
    background: var(--el-fill-color);
    padding: 1px 5px;
    border-radius: 3px;
    font-size: 12px;
  }
  .ro {
    color: var(--el-text-color-regular);
  }
  .plan-products-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  .plan-products-tip {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .plan-products-foot {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 8px;
  }
  .plan-products-count {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  /* 查看弹窗里的执行进度 / 关联工单 */
  .detail-related {
    margin-top: 14px;
  }
  .detail-related-title {
    margin: 14px 0 8px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
  .detail-related-title:first-child {
    margin-top: 0;
  }
</style>
