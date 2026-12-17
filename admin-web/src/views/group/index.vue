<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="GroupManage" @search="handlerQuery">
      <template #primary>
        <el-button v-if="isSuperAdmin" type="primary" :icon="AddIcon" @click="toAdd">{{T('Add')}}</el-button>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading">
        <el-table-column width="70" prop="id" label="ID" align="center"></el-table-column>
        <el-table-column prop="name" :label="T('Name')" min-width="175"><template #default="{row}"><div class="row-identity"><el-icon><GroupIcon/></el-icon><strong>{{row.name}}</strong></div></template></el-table-column>
        <el-table-column prop="type" :label="T('Type')" align="center">
          <template #default="{row}">
            <span v-if="row.type === 1">{{ T('CommonGroup') }}</span>
            <span v-else>{{ T('SharedGroup') }}</span>
          </template>
        </el-table-column>
        <el-table-column min-width="155" prop="created_at" :label="T('CreatedAt')" align="center"/>
        <el-table-column min-width="155" prop="updated_at" :label="T('UpdatedAt')" align="center"/>
        <el-table-column :label="T('Actions')" align="center">
          <template #default="{row}">
            <router-link :to="{path:'/user/index',query:{group:row.id}}">{{ T('UserManage') }} →</router-link>
            <el-button @click="toEdit(row)">{{ T('Edit') }}</el-button>
            <el-button v-if="isSuperAdmin" type="danger" @click="del(row)">{{ T('Delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
    <el-dialog v-model="formVisible" :title="!formData.id?T('Create'):T('Update')" width="800">
      <el-form class="dialog-form" ref="form" :model="formData" label-width="120px">
        <el-form-item :label="T('Name')" prop="name" required>
          <el-input v-model="formData.name"></el-input>
        </el-form-item>
        <el-form-item :label="T('Type')" prop="type" required>
          <el-radio-group v-model="formData.type">
            <el-radio v-for="item in groupTypes" :key="item.value" :label="item.value" :disabled="!isSuperAdmin" style="display: block">
              {{ item.label }}
              <span style="font-size: 12px;color: #999">{{ item.note }}</span>
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item>
          <el-button @click="formVisible = false">{{ T('Cancel') }}</el-button>
          <el-button @click="submit" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>
  </div>
</template>

<script setup>
import {Collection as GroupIcon, Plus as AddIcon} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
  import { computed, onMounted, reactive, watch, ref, onActivated } from 'vue'
  import { list, create, update, detail, remove } from '@/api/group'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { T } from '@/utils/i18n'
  import { useUserStore } from '@/store/user'

  const userStore = useUserStore()
  const isSuperAdmin = computed(() => userStore.role === 'super_admin')

  const listRes = reactive({
    list: [], total: 0, loading: false,
  })
  const listQuery = reactive({
    page: 1,
    page_size: 10,
  })

  const getList = async () => {
    listRes.loading = true
    const res = await list(listQuery).catch(_ => false)
    listRes.loading = false
    if (res) {
      listRes.list = res.data.list
      listRes.total = res.data.total
    }
  }
  const handlerQuery = () => {
    if (listQuery.page === 1) {
      getList()
    } else {
      listQuery.page = 1
    }
  }

  const del = async (row) => {
    const cf = await ElMessageBox.confirm(T('Confirm?', { param: T('Delete') }), {
      confirmButtonText: T('Confirm'),
      cancelButtonText: T('Cancel'),
      type: 'warning',
    }).catch(_ => false)
    if (!cf) {
      return false
    }

    const res = await remove({ id: row.id }).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      getList()
    }
  }
  onMounted(getList)
  onActivated(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)

  const groupTypes = [
    { label: T('CommonGroup'), value: 1, note: T('CommonGroupNote') },
    { label: T('SharedGroup'), value: 2, note: T('SharedGroupNote') },
  ]
  const formVisible = ref(false)
  const formData = reactive({
    id: 0,
    name: '',
    type: 1,
  })

  const toEdit = (row) => {
    formVisible.value = true
    formData.id = row.id
    formData.name = row.name
    formData.type = row.type
  }
  const toAdd = () => {
    formVisible.value = true
    formData.id = 0
    formData.name = ''
    formData.type = 1
  }
  const submit = async () => {
    const api = formData.id ? update : create
    const res = await api(formData).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      formVisible.value = false
      getList()
    }
  }

</script>

<style scoped lang="scss">

</style>
