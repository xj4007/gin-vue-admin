<template>
  <div>
    <div class="gva-table-box">
      <el-form v-loading="loading" :model="form" label-width="130px" style="max-width: 1000px">
        <el-divider content-position="left">企业基本信息</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="企业名称" required>
              <el-input v-model="form.name" placeholder="如 某某制造有限公司" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="所属行业">
              <el-input v-model="form.industry" placeholder="如 制造业-电气机械" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="企业规模">
              <el-select v-model="form.scale" clearable style="width: 100%">
                <el-option v-for="s in ENTERPRISE_SCALES" :key="s" :label="s" :value="s" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="员工人数">
              <el-input-number v-model="form.employeeCount" :min="0" :precision="0" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-divider content-position="left">能源管理联系人</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="姓名">
              <el-input v-model="form.contactName" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="职务">
              <el-input v-model="form.contactTitle" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="联系电话">
              <el-input v-model="form.contactPhone" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="邮箱">
              <el-input v-model="form.contactEmail" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-divider content-position="left">企业用能概况</el-divider>
        <el-row :gutter="16">
          <el-col :span="12">
            <el-form-item label="电压等级(kV)">
              <el-input-number v-model="form.voltageLevel" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="变压器台数">
              <el-input-number v-model="form.transformerCount" :min="0" :precision="0" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="装机容量(kW)">
              <el-input-number v-model="form.installedCapacity" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="运行容量(kW)">
              <el-input-number v-model="form.runningCapacity" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="总建筑面积(m²)">
              <el-input-number v-model="form.totalArea" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="生产车间面积(m²)">
              <el-input-number v-model="form.workshopArea" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="办公面积(m²)">
              <el-input-number v-model="form.officeArea" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="仓储面积(m²)">
              <el-input-number v-model="form.storageArea" :min="0" :precision="2" controls-position="right" style="width: 100%" />
            </el-form-item>
          </el-col>
        </el-row>

        <el-form-item>
          <el-button type="primary" :loading="saving" @click="save">保存</el-button>
        </el-form-item>
      </el-form>
    </div>
  </div>
</template>

<script setup>
  import { onMounted, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { enterpriseApi } from '@/plugin/energy/api/crud'
  import { ENTERPRISE_SCALES } from '@/plugin/energy/constants'

  defineOptions({ name: 'EnergyEnterprise' })

  const loading = ref(false)
  const saving = ref(false)
  const form = ref({})

  const load = async () => {
    loading.value = true
    try {
      const res = await enterpriseApi.find()
      if (res.code === 0 && res.data.reData) form.value = res.data.reData
    } finally {
      loading.value = false
    }
  }

  const save = async () => {
    if (!form.value.name) {
      ElMessage.warning('请填写企业名称')
      return
    }
    saving.value = true
    try {
      const res = await enterpriseApi.update(form.value)
      if (res.code === 0) {
        ElMessage.success('保存成功')
        load()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      saving.value = false
    }
  }

  onMounted(load)
</script>
