<template>
  <master-crud :config="config">
    <!-- 计划 → 工单：把未下达的部分一键生成工单，让主线往下走 -->
    <template #rowActions="{ row }">
      <el-button
        v-if="canRelease(row)"
        link
        type="primary"
        :loading="busy === row.ID"
        @click="release(row)"
      >
        下达为工单
      </el-button>
    </template>
  </master-crud>
</template>

<script setup>
  import { ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'MfgPlan' })

  const STATUSES = ['待下达', '已下达', '已完成', '已取消']
  const statusTag = { 待下达: 'info', 已下达: 'primary', 已完成: 'success', 已取消: 'danger' }

  const busy = ref(0)
  const crudRef = ref(null)

  const canRelease = (row) => row.status === '待下达' || row.status === '已下达'

  // 下达：先问清能生成多少，再一步生成，避免用户点完才发现计划已全部分配
  const release = async (row) => {
    busy.value = row.ID
    try {
      const p = await service({
        url: '/energy/mfgPlan/progress',
        method: 'get',
        params: { id: row.ID }
      })
      if (p.code !== 0) {
        ElMessage.error(p.msg || '查询计划执行情况失败')
        return
      }
      const prog = p.data || {}
      if (!prog.canGenerate) {
        ElMessage.warning((prog.blockReasons || ['该计划无法再下达']).join('；'))
        return
      }
      await ElMessageBox.confirm(
        `将按剩余计划量 ${prog.remainQty} 生成一张工单（已下达 ${prog.orderedQty}/${prog.planQty}）。` +
          `工单会继承产品、数量和日期，设备可在工单里再指定。`,
        '下达为工单',
        { type: 'info', confirmButtonText: '确认下达' }
      )
      const res = await service({
        url: '/energy/mfgPlan/genOrders',
        method: 'post',
        data: { id: row.ID }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已生成工单')
        crudRef.value?.loadList?.()
      } else {
        ElMessage.error(res.msg || '下达失败')
      }
    } catch (e) {
      // 用户取消
    } finally {
      busy.value = 0
    }
  }

  const config = {
    title: '生产计划',
    actionWidth: 280,
    api: makeCrudApi('mfgPlan'),
    columns: [
      { prop: 'code', label: '计划号', width: 140 },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct', minWidth: 200 },
      { prop: 'planQty', label: '计划数量', width: 110, align: 'right' },
      { prop: 'startDate', label: '开始日', width: 110 },
      { prop: 'endDate', label: '完成日', width: 110 },
      { prop: 'deptId', label: '负责部门', type: 'dept', width: 130 },
      { prop: 'status', label: '状态', width: 100, tagMap: statusTag },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '计划号' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES) },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct' },
      { prop: 'dateRange', label: '开始日', type: 'daterange' }
    ],
    fields: [
      { prop: 'code', label: '计划号', required: true, span: 12, placeholder: '如 JH-2026-001' },
      { prop: 'productId', label: '产品', type: 'remote', source: 'mfgProduct', required: true, span: 12 },
      { prop: 'planQty', label: '计划数量', type: 'number', required: true, span: 12 },
      { prop: 'deptId', label: '负责部门', type: 'dept', span: 12 },
      { prop: 'startDate', label: '计划开始日', type: 'date', required: true, span: 12 },
      { prop: 'endDate', label: '计划完成日', type: 'date', span: 12 },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(STATUSES), default: '待下达', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
