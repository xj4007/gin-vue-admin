<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="searchInfo">
        <el-form-item label="日期">
          <el-date-picker
            v-model="dateRange"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始"
            end-placeholder="结束"
            style="width: 240px"
          />
        </el-form-item>
        <el-form-item label="模块">
          <el-input v-model="searchInfo.module" placeholder="如 采购订单" clearable style="width: 150px" />
        </el-form-item>
        <el-form-item label="动作">
          <el-select v-model="searchInfo.action" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="a in ACTIONS" :key="a" :label="a" :value="a" />
          </el-select>
        </el-form-item>
        <el-form-item label="结果">
          <el-select v-model="searchInfo.result" clearable placeholder="全部" style="width: 100px">
            <el-option label="成功" value="成功" />
            <el-option label="失败" value="失败" />
          </el-select>
        </el-form-item>
        <el-form-item label="操作人">
          <el-input v-model="searchInfo.userName" placeholder="用户名" clearable style="width: 130px" />
        </el-form-item>
        <el-form-item label="接口路径">
          <el-input v-model="searchInfo.path" placeholder="如 purOrder" clearable style="width: 150px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="onSubmit">查询</el-button>
          <el-button icon="refresh" @click="onReset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>
    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button
          icon="delete"
          :disabled="!multipleSelection.length"
          @click="onDelete"
          >删除</el-button
        >
      </div>
      <el-table
        ref="multipleTable"
        :data="tableData"
        style="width: 100%"
        tooltip-effect="dark"
        row-key="ID"
        @selection-change="handleSelectionChange"
      >
        <el-table-column align="left" type="selection" width="55" />
        <el-table-column align="left" label="操作人" width="150">
          <template #default="scope">
            <span v-if="scope.row.user?.userName">
              {{ scope.row.user.nickName || scope.row.user.userName }}
              <span class="dim">（{{ scope.row.user.userName }}）</span>
            </span>
            <span v-else class="dim">未登录 / 已删除用户</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="日期" width="170">
          <template #default="scope">{{ formatDate(scope.row.CreatedAt) }}</template>
        </el-table-column>
        <el-table-column align="left" label="模块" width="130">
          <template #default="scope">
            <el-tag size="small" effect="plain">{{ scope.row.module || '—' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column align="left" label="动作" width="100">
          <template #default="scope">
            <el-tag size="small" :type="actionTag(scope.row.action)">
              {{ scope.row.action || '—' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column align="left" label="操作对象" min-width="180" show-overflow-tooltip>
          <template #default="scope">
            <span v-if="scope.row.target">{{ scope.row.target }}</span>
            <span v-else class="dim">—</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="IP" prop="ip" width="130" />
        <el-table-column align="left" label="状态" width="110">
          <template #default="scope">
            <el-tag size="small" :type="scope.row.result === '失败' ? 'danger' : 'success'">
              {{ scope.row.result || (scope.row.status < 400 ? '成功' : '失败') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column align="left" label="接口" prop="path" width="230" show-overflow-tooltip>
          <template #default="scope">
            <span class="dim">{{ scope.row.method }} {{ scope.row.path }}</span>
          </template>
        </el-table-column>
        <el-table-column align="left" label="请求" prop="path" width="70">
          <template #default="scope">
            <div>
              <el-popover
                v-if="scope.row.body"
                placement="left-start"
                :width="444"
              >
                <div class="popover-box">
                  <pre>{{ fmtBody(scope.row.body) }}</pre>
                </div>
                <template #reference>
                  <el-icon style="cursor: pointer"><warning /></el-icon>
                </template>
              </el-popover>

              <span v-else>无</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="响应" prop="path" width="80">
          <template #default="scope">
            <div>
              <el-popover
                v-if="scope.row.resp"
                placement="left-start"
                :width="444"
              >
                <div class="popover-box">
                  <pre>{{ fmtBody(scope.row.resp) }}</pre>
                </div>
                <template #reference>
                  <el-icon style="cursor: pointer"><warning /></el-icon>
                </template>
              </el-popover>
              <span v-else>无</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column align="left" label="操作">
          <template #default="scope">
            <el-button
              icon="delete"
              type="primary"
              link
              @click="deleteSysOperationRecordFunc(scope.row)"
              >删除</el-button
            >
          </template>
        </el-table-column>
      </el-table>
      <div class="gva-pagination">
        <el-pagination
          :current-page="page"
          :page-size="pageSize"
          :page-sizes="[10, 30, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next, jumper"
          @current-change="handleCurrentChange"
          @size-change="handleSizeChange"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
  import {
    deleteSysOperationRecord,
    getSysOperationRecordList,
    deleteSysOperationRecordByIds
  } from '@/api/sysOperationRecord' // 此处请自行替换地址
  import { formatDate } from '@/utils/format'
  import { ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'

  defineOptions({
    name: 'SysOperationRecord'
  })

  const page = ref(1)
  const total = ref(0)
  const pageSize = ref(10)
  const tableData = ref([])
  const searchInfo = ref({})
  // 日期区间单独存：后端要的是 startTime/endTime 两个参数，不是数组
  const dateRange = ref([])
  // 动作下拉候选项，和后端 ParseAction 的取值保持一致
  const ACTIONS = [
    '新增', '修改', '删除', '批量删除', '查询',
    '审核', '弃审', '批量录入', '导入', '导出',
    '下达工单', '送检', '下推收料', '下推入库', '下推出库',
    '启动', '重算', '重算领料', '处理', '扫描',
    '调拨', '盘点', '生成 COA', '出具 COA',
    '保存明细', '保存步骤', '保存父子关系', '按配方算料', '单位换算',
    '登录', '登出', '分配角色', '重置密码', '修改密码', '新增用户'
  ]
  // 动作配色：写操作醒目，查询灰一些
  const actionTag = (a) => {
    if (['新增', '导入', '批量录入', '保存明细', '保存步骤', '保存父子关系'].includes(a)) return 'primary'
    if (['修改', '重算', '重算领料', '调拨', '盘点', '按配方算料'].includes(a)) return 'warning'
    if (['删除', '批量删除', '弃审'].includes(a)) return 'danger'
    if (['审核', '出具 COA', '启动', '下达工单'].includes(a)) return 'success'
    return 'info'
  }
  const onReset = () => {
    searchInfo.value = {}
    dateRange.value = []
  }
  // 条件搜索前端看此方法
  const onSubmit = () => {
    page.value = 1
    if (searchInfo.value.status === '') {
      searchInfo.value.status = null
    }
    // 日期区间拆成 startTime / endTime
    if (Array.isArray(dateRange.value) && dateRange.value.length === 2) {
      searchInfo.value.startTime = dateRange.value[0]
      searchInfo.value.endTime = dateRange.value[1]
    } else {
      delete searchInfo.value.startTime
      delete searchInfo.value.endTime
    }
    getTableData()
  }

  // 分页
  const handleSizeChange = (val) => {
    pageSize.value = val
    getTableData()
  }

  const handleCurrentChange = (val) => {
    page.value = val
    getTableData()
  }

  // 查询
  const getTableData = async () => {
    const table = await getSysOperationRecordList({
      page: page.value,
      pageSize: pageSize.value,
      ...searchInfo.value
    })
    if (table.code === 0) {
      tableData.value = table.data.list
      total.value = table.data.total
      page.value = table.data.page
      pageSize.value = table.data.pageSize
    }
  }

  getTableData()

  const multipleSelection = ref([])
  const handleSelectionChange = (val) => {
    multipleSelection.value = val
  }
  const onDelete = async () => {
    ElMessageBox.confirm('确定要删除吗?', '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    }).then(async () => {
      const ids = []
      multipleSelection.value &&
        multipleSelection.value.forEach((item) => {
          ids.push(item.ID)
        })
      const res = await deleteSysOperationRecordByIds({ ids })
      if (res.code === 0) {
        ElMessage({
          type: 'success',
          message: '删除成功'
        })
        if (tableData.value.length === ids.length && page.value > 1) {
          page.value--
        }
        getTableData()
      }
    })
  }
  const deleteSysOperationRecordFunc = async (row) => {
    ElMessageBox.confirm('确定要删除吗?', '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    }).then(async () => {
      const res = await deleteSysOperationRecord({ ID: row.ID })
      if (res.code === 0) {
        ElMessage({
          type: 'success',
          message: '删除成功'
        })
        if (tableData.value.length === 1 && page.value > 1) {
          page.value--
        }
        getTableData()
      }
    })
  }
  const fmtBody = (value) => {
    try {
      return JSON.parse(value)
    } catch (_) {
      return value
    }
  }
</script>

<style lang="scss">
  .table-expand {
    padding-left: 60px;
    font-size: 0;
    label {
      width: 90px;
      color: #99a9bf;
      .el-form-item {
        margin-right: 0;
        margin-bottom: 0;
        width: 50%;
      }
    }
  }
  .popover-box {
    background: #112435;
    color: #f08047;
    height: 600px;
    width: 420px;
    overflow: auto;
  }
  .popover-box::-webkit-scrollbar {
    display: none; /* Chrome Safari */
  }
  /* 次要信息（用户名、接口路径）压灰，让主要列更突出 */
  .dim {
    color: var(--el-text-color-secondary);
    font-size: 12px;
  }
</style>
