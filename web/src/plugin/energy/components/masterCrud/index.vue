<template>
  <div>
    <!-- 搜索区 -->
    <div v-if="searchFields.length" class="gva-search-box">
      <el-form :inline="true" :model="search" @keyup.enter="onSearch">
        <el-form-item v-for="f in searchFields" :key="f.prop" :label="f.label">
          <el-select
            v-if="f.type === 'select' || f.type === 'area'"
            v-model="search[f.prop]"
            clearable
            :placeholder="'全部'"
            style="width: 160px"
          >
            <el-option
              v-for="o in f.type === 'area' ? areaOptions.map(toOpt) : f.options || []"
              :key="o.value"
              :label="o.label"
              :value="o.value"
            />
          </el-select>
          <el-tree-select
            v-else-if="f.type === 'dept'"
            v-model="search[f.prop]"
            :data="deptOptions"
            :props="{ label: 'name', children: 'children' }"
            node-key="ID"
            check-strictly
            clearable
            :placeholder="'全部'"
            style="width: 180px"
          />
          <el-date-picker
            v-else-if="f.type === 'daterange'"
            v-model="search[f.prop]"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            style="width: 250px"
          />
          <el-select
            v-else-if="f.type === 'remote'"
            v-model="search[f.prop]"
            clearable
            filterable
            placeholder="全部"
            style="width: 190px"
          >
            <el-option
              v-for="o in (remoteOptions[f.source] || []).map((r) => ({ label: SOURCES[f.source].label(r), value: r.ID }))"
              :key="o.value"
              :label="o.label"
              :value="o.value"
            />
          </el-select>
          <el-input v-else v-model="search[f.prop]" :placeholder="f.placeholder || '输入关键字'" clearable style="width: 180px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSearch">查询</el-button>
          <el-button icon="refresh" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <!-- 列表区 -->
    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="openCreate">{{ config.title }}</el-button>
        <el-button v-if="config.batch !== false" icon="delete" @click="onDeleteSelected">批量删除</el-button>
        <MasterExcel
          v-if="config.excel"
          :config="config.excel"
          :filters="appliedFilters"
          :export-disabled="loading"
          @imported="onImported"
        />
      </div>

      <el-table
        v-loading="loading"
        :data="tableData"
        row-key="ID"
        border
        @selection-change="onSelectionChange"
      >
        <el-table-column v-if="config.batch !== false" type="selection" width="46" />
        <el-table-column
          v-for="col in config.columns"
          :key="col.prop"
          :prop="col.prop"
          :label="col.label"
          :width="col.width"
          :min-width="col.minWidth || 120"
          :align="col.align || 'left'"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <el-tag v-if="col.tagMap" :type="col.tagMap[row[col.prop]] || 'info'" size="small">
              {{ row[col.prop] || '—' }}
            </el-tag>
            <span v-else-if="col.formatter">{{ col.formatter(row) }}</span>
            <span v-else-if="col.type === 'dept'">{{ deptMap[row[col.prop]] || '—' }}</span>
            <span v-else-if="col.type === 'area'">{{ areaMap[row[col.prop]] || '—' }}</span>
            <span v-else-if="col.type === 'device'">{{ deviceMap[row[col.prop]] || '—' }}</span>
            <!-- 设备类型不在业务表里，按 deviceId 从设备台账反查 -->
            <span v-else-if="col.type === 'deviceType'">{{ deviceTypeMap[row.deviceId] || '—' }}</span>
            <span v-else-if="col.type === 'remote'">{{ remoteLabel(col.source, row[col.prop]) || '—' }}</span>
            <span v-else>{{ display(row, col.prop) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" :width="actionWidth" fixed="right">
          <template #default="{ row }">
            <!-- 查看按钮只受菜单按钮权限 view 控制：只有后端给该菜单配了 view 并授权给当前角色才出现，
                 没有授权的页面不会因为用了这个组件就多出按钮；页面也可写 config.view === false 关掉 -->
            <el-button v-if="canView" link type="primary" @click="openDetail(row)">查看</el-button>
            <el-button v-if="config.edit !== false" link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button v-if="config.delete !== false" link type="danger" @click="onDelete(row)">删除</el-button>
            <slot name="rowActions" :row="row" />
          </template>
        </el-table-column>
      </el-table>

      <div class="gva-pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50, 100]"
          layout="total, sizes, prev, pager, next, jumper"
          @current-change="loadList"
          @size-change="loadList"
        />
      </div>
    </div>

    <!-- 表单弹窗 -->
    <el-dialog v-model="dialogVisible" :title="dialogTitle" :width="config.dialogWidth || '620px'">
      <el-form ref="formRef" :model="form" :rules="rules" :label-width="config.labelWidth || '110px'">
        <el-row :gutter="16">
          <el-col v-for="f in resolvedFields" v-show="!f.hidden" :key="f.prop" :span="f.span || 24">
            <el-form-item :label="f.label" :prop="f.prop">
              <!-- 字段说明：标签后挂一个小问号，鼠标悬停看解释。
                   用 span 而不是图标，省一次 element-plus 图标导入。 -->
              <template v-if="f.tip" #label>
                <span>{{ f.label }}</span>
                <el-tooltip :content="f.tip" placement="top">
                  <span class="field-tip-icon">?</span>
                </el-tooltip>
              </template>
              <!-- 自定义字段：页面用 #field-<prop> 插槽接管这块表单项。
                   典型场景是「产品」这种需要弹框多选的字段，下拉框放不下。 -->
              <slot v-if="f.type === 'custom'" :name="`field-${f.prop}`" :form="form" :field="f" />
              <!-- f.nullable：可空数值（如维保费用）。没填就提交 null，填 0 就保存 0，
                   不能笼统当成 0，否则「没填」和「0 元」在列表里分不开。 -->
              <el-input-number
                v-else-if="f.type === 'number'"
                v-model="form[f.prop]"
                :min="f.min ?? 0"
                :precision="f.precision ?? 2"
                :step="f.step || 1"
                :value-on-clear="f.nullable ? null : 0"
                controls-position="right"
                style="width: 100%"
              />
              <el-select
                v-else-if="f.type === 'select'"
                v-model="form[f.prop]"
                :placeholder="f.placeholder || '请选择'"
                :multiple="f.multiple"
                filterable
                :allow-create="!!f.allowCreate"
                default-first-option
                clearable
                style="width: 100%"
                @change="() => onRemoteChange(f)"
              >
                <el-option v-for="o in f.options || []" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
              <el-tree-select
                v-else-if="f.type === 'dept'"
                v-model="form[f.prop]"
                :data="deptOptions"
                :props="{ label: 'name', children: 'children' }"
                node-key="ID"
                check-strictly
                clearable
                :placeholder="f.placeholder || '请选择'"
                style="width: 100%"
              />
              <el-select
                v-else-if="f.type === 'remote'"
                v-model="form[f.prop]"
                :placeholder="f.placeholder || '请选择'"
                filterable
                :allow-create="!!f.allowCreate"
                default-first-option
                clearable
                style="width: 100%"
                @change="() => onRemoteChange(f)"
              >
                <el-option
                  v-for="o in remoteFormOptions(f.source)"
                  :key="o.ID"
                  :label="SOURCES[f.source]?.label(o) || o.name"
                  :value="o.ID"
                />
              </el-select>
              <el-switch v-else-if="f.type === 'switch'" v-model="form[f.prop]" />
              <el-date-picker
                v-else-if="f.type === 'date'"
                v-model="form[f.prop]"
                type="date"
                value-format="YYYY-MM-DD"
                :placeholder="f.placeholder || '选择日期'"
                style="width: 100%"
              />
              <el-input
                v-else-if="f.type === 'textarea'"
                v-model="form[f.prop]"
                type="textarea"
                :rows="3"
                :placeholder="f.placeholder || ''"
              />
              <el-input
                v-else
                v-model="form[f.prop]"
                :placeholder="f.placeholder || ''"
                :disabled="f.disabled"
                clearable
              />
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
      <!-- 页面可以往弹框里塞自己的内容，比如检验单下面的检验项明细表 -->
      <slot name="formExtra" :form="form" />
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">确定</el-button>
      </template>
    </el-dialog>

    <!-- 查看弹窗：纯只读，只有「关闭」。展示列表列 + 表单里多出来的字段，
         和列表共用 formatter/tagMap/dept/area/device/remote 的展示逻辑。
         页面可以用 #detailExtra="{ row }" 往下面塞自己的内容（如关联记录、子表）。 -->
    <el-dialog
      v-model="detailVisible"
      :title="detailTitle"
      :width="config.detailWidth || '760px'"
      top="6vh"
    >
      <div v-if="detailRow" class="detail-body">
        <el-descriptions :column="2" border>
          <template #title>基本信息</template>
          <el-descriptions-item v-for="col in detailColumns" :key="`c-${col.prop}`" :label="col.label">
            <el-tag v-if="col.tagMap" :type="col.tagMap[detailRow[col.prop]] || 'info'" size="small">
              {{ detailRow[col.prop] || '—' }}
            </el-tag>
            <span v-else class="detail-text">{{ detailValue(col) }}</span>
          </el-descriptions-item>
        </el-descriptions>
        <el-descriptions v-if="detailFields.length" class="detail-extra" :column="2" border>
          <template #title>更多信息</template>
          <el-descriptions-item
            v-for="f in detailFields"
            :key="`f-${f.prop}`"
            :label="f.label"
            :span="f.type === 'textarea' ? 2 : 1"
          >
            <el-tag v-if="f.tagMap" :type="f.tagMap[detailRow[f.prop]] || 'info'" size="small">
              {{ detailRow[f.prop] || '—' }}
            </el-tag>
            <span v-else class="detail-text">{{ detailValue(f) }}</span>
          </el-descriptions-item>
        </el-descriptions>
        <slot name="detailExtra" :row="detailRow" />
      </div>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { useRoute } from 'vue-router'
  import { departmentApi } from '@/plugin/energy/api/crud'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import service from '@/utils/request'
  import { useBtnAuth } from '@/utils/btnAuth'
  import MasterExcel from './MasterExcel.vue'

  const props = defineProps({
    config: { type: Object, required: true }
  })

  const route = useRoute()
  const crud = computed(() => props.config.api || makeCrudApi(props.config.path))

  // 按钮权限：后端按角色把该菜单已授权的按钮挂到路由 meta.btns 上（形如 { view: 1000 }）。
  // 只有 T1 判定「需要查看详情」且后端建了 view 按钮并授权的菜单，页面才会出现「查看」。
  const btnAuth = useBtnAuth()
  const canView = computed(() => props.config.view !== false && !!btnAuth?.view)
  // 多一个按钮要给它留位置，否则操作列会被挤成两行
  const actionWidth = computed(() => (props.config.actionWidth || 180) + (canView.value ? 48 : 0))

  const loading = ref(false)
  const submitting = ref(false)
  const dialogVisible = ref(false)
  const formRef = ref(null)
  const tableData = ref([])
  const appliedFilters = ref({})
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const selection = ref([])
  const currentId = ref(0)

  const searchFields = computed(() => props.config.searchFields || [])
  const search = reactive({})
  const form = reactive({})

  const deptTree = ref([])
  const areaOptions = ref([])
  const deviceOptions = ref([])

  // 远程下拉数据源登记表。页面里写 { type: 'remote', source: 'mfgProduct' } 即可，
  // 新增一种下拉只需在这里加一行，不用改组件其它地方。
  const SOURCES = {
    mdmWarehouse: { path: 'warehouse', label: (r) => r.name },
    mdmTeam: { path: 'team', label: (r) => `${r.code} ${r.name}` },
    mdmMaterial: { path: 'material', label: (r) => `${r.code} ${r.name}` },
    mdmSupplier: { path: 'supplier', label: (r) => r.name },
    mdmCustomer: { path: 'customer', label: (r) => r.name },
    // 计量单位：物料的基本单位等表单用；valueProp 一般配 'code'（单位编码），
    // 因为单据里存的是编码（TON），名称只用于显示。
    unit: {
      path: 'unit',
      label: (r) => (r.groupName || r.groupCode ? `${r.name}（${r.groupName || r.groupCode}）` : r.name)
    },
    mfgProduct: { path: 'mfgProduct', label: (r) => `${r.code} ${r.name}` },
    mfgPlan: { path: 'mfgPlan', label: (r) => `${r.code}（${r.status || ''}）` },
    // 配方/工艺：工单编辑时用；缺这两个源会退化成显示数字 ID，且下拉为空
    bom: { path: 'bom', label: (r) => `${r.code} ${r.name}` },
    route: { path: 'route', label: (r) => `${r.code} ${r.name}` },
    mfgWorkOrder: {
      path: 'mfgWorkOrder',
      // 报工数/计划数与首页「生产工单进度」同一口径：doneQty 由报工累计
      label: (r) => `${r.code} 报工${Number(r.doneQty || 0)}/${Number(r.planQty || 0)}（${r.status || ''}）`
    },
    // 批次号不是一张表，统一从接口取（生产批号 + 采购入库批号）
    qaBatch: {
      load: () => service({ url: '/energy/qa/batchOptions', method: 'get' }),
      label: (r) => r.name
    },
    // 检验单的关联单据：来料←采购订单，过程←报工单
    qaPurOrder: {
      load: () => service({ url: '/energy/qa/purchaseOptions', method: 'get' }),
      label: (r) => `${r.code} ${r.supplierName || ''} ${r.orderDate || ''}`.trim()
    },
    qaReport: {
      load: () => service({ url: '/energy/qa/reportOptions', method: 'get' }),
      label: (r) => `${r.reportDate || ''} ${r.orderCode || ''} 合格${Number(r.goodQty || 0)}`
    },
    devMaintainPlan: { path: 'devMaintainPlan', label: (r) => `${r.code} ${r.name}` }
  }
  const remoteOptions = ref({})

  const deptOptions = computed(() => [{ ID: 0, name: '— 不限 —', children: deptTree.value }])

  // 列表里只存了 id，展示时需要 id → 名称。三张表都一次性拉全，行数不大。
  const toMap = (list) => list.reduce((m, r) => ({ ...m, [r.ID]: r.name }), {})
  const deptMap = computed(() => {
    const m = {}
    const walk = (nodes) =>
      (nodes || []).forEach((n) => {
        m[n.ID] = n.name
        walk(n.children)
      })
    walk(deptTree.value)
    return m
  })
  const areaMap = computed(() => toMap(areaOptions.value))
  const deviceMap = computed(() => toMap(deviceOptions.value))
  // 设备类型是设备台账的字段：列表列写 { type: 'deviceType' } 即可按 deviceId 显示，
  // 业务表不用再冗余存一份（设备台账改了类型，列表立刻跟着变）。
  const deviceTypeMap = computed(() =>
    deviceOptions.value.reduce((m, r) => ({ ...m, [r.ID]: r.deviceType }), {})
  )

  // 表单里的 remote 下拉：选项来自 SOURCES 定义的接口
  const remoteFormOptions = (source) => remoteOptions.value[source] || []

  // 选了单位之后，把单位名同步到 form.unit（后端也会同步，这里是为了即时回显）
  const onRemoteChange = (f) => {
    if (f.onChange) f.onChange(form)
  }

  const dialogTitle = computed(() => (currentId.value ? `编辑${props.config.title}` : `新增${props.config.title}`))

  // 表单字段或列表列里只要出现 dept/area/device/deviceType 就自动加载对应选项，页面不用管
  const fieldsOf = (type) =>
    (props.config.fields || []).some((f) => f.type === type) ||
    searchFields.value.some((f) => f.type === type) ||
    (props.config.columns || []).some((col) => col.type === type)

  const loadOptions = async () => {
    if (fieldsOf('dept')) {
      const res = await departmentApi.tree()
      if (res.code === 0) deptTree.value = res.data.list || []
    }
    if (fieldsOf('area')) {
      const res = await makeCrudApi('area').all()
      if (res.code === 0) areaOptions.value = res.data.list || []
    }
    // 设备类型列也依赖设备台账（要拿设备 ID 反查类型）
    if (fieldsOf('device') || fieldsOf('deviceType')) {
      const res = await makeCrudApi('device').all()
      if (res.code === 0) deviceOptions.value = res.data.list || []
    }
    // 收集所有用到的远程源，逐个拉取
    const used = new Set()
    const collect = (list) => (list || []).forEach((f) => { if (f.type === 'remote' && f.source) used.add(f.source) })
    collect(props.config.fields)
    collect(searchFields.value)
    collect(props.config.columns)
    for (const key of used) {
      const def = SOURCES[key]
      if (!def) continue
      const res = def.load ? await def.load() : await makeCrudApi(def.path).all()
      if (res.code === 0) remoteOptions.value[key] = res.data.list || []
    }
  }

  // 远程源的 id → 展示文本
  const remoteLabel = (source, id) => {
    const def = SOURCES[source]
    const row = (remoteOptions.value[source] || []).find((r) => r.ID === id)
    return def && row ? def.label(row) : null
  }

  // 把 dept/area/device 类型字段的 options 动态补上，模板里统一用 f.options
  const toOpt = (r) => ({ label: r.name, value: r.ID })
  // 远程源的候选行：f.filter 可以按页面需要收窄（如成品检验只列成品物料）
  const remoteRows = (f) => {
    const all = remoteOptions.value[f.source] || []
    let rows = f.filter ? all.filter(f.filter) : all
    const valOf = (r) => (f.valueProp ? r[f.valueProp] : r.ID)
    const cur = form[f.prop]
    // 编辑旧数据时当前值可能不在候选里（老批次/停用物料），补进去否则只显示原始值
    if (cur !== '' && cur !== undefined && cur !== null && !rows.some((r) => valOf(r) === cur)) {
      const own = all.find((r) => valOf(r) === cur)
      if (own) rows = [...rows, own]
    }
    return rows
  }
  const resolvedFields = computed(() =>
    (props.config.fields || []).map((f) => {
      if (f.type === 'area') return { ...f, type: 'select', options: areaOptions.value.map(toOpt) }
      if (f.type === 'device') return { ...f, type: 'select', options: deviceOptions.value.map(toOpt) }
      if (f.type === 'remote') {
        const def = SOURCES[f.source]
        return {
          ...f,
          type: 'select',
          options: remoteRows(f).map((r) => ({
            label: def ? def.label(r) : r.ID,
            value: f.valueProp ? r[f.valueProp] : r.ID
          }))
        }
      }
      return f
    })
  )

  const display = (row, prop) => {
    const v = row[prop]
    if (v === null || v === undefined || v === '') return '—'
    return v
  }

  // ---- 查看（只读详情） ----
  const detailVisible = ref(false)
  const detailRow = ref(null)

  const detailColumns = computed(() => props.config.columns || [])
  // 列表列已经展示过的字段不再在「更多信息」里重复一遍
  const detailFields = computed(() => {
    const shown = new Set(detailColumns.value.map((c) => c.prop))
    return (props.config.fields || []).filter((f) => !f.hidden && !shown.has(f.prop))
  })
  const detailTitle = computed(() => `查看${props.config.title || '详情'}`)

  const openDetail = (row) => {
    detailRow.value = row
    detailVisible.value = true
  }

  // 远程源的 id → 展示文本。表单字段可能用 valueProp 存编码（如计量单位存 code），
  // 所以按 valueProp 匹配；和列表的 remoteLabel 同一套数据源。
  const remoteLabelOf = (def, value) => {
    const src = SOURCES[def.source]
    if (!src) return null
    const hit = (remoteOptions.value[def.source] || []).find((r) =>
      def.valueProp ? r[def.valueProp] === value : r.ID === value
    )
    return hit ? src.label(hit) : null
  }

  const optionText = (def, value) => {
    const hit = (def.options || []).find(
      (o) => o.value === value || String(o.value) === String(value)
    )
    return hit ? hit.label : null
  }

  const itemText = (v) => {
    if (v === null || v === undefined) return ''
    if (typeof v === 'object') return v.name || v.code || v.label || JSON.stringify(v)
    return String(v)
  }

  // 详情文本复用列表的展示规则：formatter / dept / area / device / remote / select 选项
  const detailValue = (def) => {
    const row = detailRow.value || {}
    const v = row[def.prop]
    if (def.formatter) {
      const text = def.formatter(row)
      return text === null || text === undefined || text === '' ? '—' : text
    }
    if (def.type === 'dept') return deptMap.value[v] || '—'
    if (def.type === 'area') return areaMap.value[v] || '—'
    if (def.type === 'device') return deviceMap.value[v] || '—'
    if (def.type === 'deviceType') return deviceTypeMap.value[row.deviceId] || '—'
    if (def.type === 'remote') return remoteLabelOf(def, v) || '—'
    if (def.type === 'switch') return v ? '是' : '否'
    if (def.type === 'select') return optionText(def, v) || display(row, def.prop)
    if (Array.isArray(v)) {
      const text = v.map(itemText).filter(Boolean).join('、')
      return text || '—'
    }
    if (typeof v === 'boolean') return v ? '是' : '否'
    return display(row, def.prop)
  }

  const rules = computed(() => {
    const r = {}
    ;(props.config.fields || []).forEach((f) => {
      if (f.required) {
        const rule = { required: true, message: `请填写${f.label}`, trigger: f.type === 'input' ? 'blur' : 'change' }
        // 多选/自定义字段的值是数组，空数组要按「没填」处理，否则 required 永远通过
        if (f.multiple || f.type === 'custom') rule.type = 'array'
        r[f.prop] = [rule]
      }
    })
    return r
  })

  const emptyForm = () => {
    const m = { ID: 0 }
    ;(props.config.fields || []).forEach((f) => {
      // 数组默认值要拷一份，否则表单里 push/splice 会把字段配置改脏
      if (f.default !== undefined) m[f.prop] = Array.isArray(f.default) ? [...f.default] : f.default
      // 可空数值默认留空（null），提交给后端就是「没填」
      else if (f.type === 'number') m[f.prop] = f.nullable ? null : 0
      else if (f.type === 'switch') m[f.prop] = true
      else if (f.type === 'custom') m[f.prop] = f.multiple === false ? '' : []
      else if (f.type === 'dept' || f.type === 'area' || f.type === 'device' || f.type === 'select') m[f.prop] = f.multiple ? [] : ''
      else m[f.prop] = ''
    })
    return m
  }

  const requestParams = () => {
    const p = { page: page.value, pageSize: pageSize.value }
    // fixedParams 是页面写死的过滤条件，用户改不了。
    // 用于「同一个组件复用成多个菜单、每个菜单只看某一类数据」的场景，
    // 比如质量管理的三个阶段页各自锁定一个 stage。
    Object.assign(p, props.config.fixedParams || {})
    searchFields.value.forEach((f) => {
      const v = search[f.prop]
      if (v === '' || v === undefined || v === null) return
      // 日期区间要拆成两个参数，默认 startDate / endDate
      if (f.type === 'daterange') {
        if (Array.isArray(v) && v.length === 2) {
          const [startKey, endKey] = f.props || ['startDate', 'endDate']
          p[startKey] = v[0]
          p[endKey] = v[1]
        }
        return
      }
      p[f.prop] = v
    })
    return p
  }

  const loadList = async () => {
    loading.value = true
    try {
      const { page: requestedPage, pageSize: requestedSize, ...filters } = requestParams()
      const res = await crud.value.list({ ...filters, page: requestedPage, pageSize: requestedSize })
      if (res.code === 0) {
        appliedFilters.value = filters
        tableData.value = res.data.list || []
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
    onSearch()
  }

  const onImported = (res) => {
    props.config.onSaved?.(res)
    onSearch()
  }

  const openCreate = async () => {
    currentId.value = 0
    Object.keys(form).forEach((k) => delete form[k])
    Object.assign(form, emptyForm())
    // 页面可以在开单前/后补默认值：onFormOpen 用来准备附属数据，onCreate 用来查默认值
    if (props.config.onFormOpen) await props.config.onFormOpen(form, false)
    if (props.config.onCreate) Object.assign(form, (await props.config.onCreate()) || {})
    dialogVisible.value = true
  }

  const openEdit = async (row) => {
    currentId.value = row.ID
    Object.keys(form).forEach((k) => delete form[k])
    Object.assign(form, emptyForm(), { ...row, ID: row.ID })
    if (props.config.onFormOpen) await props.config.onFormOpen(form, true)
    dialogVisible.value = true
  }

  // 后端这些字段是 Go uint（部门/区域/设备/远程源 ID）：表单没选时是空字符串，
  // 直接提交会报 "json: cannot unmarshal string into Go struct field Device.deptId of type uint"。
  // 统一在提交前把空的数值 ID 归一成 0，后端按「未选择」处理。
  const isNumericIdField = (f) =>
    f.type === 'dept' || f.type === 'area' || f.type === 'device' || (f.type === 'remote' && !f.valueProp)

  const normalizePayload = (payload) => {
    (props.config.fields || []).forEach((f) => {
      if (!isNumericIdField(f)) return
      const v = payload[f.prop]
      if (v === '' || v === null || v === undefined) payload[f.prop] = 0
    })
    return payload
  }
  const submit = async () => {
    if (!formRef.value) return
    await formRef.value.validate(async (valid) => {
      if (!valid) return
      // 页面自己的提交前校验：比如批量计划要求每行都填了数量。
      // 返回 false 时停在弹框里，不做任何写库操作。
      if (props.config.beforeSubmit) {
        try {
          if ((await props.config.beforeSubmit(form)) === false) return
        } catch (e) {
          ElMessage.error(e?.message || '提交前校验失败')
          return
        }
      }
      submitting.value = true
      try {
        const payload = normalizePayload({ ...form })
        const res = currentId.value
          ? await crud.value.update({ ...payload, ID: currentId.value })
          : await crud.value.create(payload)
        if (res.code === 0) {
          // 主子表一起保存：主表存成功后页面可以补存子表（如检验单的检验明细）
          if (props.config.afterSubmit) {
            try {
              await props.config.afterSubmit(res, payload)
            } catch (e) {
              ElMessage.warning(e?.message || '附属数据保存失败')
            }
          }
          ElMessage.success(res.msg || '保存成功')
          dialogVisible.value = false
          loadList()
          // 主数据改了要让下拉缓存失效，否则新增的物料在下拉里看不到
          props.config.onSaved?.(res)
        } else {
          ElMessage.error(res.msg || '保存失败')
        }
      } finally {
        submitting.value = false
      }
    })
  }

  const onDelete = (row) => {
    ElMessageBox.confirm(`确定删除这条${props.config.title}吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })
      .then(async () => {
        const res = await crud.value.remove({ ID: row.ID })
        if (res.code === 0) {
          ElMessage.success('删除成功')
          loadList()
          props.config.onSaved?.(res)
        } else {
          ElMessage.error(res.msg || '删除失败')
        }
      })
      .catch(() => {})
  }

  const onSelectionChange = (rows) => {
    selection.value = rows
  }

  const onDeleteSelected = () => {
    if (!selection.value.length) {
      ElMessage.warning('请先勾选要删除的数据')
      return
    }
    ElMessageBox.confirm(`确定删除选中的 ${selection.value.length} 条数据吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })
      .then(async () => {
        const res = await crud.value.removeByIds(selection.value.map((r) => r.ID))
        if (res.code === 0) {
          ElMessage.success('删除成功')
          selection.value = []
          loadList()
        } else {
          ElMessage.error(res.msg || '删除失败')
        }
      })
      .catch(() => {})
  }

  // URL 带参数时预填表单并直接打开新建（如工单页点「报工」带 workOrderId）
  const applyPrefill = async () => {
    const prefill = props.config.prefill
    if (!prefill) return false
    let hit = false
    for (const [formProp, queryKey] of Object.entries(prefill)) {
      const v = route.query[queryKey]
      if (v === undefined || v === '') continue
      hit = true
      await openCreate()
      form[formProp] = Number(v) || v
      // 预填也是“用户选择了这个字段”，要触发关联数据加载（如维保记录带出计划检查项）
      const f = (props.config.fields || []).find((x) => x.prop === formProp)
      if (f?.onChange) await f.onChange(form)
    }
    return hit
  }

  // 需要查接口才能算出来的预填值（如工单「送检」带出检验数量），由页面提供 prefillFrom
  const applyPrefillFrom = async () => {
    const fn = props.config.prefillFrom
    if (!fn) return
    const data = await fn(route.query)
    if (!data) return
    await openCreate()
    Object.assign(form, data)
  }

  onMounted(async () => {
    await loadOptions()
    await loadList()
    await applyPrefill()
    await applyPrefillFrom()
  })

  defineExpose({ loadList, openDetail, ref: formRef })
</script>

<style scoped>
  /* 字段说明的小问号。用圆圈 + 问号而不是图标，避免依赖 element-plus 图标包 */
  .field-tip-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 13px;
    height: 13px;
    margin-left: 3px;
    border: 1px solid var(--el-text-color-placeholder);
    border-radius: 50%;
    font-size: 10px;
    line-height: 1;
    color: var(--el-text-color-secondary);
    cursor: help;
    vertical-align: middle;
  }
  .field-tip-icon:hover {
    border-color: var(--el-color-primary);
    color: var(--el-color-primary);
  }
  /* 查看弹窗：长文本（备注/处理措施等）保留换行，避免挤成一行看不全 */
  .detail-extra {
    margin-top: 14px;
  }
  .detail-text {
    white-space: pre-wrap;
    word-break: break-word;
  }
</style>
