<template>
  <div>
    <div class="gva-search-box">
      <el-form :inline="true" :model="search">
        <el-form-item label="关键字">
          <el-input v-model="search.keyword" placeholder="部门名称 / 编号 / 负责人" clearable style="width: 260px" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" icon="search" @click="() => {}">查询</el-button>
          <el-button icon="refresh" @click="resetSearch">重置</el-button>
        </el-form-item>
      </el-form>
    </div>

    <div class="gva-table-box">
      <div class="gva-btn-list">
        <el-button type="primary" icon="plus" @click="openCreate(0)">新增部门</el-button>
        <el-button icon="sort" :disabled="expandableRowKeys.length === 0" @click="toggleAllRows">
          {{ allRowsExpanded ? '收起全部' : '展开全部' }}
        </el-button>
      </div>

      <el-table
        v-loading="loading"
        :data="tableData"
        row-key="ID"
        :tree-props="{ children: 'children' }"
        :expand-row-keys="expandedRowKeys"
        border
        @expand-change="onExpandChange"
      >
        <el-table-column prop="code" label="部门编号" width="140" />
        <el-table-column prop="name" label="部门名称" min-width="200" />
        <el-table-column prop="shortCode" label="部门代码" width="140" />
        <el-table-column prop="leaderName" label="负责人" width="120" />
        <el-table-column prop="sort" label="排序" width="80" align="center" />
        <el-table-column label="操作" :width="canView ? 340 : 290" fixed="right">
          <template #default="{ row }">
            <el-button v-if="canView" link type="primary" @click="openView(row)">查看</el-button>
            <el-button link type="primary" @click="openMembers(row)">成员</el-button>
            <el-button link type="primary" @click="openCreate(row.ID)">新增子部门</el-button>
            <el-button link type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button link type="danger" @click="onDelete(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </div>

    <!-- 部门表单 -->
    <el-dialog v-model="dialogVisible" :title="form.ID ? '编辑部门' : '新增部门'" width="520px">
      <el-form ref="formRef" :model="form" :rules="rules" label-width="100px">
        <el-form-item label="部门编号" prop="code">
          <el-input v-model="form.code" placeholder="如 DEPT001" />
        </el-form-item>
        <el-form-item label="部门名称" prop="name">
          <el-input v-model="form.name" placeholder="如 生产车间A" />
        </el-form-item>
        <el-form-item label="部门代码" prop="shortCode">
          <el-input v-model="form.shortCode" placeholder="如 WORK-A" />
        </el-form-item>
        <el-form-item label="上级部门">
          <el-tree-select
            v-model="form.parentId"
            :data="parentOptions"
            :props="{ label: 'name', children: 'children' }"
            node-key="ID"
            check-strictly
            default-expand-all
            clearable
            placeholder="不选则为顶级部门"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="负责人">
          <el-input v-model="form.leaderName" placeholder="如 李主管" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" :max="9999" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submit">确定</el-button>
      </template>
    </el-dialog>

    <!-- 部门成员：GVA 用户 ↔ 业务部门 -->
    <el-dialog v-model="memberVisible" :title="`部门成员 — ${currentDept?.name || ''}`" width="760px">
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="部门负责人角色登录后，只能看到本部门及下级部门的数据。一个用户只能属于一个部门。"
        style="margin-bottom: 12px"
      />
      <el-row :gutter="8" style="margin-bottom: 12px">
        <el-col :span="10">
          <el-select v-model="newMember.userId" filterable clearable placeholder="选择系统用户" style="width: 100%">
            <el-option
              v-for="u in userOptions"
              :key="u.ID"
              :label="`${u.nickName}（${u.userName}）`"
              :value="u.ID"
            />
          </el-select>
        </el-col>
        <el-col :span="7">
          <el-input v-model="newMember.position" placeholder="职务（可选）" />
        </el-col>
        <el-col :span="7">
          <el-button type="primary" :loading="addingMember" @click="addMember">添加成员</el-button>
        </el-col>
      </el-row>

      <el-table :data="members" border v-loading="memberLoading">
        <el-table-column prop="nickName" label="姓名" width="120" />
        <el-table-column prop="username" label="登录名" width="120" />
        <el-table-column prop="position" label="职务" width="130" />
        <el-table-column prop="phone" label="手机号" width="140" />
        <el-table-column prop="email" label="邮箱" min-width="160" />
        <el-table-column label="操作" width="90">
          <template #default="{ row }">
            <el-button link type="danger" @click="removeMember(row)">移除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <!-- 查看部门：只读详情 + 成员列表，不出现新增/编辑/移除等写操作 -->
    <el-dialog v-model="viewVisible" :title="`查看部门 — ${viewDept?.name || ''}`" width="760px">
      <el-descriptions v-if="viewDept" :column="2" border size="small">
        <el-descriptions-item label="部门编号">{{ viewDept.code || '—' }}</el-descriptions-item>
        <el-descriptions-item label="部门名称">{{ viewDept.name || '—' }}</el-descriptions-item>
        <el-descriptions-item label="部门代码">{{ viewDept.shortCode || '—' }}</el-descriptions-item>
        <el-descriptions-item label="上级部门">{{ parentName }}</el-descriptions-item>
        <el-descriptions-item label="负责人">{{ viewDept.leaderName || '—' }}</el-descriptions-item>
        <el-descriptions-item label="排序">{{ viewDept.sort ?? '—' }}</el-descriptions-item>
      </el-descriptions>

      <div class="view-members-title">部门成员</div>
      <el-table :data="viewMembers" border size="small" v-loading="viewLoading" empty-text="该部门还没有成员">
        <el-table-column prop="nickName" label="姓名" width="120" />
        <el-table-column prop="username" label="登录名" width="120" />
        <el-table-column prop="position" label="职务" width="130" />
        <el-table-column prop="phone" label="手机号" width="140" />
        <el-table-column prop="email" label="邮箱" min-width="160" />
      </el-table>

      <template #footer>
        <el-button @click="viewVisible = false">关闭</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
  import { computed, onMounted, ref } from 'vue'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { departmentApi } from '@/plugin/energy/api/crud'
  import { getUserList } from '@/api/user'
  import { useBtnAuth } from '@/utils/btnAuth'

  defineOptions({ name: 'EnergyDepartment' })

  const loading = ref(false)
  const submitting = ref(false)
  // 查看按钮只受菜单按钮权限 view 控制；后端未给该菜单配 view 时不显示
  const btnAuth = useBtnAuth()
  const canView = computed(() => !!btnAuth?.view)
  const expandRowsByDefault = ref(true)
  const rowExpansionOverrides = ref(new Map())
  const dialogVisible = ref(false)
  const formRef = ref(null)
  const search = ref({ keyword: '' })
  const tree = ref([])

  const emptyForm = () => ({ ID: 0, code: '', name: '', shortCode: '', parentId: 0, leaderName: '', sort: 0 })
  const form = ref(emptyForm())

  const rules = {
    code: [{ required: true, message: '请输入部门编号', trigger: 'blur' }],
    name: [{ required: true, message: '请输入部门名称', trigger: 'blur' }]
  }

  // 关键字过滤：命中节点保留其所有祖先，否则树会断
  const tableData = computed(() => {
    const kw = search.value.keyword.trim().toLowerCase()
    if (!kw) return tree.value
    const walk = (nodes) => {
      const out = []
      nodes.forEach((n) => {
        const children = walk(n.children || [])
        const hit = [n.name, n.code, n.leaderName]
          .filter(Boolean)
          .some((v) => String(v).toLowerCase().includes(kw))
        if (hit || children.length) out.push({ ...n, children })
      })
      return out
    }
    return walk(tree.value)
  })

  const expandableRowKeys = computed(() => {
    const keys = []
    const collectKeys = (rows) => {
      for (const { ID, children } of rows) {
        if (children?.length) {
          keys.push(String(ID))
          collectKeys(children)
        }
      }
    }
    collectKeys(tableData.value)
    return keys
  })

  const expandedRowKeys = computed(() =>
    expandableRowKeys.value.filter((key) =>
      rowExpansionOverrides.value.get(key) ?? expandRowsByDefault.value
    )
  )
  const allRowsExpanded = computed(() =>
    expandedRowKeys.value.length === expandableRowKeys.value.length
  )

  const toggleAllRows = () => {
    expandRowsByDefault.value = !allRowsExpanded.value
    rowExpansionOverrides.value.clear()
  }

  const onExpandChange = (row, expanded) => {
    const key = String(row.ID)
    if (expanded === expandRowsByDefault.value) {
      rowExpansionOverrides.value.delete(key)
    } else {
      rowExpansionOverrides.value.set(key, expanded)
    }
  }

  const parentOptions = computed(() => [{ ID: 0, name: '— 顶级部门 —', children: tree.value }])

  // 部门树 id → name，用于详情里显示上级部门名称（列表行里只有 parentId）
  const deptNameMap = computed(() => {
    const map = {}
    const walk = (nodes) => {
      (nodes || []).forEach((n) => {
        map[n.ID] = n.name
        walk(n.children)
      })
    }
    walk(tree.value)
    return map
  })
  const parentName = computed(() => {
    const pid = viewDept.value?.parentId || 0
    return pid ? deptNameMap.value[pid] || `#${pid}` : '—'
  })

  const loadTree = async () => {
    loading.value = true
    try {
      const res = await departmentApi.tree()
      if (res.code === 0) tree.value = res.data.list || []
    } finally {
      loading.value = false
    }
  }

  const resetSearch = () => {
    search.value.keyword = ''
  }

  const openCreate = (parentId) => {
    form.value = { ...emptyForm(), parentId: parentId || 0 }
    dialogVisible.value = true
  }

  const openEdit = (row) => {
    form.value = {
      ID: row.ID,
      code: row.code,
      name: row.name,
      shortCode: row.shortCode,
      parentId: row.parentId || 0,
      leaderName: row.leaderName,
      sort: row.sort
    }
    dialogVisible.value = true
  }

  const submit = async () => {
    if (!formRef.value) return
    await formRef.value.validate(async (valid) => {
      if (!valid) return
      submitting.value = true
      try {
        const payload = { ...form.value, parentId: form.value.parentId || 0 }
        const res = payload.ID
          ? await departmentApi.update(payload)
          : await departmentApi.create(payload)
        if (res.code === 0) {
          ElMessage.success(res.msg || '保存成功')
          dialogVisible.value = false
          await loadTree()
        } else {
          ElMessage.error(res.msg || '保存失败')
        }
      } finally {
        submitting.value = false
      }
    })
  }

  const onDelete = (row) => {
    ElMessageBox.confirm(`确定删除部门「${row.name}」吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })
      .then(async () => {
        const res = await departmentApi.remove({ ID: row.ID })
        if (res.code === 0) {
          ElMessage.success('删除成功')
          await loadTree()
        } else {
          ElMessage.error(res.msg || '删除失败')
        }
      })
      .catch(() => {})
  }

  // ---- 成员 ----
  // ---- 查看（只读详情 + 成员） ----
  const viewVisible = ref(false)
  const viewLoading = ref(false)
  const viewDept = ref(null)
  const viewMembers = ref([])

  const openView = async (row) => {
    viewDept.value = row
    viewMembers.value = []
    viewVisible.value = true
    viewLoading.value = true
    try {
      const res = await departmentApi.members({ ID: row.ID })
      if (res.code === 0) viewMembers.value = res.data.list || []
    } finally {
      viewLoading.value = false
    }
  }

  const memberVisible = ref(false)
  const memberLoading = ref(false)
  const addingMember = ref(false)
  const members = ref([])
  const currentDept = ref(null)
  const userOptions = ref([])
  const newMember = ref({ userId: '', position: '' })

  const loadMembers = async () => {
    memberLoading.value = true
    try {
      const res = await departmentApi.members({ ID: currentDept.value.ID })
      if (res.code === 0) members.value = res.data.list || []
    } finally {
      memberLoading.value = false
    }
  }

  // 企业内用户量不大，一次取 100 条在前端过滤即可；超过再做远程搜索
  const loadUsers = async () => {
    const res = await getUserList({ page: 1, pageSize: 100 })
    if (res.code === 0) userOptions.value = res.data.list || []
  }

  const openMembers = async (row) => {
    currentDept.value = row
    newMember.value = { userId: '', position: '' }
    memberVisible.value = true
    await Promise.all([loadMembers(), loadUsers()])
  }

  const addMember = async () => {
    if (!newMember.value.userId) {
      ElMessage.warning('请选择系统用户')
      return
    }
    addingMember.value = true
    try {
      const res = await departmentApi.addMember({
        userId: newMember.value.userId,
        deptId: currentDept.value.ID,
        position: newMember.value.position
      })
      if (res.code === 0) {
        ElMessage.success('添加成功')
        newMember.value = { userId: '', position: '' }
        await loadMembers()
      } else {
        ElMessage.error(res.msg || '添加失败')
      }
    } finally {
      addingMember.value = false
    }
  }

  const removeMember = (row) => {
    ElMessageBox.confirm(`确定把「${row.nickName}」从本部门移除吗？`, '提示', {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning'
    })
      .then(async () => {
        const res = await departmentApi.removeMember({ userId: row.userId })
        if (res.code === 0) {
          ElMessage.success('移除成功')
          await loadMembers()
        } else {
          ElMessage.error(res.msg || '移除失败')
        }
      })
      .catch(() => {})
  }

  onMounted(loadTree)
</script>

<style scoped>
  .view-members-title {
    margin: 16px 0 8px;
    font-weight: 600;
    font-size: 14px;
  }
</style>
