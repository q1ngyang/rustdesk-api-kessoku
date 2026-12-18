<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="AuditConnLog" @search="handlerQuery" :search="T('SearchPeers')" :filters="['from_peer', 'peer_id', 'date_range']" columns v-model:technical="technical" :selected="multipleSelection.length">
      <template #actions>
        <el-button :icon="DownloadFile" @click="toExport">{{ T('Export') }}</el-button>
      </template>
      <template #filters>
        <el-form-item :label="T('ControllerID')"><el-input v-model="listQuery.from_peer" clearable/></el-form-item>
        <el-form-item :label="T('ControlledID')"><el-input v-model="listQuery.peer_id" clearable/></el-form-item>
        <el-form-item :label="T('DateRange')"><DateRangeFilter v-model="listQuery.date_range"/></el-form-item>
      </template>
      <template #bulk>
        <el-button type="danger" plain @click="toBatchDelete">{{T('BatchDelete')}}</el-button>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading" @selection-change="handleSelectionChange">
        <el-table-column type="selection" align="center" width="50"/>
        <template v-if="technical"><el-table-column prop="id" :label="T('IndexNum')" align="center" width="86"/></template>
        <el-table-column :label="T('Controller')" min-width="180"><template #default="{ row }"><AuditEndpoint :id="row.from_peer" :ip="row.ip" :username="row.controller_username" :reported-name="row.from_name"/></template></el-table-column>
        <el-table-column :label="T('ControlledDevice')" min-width="180"><template #default="{ row }"><AuditEndpoint :id="row.peer_id" :ip="row.controlled_ip" :username="row.controlled_username"/></template></el-table-column>
        <el-table-column align="center" width="142">
          <template #header><InfoLabel compact :label="T('Type')" :help="T('ConnectionTypeHelp')"/></template>
          <template #default="{ row }"><el-tag :type="connectionType(row.type).tone" effect="light">{{ T(connectionType(row.type).label) }}</el-tag></template>
        </el-table-column>
        <el-table-column v-if="technical" prop="uuid" label="UUID" align="center" min-width="190" show-overflow-tooltip><template #default="{ row }">{{ row.uuid || '-' }}</template></el-table-column>
        <el-table-column :label="T('CreatedAt')" align="center" width="168"><template #default="{ row }"><DateTimeCell :value="row.created_at"/></template></el-table-column>
        <el-table-column :label="T('CloseTime')" align="center" width="168"><template #default="{ row }"><DateTimeCell v-if="row.close_time>0" :value="row.close_time" unix/><span v-else class="muted">{{T('HistoryUnclosed')}}</span></template></el-table-column>
        <el-table-column :label="T('Actions')" align="center" width="110" fixed="right"><template #default="{ row }"><el-button type="danger" text @click="del(row)">{{ T('Delete') }}</el-button></template></el-table-column>
      </el-table>
    </RecordPanel>
  </div>
</template>

<script setup>
import {Download as DownloadFile} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import {ref as makeFlag} from 'vue'
const technical=makeFlag(false)
import { onActivated, onMounted, ref, watch } from 'vue'
import { useRepositories } from '@/views/audit/reponsitories'
import AuditEndpoint from '@/components/common/AuditEndpoint.vue'
import DateRangeFilter from '@/components/common/DateRangeFilter.vue'
import DateTimeCell from '@/components/common/DateTimeCell.vue'
import InfoLabel from '@/components/common/InfoLabel.vue'
import { T } from '@/utils/i18n'

const { listRes, listQuery, getList, handlerQuery, del, batchdel, toExport } = useRepositories()
const connectionTypes = {
  0: { label: 'RemoteDesktop', tone: '' }, 1: { label: 'FileTransfer', tone: 'warning' },
  2: { label: 'TCPTunnel', tone: 'info' }, 3: { label: 'ViewCamera', tone: 'success' }, 4: { label: 'Terminal', tone: 'danger' },
}
const connectionType = value => connectionTypes[value] || { label: 'UnknownType', tone: 'info' }
onMounted(getList); onActivated(getList)
watch(() => listQuery.page, getList); watch(() => listQuery.page_size, handlerQuery)
const multipleSelection = ref([])
const handleSelectionChange = value => { multipleSelection.value = value }
const toBatchDelete = () => { if (multipleSelection.value.length) batchdel(multipleSelection.value) }
</script>
