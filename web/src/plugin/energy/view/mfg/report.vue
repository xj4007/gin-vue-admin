<template>
  <master-crud ref="crudRef" :config="config">
    <!-- 报工 → 成品检验：按工单已报工良品数生成成品检验单，把质量环节接上 -->
    <template #rowActions="{ row }">
      <el-button
        link
        type="primary"
        :loading="busy === row.ID"
        @click="genInspection(row)"
      >
        生成成品检验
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

  defineOptions({ name: 'MfgReport' })

  const busy = ref(0)
  const crudRef = ref(null)

  // 生成成品检验：同一工单只会生成一张，重复点会提示已存在
  const genInspection = async (row) => {
    busy.value = row.ID
    try {
      await ElMessageBox.confirm(
        '将按该工单已报工的合格数生成一张成品检验单，抽样数自动取值。' +
          '检验结果需要到「成品检验」页面录入后判定。',
        '生成成品检验',
        { type: 'info', confirmButtonText: '生成' }
      )
      const res = await service({
        url: '/energy/mfgReport/genInspection',
        method: 'post',
        data: { workOrderId: row.workOrderId }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已生成成品检验单')
      } else {
        ElMessage.warning(res.msg || '生成失败')
      }
      crudRef.value?.loadList?.()
    } catch (e) {
      // 用户取消
    } finally {
      busy.value = 0
    }
  }

  // 报工只允许新增和删除：改错了删掉重录。
  // 编辑会让「工单累计数量」反复回滚，容易出错。
  const config = {
    title: '报工',
    actionWidth: 280,
    api: makeCrudApi('mfgReport'),
    edit: false,
    batch: false,
    columns: [
      { prop: 'workOrderId', label: '工单', type: 'remote', source: 'mfgWorkOrder', minWidth: 260 },
      { prop: 'reportDate', label: '报工日期', width: 120 },
      { prop: 'goodQty', label: '合格数', width: 100, align: 'right' },
      { prop: 'badQty', label: '不良数', width: 100, align: 'right' },
      { prop: 'hours', label: '工时(h)', width: 100, align: 'right' },
      { prop: 'operator', label: '报工人', width: 110 },
      { prop: 'remark', label: '备注', minWidth: 150 }
    ],
    searchFields: [
      { prop: 'workOrderId', label: '工单', type: 'remote', source: 'mfgWorkOrder' },
      { prop: 'operator', label: '报工人' },
      { prop: 'dateRange', label: '报工日期', type: 'daterange' }
    ],
    fields: [
      { prop: 'workOrderId', label: '工单', type: 'remote', source: 'mfgWorkOrder', required: true },
      { prop: 'reportDate', label: '报工日期', type: 'date', required: true, span: 12 },
      { prop: 'goodQty', label: '合格数', type: 'number', required: true, span: 12 },
      { prop: 'badQty', label: '不良数', type: 'number', default: 0, span: 12 },
      { prop: 'hours', label: '投入工时(h)', type: 'number', span: 12 },
      { prop: 'operator', label: '报工人', span: 12, placeholder: '留空自动取当前登录人' },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }
</script>
