<template>
  <master-crud :config="config">
    <!-- 详情弹窗里的关联记录（只读）：维保计划 / 维修单 / 状态流水。
         共享组件只在当前角色有 view 按钮权限时才显示「查看」，这里只补充详情内容。 -->
    <template #detailExtra="{ row }">
      <div :ref="(el) => onDetailRef(el, row)" v-loading="relatedLoading" class="detail-related">
        <div class="detail-related-title">关联记录</div>
        <el-tabs v-model="relatedTab">
          <el-tab-pane :label="`维保计划（${maintainPlans.length}）`" name="maintain">
            <el-table :data="maintainPlans" border size="small" max-height="280" empty-text="该设备暂无维保计划">
              <el-table-column label="计划号" width="130">
                <template #default="{ row: r }">{{ text(r.code) }}</template>
              </el-table-column>
              <el-table-column label="计划名称" min-width="160">
                <template #default="{ row: r }">{{ text(r.name) }}</template>
              </el-table-column>
              <el-table-column label="周期(天)" width="90" align="right">
                <template #default="{ row: r }">{{ text(r.cycleDays) }}</template>
              </el-table-column>
              <el-table-column label="上次执行" width="110">
                <template #default="{ row: r }">{{ text(r.lastDate) }}</template>
              </el-table-column>
              <el-table-column label="下次到期" width="110">
                <template #default="{ row: r }">{{ text(r.nextDate) }}</template>
              </el-table-column>
              <el-table-column label="状态" width="90">
                <template #default="{ row: r }">
                  <el-tag :type="planStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="`维修单（${repairs.length}）`" name="repair">
            <el-table :data="repairs" border size="small" max-height="280" empty-text="该设备暂无维修单">
              <el-table-column label="维修单号" width="140">
                <template #default="{ row: r }">{{ text(r.code) }}</template>
              </el-table-column>
              <el-table-column label="报修时间" width="140">
                <template #default="{ row: r }">{{ text(r.reportAt) }}</template>
              </el-table-column>
              <el-table-column label="故障类别" width="110">
                <template #default="{ row: r }">{{ text(r.faultType) }}</template>
              </el-table-column>
              <el-table-column label="故障现象" min-width="160">
                <template #default="{ row: r }">{{ text(r.faultDesc) }}</template>
              </el-table-column>
              <el-table-column label="维修人" width="100">
                <template #default="{ row: r }">{{ text(r.repairer) }}</template>
              </el-table-column>
              <el-table-column label="状态" width="90">
                <template #default="{ row: r }">
                  <el-tag :type="repairStatusType(r.status)" size="small">{{ text(r.status) }}</el-tag>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="`状态流水（${statusLogs.length}）`" name="status">
            <el-table :data="statusLogs" border size="small" max-height="280" empty-text="该设备暂无状态流水">
              <el-table-column label="切换时间" width="170">
                <template #default="{ row: r }">{{ text(r.changedAt) }}</template>
              </el-table-column>
              <el-table-column label="原状态" width="100">
                <template #default="{ row: r }">{{ text(r.fromStatus) }}</template>
              </el-table-column>
              <el-table-column label="新状态" width="100">
                <template #default="{ row: r }">{{ text(r.toStatus) }}</template>
              </el-table-column>
              <el-table-column label="操作人" width="110">
                <template #default="{ row: r }">{{ text(r.operator) }}</template>
              </el-table-column>
              <el-table-column label="备注" min-width="160">
                <template #default="{ row: r }">{{ text(r.remark) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>
        </el-tabs>
      </div>
    </template>
  </master-crud>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import service from '@/utils/request'
  import { toOptions } from '@/plugin/energy/constants'
  import { useEnergyTypes } from '@/plugin/energy/composables/useEnergyTypes'
  import { useDeviceTypes } from '@/plugin/energy/composables/useDeviceTypes'
  import { useDeviceClasses } from '@/plugin/energy/composables/useDeviceClasses'

  defineOptions({ name: 'EnergyDevice' })

  const { energyTypeOptions } = useEnergyTypes()
  // 设备类型以字典「设备类型(device_type)」为准，与维保计划/记录/维修列表的筛选同一份来源
  const { deviceTypeOptions } = useDeviceTypes()
  // 设备分类以字典「设备分类(device_class)」为准，与工艺路线工序步骤同一份来源
  const { deviceClassOptions } = useDeviceClasses()

  // ---- 查看详情里的关联记录（只读，不提供任何写操作） ----
  const relatedTab = ref('maintain')
  const relatedLoading = ref(false)
  const maintainPlans = ref([])
  const repairs = ref([])
  const statusLogs = ref([])

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)
  const planStatusType = (s) => ({ 待执行: 'primary', 已执行: 'success', 已跳过: 'info' })[s] || 'info'
  const repairStatusType = (s) =>
    ({ 待处理: 'danger', 维修中: 'warning', 已修复: 'success', 已关闭: 'info' })[s] || 'info'

  // 关联记录复用现有只读 list 接口（都支持 deviceId 过滤），设备维度记录量小，一次取前 100 条
  const fetchList = async (url, deviceId) => {
    const res = await service({ url, method: 'get', params: { deviceId, page: 1, pageSize: 100 } })
    return res.code === 0 ? res.data.list || [] : []
  }

  const loadRelated = async (deviceId) => {
    if (!deviceId) return
    relatedLoading.value = true
    try {
      const [plans, repairRows, logs] = await Promise.all([
        fetchList('/energy/devMaintainPlan/list', deviceId),
        fetchList('/energy/devRepair/list', deviceId),
        fetchList('/energy/devStatusLog/list', deviceId)
      ])
      maintainPlans.value = plans
      repairs.value = repairRows
      statusLogs.value = logs
    } catch (e) {
      maintainPlans.value = []
      repairs.value = []
      statusLogs.value = []
      ElMessage.warning('关联记录加载失败')
    } finally {
      relatedLoading.value = false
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
    loadRelated(id)
  }

  const config = computed(() => ({
    title: '设备',
    api: makeCrudApi('device'),
    excel: { path: 'device', title: '设备台账', referenceHint: '所属部门、所属区域可填写名称或编码。' },
    // 详情里有 3 张关联记录表，弹窗放宽一些
    detailWidth: '980px',
    columns: [
      { prop: 'code', label: '设备编号', width: 130 },
      { prop: 'name', label: '设备名称', minWidth: 150 },
      { prop: 'deviceClass', label: '设备分类', width: 110 },
      { prop: 'deviceType', label: '设备类型', width: 110 },
      {
        prop: 'status',
        label: '状态',
        width: 90,
        tagMap: { 运行: 'success', 待机: 'info', 故障: 'danger', 维保: 'warning', 停用: 'info' }
      },
      { prop: 'vendor', label: '厂商', width: 120 },
      { prop: 'model', label: '型号', width: 110 },
      { prop: 'deptId', label: '所属部门', type: 'dept', width: 140 },
      { prop: 'areaId', label: '所属区域', type: 'area', width: 130 },
      { prop: 'ratedPower', label: '额定功率(kW)', width: 130, align: 'right' },
      { prop: 'energyType', label: '能耗类型', width: 100 },
      { prop: 'loadFactor', label: '负载系数', width: 100, align: 'right' },
      { prop: 'dutyHours', label: '日运行(h)', width: 100, align: 'right' },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '设备名称 / 编号' },
      { prop: 'areaId', label: '区域', type: 'area' },
      { prop: 'deviceClass', label: '分类', type: 'select', options: deviceClassOptions.value },
      { prop: 'deviceType', label: '设备类型', type: 'select', options: deviceTypeOptions.value },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['运行', '待机', '故障', '维保', '停用']) }
    ],
    fields: [
      { prop: 'code', label: '设备编号', required: true, span: 12, placeholder: '如 #A-2022001' },
      { prop: 'name', label: '设备名称', required: true, span: 12 },
      {
        prop: 'deviceClass',
        label: '设备分类',
        type: 'select',
        options: deviceClassOptions.value,
        span: 12,
        tip: '取字典「设备分类」(device_class)：反应釜/精馏塔/储罐/换热器…；生产订单和投料单按这个关联生产设备，要给下拉加值请到「系统管理 → 字典管理」维护'
      },
      {
        prop: 'deviceType',
        label: '设备类型',
        type: 'select',
        options: deviceTypeOptions.value,
        span: 12,
        tip: '取字典「设备类型」(device_type)：生产设备/动力设备/暖通设备…，决定能耗模型的默认班制；要给下拉加值请到「系统管理 → 字典管理」维护'
      },
      { prop: 'deptId', label: '所属部门', type: 'dept', span: 12 },
      { prop: 'areaId', label: '所属区域', type: 'area', span: 12 },
      { prop: 'ratedPower', label: '额定功率(kW)', type: 'number', span: 12 },
      {
        prop: 'energyType',
        label: '能耗类型',
        type: 'select',
        options: energyTypeOptions.value,
        default: '电',
        span: 12,
        tip: '决定折标煤系数与单位，一般设备都是「电」'
      },
      {
        prop: 'loadFactor',
        label: '负载系数',
        type: 'number',
        precision: 2,
        default: 0.75,
        span: 12,
        tip: '设备实际负荷与额定功率之比，0.75 表示平均跑在 75% 负荷'
      },
      {
        prop: 'dutyHours',
        label: '日运行小时',
        type: 'number',
        precision: 1,
        default: 8,
        span: 12,
        tip: '没有状态流水时的兜底值：能耗 = 功率×时长×负载系数'
      },
      {
        prop: 'status',
        label: '设备状态',
        type: 'select',
        options: toOptions(['运行', '待机', '故障', '维保', '停用']),
        default: '待机',
        span: 12
      },
      { prop: 'vendor', label: '厂商', span: 12 },
      { prop: 'model', label: '型号', span: 12 },
      { prop: 'serialNo', label: '出厂/资产编号', span: 12 },
      { prop: 'commissionDate', label: '投运日期', type: 'date', span: 12 },
      { prop: 'maintainCycle', label: '默认维保周期(天)', type: 'number', precision: 0, span: 12 },
      { prop: 'location', label: '安装位置', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }))
</script>

<style scoped>
  /* 查看弹窗里的关联记录：与「更多信息」之间留点间距 */
  .detail-related {
    margin-top: 14px;
  }
  .detail-related-title {
    margin-bottom: 8px;
    font-weight: 600;
    color: var(--el-text-color-primary);
  }
</style>
