<template>
  <div>
    <el-alert type="warning" :closable="false" show-icon style="margin-bottom: 12px">
      <template #title>
        仅超级管理员可见：生成会清空现有业务单据与流水（不删除主数据、用户、角色、菜单），请先备份数据库。
      </template>
      <div style="margin-top: 4px; line-height: 1.8; font-size: 12px">
        选择时间范围后，系统会重建主数据缺失项，并按真实业务顺序生成
        采购 → 生产计划/工单/领料/投料/报工/退料/入库/联副产品 → 质量检验 → 销售/库存/成本 → 能源/设备/提醒。
      </div>
    </el-alert>

    <el-card shadow="never">
      <template #header>
        <div class="card-head">
          <span>业务流程模拟数据</span>
          <el-tag type="danger" effect="plain" size="small">admin 专属</el-tag>
        </div>
      </template>

      <el-form label-width="110px">
        <el-row :gutter="16">
          <el-col :span="14">
            <el-form-item label="时间范围" required>
              <el-date-picker
                v-model="range"
                type="daterange"
                value-format="YYYY-MM-DD"
                start-placeholder="开始日期"
                end-placeholder="结束日期"
                :clearable="false"
                :disabled-date="disabledDate"
                style="width: 300px"
                @change="loadPreview"
              />
              <div class="quick">
                <el-button link type="primary" @click="applyPreset(1)">近 1 个月</el-button>
                <el-button link type="primary" @click="applyPreset(3)">近 3 个月</el-button>
                <el-button link type="primary" @click="applyPreset(6)">近 6 个月</el-button>
                <el-button link type="primary" @click="applyPreset(12)">近 12 个月</el-button>
              </div>
            </el-form-item>
          </el-col>
          <el-col :span="10">
            <el-form-item label="随机种子">
              <el-input-number
                v-model="form.seed"
                :min="1"
                :max="2147483647"
                :controls="false"
                style="width: 180px"
              />
              <span class="hint">同一种子生成的分布一致，便于反复演示</span>
            </el-form-item>
          </el-col>
        </el-row>
        <el-row :gutter="16">
          <el-col :span="14">
            <el-form-item label="覆盖范围">
              <el-tag type="info" effect="plain">全流程业务数据</el-tag>
              <span class="hint" style="margin-left: 8px">主数据只补不删；采购/销售/仓储/成本用于库存与成本勾稽</span>
            </el-form-item>
          </el-col>
          <el-col :span="10">
            <el-form-item label="提醒扫描">
              <el-switch v-model="form.scanAlarm" />
              <span class="hint">按能源阈值生成历史提醒记录</span>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item>
          <el-button :loading="previewing" @click="loadPreview">预检</el-button>
          <el-button type="primary" :loading="generating" :disabled="generating" @click="onGenerate">
            {{ generating ? `正在生成（${elapsed}s）` : '开始生成' }}
          </el-button>
          <span v-if="generating" class="hint">生成期间请勿关闭页面；24 个月数据通常 1 分钟内完成</span>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card v-if="preview" shadow="never" style="margin-top: 12px">
      <template #header>
        <div class="card-head">
          <span>生成前预检</span>
          <span class="hint">
            {{ preview.startDate }} ~ {{ preview.endDate }}（{{ preview.days }} 天 / 约 {{ preview.months }} 个月）
          </span>
        </div>
      </template>

      <el-alert
        v-for="(w, i) in preview.warnings || []"
        :key="i"
        type="warning"
        :closable="false"
        show-icon
        :title="w"
        style="margin-bottom: 8px"
      />

      <div class="section-title">主数据就绪情况</div>
      <div class="master-list">
        <el-tag
          v-for="m in preview.masters || []"
          :key="m.key"
          :type="m.ready ? 'success' : 'danger'"
          effect="plain"
          size="small"
        >
          {{ m.label }}：{{ m.ready ? m.count : '缺失' }}
        </el-tag>
      </div>

      <div class="section-title" style="margin-top: 14px">现有业务数据（生成前会清空）</div>
      <el-table :data="nonZeroExisting" border size="small" max-height="300">
        <el-table-column prop="group" label="业务域" width="90" />
        <el-table-column prop="label" label="数据" min-width="150" />
        <el-table-column prop="count" label="条数" width="100" align="right" />
        <el-table-column label="日期范围" min-width="220">
          <template #default="{ row }">
            <span v-if="row.minDate">{{ row.minDate }} ~ {{ row.maxDate }}</span>
            <span v-else class="hint">—</span>
          </template>
        </el-table-column>
      </el-table>
      <div v-if="!nonZeroExisting.length" class="hint" style="margin-top: 8px">
        当前没有业务数据，生成会从零开始。
      </div>
    </el-card>

    <el-card v-if="result" shadow="never" style="margin-top: 12px">
      <template #header>
        <div class="card-head">
          <span>生成结果</span>
          <el-tag type="success">完成</el-tag>
        </div>
      </template>
      <el-descriptions :column="4" border>
        <el-descriptions-item label="时间范围">
          {{ result.startDate }} ~ {{ result.endDate }}
        </el-descriptions-item>
        <el-descriptions-item label="随机种子">{{ result.seed }}</el-descriptions-item>
        <el-descriptions-item label="耗时">{{ (result.durationMs / 1000).toFixed(1) }} 秒</el-descriptions-item>
        <el-descriptions-item label="跳过批次">{{ result.skippedBatches || 0 }}</el-descriptions-item>
      </el-descriptions>

      <el-alert
        v-for="(w, i) in result.warnings || []"
        :key="i"
        type="warning"
        :closable="false"
        show-icon
        :title="w"
        style="margin-top: 8px"
      />

      <el-table :data="resultCounts" border size="small" max-height="420" style="margin-top: 12px">
        <el-table-column prop="group" label="业务域" width="90" />
        <el-table-column prop="label" label="数据" min-width="180" />
        <el-table-column prop="count" label="条数" width="110" align="right" />
      </el-table>
      <div class="hint" style="margin-top: 8px">
        生成后可直接刷新左侧菜单页面查看；若大屏/KPI 有缓存，刷新页面即可。
      </div>
    </el-card>

    <el-card shadow="never" style="margin-top: 12px">
      <template #header>会生成哪些菜单的数据</template>
      <el-table :data="coverage" border size="small">
        <el-table-column prop="group" label="业务域" width="120" />
        <el-table-column prop="menus" label="对应菜单" min-width="280" />
        <el-table-column prop="detail" label="生成内容" min-width="360" />
      </el-table>
      <div class="hint" style="margin-top: 8px">
        「系统管理 / 用户 / 角色 / 菜单 / 字典 / 参数 / 数据导入」不生成；admin_test 的菜单与权限不会变化。
      </div>
    </el-card>
  </div>
</template>

<script setup>
  import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import service from '@/utils/request'

  defineOptions({ name: 'EnergySimulate' })

  const range = ref([])
  const preview = ref(null)
  const result = ref(null)
  const previewing = ref(false)
  const generating = ref(false)
  const elapsed = ref(0)
  let timer = null

  const form = reactive({
    seed: 20261101,
    scanAlarm: true
  })

  const coverage = [
    {
      group: '主数据',
      menus: '企业档案 / 部门管理 / 区域建筑 / 设备台账 / 计量仪表 / 光伏设备 / 物料 / 配方 / 工艺 / 班组 / 单位',
      detail: '缺失时自动补齐；已有主数据不删除。供应商/客户/仓库/仓位为全链路补齐。'
    },
    {
      group: '生产管理',
      menus: '生产计划 / 生产工单 / 领料单 / 投料单 / 退料单 / 工单报工 / 生产入库单 / 联副产品',
      detail: '计划→工单→领料→投料→报工→入库；少量退料、联副产品；工单进度由报工回写。'
    },
    {
      group: '质量管理',
      menus: '来料检验 / 过程检验 / 成品检验 / 检验项配置 / SPC 分析 / 留样管理',
      detail: '检验单按采购入库/报工/生产入库生成，来料补物料行，成品合格出 COA 与留样。'
    },
    {
      group: '能源与设备',
      menus: '用量录入 / 光伏发电 / 能耗分析 / 费用分析 / 提醒记录 / 驾驶舱 / 设备状态 / 维保 / 维修 / 预测性维护',
      detail: '每日四类能源、区域分表、光伏、设备状态流水、维保/维修、历史提醒。'
    },
    {
      group: '管理端全链路',
      menus: '采购 / 销售 / 仓储 / 成本（admin 可见，admin_test 不可见）',
      detail: '采购订单/入库、销售订单/出库、库存台账/流水/过磅、批次成本，用于库存与成本勾稽。'
    },
    {
      group: '不生成',
      menus: '系统管理 / 用户 / 角色 / 菜单 / 字典 / 参数 / 数据导入 / 插件',
      detail: '避免动到账号与系统配置。'
    }
  ]

  const nonZeroExisting = computed(() =>
    (preview.value?.existing || []).filter((x) => Number(x.count) > 0)
  )

  const resultCounts = computed(() => (result.value?.counts || []).filter((x) => Number(x.count) > 0))

  const pad = (n) => String(n).padStart(2, '0')
  const ymd = (d) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`

  const disabledDate = (d) => d.getTime() > Date.now()

  const applyPreset = (months) => {
    const now = new Date()
    const start = new Date(now.getFullYear(), now.getMonth() - (months - 1), 1)
    range.value = [ymd(start), ymd(now)]
    loadPreview()
  }

  const validateRange = () => {
    if (!range.value || range.value.length !== 2) {
      ElMessage.warning('请选择时间范围')
      return false
    }
    const [s, e] = range.value
    const start = new Date(`${s}T00:00:00`)
    const end = new Date(`${e}T00:00:00`)
    if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime()) || end < start) {
      ElMessage.warning('时间范围不合法')
      return false
    }
    if (end.getTime() > Date.now()) {
      ElMessage.warning('结束日期不能晚于今天')
      return false
    }
    const days = Math.floor((end - start) / 86400000) + 1
    if (days > 731) {
      ElMessage.warning('时间范围最多 24 个月')
      return false
    }
    return true
  }

  const loadPreview = async () => {
    if (!range.value || range.value.length !== 2) return
    if (!validateRange()) return
    previewing.value = true
    try {
      const res = await service({
        url: '/energy/simulation/preview',
        method: 'get',
        params: {
          startDate: range.value[0],
          endDate: range.value[1],
          seed: form.seed
        },
        donNotShowLoading: true
      })
      if (res.code === 0) {
        preview.value = res.data
      } else {
        ElMessage.error(res.msg || '预检失败')
      }
    } finally {
      previewing.value = false
    }
  }

  const startTimer = () => {
    elapsed.value = 0
    stopTimer()
    timer = setInterval(() => {
      elapsed.value += 1
    }, 1000)
  }

  const stopTimer = () => {
    if (timer) {
      clearInterval(timer)
      timer = null
    }
  }

  const onGenerate = async () => {
    if (!validateRange()) return
    const [s, e] = range.value
    try {
      await ElMessageBox.prompt(
        `即将生成 ${s} ~ ${e} 的全流程模拟数据。\n生成前会清空全部业务单据与流水（主数据、用户、角色、菜单不动）。\n请输入「生成」确认。`,
        '确认覆盖业务数据',
        {
          confirmButtonText: '确认生成',
          cancelButtonText: '取消',
          inputPattern: /^生成$/,
          inputErrorMessage: '请输入「生成」两个字',
          type: 'warning'
        }
      )
    } catch {
      return
    }

    generating.value = true
    startTimer()
    try {
      const res = await service({
        url: '/energy/simulation/generate',
        method: 'post',
        data: {
          startDate: s,
          endDate: e,
          seed: form.seed,
          scanAlarm: form.scanAlarm,
          confirm: true
        },
        timeout: 600000,
        donNotShowLoading: true
      })
      if (res.code === 0) {
        result.value = res.data
        ElMessage.success(res.msg || '模拟数据生成完成')
        await loadPreview()
      } else {
        ElMessage.error(res.msg || '生成失败')
      }
    } catch (e) {
      ElMessage.error(e?.message || '生成失败，请查看后端日志')
    } finally {
      generating.value = false
      stopTimer()
    }
  }

  onMounted(() => {
    applyPreset(6)
  })

  onBeforeUnmount(stopTimer)
</script>

<style scoped>
  .card-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
  }
  .quick {
    display: inline-block;
    margin-left: 12px;
  }
  .hint {
    color: #909399;
    font-size: 12px;
    margin-left: 8px;
  }
  .section-title {
    font-weight: 600;
    margin-bottom: 8px;
  }
  .master-list {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
</style>
