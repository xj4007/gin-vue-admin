<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="物料">
          <el-select v-model="q.materialId" clearable filterable placeholder="全部" style="width: 220px">
            <el-option v-for="o in materials" :key="o.ID" :label="`${o.code} ${o.name}`" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="业务类型">
          <el-select v-model="q.bizType" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="t in STOCK_BIZ_TYPES" :key="t" :label="t" :value="t" />
          </el-select>
        </el-form-item>
        <el-form-item label="来源单据">
          <el-input v-model="q.sourceCode" clearable placeholder="单据号" style="width: 170px" />
        </el-form-item>
        <el-form-item label="批号">
          <el-input v-model="q.batchNo" clearable placeholder="精确匹配" style="width: 160px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="load">查询</el-button>
          <el-button icon="refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <el-table :data="list" border stripe size="small" v-loading="loading">
        <el-table-column label="时间" width="160">
          <template #default="{ row }">{{ (row.CreatedAt || '').replace('T', ' ').slice(0, 19) }}</template>
        </el-table-column>
        <el-table-column prop="bizType" label="业务类型" width="110" />
        <el-table-column label="方向" width="80">
          <template #default="{ row }">
            <el-tag size="small" :type="row.direction === '入库' ? 'success' : 'warning'">
              {{ row.direction }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="materialCode" label="物料编码" width="130" />
        <el-table-column prop="materialName" label="物料名称" min-width="140" />
        <el-table-column prop="batchNo" label="批号" width="160" />
        <el-table-column prop="qty" label="数量" width="110" align="right">
          <template #default="{ row }">{{ Number(row.qty).toFixed(4) }}</template>
        </el-table-column>
        <el-table-column prop="unit" label="单位" width="70" />
        <el-table-column prop="warehouse" label="仓库" width="110" />
        <el-table-column prop="location" label="仓位" width="120" />
        <el-table-column prop="sourceCode" label="来源单据" width="170" />
        <el-table-column prop="operator" label="操作人" width="100" />
      </el-table>

      <div class="gva-pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="load"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
  import { onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { loadOption } from '@/plugin/energy/components/options'
  import { STOCK_BIZ_TYPES } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemStockLog' })

  const loading = ref(false)
  const list = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(20)
  const materials = ref([])
  const q = reactive({ materialId: '', bizType: '', sourceCode: '', batchNo: '' })

  const load = async () => {
    loading.value = true
    try {
      const res = await service({
        url: '/energy/stock/logs',
        method: 'get',
        params: { page: page.value, pageSize: pageSize.value, ...q }
      })
      if (res.code === 0) {
        list.value = res.data.list || []
        total.value = res.data.total || 0
      } else {
        ElMessage.error(res.msg || '获取失败')
      }
    } finally {
      loading.value = false
    }
  }

  const reset = () => {
    Object.keys(q).forEach((k) => (q[k] = ''))
    page.value = 1
    load()
  }

  onMounted(async () => {
    materials.value = await loadOption('material')
    await load()
  })
</script>
