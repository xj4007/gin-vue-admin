<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <!-- 维保计划 → 维保记录：带上计划 ID，登记执行时自动带出检查项 -->
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="goRecord(row)">执行</el-button>
      </template>

      <!-- 计划表单下方的检查项明细，按列表选择而不是下拉 -->
      <template #formExtra>
        <div class="plan-check">
          <div class="plan-check-bar">
            <span class="plan-check-title">检查项明细</span>
            <el-button size="small" type="primary" plain @click="openCheckPicker">选择检查项</el-button>
            <span class="plan-check-tip">从「检查项」主数据勾选，标准值/单位/备注可按本计划调整</span>
          </div>
          <el-table :data="planItems" border size="small" max-height="300">
            <el-table-column prop="name" label="检查项名称" min-width="170" />
            <el-table-column label="标准值/参考标准" min-width="190">
              <template #default="{ row }">
                <el-input v-model="row.standard" size="small" placeholder="如 ≤80、0.4~0.6" />
              </template>
            </el-table-column>
            <el-table-column label="单位" width="100">
              <template #default="{ row }">
                <el-input v-model="row.unit" size="small" placeholder="如 ℃" />
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="170">
              <template #default="{ row }">
                <el-input v-model="row.remark" size="small" placeholder="可选" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="70" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="planItems.splice($index, 1)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>
          <div v-if="!planItems.length" class="plan-check-empty">还没有检查项，请点击「选择检查项」添加</div>
        </div>
      </template>

      <!-- 查看详情里的检查项明细：只读表格，不带输入框和删除按钮 -->
      <template #detailExtra="{ row }">
        <div :ref="(el) => onDetailRef(el, row)" v-loading="detailLoading" class="detail-items">
          <div class="detail-items-title">检查项明细</div>
          <el-table :data="detailItems" border size="small" max-height="320" empty-text="该计划还没有配置检查项">
            <el-table-column label="检查项名称" min-width="170">
              <template #default="{ row: r }">{{ text(r.name) }}</template>
            </el-table-column>
            <el-table-column label="标准值/参考标准" min-width="190">
              <template #default="{ row: r }">{{ text(r.standard) }}</template>
            </el-table-column>
            <el-table-column label="单位" width="100">
              <template #default="{ row: r }">{{ text(r.unit) }}</template>
            </el-table-column>
            <el-table-column label="备注" min-width="170">
              <template #default="{ row: r }">{{ text(r.remark) }}</template>
            </el-table-column>
          </el-table>
        </div>
      </template>
    </master-crud>

    <!-- 检查项选择弹框：支持关键字筛选，多选回填 -->
    <el-dialog v-model="checkPickerVisible" title="选择检查项" width="820px" append-to-body>
      <el-form :inline="true" @keyup.enter="loadCheckItems">
        <el-form-item label="关键字">
          <el-input v-model="checkKeyword" clearable placeholder="检查项名称 / 标准 / 单位" style="width: 260px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="checkLoading" @click="loadCheckItems">查询</el-button>
        </el-form-item>
      </el-form>
      <el-table
        v-loading="checkLoading"
        :data="checkItems"
        border
        size="small"
        height="420"
        @selection-change="onCheckSelectionChange"
      >
        <el-table-column type="selection" width="46" />
        <el-table-column prop="name" label="检查项名称" min-width="190" />
        <el-table-column prop="standard" label="标准值/参考标准" min-width="220" />
        <el-table-column prop="unit" label="单位" width="90" />
        <el-table-column prop="remark" label="备注" min-width="180" />
      </el-table>
      <template #footer>
        <span class="plan-check-tip" style="margin-right: 12px">已选 {{ checkSelection.length }} 项</span>
        <el-button @click="checkPickerVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmCheckPick">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import service from '@/utils/request'
  import { toOptions } from '@/plugin/energy/constants'
  import { useDeviceTypes } from '@/plugin/energy/composables/useDeviceTypes'

  defineOptions({ name: 'DevMaintainPlan' })

  const router = useRouter()
  const crudRef = ref(null)
  const STATUSES = ['待执行', '已执行', '已跳过']
  // 设备类型取字典表 device_type，和设备台账同一份来源
  const { deviceTypeOptions } = useDeviceTypes()

  const planItems = ref([])
  const checkPickerVisible = ref(false)
  const checkKeyword = ref('')
  const checkItems = ref([])
  const checkLoading = ref(false)
  const checkSelection = ref([])

  // 用「下次到期日 - 今天」判断逾期/临期，比只看状态更直观
  const dueText = (row) => {
    if (!row.nextDate) return '未设置'
    const t = new Date(`${row.nextDate}T00:00:00`)
    const today = new Date(`${new Date().toISOString().slice(0, 10)}T00:00:00`)
    const days = Math.round((t - today) / 86400000)
    if (days < 0) return `已逾期 ${-days} 天`
    if (days === 0) return '今天到期'
    return `还剩 ${days} 天`
  }

  const loadPlanItems = async (planId) => {
    planItems.value = []
    if (!planId) return
    const res = await service({
      url: '/energy/devMaintainPlan/items',
      method: 'get',
      params: { planId }
    })
    if (res.code === 0) planItems.value = res.data.list || []
  }

  // ---- 查看详情里的检查项明细（只读，和编辑用的 planItems 完全隔离） ----
  const detailItems = ref([])
  const detailLoading = ref(false)

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)

  const loadDetailItems = async (planId) => {
    if (!planId) return
    detailLoading.value = true
    try {
      const res = await service({
        url: '/energy/devMaintainPlan/items',
        method: 'get',
        params: { planId }
      })
      detailItems.value = res.code === 0 ? res.data.list || [] : []
    } catch (e) {
      detailItems.value = []
      ElMessage.warning('检查项明细加载失败')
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
    loadDetailItems(id)
  }

  const loadCheckItems = async () => {
    checkLoading.value = true
    try {
      const res = await makeCrudApi('devCheckItem').list({
        page: 1,
        pageSize: 1000,
        keyword: checkKeyword.value || undefined
      })
      checkItems.value = res.code === 0 ? res.data.list || [] : []
    } finally {
      checkLoading.value = false
    }
  }

  const openCheckPicker = async () => {
    checkPickerVisible.value = true
    checkSelection.value = []
    checkKeyword.value = ''
    await loadCheckItems()
  }

  const onCheckSelectionChange = (rows) => {
    checkSelection.value = rows
  }

  const confirmCheckPick = () => {
    if (!checkSelection.value.length) {
      ElMessage.warning('请先勾选检查项')
      return
    }
    const exists = new Set(planItems.value.map((r) => Number(r.checkItemId)))
    let added = 0
    checkSelection.value.forEach((it) => {
      if (exists.has(Number(it.ID))) return
      exists.add(Number(it.ID))
      planItems.value.push({
        checkItemId: it.ID,
        name: it.name,
        standard: it.standard || '',
        unit: it.unit || '',
        remark: it.remark || ''
      })
      added++
    })
    checkPickerVisible.value = false
    if (!added) ElMessage.info('所选检查项已在列表中')
  }

  const goRecord = (row) => {
    router.push({ name: 'devMaintainRecord', query: { planId: row.ID } }).catch(() => {
      ElMessage.warning('维保记录页面暂不可用')
    })
  }

  const config = computed(() => ({
    title: '维保计划',
    api: makeCrudApi('devMaintainPlan'),
    actionWidth: 250,
    // 详情里有检查项明细子表，弹窗放宽一些
    detailWidth: '900px',
    columns: [
      { prop: 'code', label: '计划号', width: 130 },
      { prop: 'name', label: '计划名称', minWidth: 150 },
      { prop: 'deviceId', label: '设备', type: 'device', width: 140 },
      { prop: 'deviceType', label: '设备类型', type: 'deviceType', width: 100 },
      { prop: 'deptId', label: '车间', type: 'dept', width: 120 },
      { prop: 'cycleDays', label: '周期(天)', width: 100, align: 'right' },
      { prop: 'lastDate', label: '上次执行', width: 110 },
      { prop: 'nextDate', label: '下次到期', width: 110 },
      { prop: 'dueTip', label: '到期提醒', width: 120, formatter: dueText },
      { prop: 'owner', label: '负责人', width: 100 },
      { prop: 'status', label: '状态', width: 90, tagMap: { 待执行: 'primary', 已执行: 'success', 已跳过: 'info' } }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '计划号 / 名称' },
      { prop: 'deviceId', label: '设备', type: 'device' },
      { prop: 'deviceType', label: '设备类型', type: 'select', options: deviceTypeOptions.value },
      { prop: 'deptId', label: '车间', type: 'dept' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES) }
    ],
    fields: [
      { prop: 'code', label: '计划号', required: true, span: 12, placeholder: '如 WB-2026-001' },
      { prop: 'name', label: '计划名称', required: true, span: 12 },
      { prop: 'deviceId', label: '设备', type: 'device', required: true, span: 12 },
      { prop: 'deptId', label: '车间', type: 'dept', span: 12 },
      { prop: 'cycleDays', label: '维保周期(天)', type: 'number', precision: 0, required: true, default: 90, span: 12 },
      { prop: 'lastDate', label: '上次执行日期', type: 'date', span: 12 },
      { prop: 'owner', label: '负责人', span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES), default: '待执行', span: 12, tip: '按上次执行日期和下次到期日自动计算；已跳过可人工保留' },
      { prop: 'content', label: '保养内容', type: 'textarea' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    // 编辑时把已有检查项带出来；新增时清空
    onFormOpen: async (form, isEdit) => {
      await loadPlanItems(isEdit ? form.ID : 0)
    },
    // 计划主表保存后再保存检查项子表
    afterSubmit: async (res, payload) => {
      const planId = res.data?.id || payload.ID
      if (!planId) return
      const items = planItems.value.map((it, index) => ({
        checkItemId: it.checkItemId,
        name: it.name,
        standard: it.standard || '',
        unit: it.unit || '',
        remark: it.remark || '',
        sort: index + 1
      }))
      const saveRes = await service({
        url: '/energy/devMaintainPlan/saveItems',
        method: 'post',
        data: { planId, items }
      })
      if (saveRes.code !== 0) throw new Error(saveRes.msg || '检查项明细保存失败')
    }
  }))
</script>

<style scoped>
  .plan-check {
    margin-top: 4px;
    border-top: 1px dashed var(--el-border-color);
    padding-top: 12px;
  }
  .plan-check-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  .plan-check-title {
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
  .plan-check-tip {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .plan-check-empty {
    padding: 14px;
    text-align: center;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  /* 查看弹窗里的检查项明细 */
  .detail-items {
    margin-top: 14px;
  }
  .detail-items-title {
    margin-bottom: 8px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
</style>
