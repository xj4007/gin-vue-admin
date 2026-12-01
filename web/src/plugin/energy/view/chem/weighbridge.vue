<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="供应商">
          <el-select v-model="q.supplierId" clearable filterable placeholder="全部" style="width: 200px">
            <el-option v-for="o in suppliers" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="关键字">
          <el-input v-model="q.keyword" clearable placeholder="磅单号 / 车牌号" style="width: 180px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="load">查询</el-button>
          <el-button icon="refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="openCreate">新建过磅单</el-button>
      </div>

      <el-table :data="list" border stripe size="small" v-loading="loading">
        <el-table-column prop="weighNo" label="磅单号" width="170" />
        <el-table-column prop="weighDate" label="过磅日期" width="120" />
        <el-table-column label="车辆" width="120">
          <template #default="{ row }">{{ row.vehicleNo || '—' }}</template>
        </el-table-column>
        <el-table-column prop="grossWeight" label="毛重(kg)" width="110" align="right" />
        <el-table-column prop="tareWeight" label="皮重(kg)" width="110" align="right" />
        <el-table-column prop="netWeight" label="净重(kg)" width="110" align="right" />
        <el-table-column prop="received" label="实收(吨)" width="110" align="right" />
        <el-table-column label="磅差(吨)" width="110" align="right">
          <template #default="{ row }">
            <span :class="{ warn: Math.abs(Number(row.diff || 0)) > 0.05 }">
              {{ Number(row.diff || 0).toFixed(4) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="operator" label="过磅员" width="100" />
        <el-table-column prop="remark" label="备注" min-width="140" />
      </el-table>

      <div class="gva-pagination">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="load"
        />
      </div>
    </div>

    <el-dialog v-model="visible" title="新建过磅单" width="600px">
      <el-form label-width="110px">
        <el-form-item label="物料">
          <el-select v-model="form.materialId" filterable style="width: 100%">
            <el-option v-for="o in materials" :key="o.ID" :label="`${o.code} ${o.name}`" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="form.supplierId" filterable style="width: 100%">
            <el-option v-for="o in suppliers" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="过磅日期">
          <el-date-picker v-model="form.weighDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="车牌号">
          <el-input v-model="form.vehicleNo" placeholder="如 鄂E12345" />
        </el-form-item>
        <el-form-item label="毛重(kg)">
          <el-input-number v-model="form.grossWeight" :min="0" :precision="2" style="width: 100%" />
        </el-form-item>
        <el-form-item label="皮重(kg)">
          <el-input-number v-model="form.tareWeight" :min="0" :precision="2" style="width: 100%" />
        </el-form-item>
        <el-form-item label="实收(吨)">
          <el-input-number v-model="form.received" :min="0" :precision="4" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <el-alert
        type="info"
        :closable="false"
        show-icon
        :title="`净重 ${netWeight} kg，换算 ${(netWeight / 1000).toFixed(4)} 吨，磅差 ${diff} 吨`"
      />
      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="submit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { loadOption } from '@/plugin/energy/components/options'

  defineOptions({ name: 'ChemWeighbridge' })

  const loading = ref(false)
  const busy = ref(false)
  const list = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(20)
  const materials = ref([])
  const suppliers = ref([])
  const q = reactive({ supplierId: '', keyword: '' })

  const visible = ref(false)
  const form = reactive({
    materialId: 0, supplierId: 0, weighDate: '', vehicleNo: '',
    grossWeight: 0, tareWeight: 0, received: 0, remark: ''
  })

  const netWeight = computed(() => Math.max(0, Number(form.grossWeight) - Number(form.tareWeight)))
  const diff = computed(() => (netWeight.value / 1000 - Number(form.received)).toFixed(4))

  const load = async () => {
    loading.value = true
    try {
      const res = await service({
        url: '/energy/weighbridge/list',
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

  const openCreate = () => {
    const d = new Date()
    Object.assign(form, {
      materialId: 0, supplierId: 0,
      weighDate: `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`,
      vehicleNo: '', grossWeight: 0, tareWeight: 0, received: 0, remark: ''
    })
    visible.value = true
  }

  const submit = async () => {
    busy.value = true
    try {
      const res = await service({ url: '/energy/weighbridge/create', method: 'post', data: form })
      if (res.code === 0) {
        ElMessage.success(res.msg || '保存成功')
        visible.value = false
        load()
      } else {
        ElMessage.error(res.msg || '保存失败')
      }
    } finally {
      busy.value = false
    }
  }

  onMounted(async () => {
    ;[materials.value, suppliers.value] = await Promise.all([
      loadOption('material'),
      loadOption('supplier')
    ])
    await load()
  })
</script>

<style scoped>
  .warn {
    color: var(--el-color-danger);
    font-weight: 600;
  }
</style>
