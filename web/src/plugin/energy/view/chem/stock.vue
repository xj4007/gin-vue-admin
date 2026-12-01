<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true">
        <el-form-item label="物料">
          <el-select v-model="q.materialId" clearable filterable placeholder="全部" style="width: 220px">
            <el-option v-for="o in materials" :key="o.ID" :label="`${o.code} ${o.name}`" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="q.warehouseId" clearable placeholder="全部" style="width: 140px">
            <el-option v-for="o in warehouses" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="批号">
          <el-input v-model="q.batchNo" clearable placeholder="模糊匹配" style="width: 180px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="load">查询</el-button>
          <el-button icon="refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button icon="sort" @click="openTransfer">库存调拨</el-button>
        <el-button icon="edit" @click="openCheck">盘点调整</el-button>
      </div>

      <el-table :data="list" border stripe size="small" v-loading="loading">
        <el-table-column prop="materialCode" label="物料编码" width="130" />
        <el-table-column prop="materialName" label="物料名称" min-width="140" />
        <el-table-column prop="category" label="类别" width="90" />
        <el-table-column prop="batchNo" label="批号" width="160" />
        <el-table-column prop="warehouse" label="仓库" width="110" />
        <el-table-column prop="location" label="仓位" width="120" />
        <el-table-column prop="qty" label="库存数量" width="120" align="right">
          <template #default="{ row }">{{ Number(row.qty).toFixed(4) }}</template>
        </el-table-column>
        <el-table-column prop="unit" label="单位" width="70" />
        <el-table-column prop="avgCost" label="平均单价" width="110" align="right">
          <template #default="{ row }">{{ Number(row.avgCost || 0).toFixed(2) }}</template>
        </el-table-column>
        <el-table-column label="金额" width="120" align="right">
          <template #default="{ row }">
            {{ (Number(row.qty) * Number(row.avgCost || 0)).toFixed(2) }}
          </template>
        </el-table-column>
        <el-table-column prop="auxAttr" label="批次辅助属性" min-width="180" />
        <el-table-column prop="produceDate" label="生产日期" width="110" />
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

    <!-- 调拨 -->
    <el-dialog v-model="transferVisible" title="库存调拨" width="620px">
      <el-form label-width="110px">
        <el-form-item label="物料">
          <el-select v-model="tf.materialId" filterable style="width: 100%">
            <el-option v-for="o in materials" :key="o.ID" :label="`${o.code} ${o.name}`" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="批号">
          <el-select v-model="tf.batchNo" filterable allow-create style="width: 100%" placeholder="选择或输入批号">
            <el-option v-for="b in batchOptions" :key="b" :label="b" :value="b" />
          </el-select>
        </el-form-item>
        <el-form-item label="调出">
          <el-select v-model="tf.fromWarehouseId" placeholder="仓库" style="width: 47%">
            <el-option v-for="o in warehouses" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
          <el-select v-model="tf.fromLocationId" placeholder="仓位" style="width: 47%; margin-left: 6%">
            <el-option v-for="o in fromLocs" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="调入">
          <el-select v-model="tf.toWarehouseId" placeholder="仓库" style="width: 47%">
            <el-option v-for="o in warehouses" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
          <el-select v-model="tf.toLocationId" placeholder="仓位" style="width: 47%; margin-left: 6%">
            <el-option v-for="o in toLocs" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="数量">
          <el-input-number v-model="tf.qty" :min="0" :precision="4" style="width: 100%" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="transferVisible = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="doTransfer">确认调拨</el-button>
      </template>
    </el-dialog>

    <!-- 盘点 -->
    <el-dialog v-model="checkVisible" title="盘点调整" width="560px">
      <el-alert
        type="warning"
        :closable="false"
        show-icon
        title="盘点会把账面数量直接改成实际数量，差额记一条「盘点调整」流水。"
        style="margin-bottom: 12px"
      />
      <el-form label-width="110px">
        <el-form-item label="物料">
          <el-select v-model="ck.materialId" filterable style="width: 100%">
            <el-option v-for="o in materials" :key="o.ID" :label="`${o.code} ${o.name}`" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="ck.warehouseId" style="width: 100%">
            <el-option v-for="o in warehouses" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓位">
          <el-select v-model="ck.locationId" style="width: 100%">
            <el-option v-for="o in ckLocs" :key="o.ID" :label="o.name" :value="o.ID" />
          </el-select>
        </el-form-item>
        <el-form-item label="批号">
          <el-input v-model="ck.batchNo" placeholder="留空表示无批号" />
        </el-form-item>
        <el-form-item label="实际数量">
          <el-input-number v-model="ck.actualQty" :min="0" :precision="4" style="width: 100%" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="checkVisible = false">取消</el-button>
        <el-button type="primary" :loading="busy" @click="doCheck">确认调整</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import service from '@/utils/request'
  import { loadOption } from '@/plugin/energy/components/options'

  defineOptions({ name: 'ChemStock' })

  const loading = ref(false)
  const busy = ref(false)
  const list = ref([])
  const total = ref(0)
  const page = ref(1)
  const pageSize = ref(20)
  const materials = ref([])
  const warehouses = ref([])
  const locations = ref([])

  const q = reactive({ materialId: '', warehouseId: '', batchNo: '' })

  const transferVisible = ref(false)
  const checkVisible = ref(false)
  const tf = reactive({
    materialId: 0, batchNo: '', fromWarehouseId: 0, fromLocationId: 0,
    toWarehouseId: 0, toLocationId: 0, qty: 0
  })
  const ck = reactive({ materialId: 0, warehouseId: 0, locationId: 0, batchNo: '', actualQty: 0 })

  const fromLocs = computed(() => locations.value.filter((l) => l.warehouseId === tf.fromWarehouseId))
  const toLocs = computed(() => locations.value.filter((l) => l.warehouseId === tf.toWarehouseId))
  const ckLocs = computed(() => locations.value.filter((l) => l.warehouseId === ck.warehouseId))

  // 当前选中物料的在库批号，供调拨时选
  const batchOptions = computed(() => {
    const set = new Set(
      list.value.filter((r) => r.materialId === tf.materialId && Number(r.qty) > 0).map((r) => r.batchNo)
    )
    return [...set].filter(Boolean)
  })

  const load = async () => {
    loading.value = true
    try {
      const res = await service({
        url: '/energy/stock/list',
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

  const openTransfer = () => {
    Object.assign(tf, {
      materialId: 0, batchNo: '', fromWarehouseId: 0, fromLocationId: 0,
      toWarehouseId: 0, toLocationId: 0, qty: 0
    })
    transferVisible.value = true
  }

  const openCheck = () => {
    Object.assign(ck, { materialId: 0, warehouseId: 0, locationId: 0, batchNo: '', actualQty: 0 })
    checkVisible.value = true
  }

  const doTransfer = async () => {
    busy.value = true
    try {
      const res = await service({ url: '/energy/stock/transfer', method: 'post', data: tf })
      if (res.code === 0) {
        ElMessage.success(res.msg || '调拨完成')
        transferVisible.value = false
        load()
      } else {
        ElMessage.error(res.msg || '调拨失败')
      }
    } finally {
      busy.value = false
    }
  }

  const doCheck = async () => {
    busy.value = true
    try {
      const res = await service({ url: '/energy/stock/check', method: 'post', data: ck })
      if (res.code === 0) {
        ElMessage.success(res.msg || '调整完成')
        checkVisible.value = false
        load()
      } else {
        ElMessage.error(res.msg || '调整失败')
      }
    } finally {
      busy.value = false
    }
  }

  onMounted(async () => {
    ;[materials.value, warehouses.value, locations.value] = await Promise.all([
      loadOption('material'),
      loadOption('warehouse'),
      loadOption('location')
    ])
    await load()
  })
</script>
