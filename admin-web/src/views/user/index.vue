<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="UserManage" @search="handlerQuery" :search="T('SearchUser')" :filters="['username', 'group_id']" columns v-model:technical="technical">
      <template #primary>
        <el-button type="primary" :icon="AddIcon" @click="toAdd">{{T('UserAdd')}}</el-button>
      </template>
      <template #actions>
        <el-button :icon="DownloadFile" @click="toExport">{{ T('Export') }}</el-button>
      </template>
      <template #filters>
        <el-form-item :label="T('Username')">
          <el-input v-model="listQuery.username"></el-input>
        </el-form-item>
        <el-form-item :label="T('Group')">
          <el-select v-model="listQuery.group_id" clearable filterable><el-option v-for="g in listRes.groups" :key="g.id" :label="g.name" :value="g.id"/></el-select>
        </el-form-item>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading">
        <el-table-column v-if="technical" prop="id" label="ID" align="center" width="72"/>
        <el-table-column prop="username" :label="T('Username')" min-width="170"><template #default="{row}">
          <div class="row-identity"><UserAvatar :user="row"/><span><strong>{{row.nickname || row.username}}</strong><small v-if="row.nickname">{{row.username}}</small></span></div>
        </template></el-table-column>
        <el-table-column v-if="technical" prop="email" :label="T('Email')" align="center" min-width="190" show-overflow-tooltip/>
        <el-table-column prop="role" :label="T('Role')" align="center" width="140">
          <template #default="{row}"><el-tag :type="roleType(row.role)" effect="light">{{ T(roleLabel(row.role)) }}</el-tag></template>
        </el-table-column>
        <el-table-column :label="T('Group')" align="center" width="128">
          <template #default="{row}">
            <span v-if="row.group_id"> <el-tag>{{ listRes.groups?.find(g => g.id === row.group_id)?.name || `#${row.group_id}` }} </el-tag> </span>
            <span v-else> - </span>
          </template>
        </el-table-column>
        <el-table-column :label="T('Status')" align="center" width="88">
          <template #default="{row}">
            <el-switch :model-value="row.status" :aria-label="row.username"
                       :active-value="ENABLE_STATUS"
                       :inactive-value="DISABLE_STATUS"
                       @change="value=>changeStatus(row,value)"
            ></el-switch>
          </template>
        </el-table-column>
        <el-table-column v-if="technical" prop="remark" :label="T('Remark')" align="center" min-width="160" show-overflow-tooltip/>
        <el-table-column v-if="technical" prop="created_at" :label="T('CreatedAt')" align="center" width="154"/>
        <el-table-column v-if="technical" prop="updated_at" :label="T('UpdatedAt')" align="center" width="154"/>
        <el-table-column :label="T('Actions')" align="center" width="176" class-name="table-actions" fixed="right">
          <template #default="{row}">
            <el-button @click="toEdit(row)">{{ T('Edit') }}</el-button>
            <el-dropdown trigger="click" @command="command => handleUserAction(command, row)">
              <el-button>{{ T('More') }}<el-icon class="el-icon--right"><ArrowDown/></el-icon></el-button>
              <template #dropdown><el-dropdown-menu>
                <el-dropdown-item v-if="isSuperAdmin" command="tags">{{ T('UserTags') }}</el-dropdown-item>
                <el-dropdown-item v-if="isSuperAdmin" command="address">{{ T('UserAddressBook') }}</el-dropdown-item>
                <el-dropdown-item v-if="isSuperAdmin && row.role === 'admin'" command="access">{{ T('AccessScope') }}</el-dropdown-item>
                <el-dropdown-item command="password" divided>{{ T('ResetPassword') }}</el-dropdown-item>
                <el-dropdown-item command="revoke">{{ T('RevokeSessions') }}</el-dropdown-item>
                <el-dropdown-item v-if="isSuperAdmin" command="delete" divided>{{ T('Delete') }}</el-dropdown-item>
              </el-dropdown-menu></template>
            </el-dropdown>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
  </div>
</template>

<script setup>
import UserAvatar from '@/components/avatar/UserAvatar.vue'
import {Download as DownloadFile, Plus as AddIcon} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import {useRoute as useListRoute} from 'vue-router'
const listRoute=useListRoute()
import {ref as makeFlag} from 'vue'
const technical=makeFlag(false)
  import { useRepositories, useDel, useToEditOrAdd, useChangePwd } from '@/views/user/composables'
  import { T } from '@/utils/i18n'
  import { DISABLE_STATUS, ENABLE_STATUS } from '@/utils/common_options'
  import { revokeSessions, update } from '@/api/user'
  import { ElMessageBox, ElMessage } from 'element-plus'
  import { computed, onMounted, watch } from 'vue'
  import { useUserStore } from '@/store/user'
  import { ArrowDown } from '@element-plus/icons-vue'
  //列表
  const {
    listRes,
    listQuery,
    handlerQuery,
    getList,
    getGroups,
    toExport,
  } = useRepositories()

  listQuery.group_id=Number(listRoute.query.group)||null
  watch(()=>listRoute.query.group,v=>{listQuery.group_id=Number(v)||null;handlerQuery()})
  onMounted(getGroups)

  onMounted(getList)

  watch(() => listQuery.page, getList)
  watch(() => listQuery.page_size, handlerQuery)

  const { toEdit, toAdd, toAddressBook, toTag, toAccess } = useToEditOrAdd()
  const userStore = useUserStore()
  const isSuperAdmin = computed(() => userStore.role === 'super_admin')
  const roleLabel = role => ({ user: 'OrdinaryUser', admin: 'ScopedAdministrator', super_admin: 'SuperAdministrator' }[role] || 'OrdinaryUser')
  const roleType = role => ({ user: 'info', admin: 'primary', super_admin: 'primary' }[role] || 'info')

  const { changePass } = useChangePwd()

  //删除
  const { del } = useDel()
  const remove = async (row) => {
    const res = await del(row.id)
    if (res) {
      getList(listQuery)
    }
  }

  const changeStatus = async (row,status) => {
    const action=T(status===ENABLE_STATUS?'Enable':'Disable')
    const ok=await ElMessageBox.confirm(T('Confirm?',{param:action+' · '+row.username}),{
      confirmButtonText:action,cancelButtonText:T('Cancel')
    }).then(()=>true,()=>false)
    if(!ok)return
    if(await update({...row,status}).catch(()=>false)){
      ElMessage.success(T('Saved'))
      await getList(listQuery)
    }
  }

  const revoke = async row => {
    const confirmed = await ElMessageBox.confirm(T('Confirm?', { param: T('RevokeSessions') }), { confirmButtonText: T('Confirm'), cancelButtonText: T('Cancel'), type: 'warning', customClass: 'compact-message-box' }).catch(() => false)
    if (!confirmed) return
    const res = await revokeSessions({ id: row.id }).catch(() => false)
    if (res) ElMessage.success(T('OperationSuccess'))
  }

  const handleUserAction = (command, row) => {
    if (command === 'tags') toTag(row)
    if (command === 'address') toAddressBook(row)
    if (command === 'access') toAccess(row)
    if (command === 'password') changePass(row)
    if (command === 'revoke') revoke(row)
    if (command === 'delete') remove(row)
  }

</script>

<style scoped>
</style>
