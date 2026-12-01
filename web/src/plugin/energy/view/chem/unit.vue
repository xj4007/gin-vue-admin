<template>
  <div>
    <master-crud :config="config" />

    <!-- 换算关系一览：铝蝶风格，一眼看清 1 吨 = 1000 千克 -->
    <el-card shadow="never" style="margin-top: 14px">
      <template #header>
        <div class="unit-head">
          <span class="unit-title">单位换算关系</span>
          <span class="unit-tip">
            同组内可互转，跨组不能（重量换体积需要密度，属于物料属性）
          </span>
          <el-button size="small" @click="loadGroups">刷新</el-button>
        </div>
      </template>

      <el-row :gutter="14">
        <el-col v-for="g in groups" :key="g.groupCode" :span="8">
          <div class="unit-group">
            <div class="ug-head">
              <b>{{ g.groupName || g.groupCode }}</b>
              <span class="ug-base">基本单位：{{ g.baseName || '未设' }}</span>
            </div>
            <el-table :data="g.units" size="small" border>
              <el-table-column prop="name" label="单位" width="90" />
              <el-table-column prop="code" label="编码" min-width="80" />
              <el-table-column label="换算" width="150" align="right">
                <template #default="{ row }">
                  <span v-if="row.isBase" class="is-base">基本单位</span>
                  <span v-else>1 {{ row.name }} = {{ row.rate }} {{ g.baseName }}</span>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-col>
      </el-row>

      <el-empty v-if="!groups.length" description="还没有配置计量单位，先在上方新增" />
    </el-card>
  </div>
</template>

<script setup>
  import { onMounted, ref } from 'vue'
  import service from '@/utils/request'
  import MasterCrud from '@/plugin/energy/components/masterCrud/index.vue'
  import { makeCrudApi } from '@/plugin/energy/api/crud'
  import { invalidateOptions } from '@/plugin/energy/components/options'
  import { toOptions } from '@/plugin/energy/constants'

  defineOptions({ name: 'ChemUnit' })

  const groups = ref([])

  const loadGroups = async () => {
    const res = await service({ url: '/energy/unit/groups', method: 'get' })
    if (res.code === 0) groups.value = res.data.list || []
  }

  // 计量单位：金蝶的做法是「单位组 + 基本单位 + 换算率」。
  // 换算率口径：1 个本单位 = N 个基本单位（吨 = 1000，克 = 0.001）。
  const config = {
    title: '计量单位',
    api: makeCrudApi('unit'),
    dialogWidth: '680px',
    actionWidth: 150,
    columns: [
      { prop: 'groupName', label: '单位组', width: 120 },
      { prop: 'name', label: '单位名称', width: 110 },
      { prop: 'code', label: '单位编码', width: 110 },
      {
        prop: 'isBase',
        label: '基本单位',
        width: 110,
        formatter: (r) => (r.isBase ? '是' : '否')
      },
      { prop: 'rate', label: '换算率', width: 120, align: 'right' },
      { prop: 'precision', label: '小数位', width: 90, align: 'right' },
      { prop: 'status', label: '状态', width: 80 },
      { prop: 'remark', label: '备注', minWidth: 140 }
    ],
    searchFields: [
      { prop: 'keyword', label: '关键字', placeholder: '编码 / 名称 / 单位组' },
      { prop: 'groupCode', label: '单位组', placeholder: '如 WEIGHT' },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']) }
    ],
    fields: [
      {
        prop: 'groupCode',
        label: '单位组编码',
        required: true,
        span: 12,
        placeholder: '如 WEIGHT',
        tip: '同一组内的单位可以互相换算。重量组、体积组、数量组各用一个编码'
      },
      {
        prop: 'groupName',
        label: '单位组名称',
        span: 12,
        placeholder: '如 重量组'
      },
      { prop: 'code', label: '单位编码', required: true, span: 12, placeholder: '如 TON' },
      { prop: 'name', label: '单位名称', required: true, span: 12, placeholder: '如 吨' },
      {
        prop: 'isBase',
        label: '是否基本单位',
        type: 'switch',
        default: false,
        span: 12,
        tip: '一个单位组只能有一个基本单位，它的换算率固定为 1。如重量组用「千克」做基本单位'
      },
      {
        prop: 'rate',
        label: '换算率',
        type: 'number',
        precision: 6,
        default: 1,
        span: 12,
        tip: '1 个本单位 = ? 个基本单位。吨 = 1000（1吨=1000千克），克 = 0.001'
      },
      {
        prop: 'precision',
        label: '小数位数',
        type: 'number',
        precision: 0,
        default: 4,
        span: 12,
        tip: '单据上这个单位保留几位小数'
      },
      { prop: 'status', label: '状态', type: 'select', options: toOptions(['启用', '停用']), default: '启用', span: 12 },
      { prop: 'remark', label: '备注', type: 'textarea' }
    ],
    onSaved: () => {
      invalidateOptions('unit')
      loadGroups()
    }
  }

  onMounted(loadGroups)
</script>

<style scoped>
  .unit-head {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .unit-title {
    font-weight: 600;
    font-size: 14px;
  }
  .unit-tip {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .unit-head .el-button {
    margin-left: auto;
  }
  .unit-group {
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;
    padding: 10px 12px;
  }
  .ug-head {
    display: flex;
    align-items: baseline;
    gap: 10px;
    margin-bottom: 8px;
  }
  .ug-base {
    font-size: 12px;
    color: var(--el-text-color-secondary);
  }
  .is-base {
    color: var(--el-color-success);
    font-size: 12px;
  }
</style>
