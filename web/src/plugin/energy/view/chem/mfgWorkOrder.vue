<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <!-- 金蝶式工单操作：启动 → 领料 → 报工 → 送检 → 入库 -->
      <template #rowActions="{ row }">
        <el-button
          v-if="row.status === '待生产'"
          link
          type="success"
          :loading="busy === row.ID"
          @click="onStart(row)"
        >
          启动
        </el-button>

        <el-button
          v-if="row.status !== '待生产' && row.status !== '已关闭'"
          link
          type="primary"
          @click="go('chemRequisition', row)"
        >
          领料
        </el-button>

        <el-button
          v-if="row.status === '进行中' || row.status === '已完成'"
          link
          type="primary"
          @click="go('chemMfgReport', row)"
        >
          报工
        </el-button>

        <el-button
          v-if="row.status !== '待生产'"
          link
          type="warning"
          @click="onInspect(row)"
        >
          送检
        </el-button>

        <el-button
          v-if="row.status !== '待生产' && row.status !== '已关闭'"
          link
          type="success"
          @click="go('chemMfgInbound', row)"
        >
          入库
        </el-button>
      </template>

      <!-- 查看详情：生产进度 + 关联单据只读汇总（不提供启动/领料/报工/送检/入库等写操作） -->
      <template #detailExtra="{ row }">
        <div :ref="(el) => onDetailRef(el, row)" v-loading="detailLoading" class="detail-related">
          <div class="detail-related-title">生产进度</div>
          <el-descriptions :column="3" border size="small">
            <el-descriptions-item label="计划产量">{{ num(row.planQty) }}</el-descriptions-item>
            <el-descriptions-item label="累计报工">{{ num(row.doneQty) }}</el-descriptions-item>
            <el-descriptions-item label="合格产出">{{ num(row.outputQty) }}</el-descriptions-item>
            <el-descriptions-item label="不良数">{{ num(row.badQty) }}</el-descriptions-item>
            <el-descriptions-item label="收率">{{ rateText(row.yieldRate) }}</el-descriptions-item>
            <el-descriptions-item label="领料状态">{{ text(row.feedStatus) }}</el-descriptions-item>
            <el-descriptions-item label="入库状态">{{ text(row.inboundStatus) }}</el-descriptions-item>
            <el-descriptions-item label="计划号">{{ text(row.planCode) }}</el-descriptions-item>
          </el-descriptions>

          <div class="detail-related-title">关联单据</div>
          <el-tabs v-model="detailTab">
            <el-tab-pane :label="`领料单（${requisitions.length}）`" name="requisition">
              <el-table :data="requisitions" border size="small" max-height="260" empty-text="该工单暂无领料单">
                <el-table-column label="单据号" width="150">
                  <template #default="{ row: r }">{{ text(r.code) }}</template>
                </el-table-column>
                <el-table-column label="领料日期" width="120">
                  <template #default="{ row: r }">{{ text(r.reqDate) }}</template>
                </el-table-column>
                <el-table-column label="领料人" width="100">
                  <template #default="{ row: r }">{{ text(r.operator) }}</template>
                </el-table-column>
                <el-table-column label="状态" width="100">
                  <template #default="{ row: r }">
                    <el-tag :type="docStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </el-tab-pane>

            <el-tab-pane :label="`投料单（${feedings.length}）`" name="feeding">
              <el-table :data="feedings" border size="small" max-height="260" empty-text="该工单暂无投料单">
                <el-table-column label="单据号" width="150">
                  <template #default="{ row: r }">{{ text(r.code) }}</template>
                </el-table-column>
                <el-table-column label="投料日期" width="120">
                  <template #default="{ row: r }">{{ text(r.feedDate) }}</template>
                </el-table-column>
                <el-table-column label="计划产出量" width="120" align="right">
                  <template #default="{ row: r }">{{ num(r.outputQty) }}</template>
                </el-table-column>
                <el-table-column label="投料人" width="100">
                  <template #default="{ row: r }">{{ text(r.operator) }}</template>
                </el-table-column>
                <el-table-column label="状态" width="100">
                  <template #default="{ row: r }">
                    <el-tag :type="docStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </el-tab-pane>

            <el-tab-pane :label="`退料单（${returns.length}）`" name="return">
              <el-table :data="returns" border size="small" max-height="260" empty-text="该工单暂无退料单">
                <el-table-column label="单据号" width="150">
                  <template #default="{ row: r }">{{ text(r.code) }}</template>
                </el-table-column>
                <el-table-column label="退料日期" width="120">
                  <template #default="{ row: r }">{{ text(r.returnDate) }}</template>
                </el-table-column>
                <el-table-column label="退料数量" width="110" align="right">
                  <template #default="{ row: r }">{{ num(r.totalQty) }}</template>
                </el-table-column>
                <el-table-column label="退料原因" min-width="150">
                  <template #default="{ row: r }">{{ text(r.reason) }}</template>
                </el-table-column>
                <el-table-column label="状态" width="100">
                  <template #default="{ row: r }">
                    <el-tag :type="docStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </el-tab-pane>

            <el-tab-pane :label="`报工（${reports.length}）`" name="report">
              <el-table :data="reports" border size="small" max-height="260" empty-text="该工单暂无报工记录">
                <el-table-column label="报工日期" width="120">
                  <template #default="{ row: r }">{{ text(r.reportDate) }}</template>
                </el-table-column>
                <el-table-column label="合格数" width="100" align="right">
                  <template #default="{ row: r }">{{ num(r.goodQty) }}</template>
                </el-table-column>
                <el-table-column label="不良数" width="100" align="right">
                  <template #default="{ row: r }">{{ num(r.badQty) }}</template>
                </el-table-column>
                <el-table-column label="投入工时" width="100" align="right">
                  <template #default="{ row: r }">{{ num(r.hours) }}</template>
                </el-table-column>
                <el-table-column label="报工人" min-width="100">
                  <template #default="{ row: r }">{{ text(r.operator) }}</template>
                </el-table-column>
              </el-table>
            </el-tab-pane>

            <el-tab-pane :label="`入库单（${inbounds.length}）`" name="inbound">
              <el-table :data="inbounds" border size="small" max-height="260" empty-text="该工单暂无入库单">
                <el-table-column label="单据号" width="150">
                  <template #default="{ row: r }">{{ text(r.code) }}</template>
                </el-table-column>
                <el-table-column label="入库日期" width="120">
                  <template #default="{ row: r }">{{ text(r.inboundDate) }}</template>
                </el-table-column>
                <el-table-column label="合计数量" width="110" align="right">
                  <template #default="{ row: r }">{{ num(r.totalQty) }}</template>
                </el-table-column>
                <el-table-column label="保管员" width="100">
                  <template #default="{ row: r }">{{ text(r.keeper) }}</template>
                </el-table-column>
                <el-table-column label="状态" width="100">
                  <template #default="{ row: r }">
                    <el-tag :type="docStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                  </template>
                </el-table-column>
              </el-table>
            </el-tab-pane>
          </el-tabs>
        </div>
      </template>
    </master-crud>
  </div>
</template>

<script setup>
  import { ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { loadOption } from '@/plugin/energy/components/options'
  import { MFG_INBOUND_STATES, toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemMfgWorkOrder' })

  const router = useRouter()
  const crudRef = ref(null)
  const busy = ref(0)

  const STATUSES = ['待生产', '进行中', '已完成', '已关闭']
  const FEED_STATES = ['未领料', '部分领料', '已领料']
  // 入库状态由后端按已审核生产入库量自动回算，前端只用于筛选/展示
  const INBOUND_STATES = MFG_INBOUND_STATES
  const INBOUND_TAG_MAP = { 未入库: 'info', 部分入库: 'warning', 完全入库: 'success' }

  // ---- 查看详情：生产进度 + 关联单据只读汇总 ----
  const detailLoading = ref(false)
  const detailTab = ref('requisition')
  const requisitions = ref([])
  const feedings = ref([])
  const returns = ref([])
  const reports = ref([])
  const inbounds = ref([])

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)
  const num = (v, d = 2) => {
    if (v === null || v === undefined || v === '' || Number.isNaN(Number(v))) return '—'
    return Number(v).toLocaleString('zh-CN', { minimumFractionDigits: d, maximumFractionDigits: d })
  }
  // 收率和列表同一口径：0 表示还没领料/还没入库，显示 — 而不是 0%
  const rateText = (v) => {
    const n = Number(v || 0)
    return n > 0 ? (n * 100).toFixed(1) + '%' : '—'
  }
  const docStatusType = (s) => ({ 待审核: 'info', 已审核: 'success', 已作废: 'danger' })[s] || 'info'

  // 关联单据全部复用现有只读 list 接口（领料/投料/退料/入库支持 orderId，报工支持 workOrderId）
  const fetchList = async (url, params) => {
    const res = await service({ url, method: 'get', params: { ...params, page: 1, pageSize: 100 } })
    return res.code === 0 ? res.data.list || [] : []
  }

  const loadDetail = async (orderId) => {
    if (!orderId) return
    detailLoading.value = true
    try {
      const [req, feed, ret, rep, inb] = await Promise.all([
        fetchList('/energy/mfgRequisition/list', { orderId }),
        fetchList('/energy/mfgFeeding/list', { orderId }),
        fetchList('/energy/mfgReturn/list', { orderId }),
        fetchList('/energy/mfgReport/list', { workOrderId: orderId }),
        fetchList('/energy/mfgInbound/list', { orderId })
      ])
      requisitions.value = req
      feedings.value = feed
      returns.value = ret
      reports.value = rep
      inbounds.value = inb
    } catch (e) {
      requisitions.value = []
      feedings.value = []
      returns.value = []
      reports.value = []
      inbounds.value = []
      ElMessage.warning('关联单据加载失败')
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

  // 选中物料后自动带出该物料启用中的配方和工艺路线。
  // 编辑旧工单时如果 bomId/routeId 还是 0，也按物料补默认值，用户不用再手选。
  const applyMaterialDefaults = async (form, force = false) => {
    const productId = Number(form.productId || 0)
    if (!productId) return
    const [boms, routes] = await Promise.all([loadOption('bom'), loadOption('route')])
    const pick = (list) =>
      (list || []).find((r) => Number(r.materialId) === productId && (!r.status || r.status === '启用'))
    const bom = pick(boms)
    const route = pick(routes)
    if (force) {
      // 用户主动换物料时以新物料的默认配方/工艺为准，找不到就清空旧关联
      form.bomId = bom ? bom.ID : ''
      form.routeId = route ? route.ID : ''
      return
    }
    if (bom && (!form.bomId || Number(form.bomId) === 0)) form.bomId = bom.ID
    if (route && (!form.routeId || Number(form.routeId) === 0)) form.routeId = route.ID
  }

  // 生产工单：字段和状态对齐甲方金蝶系统的工单列表。
  // 领料状态由领料单/退料单审核时自动回写，不能手工改。
  const config = {
    title: '生产工单',
    api: makeCrudApi('mfgWorkOrder'),
    actionWidth: 320,
    dialogWidth: '900px',
    // 详情里有生产进度 + 5 类关联单据，弹窗放宽一些
    detailWidth: '1000px',
    columns: [
      { prop: 'code', label: '工单号', width: 165 },
      // 计划号：由 PlanID 关联生产计划自动回填（下达和手工建单都会写），
      // 计划改号/历史数据由后端启动时回填，不依赖前端再查一次计划表。
      { prop: 'planCode', label: '计划号', width: 150 },
      { prop: 'batchNo', label: '生产批号', width: 165 },
      { prop: 'productId', label: '物料', type: 'remote', source: 'mdmMaterial', minWidth: 200 },
      { prop: 'planQty', label: '计划产量', width: 105, align: 'right' },
      { prop: 'outputQty', label: '合格产出', width: 110, align: 'right' },
      {
        prop: 'yieldRate',
        label: '收率',
        width: 100,
        align: 'right',
        // 收率 = 合格产出 ÷ 投料总量。
        // 值为 0 只有两种情况：还没领料（分母 0），或领了但还没入库（分子 0）。
        // 两种都是「算不出来」而不是「收率 0%」，所以显示 —，
        // 原因看相邻的「领料状态」列。
        formatter: (r) => {
          const v = Number(r.yieldRate || 0)
          return v > 0 ? (v * 100).toFixed(1) + '%' : '—'
        }
      },
      { prop: 'feedStatus', label: '领料状态', width: 105, tagMap: { 未领料: 'danger', 部分领料: 'warning', 已领料: 'success' } },
      { prop: 'inboundStatus', label: '入库状态', width: 105, tagMap: INBOUND_TAG_MAP },
      { prop: 'team', label: '班组', width: 130 },
      { prop: 'deptId', label: '生产车间', type: 'dept', width: 130 },
      { prop: 'deviceId', label: '主设备', type: 'device', width: 130 },
      { prop: 'startDate', label: '开工日', width: 110 },
      { prop: 'dueDate', label: '交期', width: 110 },
      {
        prop: 'status',
        label: '业务状态',
        width: 100,
        tagMap: { 待生产: 'info', 进行中: 'primary', 已完成: 'success', 已关闭: 'danger' }
      }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '工单号 / 计划号 / 批号 / 班组' },
      { prop: 'planId', label: '计划号', type: 'remote', source: 'mfgPlan' },
      { prop: 'status', label: '业务状态', type: 'select', options: toOptions(STATUSES) },
      { prop: 'feedStatus', label: '领料状态', type: 'select', options: toOptions(FEED_STATES) },
      { prop: 'inboundStatus', label: '入库状态', type: 'select', options: toOptions(INBOUND_STATES) },
      { prop: 'batchNo', label: '批号', placeholder: '精确匹配' },
      { prop: 'dateRange', label: '开工日', type: 'daterange' }
    ],
    fields: [
      { prop: 'code', label: '单据编号', required: true, span: 12, placeholder: '如 GD-202611-01' },
      {
        prop: 'planId',
        label: '计划号',
        type: 'remote',
        source: 'mfgPlan',
        span: 12,
        tip: '从生产计划里选，工单上的计划号会按计划主数据自动带出；留空为独立工单，不参与计划完成判定'
      },
      {
        prop: 'batchNo',
        label: '生产批号',
        span: 12,
        placeholder: '如 LQ0012611001-A',
        tip: '批号跟着货走：领料 → 入库 → 出库 → 追溯，化工必须填'
      },
      {
        prop: 'productId',
        label: '物料编码/名称',
        type: 'remote',
        source: 'mdmMaterial',
        required: true,
        span: 12,
        onChange: (form) => applyMaterialDefaults(form, true)
      },
      { prop: 'planQty', label: '计划产量', type: 'number', required: true, span: 12 },
      { prop: 'bomId', label: '配方', type: 'remote', source: 'bom', span: 12 },
      { prop: 'routeId', label: '工艺路线', type: 'remote', source: 'route', span: 12 },
      { prop: 'deptId', label: '生产车间', type: 'dept', span: 12 },
      {
        prop: 'teamId',
        label: '班组',
        type: 'remote',
        source: 'mdmTeam',
        span: 12,
        tip: '班组从主数据选，不要在备注里手写，否则班组产量统计会乱'
      },
      { prop: 'deviceId', label: '主设备', type: 'device', span: 12 },
      { prop: 'startDate', label: '开工日', type: 'date', required: true, span: 12 },
      { prop: 'dueDate', label: '交期', type: 'date', span: 12 },
      {
        prop: 'status',
        label: '业务状态',
        type: 'select',
        options: toOptions(STATUSES),
        default: '待生产',
        span: 12,
        tip: '新建默认「待生产」，点【启动】后变「进行中」；报工满计划量且有入库后自动变「已完成」'
      },
      {
        prop: 'inboundStatus',
        label: '入库状态',
        span: 12,
        disabled: true,
        tip: '按生产入库单的审核/弃审自动回算：未入库 / 部分入库 / 完全入库，不能手工修改'
      },
      {
        prop: 'yieldRate',
        label: '收率',
        type: 'number',
        span: 12,
        tip: '合格产出 ÷ 投料总量，由生产入库自动回写。配方 1.27 吨料出 1 吨货，收率上限约 0.79，0.6~0.8 属正常'
      },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    // 编辑打开时补默认配方/工艺；新增时由物料 onChange 触发
    onFormOpen: async (form, isEdit) => {
      if (isEdit) await applyMaterialDefaults(form, false)
    }
  }

  // ---- 工单动作 ----

  // 启动：待生产 → 进行中
  const onStart = async (row) => {
    busy.value = row.ID
    try {
      const res = await service({
        url: '/energy/mfgWorkOrder/start',
        method: 'post',
        data: { id: row.ID }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已启动')
        crudRef.value?.loadList?.()
      } else {
        ElMessage.error(res.msg || '启动失败')
      }
    } finally {
      busy.value = 0
    }
  }

  // 送检：跳到成品检验单新增页，工单号、批号、物料、送检数/抽检数自动带出
  const onInspect = (row) => {
    router
      .push({ name: 'qaFinal', query: { orderId: row.ID } })
      .catch(() => ElMessage.warning('目标页面暂不可用'))
  }

  // 领料/报工/入库：跳到对应页面并带上工单号，省得手输
  const go = (routeName, row) => {
    router
      .push({ name: routeName, query: { orderId: row.ID, orderCode: row.code } })
      .catch(() => ElMessage.warning('目标页面暂不可用'))
  }
</script>

<style scoped>
  /* 查看弹窗里的生产进度 / 关联单据 */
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
