<template>
  <div>
    <!-- 三个阶段各有一个独立菜单，进来说明一句这个阶段是干什么的 -->
    <el-alert
      v-if="lockedStage"
      type="info"
      :closable="false"
      show-icon
      :title="pageDesc"
      style="margin-bottom: 12px"
    />
    <master-crud ref="crudRef" :config="config">
      <!-- 弹框下方：来料检验的物料列表（采购订单带出）+ 检验项结果 -->
      <template #formExtra="{ form: mainForm }">
        <!-- 来料检验：一张单对应采购订单的多个物料，每行记送检数/合格数 -->
        <div v-if="lockedStage === '来料'" class="qa-lines">
          <div class="qa-lines-bar">
            <span class="qa-lines-title">物料检验列表</span>
            <el-button size="small" type="primary" @click="openMaterialPicker">选择物料</el-button>
            <el-button size="small" plain @click="addMatRow">加一行</el-button>
            <span class="qa-lines-tip">从物料列表勾选，或手工加行；填每个物料的送检数/合格数</span>
          </div>
          <el-table :data="matRows" border size="small" max-height="260">
            <el-table-column prop="code" label="原料编号" width="120" />
            <el-table-column prop="name" label="名称" min-width="130" />
            <el-table-column prop="category" label="分类" width="80" />
            <el-table-column prop="spec" label="规格" min-width="110" />
            <el-table-column prop="unit" label="单位" width="70" />
            <el-table-column label="送检数量" width="120">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.inspectQty"
                  :min="0"
                  :precision="2"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                  @change="() => syncMatTotals(mainForm)"
                />
              </template>
            </el-table-column>
            <el-table-column label="合格数量" width="120">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.qualifiedQty"
                  :min="0"
                  :precision="2"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                  @change="() => syncMatTotals(mainForm)"
                />
              </template>
            </el-table-column>
            <el-table-column label="合格率" width="90" align="right">
              <template #default="{ row }">{{ qualRate(row) }}</template>
            </el-table-column>
            <el-table-column label="批号" width="150">
              <template #default="{ row }">
                <el-input v-model="row.batchNo" size="small" placeholder="到货批号" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeMatRow($index, mainForm)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>

        <!-- 检验项结果：数值项按规格上下限判合格/不合格 -->
        <div class="qa-lines">
          <div class="qa-lines-bar">
            <span class="qa-lines-title">检验结果</span>
            <el-button size="small" type="primary" plain @click="addItemRow">加一行</el-button>
            <span class="qa-lines-tip">从「检验项配置」里选指标、填实测值，判定由规格上下限自动算</span>
          </div>
          <el-table :data="editRows" border size="small" max-height="320">
            <el-table-column label="检验项" min-width="240">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  clearable
                  placeholder="选择检验项"
                  size="small"
                  style="width: 100%"
                >
                  <el-option
                    v-for="it in stageItems"
                    :key="it.ID"
                    :label="`${it.code} ${it.name}`"
                    :value="it.ID"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="实测值" width="170">
              <template #default="{ row }">
                <el-input
                  v-if="rowIsText(row)"
                  v-model="row.measuredText"
                  size="small"
                  placeholder="外观描述"
                />
                <el-input-number
                  v-else
                  v-model="row.measured"
                  :precision="4"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="单位" width="80" align="center">
              <template #default="{ row }">{{ itemUnit(row.itemId) }}</template>
            </el-table-column>
            <el-table-column label="标准范围" width="130" align="center">
              <template #default="{ row }">{{ itemRange(row.itemId) }}</template>
            </el-table-column>
            <el-table-column label="判定" width="90">
              <template #default="{ row }">
                <el-tag v-if="rowJudge(row)" size="small" :type="rowJudge(row) === '不合格' ? 'danger' : 'success'">
                  {{ rowJudge(row) }}
                </el-tag>
                <span v-else>—</span>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="150">
              <template #default="{ row }">
                <el-input v-model="row.remark" size="small" placeholder="可选" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="editRows.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </template>
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="openDetails(row)">明细</el-button>
        <el-button
          v-if="row.stage === '成品' && (row.result === '合格' || row.result === '让步接收')"
          link
          type="success"
          @click="openCoa(row)"
        >
          COA
        </el-button>
      </template>

      <!-- 查看详情：只读的检验结果 + 来料检验的物料行，不出现录入/删除等写操作 -->
      <template #detailExtra="{ row }">
        <div :ref="(el) => onViewDetailRef(el, row)" v-loading="viewDetailLoading" class="qa-view">
          <div class="qa-view-title">检验结果</div>
          <el-table :data="viewDetails" border size="small" max-height="320" empty-text="该检验单还没有检验结果">
            <el-table-column label="检验项" min-width="190">
              <template #default="{ row: r }">{{ itemLabel(r.itemId) }}</template>
            </el-table-column>
            <el-table-column label="实测值" width="130" align="right">
              <template #default="{ row: r }">{{ viewText(r.measuredText || r.measured) }}</template>
            </el-table-column>
            <el-table-column label="判定" width="100">
              <template #default="{ row: r }">
                <el-tag :type="r.judge === '合格' ? 'success' : 'danger'" size="small">
                  {{ viewText(r.judge) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="180">
              <template #default="{ row: r }">{{ viewText(r.remark) }}</template>
            </el-table-column>
          </el-table>

          <template v-if="lockedStage === '来料'">
            <div class="qa-view-title">物料检验列表</div>
            <el-table :data="viewMatRows" border size="small" max-height="260" empty-text="该检验单还没有物料检验行">
              <el-table-column prop="code" label="原料编号" width="120" />
              <el-table-column prop="name" label="名称" min-width="140" />
              <el-table-column prop="category" label="分类" width="90" />
              <el-table-column prop="spec" label="规格" min-width="120" />
              <el-table-column prop="unit" label="单位" width="80" />
              <el-table-column prop="batchNo" label="批号" width="150" />
              <el-table-column label="送检数量" width="110" align="right">
                <template #default="{ row: r }">{{ viewText(r.inspectQty) }}</template>
              </el-table-column>
              <el-table-column label="合格数量" width="110" align="right">
                <template #default="{ row: r }">{{ viewText(r.qualifiedQty) }}</template>
              </el-table-column>
            </el-table>
          </template>
        </div>
      </template>
    </master-crud>

    <el-dialog v-model="detailVisible" :title="`检验明细 — ${current.code || ''}`" width="820px">
      <el-row :gutter="8" style="margin-bottom: 12px">
        <el-col :span="9">
          <el-select v-model="form.itemId" filterable clearable placeholder="选择检验项" style="width: 100%">
            <el-option
              v-for="it in items"
              :key="it.ID"
              :label="`${it.code} ${it.name}${it.hasLimit ? `（${it.lowerLimit}~${it.upperLimit}）` : ''}`"
              :value="it.ID"
            />
          </el-select>
        </el-col>
        <el-col :span="5">
          <el-input
            v-if="currentItemIsText"
            v-model="form.measuredText"
            placeholder="外观描述"
            style="width: 100%"
          />
          <el-input-number
            v-else
            v-model="form.measured"
            :precision="4"
            :controls="false"
            placeholder="实测值"
            style="width: 100%"
          />
        </el-col>
        <el-col :span="7">
          <el-input v-model="form.remark" placeholder="备注（可选）" />
        </el-col>
        <el-col :span="3">
          <el-button type="primary" :loading="adding" @click="addDetail">录入</el-button>
        </el-col>
      </el-row>

      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="判定由后端按检验项的规格上下限自动计算。SPC 分析只读取这里的实测值。"
        style="margin-bottom: 12px"
      />

      <el-table :data="details" border size="small" max-height="380" v-loading="detailLoading">
        <el-table-column label="检验项" min-width="180">
          <template #default="{ row }">{{ itemLabel(row.itemId) }}</template>
        </el-table-column>
        <el-table-column prop="measured" label="实测值" width="110" align="right" />
        <el-table-column label="判定" width="100">
          <template #default="{ row }">
            <el-tag :type="row.judge === '合格' ? 'success' : 'danger'" size="small">{{ row.judge }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="160" />
        <el-table-column label="操作" width="80">
          <template #default="{ row }">
            <el-button link type="danger" @click="removeDetail(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <!-- 物料选择：列表 + 筛选，不在下拉框里找 -->
    <el-dialog v-model="materialPickerVisible" title="选择物料" width="880px" append-to-body>
      <el-form :inline="true" @keyup.enter="loadMaterialOptions">
        <el-form-item label="关键字">
          <el-input v-model="materialKeyword" clearable placeholder="物料编码 / 名称 / 规格" style="width: 220px" />
        </el-form-item>
        <el-form-item label="物料类别">
          <el-select v-model="materialCategory" clearable placeholder="全部" style="width: 150px">
            <el-option v-for="c in MATERIAL_CATEGORIES" :key="c" :label="c" :value="c" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="materialLoading" @click="loadMaterialOptions">查询</el-button>
        </el-form-item>
      </el-form>
      <el-table
        v-loading="materialLoading"
        :data="materialOptions"
        border
        size="small"
        height="420"
        @selection-change="onMaterialSelectionChange"
      >
        <el-table-column type="selection" width="46" />
        <el-table-column prop="code" label="物料编码" width="140" />
        <el-table-column prop="name" label="物料名称" min-width="180" />
        <el-table-column prop="category" label="类别" width="90" />
        <el-table-column prop="spec" label="规格型号" min-width="160" />
        <el-table-column prop="unit" label="单位" width="80" />
      </el-table>
      <template #footer>
        <span class="hint" style="margin-right: 12px">已选 {{ materialSelection.length }} 个物料</span>
        <el-button @click="materialPickerVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmMaterialPick">确定</el-button>
      </template>
    </el-dialog>

    <!-- COA 质检报告：客户随货要的单据，做成可打印的样子 -->
    <el-dialog v-model="coaVisible" title="COA 产品质量检验报告" width="760px">
      <div v-if="coa" class="coa">
        <div class="coa-head">
          <div class="coa-title">产品质量检验报告</div>
          <div class="coa-sub">CERTIFICATE OF ANALYSIS</div>
          <div class="coa-ent">{{ coa.enterprise || '—' }}</div>
        </div>
        <table class="coa-table">
          <tr>
            <th>报告编号</th><td>{{ coa.coaNo }}</td>
            <th>检验日期</th><td>{{ coa.inspectDate }}</td>
          </tr>
          <tr>
            <th>产品名称</th><td>{{ coa.materialName }}</td>
            <th>规格型号</th><td>{{ coa.spec || '—' }}</td>
          </tr>
          <tr>
            <th>批号</th><td>{{ coa.batchNo }}</td>
            <th>物料编码</th><td>{{ coa.materialCode }}</td>
          </tr>
          <tr>
            <th>送检数量</th><td>{{ coa.inspectQty }}</td>
            <th>抽检数量</th><td>{{ coa.sampleQty }}</td>
          </tr>
          <tr>
            <th>合格数量</th><td>{{ coa.qualifiedQty }}</td>
            <th>检验结论</th>
            <td><b>{{ coa.result }}</b></td>
          </tr>
        </table>
        <table class="coa-table" style="margin-top: 10px">
          <thead>
            <tr><th>检验项目</th><th>单位</th><th>标准要求</th><th>实测结果</th><th>判定</th></tr>
          </thead>
          <tbody>
            <tr v-for="(it, i) in coa.items || []" :key="i">
              <td>{{ it.name }}</td>
              <td>{{ it.unit || '—' }}</td>
              <td>{{ it.standard }}</td>
              <td>{{ it.measured }}</td>
              <td>{{ it.judge }}</td>
            </tr>
            <tr v-if="!(coa.items || []).length">
              <td colspan="5" style="text-align: center; color: #999">尚未录入检验明细</td>
            </tr>
          </tbody>
        </table>
        <div class="coa-foot">
          <span>检验员：{{ coa.inspector || '—' }}</span>
          <span>审核：____________</span>
          <span>日期：{{ coa.inspectDate }}</span>
        </div>
      </div>
      <template #footer>
        <el-button @click="coaVisible = false">关闭</el-button>
        <el-button @click="printCoa">打印</el-button>
        <el-button type="primary" @click="confirmCoa">确认出具</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import service from '@/utils/request'
  import { MATERIAL_CATEGORIES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'QaInspection' })

  // lockedStage 用来把同一个页面复用成三个独立菜单：
  //   来料检验（来料）/ 过程检验（过程，也叫报工检、工序检）/ 成品检验（成品，成品入库检）
  // 传了就把阶段锁死：不显示阶段列和筛选项，新建时自动填这个阶段。
  const props = defineProps({
    lockedStage: { type: String, default: '' },
    // fixedStage 会被塞进列表查询条件，锁定这个页面只看某一阶段的数据
    fixedStage: { type: String, default: '' },
    pageTitle: { type: String, default: '' },
    pageDesc: { type: String, default: '' }
  })

  // 化工三阶段：来料（到货检）/ 过程（生产中取样）/ 成品（入库检）
  const STAGES = ['来料', '过程', '成品']
  const RESULTS = ['合格', '不合格', '让步接收']

  const crudRef = ref(null)
  const detailVisible = ref(false)
  const detailLoading = ref(false)
  const adding = ref(false)
  const details = ref([])
  const items = ref([])
  const current = ref({})
  const form = reactive({ itemId: '', measured: undefined, measuredText: '', remark: '' })

  // 外观类指标录文字，数值类录数字：两类指标同一条明细表，用 itemType 区分
  const currentItemIsText = computed(
    () => items.value.find((x) => x.ID === form.itemId)?.itemType === '外观'
  )

  // 物料按页面阶段收窄：成品检验只列成品物料
  const materialFilter = (r) => (props.lockedStage === '成品' ? r.category === '成品' : true)
  const batchFilter = (r) =>
    !props.lockedStage || r.stage === (props.lockedStage === '来料' ? '来料' : '生产')
  const today = () => {
    const d = new Date()
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  }

  const config = {
    title: '检验单',
    api: makeCrudApi('qaInspection'),
    actionWidth: 220,
    // 查看详情里还会展示检验结果/来料物料行，弹框放宽
    detailWidth: '900px',
    columns: [
      { prop: 'code', label: '检验单号', width: 140 },
      { prop: 'stage', label: '阶段', width: 80, tagMap: { 来料: 'warning', 过程: 'info', 成品: 'primary' } },
      { prop: 'materialId', label: '物料', type: 'remote', source: 'mdmMaterial', minWidth: 190 },
      { prop: 'batchNo', label: '批次号', width: 120 },
      { prop: 'supplier', label: '供应商', width: 130 },
      { prop: 'inspectDate', label: '检验日期', width: 110 },
      { prop: 'sampleQty', label: '抽检', width: 80, align: 'right' },
      { prop: 'qualifiedQty', label: '合格数', width: 90, align: 'right' },
      {
        prop: 'result',
        label: '结论',
        width: 100,
        tagMap: { 合格: 'success', 不合格: 'danger', 让步接收: 'warning' }
      },
      { prop: 'inspector', label: '检验员', width: 100 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '单号 / 批次 / 供应商' },
      { prop: 'stage', label: '阶段', type: 'select', options: toOptions(STAGES) },
      { prop: 'result', label: '结论', type: 'select', options: toOptions(RESULTS) },
      { prop: 'dateRange', label: '检验日期', type: 'daterange' }
    ],
    fields: [
      { prop: 'code', label: '检验单号', required: true, span: 12, placeholder: '留空自动生成，也可手改' },
      { prop: 'stage', label: '阶段', type: 'select', options: toOptions(STAGES), default: '成品', span: 12 },
      { prop: 'materialId', label: '物料', type: 'remote', source: 'mdmMaterial', filter: materialFilter, required: true, span: 12 },
      { prop: 'batchNo', label: '批次号', type: 'remote', source: 'qaBatch', filter: batchFilter, span: 12 },
      { prop: 'supplier', label: '供应商（来料）', type: 'remote', source: 'mdmSupplier', valueProp: 'name', span: 12 },
      { prop: 'inspectDate', label: '检验日期', type: 'date', required: true, span: 12, default: today() },
      { prop: 'inspectQty', label: '送检数量', type: 'number', span: 12 },
      { prop: 'sampleQty', label: '抽检数量', type: 'number', span: 12 },
      { prop: 'qualifiedQty', label: '合格数量', type: 'number', span: 12, tip: '填实际检验合格数；留 0 且抽检数大于 0 会被判为不合格' },
      { prop: 'result', label: '结论', type: 'select', options: toOptions(RESULTS), span: 12, placeholder: '留空自动按数量判断' },
      { prop: 'inspector', label: '检验员', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }

  // 锁定阶段：去掉阶段列/筛选项，新建设为固定阶段
  if (props.lockedStage) {
    if (props.pageTitle) config.title = props.pageTitle
    // 列表查询锁定阶段，否则三个页面都会显示全部检验单
    config.fixedParams = { stage: props.fixedStage || props.lockedStage }
    // 供应商只属于来料检验；过程/成品检验的列表不显示这一列，避免整列空白
    config.columns = (config.columns || []).filter(
      (c) => c.prop !== 'stage' && !(c.prop === 'supplier' && props.lockedStage !== '来料')
    )
    config.searchFields = (config.searchFields || []).filter((f) => f.prop !== 'stage')
    if (props.lockedStage !== '来料') {
      config.searchFields = config.searchFields.map((f) =>
        f.prop === 'keyword' ? { ...f, placeholder: '单号 / 批次' } : f
      )
    }
    config.fields = (config.fields || []).map((f) =>
      f.prop === 'stage' ? { ...f, hidden: true, default: props.lockedStage } : f
    )
  }

  // ---- 三个阶段的关联单据 ----
  // 来料 ← 采购订单；过程 ← 报工单；成品 ← 生产工单（送检跳转 / 手动选单）
  const hideField = (prop, hidden = true) => {
    const i = config.fields.findIndex((f) => f.prop === prop)
    if (i >= 0) config.fields[i] = { ...config.fields[i], hidden }
  }

  // 来料检验的物料行：从物料列表勾选后带出，每行填送检数/合格数
  const matRows = ref([])
  const lineReady = ref(true)

  // 物料选择弹框（客户可能没有采购订单，因此用物料列表筛选选择，而不是下拉）
  const materialPickerVisible = ref(false)
  const materialKeyword = ref('')
  const materialCategory = ref('')
  const materialOptions = ref([])
  const materialLoading = ref(false)
  const materialSelection = ref([])

  const loadMaterialOptions = async () => {
    materialLoading.value = true
    try {
      const res = await makeCrudApi('material').list({
        page: 1,
        pageSize: 1000,
        keyword: materialKeyword.value || undefined,
        category: materialCategory.value || undefined,
        status: '启用'
      })
      materialOptions.value = res.code === 0 ? res.data.list || [] : []
    } finally {
      materialLoading.value = false
    }
  }

  const openMaterialPicker = async () => {
    materialPickerVisible.value = true
    materialSelection.value = []
    materialKeyword.value = ''
    materialCategory.value = ''
    await loadMaterialOptions()
  }

  const onMaterialSelectionChange = (rows) => {
    materialSelection.value = rows
  }

  const confirmMaterialPick = () => {
    if (!materialSelection.value.length) {
      ElMessage.warning('请先勾选物料')
      return
    }
    const exists = new Set(matRows.value.map((r) => Number(r.materialId)))
    let added = 0
    materialSelection.value.forEach((m) => {
      if (exists.has(Number(m.ID))) return
      exists.add(Number(m.ID))
      matRows.value.push({
        materialId: m.ID,
        code: m.code,
        name: m.name,
        category: m.category || '',
        spec: m.spec || '',
        unit: m.unit || '',
        batchNo: '',
        inspectQty: 0,
        qualifiedQty: 0
      })
      added++
    })
    materialPickerVisible.value = false
    if (!added) ElMessage.info('所选物料已在检验列表中')
  }
  const blankMatRow = () => ({
    materialId: '', code: '', name: '', category: '', spec: '', unit: '',
    batchNo: '', inspectQty: 0, qualifiedQty: 0
  })
  const addMatRow = () => matRows.value.push(blankMatRow())
  const removeMatRow = (i, f) => {
    matRows.value.splice(i, 1)
    syncMatTotals(f)
  }
  const qualRate = (row) =>
    row.inspectQty > 0 ? ((Number(row.qualifiedQty || 0) / row.inspectQty) * 100).toFixed(1) + '%' : '—'

  // 物料行的合计回写表头：列表页看合计，后端也按表头数量判结论
  const syncMatTotals = (f) => {
    if (!f) return
    const ins = matRows.value.reduce((s, r) => s + Number(r.inspectQty || 0), 0)
    const qua = matRows.value.reduce((s, r) => s + Number(r.qualifiedQty || 0), 0)
    f.inspectQty = ins
    f.sampleQty = ins
    f.qualifiedQty = qua
    const first = matRows.value.find((r) => r.materialId)
    if (first) {
      f.materialId = first.materialId
      if (!f.batchNo) f.batchNo = first.batchNo || ''
    }
  }

  const fillFromReport = async (f) => {
    if (!f.reportId) return
    const res = await service({
      url: '/energy/qa/reportPrefill',
      method: 'get',
      params: { reportId: f.reportId }
    })
    if (res.code !== 0) {
      ElMessage.warning(res.msg || '带出报工单失败')
      return
    }
    const d = res.data
    f.materialId = d.productId
    f.batchNo = d.batchNo
    f.inspectQty = d.inspectQty
    f.sampleQty = d.sampleQty
  }

  const fillFromWorkOrder = async (f) => {
    if (!f.workOrderId) return
    const res = await service({
      url: '/energy/mfgWorkOrder/inspectPrefill',
      method: 'get',
      params: { orderId: f.workOrderId }
    })
    if (res.code !== 0) {
      ElMessage.warning(res.msg || '按工单带出失败')
      return
    }
    const d = res.data
    if (d.existingId) {
      ElMessage.warning(`该工单已有成品检验单 ${d.existingCode}，请到列表里编辑`)
      return
    }
    f.materialId = d.productId
    f.batchNo = d.batchNo
    f.inspectQty = d.inspectQty
    f.sampleQty = d.sampleQty
  }

  if (props.lockedStage === '来料') {
    config.fields = [
      {
        // 最终客户没有系统采购订单，来料检验只记录一个手填的采购订单号
        prop: 'purOrderNo',
        label: '采购订单号',
        type: 'input',
        span: 12,
        placeholder: '手工填写，可留空'
      },
      ...config.fields
    ]
    // 物料、批号、数量都在下方的物料检验列表里逐行维护，表头不再重复填
    ;['materialId', 'batchNo', 'inspectQty', 'sampleQty', 'qualifiedQty'].forEach((p) => hideField(p))
  }

  if (props.lockedStage === '过程') {
    config.fields = [
      {
        prop: 'reportId',
        label: '报工单',
        type: 'remote',
        source: 'qaReport',
        required: true,
        span: 12,
        onChange: (f) => fillFromReport(f)
      },
      ...config.fields
    ]
    hideField('supplier')
  }

  // 成品检验单挂生产工单：工单「送检」跳过来时整张单的默认值一起带出，
  // 后面生产入库也靠这个关联找检验单的合格数量。
  if (props.lockedStage === '成品') {
    config.fields = [
      {
        prop: 'workOrderId',
        label: '生产工单',
        type: 'remote',
        source: 'mfgWorkOrder',
        span: 12,
        onChange: (f) => fillFromWorkOrder(f)
      },
      ...config.fields
    ]
    hideField('supplier')
    config.prefillFrom = async (q) => {
      if (!q.orderId) return null
      const res = await service({
        url: '/energy/mfgWorkOrder/inspectPrefill',
        method: 'get',
        params: { orderId: q.orderId }
      })
      if (res.code !== 0) {
        ElMessage.warning(res.msg || '按工单带出失败')
        return null
      }
      const d = res.data
      if (d.existingId) {
        ElMessage.warning(`该工单已有成品检验单 ${d.existingCode}，请直接到列表里编辑`)
        return null
      }
      return {
        code: d.code,
        stage: '成品',
        workOrderId: d.orderId,
        materialId: d.productId,
        batchNo: d.batchNo,
        inspectDate: d.inspectDate,
        inspectQty: d.inspectQty,
        sampleQty: d.sampleQty
      }
    }
  }

  // ---- 弹框里的检验项明细：跟检验单一起提交 ----
  const editRows = ref([])
  const detailReady = ref(true)
  const blankRow = () => ({ itemId: '', measured: undefined, measuredText: '', remark: '' })
  const itemOf = (id) => items.value.find((x) => x.ID === id)
  const stageItems = computed(() => {
    if (!props.lockedStage) return items.value
    return items.value.filter((it) => !it.stage || it.stage === props.lockedStage)
  })
  const rowIsText = (row) => itemOf(row.itemId)?.itemType === '外观'
  // 单位与标准范围（规格上下限）分两列，数据都取自检验项主数据，只是展示拆开。
  // 外观类检验项没有上下限，标准范围写「目检」（实测值录文字描述）。
  const itemUnit = (id) => itemOf(id)?.unit || '—'
  const itemRange = (id) => {
    const it = itemOf(id)
    if (!it) return '—'
    const hasLimit = it.hasLimit === undefined || it.hasLimit === null ? true : !!it.hasLimit
    return hasLimit ? `${it.lowerLimit} ~ ${it.upperLimit}` : '目检'
  }
  const addItemRow = () => editRows.value.push(blankRow())
  // 实时判定：数值项按规格上下限，外观项填了描述即视为已检
  const rowJudge = (row) => {
    const it = itemOf(row.itemId)
    if (!it) return ''
    const hasLimit = it.hasLimit === undefined || it.hasLimit === null ? true : !!it.hasLimit
    if (!hasLimit) return row.measuredText ? '合格' : ''
    if (row.measured === undefined || row.measured === null || row.measured === '') return ''
    const v = Number(row.measured)
    return v > Number(it.upperLimit) || v < Number(it.lowerLimit) ? '不合格' : '合格'
  }

  // 新建时自动生成检验单号（可手改）；编辑时把已有明细装进表格
  config.onCreate = async () => {
    const stage = props.lockedStage || '成品'
    const res = await service({
      url: '/energy/qaInspection/nextCode',
      method: 'get',
      params: { stage }
    })
    return res.code === 0 ? { code: res.data.code } : null
  }

  config.onFormOpen = async (f, isEdit) => {
    editRows.value = [blankRow()]
    matRows.value = []
    detailReady.value = !isEdit
    lineReady.value = !isEdit
    if (!isEdit) return
    const res = await service({
      url: '/energy/qaInspectionDetail/list',
      method: 'get',
      params: { inspectionId: f.ID }
    })
    if (res.code === 0) {
      const list = res.data.list || []
      editRows.value = list.length
        ? list.map((d) => ({
            itemId: d.itemId,
            measured: d.measured,
            measuredText: d.measuredText,
            remark: d.remark
          }))
        : [blankRow()]
      detailReady.value = true
    } else {
      ElMessage.warning('检验明细没加载出来，本次保存不会改动已有明细')
    }
    // 来料检验的物料行
    if (props.lockedStage === '来料') {
      const lr = await service({
        url: '/energy/qaInspectionLine/list',
        method: 'get',
        params: { inspectionId: f.ID }
      })
      if (lr.code === 0) {
        matRows.value = (lr.data.list || []).map((d) => ({
          materialId: d.materialId,
          code: d.code,
          name: d.name,
          category: d.category,
          spec: d.spec,
          unit: d.unit,
          batchNo: d.batchNo,
          inspectQty: d.inspectQty,
          qualifiedQty: d.qualifiedQty
        }))
        lineReady.value = true
      } else {
        ElMessage.warning('物料行没加载出来，本次保存不会改动已有物料行')
      }
    }
  }

  config.afterSubmit = async (res, payload) => {
    const inspectionId = payload.ID || res.data?.id
    if (!inspectionId) return
    if (detailReady.value) {
      const details = editRows.value
        .filter((r) => r.itemId)
        .map((r) => ({
          itemId: r.itemId,
          measured: Number(r.measured) || 0,
          measuredText: r.measuredText || '',
          remark: r.remark || ''
        }))
      const out = await service({
        url: '/energy/qaInspectionDetail/saveAll',
        method: 'post',
        data: { inspectionId, details }
      })
      if (out.code !== 0) {
        ElMessage.warning(out.msg || '检验明细没存上，可用列表里的「明细」按钮补录')
      }
    }
    // 来料检验：物料行一起保存
    if (props.lockedStage === '来料' && lineReady.value) {
      const lines = matRows.value
        .filter((r) => r.materialId)
        .map((r) => ({
          materialId: r.materialId,
          code: r.code,
          name: r.name,
          category: r.category,
          spec: r.spec,
          unit: r.unit,
          batchNo: r.batchNo || '',
          inspectQty: Number(r.inspectQty) || 0,
          qualifiedQty: Number(r.qualifiedQty) || 0
        }))
      const out = await service({
        url: '/energy/qaInspectionLine/saveAll',
        method: 'post',
        data: { inspectionId, lines }
      })
      if (out.code !== 0) {
        ElMessage.warning(out.msg || '物料行没存上')
      }
    }
  }

  const itemLabel = (id) => {
    const it = items.value.find((x) => x.ID === id)
    return it ? `${it.code} ${it.name}` : `#${id}`
  }

  const loadItems = async () => {
    const res = await makeCrudApi('qaItem').all()
    if (res.code === 0) items.value = res.data.list || []
  }

  // ---- 查看详情（只读，与编辑用的 details/form 状态完全隔离） ----
  const viewDetailLoading = ref(false)
  const viewDetails = ref([])
  const viewMatRows = ref([])
  let viewLoadedId = 0

  const viewText = (v) => (v === null || v === undefined || v === '' ? '—' : v)

  const loadViewDetails = async (row) => {
    if (!row?.ID) return
    viewDetailLoading.value = true
    viewDetails.value = []
    viewMatRows.value = []
    try {
      const [detailRes, lineRes] = await Promise.all([
        service({
          url: '/energy/qaInspectionDetail/list',
          method: 'get',
          params: { inspectionId: row.ID }
        }),
        props.lockedStage === '来料'
          ? service({
              url: '/energy/qaInspectionLine/list',
              method: 'get',
              params: { inspectionId: row.ID }
            })
          : Promise.resolve({ code: 0, data: { list: [] } })
      ])
      if (detailRes.code === 0) viewDetails.value = detailRes.data.list || []
      if (lineRes.code === 0) viewMatRows.value = lineRes.data.list || []
    } finally {
      viewDetailLoading.value = false
    }
  }

  // 共享组件的详情弹窗没有对外事件，用函数 ref 在内容挂载/切换记录时加载；
  // 用已加载记录 ID 挡住同一行重复渲染造成的重复请求。
  const onViewDetailRef = (el, row) => {
    if (!el) return
    const id = row?.ID
    if (!id || viewLoadedId === id) return
    viewLoadedId = id
    loadViewDetails(row)
  }

  const loadDetails = async () => {
    detailLoading.value = true
    try {
      const res = await service({
        url: '/energy/qaInspectionDetail/list',
        method: 'get',
        params: { inspectionId: current.value.ID }
      })
      if (res.code === 0) details.value = res.data.list || []
    } finally {
      detailLoading.value = false
    }
  }

  const openDetails = async (row) => {
    current.value = row
    form.itemId = ''
    form.measured = undefined
    form.remark = ''
    detailVisible.value = true
    await loadDetails()
  }

  const addDetail = async () => {
    if (!form.itemId) {
      ElMessage.warning('请选择检验项')
      return
    }
    if (form.measured === undefined || form.measured === null) {
      ElMessage.warning('请填写实测值')
      return
    }
    adding.value = true
    try {
      const res = await service({
        url: '/energy/qaInspectionDetail/create',
        method: 'post',
        data: {
          inspectionId: current.value.ID,
          itemId: form.itemId,
          measured: currentItemIsText.value ? 0 : Number(form.measured),
          measuredText: form.measuredText || '',
          remark: form.remark
        }
      })
      if (res.code === 0) {
        ElMessage.success(`已录入，判定：${res.data.judge}`)
        form.measured = undefined
        form.remark = ''
        await loadDetails()
      } else {
        ElMessage.error(res.msg || '录入失败')
      }
    } finally {
      adding.value = false
    }
  }

  const removeDetail = (row) => {
    ElMessageBox.confirm('确定删除这条明细吗？', '提示', { type: 'warning' })
      .then(async () => {
        const res = await service({
          url: '/energy/qaInspectionDetail/delete',
          method: 'delete',
          params: { ID: row.ID }
        })
        if (res.code === 0) {
          ElMessage.success('已删除')
          await loadDetails()
        } else {
          ElMessage.error(res.msg || '删除失败')
        }
      })
      .catch(() => {})
  }

  // ---- COA 质检报告 ----
  const coaVisible = ref(false)
  const coa = ref(null)
  const coaBusy = ref(false)

  const openCoa = async (row) => {
    coaBusy.value = true
    try {
      const res = await service({
        url: '/energy/qaInspection/coa',
        method: 'get',
        params: { id: row.ID }
      })
      if (res.code === 0) {
        coa.value = res.data
        coaVisible.value = true
      } else {
        ElMessage.error(res.msg || '生成失败')
      }
    } finally {
      coaBusy.value = false
    }
  }

  const confirmCoa = async () => {
    const res = await service({
      url: '/energy/qaInspection/confirmCoa',
      method: 'post',
      data: { id: coa.value.inspectionId }
    })
    if (res.code === 0) {
      ElMessage.success(res.msg || '已出具')
      coa.value.coaNo = res.data.coaNo
      crudRef.value?.loadList?.()
    } else {
      ElMessage.error(res.msg || '操作失败')
    }
  }

  const printCoa = () => window.print()

  onMounted(loadItems)
</script>

<style scoped>
  .coa { font-size: 13px; color: #222; }
  .coa-head { text-align: center; margin-bottom: 14px; }
  .coa-title { font-size: 20px; font-weight: 700; letter-spacing: 4px; }
  .coa-sub { font-size: 11px; letter-spacing: 2px; color: #888; margin-top: 2px; }
  .coa-ent { font-size: 13px; margin-top: 8px; padding-bottom: 8px; border-bottom: 2px solid #333; }
  .coa-table { width: 100%; border-collapse: collapse; }
  .coa-table th, .coa-table td { border: 1px solid #666; padding: 5px 8px; text-align: left; }
  .coa-table th { background: #f2f2f2; font-weight: 600; white-space: nowrap; }
  .coa-foot { display: flex; justify-content: space-between; margin-top: 18px; font-size: 13px; }
  /* 查看弹窗里的只读检验结果/物料行 */
  .qa-view { margin-top: 14px; }
  .qa-view-title { margin: 14px 0 8px; font-weight: 600; font-size: 14px; }
  /* 检验单弹框下方的检验项明细 */
  .qa-lines { margin-top: 6px; padding-top: 10px; border-top: 1px dashed var(--el-border-color); }
  .qa-lines-bar { display: flex; align-items: center; gap: 10px; margin-bottom: 8px; }
  .qa-lines-title { font-weight: 600; font-size: 14px; }
  .qa-lines-tip { font-size: 12px; color: var(--el-text-color-secondary); }
</style>