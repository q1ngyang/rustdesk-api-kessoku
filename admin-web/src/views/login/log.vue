<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="LoginLog" @search="handlerQuery" :search="T('SearchLogin')" :filters="['user_id', 'date_range']" columns v-model:technical="technical" :selected="multipleSelection.length">
      <template #actions>
        <el-button :icon="DownloadFile" @click="toExport">{{ T('Export') }}</el-button>
      </template>
      <template #filters>
        <el-form-item :label="T('User')">
          <el-select v-model="listQuery.user_id" clearable>
            <el-option
                v-for="item in allUsers"
                :key="item.id"
                :label="item.username"
                :value="item.id"
            ></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('DateRange')"><DateRangeFilter v-model="listQuery.date_range"/></el-form-item>
      </template>
      <template #bulk>
        <el-button type="danger" plain @click="toBatchDelete">{{T('BatchDelete')}}</el-button>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading" @selection-change="handleSelectionChange">
        <el-table-column type="selection" align="center" width="50"/>
        <template v-if="technical"><el-table-column prop="id" :label="T('IndexNum')" align="center" width="86"/></template>
        <el-table-column :label="T('Username')" align="center" width="168">
          <template #default="{row}">
            <UsernameCell :value="usernameFor(row.user_id)"/>
          </template>
        </el-table-column>
        <el-table-column prop="client" align="center" min-width="154"><template #default="{row}"><strong>{{clientName(row.client)}}</strong><small v-if="!technical && row.platform" class="platform-line">{{row.platform}}</small></template><template #header><InfoLabel compact :label="T('ClientType')" :help="T('LoginClientHelp')"/></template></el-table-column>
        <el-table-column prop="device_id" :label="T('Device')" align="center" min-width="170">
          <template #default="{row}">
            {{ row.device_id || '-' }}
          </template>
        </el-table-column>
        <el-table-column v-if="technical" prop="uuid" label="UUID" align="center" min-width="250"><template #default="{row}">{{ row.uuid || '-' }}</template></el-table-column>
        <el-table-column prop="ip" label="IP" align="center" width="170"><template #default="{row}"><IpAddress :value="row.ip"/></template></el-table-column>
        <el-table-column prop="type" align="center" min-width="130"><template #default="{row}"><el-tag type="info">{{signInMethod(row.type)}}</el-tag></template><template #header><InfoLabel compact :label="T('Type')" :help="T('LoginTypeHelp')"/></template></el-table-column>
        <el-table-column v-if="technical" prop="platform" :label="T('Platform')"  align="center" width="120" show-overflow-tooltip/>
        <el-table-column prop="created_at" :label="T('CreatedAt')" align="center" width="168"><template #default="{row}"><DateTimeCell :value="row.created_at"/></template></el-table-column>
        <el-table-column :label="T('Actions')" align="center" width="110" fixed="right">
          <template #default="{row}">
            <el-button type="danger" @click="del(row)">{{ T('Delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
  </div>
</template>

<script setup>
import {Download as DownloadFile} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import {ref as makeFlag} from 'vue'
const technical=makeFlag(false)
import {clientName,signInMethod} from '@/utils/sessionLabels'
  import { onActivated, onMounted, ref, watch } from 'vue'
  import { loadAllUsers } from '@/global'
  import { useRepositories } from '@/views/login/log.js'
  import { T } from '@/utils/i18n'
  import IpAddress from '@/components/common/IpAddress.vue'
  import DateTimeCell from '@/components/common/DateTimeCell.vue'
  import DateRangeFilter from '@/components/common/DateRangeFilter.vue'
  import InfoLabel from '@/components/common/InfoLabel.vue'
  import UsernameCell from '@/components/common/UsernameCell.vue'

  const { allUsers, getAllUsers } = loadAllUsers()
  getAllUsers()

  const {
    listRes,
    listQuery,
    getList,
    handlerQuery,
    del,
    batchdel,
    toExport,
  } = useRepositories('admin')

  onMounted(getList)
  onActivated(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)
  const multipleSelection = ref([])
  const usernameFor = userId => allUsers.value?.find(user => user.id === userId)?.username || ''
  const handleSelectionChange = (val) => {
    multipleSelection.value = val
  }
  const toBatchDelete = () => {
    if (multipleSelection.value.length === 0) {
      return
    }
    batchdel(multipleSelection.value)
  }

</script>

<style scoped lang="scss">
.list-query .el-select {
  --el-select-width: 160px;
}


</style>
