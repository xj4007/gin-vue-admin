<template>
  <el-button :icon="Upload" @click="openImport">导入</el-button>
  <el-button :icon="Download" :disabled="exportDisabled" :loading="exporting" @click="exportList">导出</el-button>

  <el-dialog
    v-model="visible"
    :title="`导入${config.title}`"
    width="min(680px, calc(100vw - 32px))"
    :show-close="!importing"
    :close-on-click-modal="false"
    :close-on-press-escape="!importing"
  >
    <div class="excel-actions">
      <el-button :icon="Download" :loading="downloading" @click="downloadTemplate">下载导入模板</el-button>
      <el-button :icon="Upload" :disabled="importing" @click="fileInput?.click()">选择文件</el-button>
      <input ref="fileInput" type="file" accept=".xlsx" hidden @change="selectFile" />
    </div>
    <p v-if="file" class="excel-filename">{{ file.name }}</p>
    <p class="excel-hint">仅支持 .xlsx，最大 5 MB、5000 行。{{ config.referenceHint }}编码不可重复；有错误时整批不写入。</p>
    <el-alert v-if="error" type="error" :title="error" show-icon :closable="false" />
    <el-table v-if="issues.length" :data="issues" class="excel-issues" border max-height="260" size="small">
      <el-table-column prop="row" label="Excel 行号" width="90" />
      <el-table-column prop="code" label="编码 / 编号" width="135" />
      <el-table-column prop="message" label="失败原因" min-width="180" />
    </el-table>
    <template #footer>
      <el-button :disabled="importing" @click="visible = false">取消</el-button>
      <el-button type="primary" :loading="importing" :disabled="!file" @click="submit">开始导入</el-button>
    </template>
  </el-dialog>
</template>

<script setup>
  import { computed, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { Download, Upload } from '@element-plus/icons-vue'
  import { makeMasterExcelApi } from '@/plugin/energy/api/crud'

  const props = defineProps({
    config: { type: Object, required: true },
    filters: { type: Object, default: () => ({}) },
    exportDisabled: Boolean
  })
  const emit = defineEmits(['imported'])
  const api = computed(() => makeMasterExcelApi(props.config.path))
  const visible = ref(false)
  const fileInput = ref(null)
  const file = ref(null)
  const error = ref('')
  const issues = ref([])
  const importing = ref(false)
  const downloading = ref(false)
  const exporting = ref(false)

  const clearErrors = () => {
    error.value = ''
    issues.value = []
  }

  const openImport = () => {
    file.value = null
    clearErrors()
    visible.value = true
  }

  const selectFile = (event) => {
    const next = event.target.files?.[0]
    event.target.value = ''
    if (!next) return
    file.value = null
    clearErrors()
    if (!/\.xlsx$/i.test(next.name)) {
      error.value = '请选择 .xlsx 文件'
    } else if (next.size > 5 * 1024 * 1024) {
      error.value = 'Excel 文件不能超过 5 MB'
    } else if (!next.size) {
      error.value = 'Excel 文件为空'
    } else {
      file.value = next
    }
  }

  const submit = async () => {
    if (!file.value || importing.value) return
    clearErrors()
    importing.value = true
    try {
      const res = await api.value.import(file.value)
      if (res.code === 0) {
        visible.value = false
        ElMessage.success(res.msg)
        emit('imported', res)
      } else {
        error.value = res.msg || '导入失败，请重试'
        issues.value = res.data?.issues || []
      }
    } catch {
      error.value = '未能确认导入结果，请先刷新列表核对，再决定是否重试'
    } finally {
      importing.value = false
    }
  }

  const saveWorkbook = async (response, name) => {
    const blob = response?.data
    if (!(blob instanceof Blob)) throw new Error(response?.msg || '服务器未返回 Excel 文件')
    if (blob.type.includes('json')) {
      const result = JSON.parse(await blob.text())
      throw new Error(result.msg || '下载失败')
    }
    if (!blob.type.includes('spreadsheetml.sheet')) throw new Error('服务器未返回 Excel 文件')
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${name}.xlsx`
    document.body.appendChild(link)
    link.click()
    link.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  const download = async (busy, request, name) => {
    if (busy.value) return
    busy.value = true
    try {
      await saveWorkbook(await request(), name)
    } catch (err) {
      ElMessage.error(err?.message || '下载失败，请重试')
    } finally {
      busy.value = false
    }
  }

  const downloadTemplate = () => download(downloading, api.value.template, `${props.config.title}导入模板`)
  const exportList = () => download(exporting, () => api.value.export(props.filters), props.config.title)
</script>

<style scoped>
  .excel-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  .excel-actions :deep(.el-button + .el-button) {
    margin-left: 0;
  }

  .excel-filename {
    overflow-wrap: anywhere;
  }

  .excel-hint {
    margin: 12px 0;
    color: var(--el-text-color-secondary);
  }

  .excel-issues {
    margin-top: 12px;
  }
</style>
