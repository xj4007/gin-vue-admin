<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="viewRecordItems(row)">详情</el-button>
      </template>

      <!-- 登记执行时录入每个检查项的实际结果 -->
      <template #formExtra>
        <div class="record-check">
          <div class="record-check-bar">
            <span class="record-check-title">检查项明细</span>
            <span class="record-check-tip">
              按维保计划带出；请填写实际值、是否合格和备注
            </span>
          </div>
          <el-table :data="recordItems" border size="small" max-height="320">
            <el-table-column prop="name" label="检查项名称" min-width="160" />
            <el-table-column prop="standard" label="标准值/参考标准" min-width="180" />
            <el-table-column prop="unit" label="单位" width="90" />
            <el-table-column label="实际值" width="170">
              <template #default="{ row }">
                <el-input v-model="row.actualValue" size="small" placeholder="填写实际值" />
              </template>
            </el-table-column>
            <el-table-column label="是否合格" width="120">
              <template #default="{ row }">
                <el-select v-model="row.qualified" clearable size="small" placeholder="请选择">
                  <el-option label="合格" value="合格" />
                  <el-option label="不合格" value="不合格" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="170">
              <template #default="{ row }">
                <el-input v-model="row.remark" size="small" placeholder="可选" />
              </template>
            </el-table-column>
          </el-table>
          <div v-if="!recordItems.length" class="record-check-empty">
            该维保计划还没有配置检查项，请先到「维保计划」里选择检查项。
          </div>
        </div>
      </template>
    </master-crud>

    <el-dialog v-model="viewVisible" title="检查项详情" width="900px">
      <el-table v-loading="viewLoading" :data="viewItems" border size="small" max-height="520">
        <el-table-column prop="name" label="检查项名称" min-width="160" />
        <el-table-column prop="standard" label="标准值/参考标准" min-width="180" />
        <el-table-column prop="unit" label="单位" width="90" />
        <el-table-column prop="actualValue" label="实际值" width="150" />
        <el-table-column label="是否合格" width="100">
          <template #default="{ row }">
            <el-tag :type="row.qualified === '合格' ? 'success' : row.qualified === '不合格' ? 'danger' : 'info'" size="small">
              {{ row.qualified || '—' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="180" />
      </el-table>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import service from '@/utils/request'
  import { toOptions } from '@/plugin/energy/constants'
  import { useDeviceTypes } from '@/plugin/energy/composables/useDeviceTypes'

  defineOptions({ name: 'DevMaintainRecord' })

  const crudRef = ref(null)
  const recordItems = ref([])
  const viewVisible = ref(false)
  const viewLoading = ref(false)
  const viewItems = ref([])
  // 设备类型取字典表 device_type，和设备台账同一份来源
  const { deviceTypeOptions } = useDeviceTypes()

  const resetRecordItems = () => {
    recordItems.value = []
  }

  const loadPlanItems = async (planId) => {
    recordItems.value = []
    if (!planId) return
    const res = await service({
      url: '/energy/devMaintainPlan/items',
      method: 'get',
      params: { planId }
    })
    if (res.code !== 0) {
      ElMessage.warning(res.msg || '带出维保计划检查项失败')
      return
    }
    recordItems.value = (res.data.list || []).map((it) => ({
      planItemId: it.ID,
      checkItemId: it.checkItemId,
      name: it.name,
      standard: it.standard || '',
      unit: it.unit || '',
      actualValue: '',
      qualified: '',
      remark: ''
    }))
  }

  const viewRecordItems = async (row) => {
    viewVisible.value = true
    viewLoading.value = true
    try {
      const res = await service({
        url: '/energy/devMaintainRecord/items',
        method: 'get',
        params: { recordId: row.ID }
      })
      viewItems.value = res.code === 0 ? res.data.list || [] : []
    } finally {
      viewLoading.value = false
    }
  }

  // 费用只有「没填」才显示「-」：后端 cost 是可空数值，NULL 表示没填，0 表示确实花了 0 元。
  // 注意不能用 Number(row.cost) 判断，那样会把用户填的 0 也吞掉。
  const costText = (row) => {
    const v = row.cost
    if (v === null || v === undefined || v === '') return '-'
    return v
  }

  // 登记执行后自动把计划「下次到期日」顺延一个周期，所以不允许编辑，
  // 删掉重录即可（删除时也会重算计划的到期日）。
  const config = computed(() => ({
    title: '维保记录',
    api: makeCrudApi('devMaintainRecord'),
    edit: false,
    batch: false,
    actionWidth: 230,
    prefill: { planId: 'planId' },
    columns: [
      { prop: 'planId', label: '维保计划', type: 'remote', source: 'devMaintainPlan', minWidth: 230 },
      { prop: 'deviceId', label: '设备', type: 'device', width: 150 },
      { prop: 'deviceType', label: '设备类型', type: 'deviceType', width: 100 },
      { prop: 'executeDate', label: '执行日期', width: 120 },
      { prop: 'executor', label: '执行人', width: 100 },
      { prop: 'result', label: '结果', width: 100 },
      { prop: 'cost', label: '费用(元)', width: 110, align: 'right', formatter: costText },
      { prop: 'content', label: '实际保养内容', minWidth: 180 }
    ],
    searchFields: [
      { prop: 'deviceId', label: '设备', type: 'device' },
      { prop: 'deviceType', label: '设备类型', type: 'select', options: deviceTypeOptions.value },
      { prop: 'planId', label: '计划', type: 'remote', source: 'devMaintainPlan' },
      { prop: 'dateRange', label: '执行日期', type: 'daterange' }
    ],
    fields: [
      {
        prop: 'planId',
        label: '维保计划',
        type: 'remote',
        source: 'devMaintainPlan',
        required: true,
        onChange: (form) => loadPlanItems(form.planId)
      },
      { prop: 'executeDate', label: '执行日期', type: 'date', required: true, span: 12 },
      { prop: 'executor', label: '执行人', span: 12 },
      { prop: 'result', label: '结果', type: 'select', options: toOptions(['正常', '异常', '需跟进']), default: '正常', span: 12 },
      // nullable：不填就提交 null（列表显示「-」），填 0 则如实保存 0
      { prop: 'cost', label: '费用(元)', type: 'number', nullable: true, span: 12 },
      { prop: 'content', label: '实际保养内容', type: 'textarea' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onFormOpen: () => {
      resetRecordItems()
    },
    afterSubmit: async (res, payload) => {
      const recordId = res.data?.id || payload.ID
      if (!recordId) return
      const items = recordItems.value.map((it, index) => ({
        planItemId: it.planItemId,
        checkItemId: it.checkItemId,
        name: it.name,
        standard: it.standard || '',
        unit: it.unit || '',
        actualValue: it.actualValue || '',
        qualified: it.qualified || '',
        remark: it.remark || '',
        sort: index + 1
      }))
      const saveRes = await service({
        url: '/energy/devMaintainRecord/saveItems',
        method: 'post',
        data: { recordId, items }
      })
      if (saveRes.code !== 0) throw new Error(saveRes.msg || '检查项结果保存失败')
    }
  }))
</script>

<style scoped>
  .record-check {
    margin-top: 4px;
    border-top: 1px dashed var(--el-border-color);
    padding-top: 12px;
  }
  .record-check-bar {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 8px;
  }
  .record-check-title {
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
  .record-check-tip {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .record-check-empty {
    padding: 14px;
    text-align: center;
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
</style>
