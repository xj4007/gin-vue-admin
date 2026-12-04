<template>
  <div>
    <el-tabs v-model="tab">
      <el-tab-pane label="设备状态" name="status">
        <div class="gva-search-box">
          <el-form :inline="true" @keyup.enter="onSearch">
            <el-form-item label="关键字">
              <el-input v-model="keyword" placeholder="设备编号 / 名称" clearable style="width: 200px" />
            </el-form-item>
            <el-form-item label="类型">
              <el-select v-model="typeFilter" clearable placeholder="全部" style="width: 140px">
                <el-option v-for="t in typeOptions" :key="t" :label="t" :value="t" />
              </el-select>
            </el-form-item>
            <el-form-item label="安装位置">
              <el-input v-model="locationFilter" placeholder="模糊匹配" clearable style="width: 160px" />
            </el-form-item>
            <el-form-item label="状态">
              <el-select v-model="statusFilter" clearable placeholder="全部" style="width: 130px">
                <el-option v-for="s in STATUSES" :key="s" :label="s" :value="s" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" icon="search" @click="onSearch">查询</el-button>
              <el-button icon="refresh" @click="onReset">重置</el-button>
            </el-form-item>
          </el-form>
        </div>

        <div class="gva-table-box">
          <el-alert
            type="info"
            :closable="false"
            show-icon
            title="设备状态由人工切换，切换记录会写进「状态流水」，设备驾驶舱的运开率按流水时长计算。"
            style="margin-bottom: 12px"
          />
          <el-table v-loading="loading" :data="devices" border>
            <el-table-column prop="code" label="设备编号" width="140" show-overflow-tooltip />
            <el-table-column prop="name" label="设备名称" min-width="160" show-overflow-tooltip />
            <el-table-column prop="deviceType" label="类型" width="110" show-overflow-tooltip />
            <el-table-column label="当前状态" width="110">
              <template #default="{ row }">
                <el-tag :type="statusType(row.status)" size="small">{{ row.status || '未设置' }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="vendor" label="厂商" width="130" show-overflow-tooltip />
            <el-table-column prop="model" label="型号" width="120" show-overflow-tooltip />
            <el-table-column prop="location" label="安装位置" min-width="140" show-overflow-tooltip />
            <el-table-column v-if="canView || canSwitch" label="操作" :width="actionWidth" fixed="right">
              <template #default="{ row }">
                <el-button v-if="canView" link type="primary" @click="openDetail(row)">查看</el-button>
                <el-button v-if="canSwitch" link type="primary" @click="openSwitch(row)">切换状态</el-button>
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
              @current-change="loadDevices"
              @size-change="onSizeChange"
            />
          </div>
        </div>
      </el-tab-pane>

      <el-tab-pane label="状态流水" name="log">
        <div class="gva-search-box">
          <el-form :inline="true" @keyup.enter="onLogSearch">
            <el-form-item label="设备">
              <el-select v-model="logDeviceId" clearable placeholder="全部" filterable style="width: 220px">
                <el-option v-for="d in allDevices" :key="d.ID" :label="`${d.code} ${d.name}`" :value="d.ID" />
              </el-select>
            </el-form-item>
            <el-form-item>
              <el-button type="primary" icon="search" @click="onLogSearch">查询</el-button>
              <el-button icon="refresh" @click="onLogReset">重置</el-button>
            </el-form-item>
          </el-form>
        </div>
        <div class="gva-table-box">
          <el-table v-loading="logLoading" :data="logs" border>
            <el-table-column label="设备" min-width="180" show-overflow-tooltip>
              <template #default="{ row }">{{ deviceName(row.deviceId) }}</template>
            </el-table-column>
            <el-table-column prop="fromStatus" label="原状态" width="110" show-overflow-tooltip />
            <el-table-column label="新状态" width="110">
              <template #default="{ row }">
                <el-tag :type="statusType(row.toStatus)" size="small">{{ row.toStatus }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="ChangedAt" label="切换时间" width="180" show-overflow-tooltip>
              <template #default="{ row }">{{ row.changedAt || row.ChangedAt }}</template>
            </el-table-column>
            <el-table-column prop="operator" label="操作人" width="110" show-overflow-tooltip />
            <el-table-column prop="remark" label="备注" min-width="160" show-overflow-tooltip />
          </el-table>

          <div class="gva-pagination">
            <el-pagination
              v-model:current-page="logPage"
              v-model:page-size="logPageSize"
              :total="logTotal"
              :page-sizes="[10, 20, 50, 100]"
              layout="total, sizes, prev, pager, next, jumper"
              @current-change="loadLogs"
              @size-change="onLogSizeChange"
            />
          </div>
        </div>
      </el-tab-pane>
    </el-tabs>

    <el-dialog v-model="dialogVisible" :title="`切换状态 — ${current.name || ''}`" width="460px">
      <el-form label-width="90px">
        <el-form-item label="当前状态">
          <el-tag :type="statusType(current.status)" size="small">{{ current.status }}</el-tag>
        </el-form-item>
        <el-form-item label="切换为">
          <el-select v-model="form.status" style="width: 100%">
            <el-option v-for="s in STATUSES" :key="s" :label="s" :value="s" :disabled="s === current.status" />
          </el-select>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" placeholder="如：产线换型停机 / 轴承异响待修" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitSwitch">确定</el-button>
      </template>
    </el-dialog>

    <!-- 查看详情：只读展示设备台账字段；不含任何保存/切换操作 -->
    <el-dialog
      v-model="detailVisible"
      :title="`设备详情 — ${detailRow.code || ''} ${detailRow.name || ''}`"
      width="860px"
      top="6vh"
    >
      <el-descriptions v-if="detailRow.ID" :column="2" border>
        <el-descriptions-item label="设备编号">{{ text(detailRow.code) }}</el-descriptions-item>
        <el-descriptions-item label="设备名称">{{ text(detailRow.name) }}</el-descriptions-item>
        <el-descriptions-item label="类型">{{ text(detailRow.deviceType) }}</el-descriptions-item>
        <el-descriptions-item label="当前状态">
          <el-tag :type="statusType(detailRow.status)" size="small">{{ detailRow.status || '未设置' }}</el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="所属部门">{{ deptMap[detailRow.deptId] || '—' }}</el-descriptions-item>
        <el-descriptions-item label="所属区域">{{ areaMap[detailRow.areaId] || '—' }}</el-descriptions-item>
        <el-descriptions-item label="厂商">{{ text(detailRow.vendor) }}</el-descriptions-item>
        <el-descriptions-item label="型号">{{ text(detailRow.model) }}</el-descriptions-item>
        <el-descriptions-item label="出厂/资产编号">{{ text(detailRow.serialNo) }}</el-descriptions-item>
        <el-descriptions-item label="投运日期">{{ text(detailRow.commissionDate) }}</el-descriptions-item>
        <el-descriptions-item label="安装位置">{{ text(detailRow.location) }}</el-descriptions-item>
        <el-descriptions-item label="默认维保周期">
          {{ detailRow.maintainCycle ? `${detailRow.maintainCycle} 天` : '—' }}
        </el-descriptions-item>
        <el-descriptions-item label="能耗类型">{{ text(detailRow.energyType) }}</el-descriptions-item>
        <el-descriptions-item label="额定功率">
          {{ detailRow.ratedPower ? `${detailRow.ratedPower} kW` : '—' }}
        </el-descriptions-item>
        <el-descriptions-item label="负载系数">{{ text(detailRow.loadFactor) }}</el-descriptions-item>
        <el-descriptions-item label="日运行小时">
          {{ detailRow.dutyHours ? `${detailRow.dutyHours} h` : '—' }}
        </el-descriptions-item>
        <el-descriptions-item label="备注" :span="2">{{ text(detailRow.remark) }}</el-descriptions-item>
      </el-descriptions>
      <template #footer>
        <el-button @click="detailVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { departmentApi, makeCrudApi } from '@/plugin/energy/api/crud'
  import { DEVICE_TYPES } from '@/plugin/energy/constants'
  import { useBtnAuth } from '@/utils/btnAuth'

  defineOptions({ name: 'DevStatus' })

  const STATUSES = ['运行', '待机', '故障', '维保', '停用']

  // 按钮权限：后端按角色把该菜单已授权的按钮挂到路由 meta.btns 上
  // （形如 { view: 1000, switchStatus: 1000 }）。角色管理里取消【切换状态】
  // 或接口权限后，这里读不到 switchStatus，按钮不再渲染，避免点开表单再报权限不足。
  const btnAuth = useBtnAuth()
  const canView = computed(() => !!btnAuth?.view)
  const canSwitch = computed(() => !!btnAuth?.switchStatus)
  const actionWidth = computed(() => (canView.value && canSwitch.value ? 176 : 116))

  const tab = ref('status')
  const loading = ref(false)
  const devices = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(10)
  const keyword = ref('')
  const typeFilter = ref('')
  const locationFilter = ref('')
  const statusFilter = ref('')

  // 状态流水里的设备下拉与名称回显需要完整设备列表，
  // 不能复用上面分页后的 devices，否则只能看到当前页的设备。
  const allDevices = ref([])

  const logs = ref([])
  const logLoading = ref(false)
  const logTotal = ref(0)
  const logPage = ref(1)
  const logPageSize = ref(10)
  const logDeviceId = ref('')

  // 查看详情里的部门/区域名称映射，避免详情只显示数字 ID
  const deptTree = ref([])
  const areaOptions = ref([])

  const dialogVisible = ref(false)
  const submitting = ref(false)
  const current = ref({})
  const form = reactive({ status: '', remark: '' })

  const detailVisible = ref(false)
  const detailRow = ref({})

  const text = (v) => (v === null || v === undefined || v === '' ? '—' : v)

  const deptMap = computed(() => {
    const map = {}
    const walk = (nodes) =>
      (nodes || []).forEach((n) => {
        map[n.ID] = n.name
        walk(n.children)
      })
    walk(deptTree.value)
    return map
  })

  const areaMap = computed(() => {
    const map = {}
    areaOptions.value.forEach((a) => {
      map[a.ID] = a.name
    })
    return map
  })

  // 内置标准类型 + 台账里已有的自定义类型，避免旧台账的自定义类型无法筛选
  const typeOptions = computed(() => {
    const set = new Set(DEVICE_TYPES)
    allDevices.value.forEach((d) => {
      if (d.deviceType) set.add(d.deviceType)
    })
    return [...set]
  })

  const statusType = (s) =>
    ({ 运行: 'success', 待机: 'info', 故障: 'danger', 维保: 'warning', 停用: 'info' })[s] || 'info'

  const deviceName = (id) => {
    const d = allDevices.value.find((x) => x.ID === id)
    return d ? `${d.code} ${d.name}` : '—'
  }

  const loadDevices = async () => {
    loading.value = true
    try {
      const params = { page: page.value, pageSize: pageSize.value }
      if (keyword.value) params.keyword = keyword.value
      if (typeFilter.value) params.deviceType = typeFilter.value
      if (locationFilter.value) params.location = locationFilter.value
      if (statusFilter.value) params.status = statusFilter.value
      const res = await makeCrudApi('device').list(params)
      if (res.code === 0) {
        devices.value = res.data.list || []
        total.value = res.data.total || 0
      }
    } finally {
      loading.value = false
    }
  }

  const loadAllDevices = async () => {
    const res = await makeCrudApi('device').all()
    if (res.code === 0) allDevices.value = res.data.list || []
  }

  // 详情里的部门/区域名称映射。接口失败不影响主列表，详情退化为「—」。
  const loadDeptTree = async () => {
    try {
      const res = await departmentApi.tree()
      if (res.code === 0) deptTree.value = res.data.list || []
    } catch (e) {
      deptTree.value = []
    }
  }

  const loadAreas = async () => {
    try {
      const res = await makeCrudApi('area').all()
      if (res.code === 0) areaOptions.value = res.data.list || []
    } catch (e) {
      areaOptions.value = []
    }
  }

  const loadLogs = async () => {
    logLoading.value = true
    try {
      const params = { page: logPage.value, pageSize: logPageSize.value }
      if (logDeviceId.value) params.deviceId = logDeviceId.value
      const res = await service({ url: '/energy/devStatusLog/list', method: 'get', params })
      if (res.code === 0) {
        logs.value = res.data.list || []
        logTotal.value = res.data.total || 0
      }
    } finally {
      logLoading.value = false
    }
  }

  const onSearch = () => {
    page.value = 1
    loadDevices()
  }

  const onReset = () => {
    keyword.value = ''
    typeFilter.value = ''
    locationFilter.value = ''
    statusFilter.value = ''
    onSearch()
  }

  // 切每页条数时回到第一页，避免当前页超出总页数后出现空列表
  const onSizeChange = () => {
    page.value = 1
    loadDevices()
  }

  const onLogSearch = () => {
    logPage.value = 1
    loadLogs()
  }

  const onLogReset = () => {
    logDeviceId.value = ''
    onLogSearch()
  }

  const onLogSizeChange = () => {
    logPage.value = 1
    loadLogs()
  }

  const openDetail = (row) => {
    detailRow.value = row
    detailVisible.value = true
  }

  const openSwitch = (row) => {
    if (!canSwitch.value) {
      ElMessage.warning('当前角色没有切换设备状态的权限')
      return
    }
    current.value = row
    form.status = STATUSES.find((s) => s !== row.status) || STATUSES[0]
    form.remark = ''
    dialogVisible.value = true
  }

  const submitSwitch = async () => {
    if (!form.status) {
      ElMessage.warning('请选择要切换的状态')
      return
    }
    submitting.value = true
    try {
      const res = await service({
        url: '/energy/dev/switchStatus',
        method: 'post',
        data: { deviceId: current.value.ID, status: form.status, remark: form.remark }
      })
      if (res.code === 0) {
        ElMessage.success(res.msg || '已切换')
        dialogVisible.value = false
        await loadDevices()
        if (tab.value === 'log') await loadLogs()
      } else {
        ElMessage.error(res.msg || '切换失败')
      }
    } finally {
      submitting.value = false
    }
  }

  onMounted(async () => {
    await Promise.all([loadDevices(), loadAllDevices(), loadLogs(), loadDeptTree(), loadAreas()])
  })
</script>
