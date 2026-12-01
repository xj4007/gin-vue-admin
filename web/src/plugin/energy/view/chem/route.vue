<template>
  <div>
    <master-crud ref="crudRef" :config="config">
      <template #rowActions="{ row }">
        <el-button link type="primary" @click="openSteps(row)">工序步骤</el-button>
      </template>
    </master-crud>

    <el-drawer v-model="drawer" :title="`工序步骤 — ${current?.name || ''}`" size="min(960px, 100vw)">
      <div v-if="router.hasRoute('dictionary')" class="mb-3 flex justify-end">
        <el-button link type="primary" @click="router.push({ name: 'dictionary' })">
          管理工序设备类型
        </el-button>
      </div>
      <el-table v-loading="loading" :data="steps" border size="small">
        <el-table-column type="index" width="46" align="center" />
        <el-table-column label="工序名称" min-width="140">
          <template #default="{ row }">
            <el-input v-model="row.stepName" size="small" placeholder="如 投料 / 升温 / 精馏" />
          </template>
        </el-table-column>
        <el-table-column label="设备类型" width="130">
          <template #default="{ row }">
            <el-select v-model="row.deviceClass" size="small" clearable filterable style="width: 100%">
              <el-option
                v-if="row.deviceClass && !deviceClassOptions.some((option) => option.value === row.deviceClass)"
                :label="row.deviceClass"
                :value="row.deviceClass"
                disabled
              />
              <el-option v-for="d in deviceClassOptions" :key="d.value" :label="d.label" :value="d.value" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="标准时长(h)" width="126">
          <template #default="{ row }">
            <el-input v-model="row.stdHours" maxlength="120" size="small" placeholder="8-12 / 连续" />
          </template>
        </el-table-column>
        <el-table-column label="温度(℃)" width="126">
          <template #default="{ row }">
            <el-input v-model="row.temperature" maxlength="120" size="small" placeholder="65-72℃ / 常温" />
          </template>
        </el-table-column>
        <el-table-column label="压力（默认 MPa）" width="140">
          <template #default="{ row }">
            <el-input v-model="row.pressure" maxlength="120" size="small" placeholder="180-230 kPa" />
          </template>
        </el-table-column>
        <el-table-column label="操作说明" min-width="180">
          <template #default="{ row }">
            <el-input v-model="row.description" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="操作" width="60" align="center">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="steps.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-button size="small" type="primary" plain :disabled="!loaded || saving" style="margin-top: 10px" @click="addStep">加一步</el-button>

      <template #footer>
        <el-button @click="drawer = false">取消</el-button>
        <el-button type="primary" :disabled="!loaded" :loading="saving" @click="saveSteps">保存步骤</el-button>
      </template>
    </el-drawer>
  </div>
</template>

<script setup>
  import { ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemRoute' })

  const router = useRouter()
  const drawer = ref(false)
  const saving = ref(false)
  const loading = ref(false)
  const loaded = ref(false)
  const current = ref(null)
  const steps = ref([])
  const deviceClassOptions = ref([])
  let loadVersion = 0

  const config = {
    title: '工艺路线',
    api: makeCrudApi('route'),
    actionWidth: 200,
    columns: [
      { prop: 'code', label: '工艺编码', width: 150 },
      { prop: 'name', label: '工艺名称', minWidth: 180 },
      { prop: 'materialId', label: '适用物料', type: 'remote', source: 'mdmMaterial', minWidth: 180 },
      { prop: 'version', label: '版本', width: 80 },
      { prop: 'status', label: '状态', width: 80 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '工艺编码 / 名称' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']) }
    ],
    fields: [
      { prop: 'code', label: '工艺编码', required: true, span: 12, placeholder: '如 RT-LQ010801' },
      { prop: 'name', label: '工艺名称', required: true, span: 12, placeholder: '如 精制硅油工艺' },
      { prop: 'materialId', label: '适用物料', type: 'remote', source: 'mdmMaterial', required: true, span: 12 },
      { prop: 'version', label: '版本', span: 12, default: 'V1' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']), default: '启用', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ]
  }

  const blank = () => ({
    stepName: '',
    deviceClass: '',
    stdHours: '',
    temperature: '',
    pressure: '',
    description: ''
  })

  const openSteps = async (row) => {
    const version = ++loadVersion
    current.value = row
    steps.value = []
    deviceClassOptions.value = []
    loaded.value = false
    loading.value = true
    drawer.value = true
    try {
      const res = await service({
        url: '/energy/route/steps',
        method: 'get',
        params: { routeId: row.ID }
      }).catch(() => null)
      if (version !== loadVersion || res?.code !== 0) return

      deviceClassOptions.value = res.data.deviceClassOptions || []
      steps.value = res.data.list?.length
        ? res.data.list.map((s) => ({
            stepName: s.stepName,
            deviceClass: s.deviceClass,
            stdHours: String(s.stdHours ?? ''),
            temperature: String(s.temperature ?? ''),
            pressure: String(s.pressure ?? ''),
            description: s.description
          }))
        : [blank()]
      loaded.value = true
    } finally {
      if (version === loadVersion) loading.value = false
    }
  }

  const addStep = () => steps.value.push(blank())

  const saveSteps = async () => {
    if (!loaded.value || saving.value) return
    const version = loadVersion
    saving.value = true
    try {
      const res = await service({
        url: '/energy/route/saveSteps',
        method: 'post',
        data: { routeId: current.value.ID, steps: steps.value }
      }).catch(() => null)
      if (res?.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        if (version === loadVersion) drawer.value = false
      }
    } finally {
      saving.value = false
    }
  }
</script>
