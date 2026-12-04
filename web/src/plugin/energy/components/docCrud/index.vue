<template>
  <div>
    <!-- 搜索区 -->
    <div v-if="searchFields.length" class="gva-search-box">
      <el-form :inline="true" :model="search" @keyup.enter="onSearch">
        <el-form-item v-for="f in searchFields" :key="f.prop" :label="f.label">
          <el-select
            v-if="f.type === 'select'"
            v-model="search[f.prop]"
            clearable
            placeholder="全部"
            style="width: 140px"
          >
            <el-option v-for="o in f.options || []" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
          <el-select
            v-else-if="f.type === 'supplier' || f.type === 'customer'"
            v-model="search[f.prop]"
            clearable
            filterable
            placeholder="全部"
            style="width: 200px"
          >
            <el-option
              v-for="o in options[f.type] || []"
              :key="o.ID"
              :label="o.name"
              :value="o.ID"
            />
          </el-select>
          <el-date-picker
            v-else-if="f.type === 'daterange'"
            v-model="search[f.prop]"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 250px"
          />
          <el-input
            v-else
            v-model="search[f.prop]"
            :placeholder="f.placeholder || '输入关键字'"
            clearable
            style="width: 180px"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSearch">查询</el-button>
          <el-button icon="refresh" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <!-- 列表 -->
    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="openCreate">新增{{ config.title }}</el-button>
        <slot name="toolbar" />
      </div>

      <el-table :data="list" border stripe size="small" v-loading="loading">
        <el-table-column prop="code" label="单据号" width="180" fixed />
        <el-table-column
          v-for="c in config.columns || []"
          :key="c.prop"
          :prop="c.prop"
          :label="c.label"
          :width="c.width"
          :min-width="c.minWidth"
          :align="c.align || 'left'"
        >
          <template #default="{ row }">
            <span v-if="c.type === 'supplier'">{{ supplierName(row[c.prop]) }}</span>
            <span v-else-if="c.type === 'customer'">{{ customerName(row[c.prop]) }}</span>
            <span v-else-if="c.type === 'material'">{{ materialName(row[c.prop]) }}</span>
            <span v-else-if="c.type === 'qty'">{{ fmt(row[c.prop], 4) }}</span>
            <el-tag v-else-if="c.prop === 'status'" size="small" :type="statusTag(row.status)">
              {{ row.status }}
            </el-tag>
            <span v-else>{{ row[c.prop] ?? '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag size="small" :type="statusTag(row.status)">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" :width="actionWidth" fixed="right">
          <template #default="{ row }">
            <!-- 查看按钮只受菜单按钮权限 view 控制：后端没给该菜单配 view / 没授权给当前角色就不显示 -->
            <el-button v-if="canView" link type="primary" @click="openDetail(row)">查看</el-button>
            <el-button
              v-if="row.status === '待审核'"
              link
              type="primary"
              @click="openEdit(row)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.status === '待审核'"
              link
              type="success"
              :loading="busy === row.ID"
              @click="onAudit(row)"
            >
              审核
            </el-button>
            <el-button
              v-if="row.status === '已审核'"
              link
              type="warning"
              :loading="busy === row.ID"
              @click="onUnaudit(row)"
            >
              弃审
            </el-button>
            <el-button
              v-if="config.pushApi"
              link
              type="primary"
              :loading="busy === row.ID"
              @click="onPush(row)"
            >
              {{ config.pushLabel || '下推' }}
            </el-button>
            <el-button
              v-if="row.status !== '已审核'"
              link
              type="danger"
              @click="onDelete(row)"
            >
              删除
            </el-button>
            <slot name="rowActions" :row="row" />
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
          @current-change="loadList"
          @size-change="loadList"
        />
      </div>
    </div>

    <!-- 单据弹窗：表头 + 明细 -->
    <el-dialog
      v-model="dialogVisible"
      :title="dialogTitle"
      :width="config.dialogWidth || '1180px'"
      top="4vh"
      :close-on-click-modal="false"
    >
      <el-form ref="formRef" :model="header" :rules="rules" label-width="100px">
        <el-row :gutter="16">
          <el-col v-for="f in config.headerFields || []" :key="f.prop" :span="f.span || 8">
            <el-form-item :label="f.label" :prop="f.prop">
              <el-input-number
                v-if="f.type === 'number'"
                v-model="header[f.prop]"
                :min="0"
                :precision="f.precision ?? 2"
                controls-position="right"
                style="width: 100%"
              />
              <el-select
                v-else-if="f.type === 'supplier'"
                v-model="header[f.prop]"
                filterable
                clearable
                placeholder="请选择"
                style="width: 100%"
              >
                <el-option v-for="o in options.supplier" :key="o.ID" :label="o.name" :value="o.ID" />
              </el-select>
              <el-select
                v-else-if="f.type === 'customer'"
                v-model="header[f.prop]"
                filterable
                clearable
                placeholder="请选择"
                style="width: 100%"
              >
                <el-option v-for="o in options.customer" :key="o.ID" :label="o.name" :value="o.ID" />
              </el-select>
              <el-select
                v-else-if="f.type === 'order'"
                v-model="header[f.prop]"
                filterable
                clearable
                placeholder="可选：关联生产订单"
                style="width: 100%"
                @change="() => onOrderChange(f)"
              >
                <el-option
                  v-for="o in options.mfgWorkOrder"
                  :key="o.ID"
                  :label="`${o.code}${o.batchNo ? ' / ' + o.batchNo : ''}`"
                  :value="o.ID"
                />
              </el-select>
              <el-date-picker
                v-else-if="f.type === 'date'"
                v-model="header[f.prop]"
                type="date"
                value-format="YYYY-MM-DD"
                placeholder="选择日期"
                style="width: 100%"
              />
              <el-select
                v-else-if="f.type === 'select'"
                v-model="header[f.prop]"
                clearable
                placeholder="请选择"
                style="width: 100%"
              >
                <el-option v-for="o in f.options || []" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
              <el-input
                v-else
                v-model="header[f.prop]"
                :placeholder="f.placeholder || ''"
                :disabled="f.disabled"
                clearable
              />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>

      <!-- 明细行编辑 -->
      <div class="line-bar">
        <span class="line-title">明细</span>
        <el-button size="small" type="primary" plain @click="addLine">加一行</el-button>
        <span v-if="config.lineSummary" class="line-sum">
          合计数量 <b>{{ fmt(sumQty, 4) }}</b>
          <template v-if="sumAmount"> / 金额 <b>{{ fmt(sumAmount, 2) }}</b></template>
        </span>
      </div>

      <el-table :data="lines" border size="small" max-height="420">
        <el-table-column type="index" width="46" align="center" />
        <el-table-column
          v-for="f in editLineFields"
          :key="f.prop"
          :label="f.label"
          :width="f.width"
          :min-width="f.minWidth"
        >
          <template #default="{ row }">
            <el-select
              v-if="f.type === 'material'"
              v-model="row[f.prop]"
              filterable
              clearable
              size="small"
              placeholder="选择物料"
              style="width: 100%"
              @change="() => onMaterialChange(row)"
            >
              <el-option
                v-for="o in materialOptions(f, row)"
                :key="o.ID"
                :label="`${o.code} ${o.name}`"
                :value="o.ID"
              />
            </el-select>
            <el-select
              v-else-if="f.type === 'warehouse'"
              v-model="row[f.prop]"
              clearable
              size="small"
              placeholder="仓库"
              style="width: 100%"
              @change="() => onWarehouseChange(row)"
            >
              <el-option v-for="o in options.warehouse" :key="o.ID" :label="o.name" :value="o.ID" />
            </el-select>
            <el-select
              v-else-if="f.type === 'location'"
              v-model="row[f.prop]"
              clearable
              size="small"
              placeholder="仓位"
              style="width: 100%"
            >
              <el-option
                v-for="o in locationOptions(row)"
                :key="o.ID"
                :label="o.name"
                :value="o.ID"
              />
            </el-select>
            <el-input-number
              v-else-if="f.type === 'number'"
              v-model="row[f.prop]"
              :min="0"
              :precision="f.precision ?? 4"
              :controls="false"
              :disabled="f.readonly"
              size="small"
              style="width: 100%"
            />
            <span v-else-if="f.type === 'text'">{{ row[f.prop] ?? '—' }}</span>
            <el-input
              v-else
              v-model="row[f.prop]"
              size="small"
              :placeholder="f.placeholder || ''"
              clearable
            />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="60" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="removeLine($index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">
          {{ currentId ? '保存' : '创建' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 查看弹窗：只读表头 + 明细，数据走现有的 /find 接口（和编辑同一份），
         没有任何输入框/保存/审核入口，不会触发写操作。
         页面可以用 #detailExtra="{ row, header, lines }" 补充自己的内容。 -->
    <el-dialog
      v-model="detailVisible"
      :title="detailTitle"
      :width="config.detailWidth || '1180px'"
      top="4vh"
    >
      <div v-loading="detailLoading">
        <el-descriptions :column="3" border size="small">
          <template #title>单据信息</template>
          <el-descriptions-item label="单据号">{{ detailRow?.code || '—' }}</el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag size="small" :type="statusTag(detailRow?.status)">
              {{ detailRow?.status || '—' }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item
            v-for="f in config.headerFields || []"
            :key="f.prop"
            :label="f.label"
            :span="headerSpan(f)"
          >
            <span class="detail-text">{{ headerText(f) }}</span>
          </el-descriptions-item>
        </el-descriptions>

        <div class="line-bar">
          <span class="line-title">明细</span>
          <span v-if="config.lineSummary" class="line-sum">
            合计数量 <b>{{ fmt(detailSumQty, 4) }}</b>
            <template v-if="detailSumAmount"> / 金额 <b>{{ fmt(detailSumAmount, 2) }}</b></template>
          </span>
        </div>

        <el-table :data="detailLines" border size="small" max-height="420">
          <el-table-column type="index" width="46" align="center" />
          <el-table-column
            v-for="f in config.lineFields || []"
            :key="f.prop"
            :label="f.label"
            :width="f.width"
            :min-width="f.minWidth"
          >
            <template #default="{ row }">
              <span class="detail-text">{{ lineText(f, row) }}</span>
            </template>
          </el-table-column>
        </el-table>

        <slot name="detailExtra" :row="detailRow" :header="detailHeader" :lines="detailLines" />
      </div>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { useRoute } from 'vue-router'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import service from '@/utils/request'
  import { useBtnAuth } from '@/utils/btnAuth'
  import { loadOption } from '@/plugin/energy/components/options'

  // 通用单据组件：表头 + 明细行 + 单据号 + 审核/弃审 + 下推。
  //
  // 采购、生产、销售共 12 种单据结构完全一样，所以页面只需要写配置，
  // 交互逻辑全在这里。改一次审核流程，12 张单据一起生效。

  const props = defineProps({
    config: { type: Object, required: true }
  })

  // 从别的页面跳过来时，URL 上可能带着工单号（工单页的「领料/入库」按钮）。
  // 这里把它填进搜索条件，并直接打开新建弹窗预填好工单——省得用户再找一遍。
  const route = useRoute()

  const loading = ref(false)
  const submitting = ref(false)
  const busy = ref(0)
  const list = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)

  const dialogVisible = ref(false)
  const formRef = ref(null)
  const header = reactive({})
  const lines = ref([])
  const currentId = ref(0)

  const options = reactive({
    supplier: [],
    customer: [],
    warehouse: [],
    location: [],
    material: [],
    materialRaw: [],
    materialProduct: [],
    mfgWorkOrder: []
  })

  const searchFields = computed(() => props.config.searchFields || [])
  const search = reactive({})

  // 编辑弹窗的明细列：带 editHidden 的字段不显示，但仍参与回显和保存。
  // 仓库/仓位/库存/原料批号这类由工单自动带出的字段，编辑时不需要人工改，
  // 直接从配置里删掉又会在保存时丢掉原值（后端要求仓库/仓位必填），所以只隐藏。
  // 新增时仍然全部显示：第一次开单要选来源仓库/仓位和原料批号。
  const editLineFields = computed(() => {
    const fields = props.config.lineFields || []
    return currentId.value ? fields.filter((f) => !f.editHidden) : fields
  })

  const base = computed(() => props.config.path)
  // 按钮权限：后端按角色把该菜单已授权的按钮挂到路由 meta.btns（形如 { view: 1000 }）。
  // 只有后端给该菜单配了 view 按钮并授权给当前角色，「查看」才会出现。
  const btnAuth = useBtnAuth()
  const canView = computed(() => props.config.view !== false && !!btnAuth?.view)
  // 操作列多一个按钮要留位置，否则 6 个按钮会挤成两行
  const actionWidth = computed(() => (props.config.actionWidth || 300) + (canView.value ? 48 : 0))

  const dialogTitle = computed(() =>
    currentId.value ? `编辑${props.config.title}` : `新增${props.config.title}`
  )

  // ---- 选项加载 ----
  const needOption = (type) => {
    const inHeader = (props.config.headerFields || []).some((f) => f.type === type)
    const inSearch = searchFields.value.some((f) => f.type === type)
    const inLine = (props.config.lineFields || []).some((f) => f.type === type)
    return inHeader || inSearch || inLine
  }

  const loadAllOptions = async () => {
    const tasks = []
    if (needOption('supplier')) tasks.push(loadOption('supplier').then((v) => (options.supplier = v)))
    if (needOption('customer')) tasks.push(loadOption('customer').then((v) => (options.customer = v)))
    if (needOption('warehouse')) tasks.push(loadOption('warehouse').then((v) => (options.warehouse = v)))
    if (needOption('location')) tasks.push(loadOption('location').then((v) => (options.location = v)))
    if (needOption('material')) tasks.push(loadOption('material').then((v) => (options.material = v)))
    if (needOption('order')) {
      tasks.push(loadOption('mfgWorkOrder').then((v) => (options.mfgWorkOrder = v)))
    }
    // 明细里的物料可能限定类别（投料只要原料，入库只要成品）
    const matField = (props.config.lineFields || []).find((f) => f.type === 'material')
    if (matField?.category === '原料') {
      tasks.push(loadOption('materialRaw').then((v) => (options.materialRaw = v)))
    } else if (matField?.category === '成品') {
      tasks.push(loadOption('materialProduct').then((v) => (options.materialProduct = v)))
    }
    await Promise.all(tasks)
  }

  const materialOptions = (f, row) => {
    let pool = options.material
    if (f.category === '原料' && options.materialRaw.length) pool = options.materialRaw
    else if (f.category === '成品' && options.materialProduct.length) pool = options.materialProduct
    // 已选物料可能不在类别池里（配方里混了别的类别，比如副产品罐存料），
    // 不补进去 select 只会显示一个 ID
    if (row?.materialId && !pool.some((m) => m.ID === row.materialId)) {
      const own = options.material.find((m) => m.ID === row.materialId)
      if (own) return [...pool, own]
    }
    return pool
  }

  // 仓位按行里的仓库过滤：选了仓库只显示该仓库下的罐/货架
  const locationOptions = (row) => {
    if (!row.warehouseId) return options.location
    return options.location.filter((l) => l.warehouseId === row.warehouseId)
  }

  const supplierName = (id) => options.supplier.find((s) => s.ID === id)?.name || '—'
  const customerName = (id) => options.customer.find((s) => s.ID === id)?.name || '—'
  const materialName = (id) => {
    const m = options.material.find((x) => x.ID === id)
    return m ? `${m.code} ${m.name}` : '—'
  }

  // 选中物料后自动带出单位、类别、规格。
  // 明细表里没有类别/规格/单位这三项（它们是物料主数据的属性，不是单据数据），
  // 所以编辑回显和选料都要按 materialId 现查一次，否则弹窗只显示「—」。
  const fillFromMaterial = (row, overwrite = false) => {
    if (!row?.materialId) return
    const pool = [...options.material, ...options.materialRaw, ...options.materialProduct]
    const m = pool.find((x) => x.ID === row.materialId)
    if (!m) return
    const has = (prop) => (props.config.lineFields || []).some((f) => f.prop === prop)
    if (has('unit') && !row.unit) row.unit = m.unit
    if (has('category') && (overwrite || !row.category)) row.category = m.category
    if (has('spec') && (overwrite || !row.spec)) row.spec = m.spec
  }

  const onMaterialChange = (row) => fillFromMaterial(row, true)

  // 换仓库时清掉仓位，否则会留下不属于新仓库的仓位
  const onWarehouseChange = (row) => {
    row.locationId = 0
  }

  // ---- 列表 ----
  const buildParams = () => {
    const p = { page: page.value, pageSize: pageSize.value }
    Object.entries(search).forEach(([k, v]) => {
      if (v === '' || v === null || v === undefined) return
      if (Array.isArray(v)) {
        if (v.length === 2) {
          p.startDate = v[0]
          p.endDate = v[1]
        }
        return
      }
      p[k] = v
    })
    return p
  }

  const loadList = async () => {
    loading.value = true
    try {
      const res = await service({ url: `/energy/${base.value}/list`, method: 'get', params: buildParams() })
      if (res.code === 0) {
        list.value = res.data.list || []
        total.value = res.data.total || 0
      } else {
        ElMessage.error(res.msg || '获取失败')
      }
    } finally {
      loading.value = false
    }
  }

  const onSearch = () => {
    page.value = 1
    loadList()
  }

  const onReset = () => {
    Object.keys(search).forEach((k) => delete search[k])
    page.value = 1
    loadList()
  }

  // ---- 新建 / 编辑 ----
  const blankLine = () => {
    const l = {}
    ;(props.config.lineFields || []).forEach((f) => {
      if (f.type === 'number') l[f.prop] = f.default ?? 0
      else if (f.default !== undefined) l[f.prop] = f.default
      else l[f.prop] = f.type === 'material' || f.type === 'warehouse' || f.type === 'location' ? 0 : ''
    })
    return l
  }

  const addLine = () => lines.value.push(blankLine())
  const removeLine = (i) => lines.value.splice(i, 1)

  const openCreate = () => {
    currentId.value = 0
    Object.keys(header).forEach((k) => delete header[k])
    ;(props.config.headerFields || []).forEach((f) => {
      if (f.default !== undefined) header[f.prop] = f.default
      else if (f.type === 'number') header[f.prop] = 0
      else header[f.prop] = ''
    })
    // 日期字段默认今天，省得每次手选
    ;(props.config.headerFields || []).forEach((f) => {
      if (f.type === 'date' && !header[f.prop]) header[f.prop] = today()
    })
    lines.value = [blankLine()]
    dialogVisible.value = true
  }

  const openEdit = async (row) => {
    currentId.value = row.ID
    const res = await service({
      url: `/energy/${base.value}/find`,
      method: 'get',
      params: { ID: row.ID }
    })
    if (res.code !== 0) {
      ElMessage.error(res.msg || '查询失败')
      return
    }
    const h = res.data.reData || {}
    Object.keys(header).forEach((k) => delete header[k])
    ;(props.config.headerFields || []).forEach((f) => {
      header[f.prop] = h[f.prop] ?? ''
    })
    // 后端的明细字段名可能和前端配置不同（order_id → orderId），
    // 用 lineFields 的 prop 直接取值，取不到给默认值
    const src = res.data.lines || []
    lines.value = src.length
      ? src.map((l) => {
          const o = {}
          ;(props.config.lineFields || []).forEach((f) => {
            o[f.prop] = l[f.prop] ?? (f.type === 'number' ? 0 : '')
          })
          fillFromMaterial(o)
          return o
        })
      : [blankLine()]
    dialogVisible.value = true
  }

  // ---- 查看（只读详情） ----
  const detailVisible = ref(false)
  const detailLoading = ref(false)
  const detailRow = ref(null)
  const detailHeader = reactive({})
  const detailLines = ref([])
  const detailTitle = computed(() => `查看${props.config.title || '单据'}`)

  // 打开查看：走现有的 /find 只读接口，把表头 + 明细装到详情专用的状态里，
  // 不碰编辑用的 header/lines/currentId，避免影响正在编辑的内容。
  const openDetail = async (row) => {
    detailRow.value = row
    Object.keys(detailHeader).forEach((k) => delete detailHeader[k])
    detailLines.value = []
    detailVisible.value = true
    detailLoading.value = true
    try {
      const res = await service({
        url: `/energy/${base.value}/find`,
        method: 'get',
        params: { ID: row.ID }
      })
      if (res.code !== 0) {
        ElMessage.error(res.msg || '查询失败')
        return
      }
      const h = res.data.reData || {}
      ;(props.config.headerFields || []).forEach((f) => {
        detailHeader[f.prop] = h[f.prop] ?? ''
      })
      detailLines.value = (res.data.lines || []).map((l) => {
        const o = {}
        ;(props.config.lineFields || []).forEach((f) => {
          o[f.prop] = l[f.prop] ?? ''
        })
        fillFromMaterial(o)
        return o
      })
    } finally {
      detailLoading.value = false
    }
  }

  // 详情里的表头字段：把 id 类字段翻成名称，和列表/下拉保持同一口径
  const headerSpan = (f) => Math.min(3, Math.max(1, Math.round((f.span || 8) / 8)))
  const orderName = (id) => {
    const o = options.mfgWorkOrder.find((x) => x.ID === id)
    return o ? `${o.code}${o.batchNo ? ' / ' + o.batchNo : ''}` : '—'
  }
  const warehouseName = (id) => options.warehouse.find((x) => x.ID === id)?.name || '—'
  const locationName = (id) => options.location.find((x) => x.ID === id)?.name || '—'

  const headerText = (f) => {
    const v = detailHeader[f.prop]
    if (f.type === 'supplier') return supplierName(v)
    if (f.type === 'customer') return customerName(v)
    if (f.type === 'order') return orderName(v)
    if (f.type === 'number') return fmt(v, f.precision ?? 2)
    if (f.type === 'select') {
      const hit = (f.options || []).find(
        (o) => o.value === v || String(o.value) === String(v)
      )
      if (hit) return hit.label
    }
    return v === null || v === undefined || v === '' ? '—' : v
  }

  // 明细只读文本：物料/仓库/仓位转名称，数量按配置精度显示
  const lineText = (f, row) => {
    const v = row?.[f.prop]
    if (f.type === 'material') return materialName(v)
    if (f.type === 'warehouse') return warehouseName(v)
    if (f.type === 'location') return locationName(v)
    if (f.type === 'number') return fmt(v, f.precision ?? 4)
    return v === null || v === undefined || v === '' ? '—' : v
  }

  const today = () => {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }

  // ---- 合计 ----
  const sumQty = computed(() => {
    const field = (props.config.lineFields || []).find((f) => f.sumQty)
    if (!field) return 0
    return lines.value.reduce((s, l) => s + Number(l[field.prop] || 0), 0)
  })

  const sumAmount = computed(() => {
    const qtyF = (props.config.lineFields || []).find((f) => f.sumQty)
    const priceF = (props.config.lineFields || []).find((f) => f.sumPrice)
    if (!qtyF || !priceF) return 0
    return lines.value.reduce(
      (s, l) => s + Number(l[qtyF.prop] || 0) * Number(l[priceF.prop] || 0),
      0
    )
  })

  // 查看弹窗的合计：口径与编辑弹窗一致，只是数据源换成只读明细
  const detailSumQty = computed(() => {
    const field = (props.config.lineFields || []).find((f) => f.sumQty)
    if (!field) return 0
    return detailLines.value.reduce((s, l) => s + Number(l[field.prop] || 0), 0)
  })

  const detailSumAmount = computed(() => {
    const qtyF = (props.config.lineFields || []).find((f) => f.sumQty)
    const priceF = (props.config.lineFields || []).find((f) => f.sumPrice)
    if (!qtyF || !priceF) return 0
    return detailLines.value.reduce(
      (s, l) => s + Number(l[qtyF.prop] || 0) * Number(l[priceF.prop] || 0),
      0
    )
  })

  // ---- 按工单带出表头与明细 ----
  // 领料单、投料单共用这个接口：一次拿回工单信息 + 按配方展开的原料行，
  // 各页面用自己的 orderPrefill 映射成本页字段（两者表头/明细字段名不同）。
  const prefillFromOrder = async (orderId) => {
    const map = props.config.orderPrefill
    if (!map || !orderId) return
    const res = await service({
      url: props.config.prefillApi || '/energy/mfgWorkOrder/feedLines',
      method: 'get',
      params: { orderId }
    })
    if (res.code !== 0) {
      ElMessage.warning(res.msg || '按工单带出失败')
      return
    }
    const mapped = map(res.data)
    Object.assign(header, mapped.header || {})
    lines.value = mapped.lines || []
  }

  const onOrderChange = (f) => {
    if (props.config.orderPrefill) prefillFromOrder(header[f.prop])
  }

  // ---- 提交 ----
  const rules = computed(() => {
    const r = {}
    ;(props.config.headerFields || []).forEach((f) => {
      if (f.required) r[f.prop] = [{ required: true, message: `请填写${f.label}`, trigger: 'blur' }]
    })
    return r
  })

  const submit = () => {
    formRef.value?.validate(async (valid) => {
      if (!valid) return
      if (!lines.value.length) {
        ElMessage.warning('请至少添加一行明细')
        return
      }
      submitting.value = true
      try {
        const payload = { header: { ...header }, lines: lines.value }
        const url = currentId.value
          ? `/energy/${base.value}/update?ID=${currentId.value}`
          : `/energy/${base.value}/create`
        const res = await service({
          url,
          method: currentId.value ? 'put' : 'post',
          data: payload
        })
        if (res.code === 0) {
          ElMessage.success(res.msg || '保存成功')
          dialogVisible.value = false
          loadList()
        } else {
          ElMessage.error(res.msg || '保存失败')
        }
      } finally {
        submitting.value = false
      }
    })
  }

  // ---- 审核 / 弃审 / 删除 / 下推 ----
  const statusTag = (s) => ({ 待审核: 'info', 已审核: 'success', 已作废: 'danger' })[s] || 'info'

  const onAudit = async (row) => {
    busy.value = row.ID
    try {
      const res = await service({
        url: `/energy/${base.value}/audit?ID=${row.ID}`,
        method: 'post'
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '审核成功')
        loadList()
      } else {
        ElMessage.error(res.msg || '审核失败')
      }
    } finally {
      busy.value = 0
    }
  }

  const onUnaudit = async (row) => {
    try {
      await ElMessageBox.confirm(
        '弃审会把已经过账的库存冲回。如果这批货已经被领用或卖出，弃审会失败。',
        '确认弃审',
        { type: 'warning', confirmButtonText: '弃审' }
      )
    } catch {
      return
    }
    busy.value = row.ID
    try {
      const res = await service({
        url: `/energy/${base.value}/unaudit?ID=${row.ID}`,
        method: 'post'
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '弃审成功')
        loadList()
      } else {
        ElMessage.error(res.msg || '弃审失败')
      }
    } finally {
      busy.value = 0
    }
  }

  const onDelete = async (row) => {
    try {
      await ElMessageBox.confirm(`确认删除单据 ${row.code}？`, '确认删除', { type: 'warning' })
    } catch {
      return
    }
    const res = await service({
      url: `/energy/${base.value}/delete?ID=${row.ID}`,
      method: 'delete'
    })
    if (res.code === 0) {
      ElMessage.success('删除成功')
      loadList()
    } else {
      ElMessage.error(res.msg || '删除失败')
    }
  }

  const onPush = async (row) => {
    try {
      await ElMessageBox.confirm(props.config.pushConfirm || '确认向下推单？', '下推', {
        type: 'info'
      })
    } catch {
      return
    }
    busy.value = row.ID
    try {
      const res = await service({
        url: `/energy/${props.config.pushApi}`,
        method: 'post',
        data: { id: row.ID }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '下推成功')
        loadList()
      } else {
        ElMessage.error(res.msg || '下推失败')
      }
    } finally {
      busy.value = 0
    }
  }

  const fmt = (v, d = 2) => {
    if (v === null || v === undefined || v === '') return '—'
    return Number(v).toFixed(d)
  }

  // 把 URL 上的预填参数写进表单/搜索
  const applyPrefill = () => {
    const prefill = props.config.prefill
    if (!prefill) return false
    let hit = false
    Object.entries(prefill).forEach(([formProp, queryKey]) => {
      const v = route.query[queryKey]
      if (v === undefined || v === '') return
      header[formProp] = Number(v) || v
      hit = true
    })
    if (hit) search.orderId = Number(route.query[prefill.orderId] || 0) || undefined
    return hit
  }

  onMounted(async () => {
    await loadAllOptions()
    await loadList()
    const prefill = props.config.prefill
    if (!prefill || !Object.values(prefill).some((k) => route.query[k])) return
    // 从工单页跳过来：开单后把工单号、批号和按配方展开的明细填好
    openCreate()
    applyPrefill()
    await prefillFromOrder(header.orderId)
  })

  defineExpose({ loadList, reload: loadList, openDetail })
</script>

<style scoped>
  .line-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 14px 0 8px;
  }
  .line-title {
    font-weight: 600;
    font-size: 14px;
  }
  .line-sum {
    margin-left: auto;
    font-size: 13px;
    color: var(--el-text-color-regular);
  }
  .line-sum b {
    color: var(--el-text-color-primary);
    font-variant-numeric: tabular-nums;
  }
  /* 查看弹窗里的长文本（备注/原因等）保留换行 */
  .detail-text {
    white-space: pre-wrap;
    word-break: break-word;
  }
</style>
