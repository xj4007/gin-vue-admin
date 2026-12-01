<template>
  <div>
    <div class="gva-table-box">
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="用甲方提供的《能碳管理平台_基础数据模板》直接导入。系统按表头文字识别列，不要求列顺序一致。"
        style="margin-bottom: 16px"
      >
        <div style="line-height: 1.8">
          1. 「人员信息」会用姓名匹配 GVA 用户，匹配不到的行会列在下方错误清单里，需先在「用户管理」建账号<br />
          2. 「每日用量数据」是宽表，系统会自动拆成「一天一能源一行」<br />
          3. 建议先点「预检」确认没有明显问题，再点「导入」
        </div>
      </el-alert>

      <el-upload
        drag
        :auto-upload="false"
        :limit="1"
        :on-change="onFileChange"
        :on-remove="() => (file = null)"
        accept=".xlsx,.xls"
      >
        <el-icon class="el-icon--upload"><upload-filled /></el-icon>
        <div class="el-upload__text">把 Excel 拖到这里，或<em>点击选择文件</em></div>
      </el-upload>

      <div class="gva-btn-list" style="margin-top: 16px">
        <el-button :disabled="!file" :loading="checking" @click="doImport(true)">预检</el-button>
        <el-button type="primary" :disabled="!file" :loading="importing" @click="doImport(false)">
          导入
        </el-button>
      </div>

      <template v-if="result">
        <el-divider content-position="left">
          {{ dryRun ? '预检结果（未写入数据库）' : '导入结果' }}
        </el-divider>
        <el-row :gutter="16" style="margin-bottom: 12px">
          <el-col :span="8"><el-statistic title="成功行数" :value="result.total" /></el-col>
          <el-col :span="8"><el-statistic title="跳过行数" :value="result.failed" /></el-col>
          <el-col :span="8"><el-statistic title="处理 sheet 数" :value="result.sheets?.length || 0" /></el-col>
        </el-row>

        <el-table :data="result.sheets" border>
          <el-table-column prop="sheet" label="工作表" width="200" />
          <el-table-column prop="success" label="成功" width="90" align="right" />
          <el-table-column prop="skipped" label="跳过" width="90" align="right" />
          <el-table-column label="问题清单" min-width="400">
            <template #default="{ row }">
              <div v-if="!row.errors || !row.errors.length" style="color: #67c23a">无</div>
              <div v-for="(e, i) in row.errors" :key="i" style="color: #e6a23c; line-height: 1.6">
                {{ e }}
              </div>
            </template>
          </el-table-column>
        </el-table>
      </template>
    </div>
  </div>
</template>

<script setup>
  import { ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { UploadFilled } from '@element-plus/icons-vue'
  import service from '@/utils/request'

  defineOptions({ name: 'EnergyImport' })

  const file = ref(null)
  const checking = ref(false)
  const importing = ref(false)
  const result = ref(null)
  const dryRun = ref(true)

  const onFileChange = (uploadFile) => {
    file.value = uploadFile.raw
    result.value = null
  }

  const doImport = async (isDryRun) => {
    if (!file.value) return
    const flag = isDryRun ? checking : importing
    flag.value = true
    try {
      const form = new FormData()
      form.append('file', file.value)
      const res = await service({
        url: '/energy/import/master',
        method: 'post',
        params: isDryRun ? { dryRun: 1 } : {},
        data: form,
        headers: { 'Content-Type': 'multipart/form-data' }
      })
      if (res.code === 0) {
        result.value = res.data.result
        dryRun.value = isDryRun
        ElMessage.success(res.msg || '处理完成')
      } else {
        ElMessage.error(res.msg || '导入失败')
      }
    } finally {
      flag.value = false
    }
  }
</script>
