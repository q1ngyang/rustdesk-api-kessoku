<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="Nav21" @search="handlerQuery" :search="T('SearchDevice')" :filters="['id', 'hostname', 'time_ago', 'username', 'ip', 'group_id']" :selected="multipleSelection.length">
      <template #primary>
        <el-popover v-if="isSuperAdmin" :visible="showImport" placement="bottom" :width="'min(600px, 94vw)'">
            <el-upload
                class="upload-demo"
                drag
                accept=".csv"
                :before-upload="parseCsv"
            >
              <el-icon class="el-icon--upload">
                <upload-filled/>
              </el-icon>
              <div class="el-upload__text">
                {{ T('Drop file here or click to upload') }}
              </div>
              <template #tip>
                <div class="el-upload__tip">
                  {{ T('Please upload csv file') }} <br>
                  {{ T('Columns') }}: <span style="font-weight: bold;font-size: 15px">id,cpu,hostname,memory,os,username,uuid,version,group_id</span>
                  <br>
                  <span>{{ T('You can reference export file') }}</span>
                </div>
              </template>
            </el-upload>
            <el-button @click="showImport=false" type="primary">{{ T('Cancel') }}</el-button>
            <template #reference>
              <el-button @click="showImport=true" type="primary" :icon="UploadFile">{{ T('Import') }}</el-button>
            </template>
          </el-popover>
      </template>
      <template #actions>
        <el-button :icon="DownloadFile" @click="toExport">{{ T('Export') }}</el-button>
        <el-button v-if="isSuperAdmin" type="primary" :icon="AddIcon" @click="toAdd">{{T('Add')}}</el-button>
        <el-button :icon="Setting" @click="showColumnSetting">{{T('Columns')}}</el-button>
      </template>
      <template #filters>
        <el-form-item label="ID">
          <el-input v-model="listQuery.id" clearable/>
        </el-form-item>
        <el-form-item :label="T('Hostname')">
          <el-input v-model="listQuery.hostname" clearable/>
        </el-form-item>
        <el-form-item :label="T('LastOnlineTime')">
          <el-select v-model="listQuery.time_ago" clearable>
            <el-option
                v-for="item in timeFilters"
                :key="item.value"
                :label="item.text"
                :value="item.value"
                :disabled="item.value === 0"
            ></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('Username')">
          <el-input v-model="listQuery.username" clearable/>
        </el-form-item>
        <el-form-item label="IP">
          <el-input v-model="listQuery.ip" clearable/>
        </el-form-item>
        <el-form-item :label="T('Group')">
          <el-select v-model="listQuery.group_id" clearable filterable><el-option v-for="g in groupListRes.list" :key="g.id" :label="g.name" :value="g.id"/></el-select>
        </el-form-item>
      </template>
      <template #bulk>
        <el-button type="danger" plain :disabled="multipleSelection.some(protectedPeer)" @click="toBatchDelete">{{T('BatchDelete')}}</el-button>
        <el-button @click="openBatchAddToAB">{{T('BatchAddToAB')}}</el-button>
      </template>
      <div class="access-strip" role="group" :aria-label="T('DeviceAccess')">
        <button v-for="[id,name] in filters" :key="id" :aria-pressed="listQuery.access===id"
          @click="listQuery.access=id;handlerQuery()">{{T(name)}}</button>
      </div>
      <el-table :data="listRes.list" v-loading="listRes.loading" @selection-change="handleSelectionChange">
        <el-table-column type="selection" width="55" align="center"/>
        <template v-for="c in visibleColumns.filter(cc => cc.visible)" :key="c.name">
          <el-table-column v-if="c.name==='id'" prop="id" label="ID" align="center" width="126">
            <template #default="{row}">
              <button class="copy-value" :aria-label="T('Copy')+' '+row.id" @click="handleClipboard(row.id,$event)">{{row.id}}<el-icon><CopyDocument/></el-icon></button>
            </template>
          </el-table-column>
          <el-table-column v-if="c.name==='hostname'" prop="hostname" :label="T('Device')" min-width="185">
            <template #default="{row}"><div class="row-identity"><el-icon><DeviceIcon/></el-icon><span><strong>{{row.alias || row.hostname || row.id}}</strong><small>{{[row.alias?row.hostname:'',row.os].filter(Boolean).join(' · ')}}</small></span></div></template>
          </el-table-column>
          <el-table-column v-if="c.name==='username'" prop="username" :label="T('Username')" align="center" width="120" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='group_id'" prop="group_id" :label="T('Group')" align="center" width="120">
            <template #default="{row}">
              <span v-if="row.group_id"><el-tag>{{ groupListRes.list?.find(g => g.id === row.group_id)?.name || `#${row.group_id}` }}</el-tag></span>
              <span v-else>-</span>
            </template>
          </el-table-column>
          <el-table-column v-if="c.name==='alias'" prop="alias" :label="T('Alias')" align="center" width="100" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='last_online_time'" prop="last_online_time" :label="T('LastOnlineTime')" align="center" width="140">
            <template #default="{row}">
              <el-tag v-if="!row.network_blocked" :type="row.online?'success':'info'">{{T(row.online?'FleetOnline':'FleetOffline')}}</el-tag>
              <small v-if="row.last_online_time" style="display:block">{{timeAgo(row.last_online_time*1000)}}</small>
            </template>
          </el-table-column>
          <el-table-column v-if="c.name==='last_online_ip'" prop="last_online_ip" :label="T('LastOnlineIp')" align="center" min-width="150"><template #default="{row}"><IpAddress :value="row.last_online_ip"/></template></el-table-column>
          <el-table-column v-if="c.name==='os'" prop="os" :label="T('Os')" align="center" width="136" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='version'" prop="version" :label="T('Version')" align="center" width="88"/>
          <el-table-column v-if="c.name==='uuid'" prop="uuid" :label="T('Uuid')" align="center" width="160" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='cpu'" prop="cpu" label="CPU" align="center" width="160" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='memory'" prop="memory" :label="T('Memory')" align="center" width="108" show-overflow-tooltip/>
          <el-table-column v-if="c.name==='created_at'" prop="created_at" :label="T('CreatedAt')" align="center" width="150"/>
          <el-table-column v-if="c.name==='updated_at'" prop="updated_at" :label="T('UpdatedAt')" align="center" width="150"/>
        </template>

        <el-table-column :label="T('DeviceAccess')" min-width="146">
          <template #default="{row}">
            <div class="access-summary">
              <span>{{T(discovered(row)?row.signed_in?'AccessSigned':'AccessGuest':'AccessManual')}}</span>
              <el-button v-if="protectedPeer(row)" link :type="row.network_pending?'warning':'danger'" @click="openAccess(row)">
                {{T(row.network_pending?'AccessPending':'AccessBlocked')}}
              </el-button>
              <small v-else-if="row.identity_source==='starry_registry'">{{T('AccessFound')}}</small>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="T('Actions')" align="center" width="154" class-name="table-actions" fixed="right">
          <template #default="{row}">
            <el-button v-if="!protectedPeer(row) && appStore.webClientEnabled" type="primary" text @click="connectByClient(row.id)">{{ T('Link') }}</el-button>
            <el-dropdown trigger="click" @command="command => handlePeerAction(command, row)">
              <el-button>{{ T('More') }}<el-icon class="el-icon--right"><ArrowDown/></el-icon></el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="address">{{T('AddToAddressBook')}}</el-dropdown-item>
                  <el-dropdown-item command="edit">{{T('Edit')}}</el-dropdown-item>
                  <el-dropdown-item v-if="isSuperAdmin" command="auditConn">{{T('AuditConnLog')}}</el-dropdown-item>
                  <el-dropdown-item v-if="isSuperAdmin" command="auditFile">{{T('AuditFileLog')}}</el-dropdown-item>
                  <el-dropdown-item v-if="discovered(row)" command="state" divided>{{T('AccessInspect')}}</el-dropdown-item>
                  <el-dropdown-item v-if="discovered(row)" command="access">{{T(row.network_pending?'AccessRetry':row.network_blocked?'AccessAllow':'AccessBlock')}}</el-dropdown-item>
                  <el-dropdown-item v-if="!protectedPeer(row)" command="delete">{{T('Delete')}}</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
    <el-dialog v-model="showState" :title="T('AccessInspect')" width="min(510px,94vw)" @close="inspection++">
      <div v-if="target" class="access-check">
        <strong>{{ [target.alias || target.hostname, target.id].filter(Boolean).join(' · ') }}</strong>
        <p>{{ T('AccessReadyHint') }}</p>
        <section v-loading="reading" class="inspection" aria-live="polite">
          <article v-for="(s, center) in centers" :key="center">
            <code>{{ center }}</code>
            <div><b>{{ T(stateKeys[s.state] || 'AccessTimeout') }}</b>
              <small v-if="s.transport && s.transport !== 'none'"> · {{ s.transport === 'websocket' ? 'WebSocket' : 'RustDesk' }}</small>
              <p v-if="s.mode === 'strict'">{{T('AccessStrict')}}</p>
            </div>
          </article>
          <p v-if="!reading && !Object.keys(centers).length">{{ T('AccessTimeout') }}</p>
        </section>
        <p v-if="!reading && (!Object.keys(centers).length || Object.values(centers).some(c=>c.state==='unsupported'))">{{T('AccessReadHelp')}}</p>
        <el-alert v-if="target.network_pending" :title="T('AccessIncomplete')" type="warning" :closable="false"/>
        <p class="scope-note">{{T('AccessBoundary')}}</p>
      </div>
      <template #footer>
        <el-button @click="showState=false">{{T('Close')}}</el-button>
        <el-button type="primary" :loading="reading" @click="inspectAccess(target)">{{T('Refresh')}}</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="showAccess" :title="T(block?'AccessBlock':'AccessAllow')" width="min(510px,94vw)"
      :close-on-click-modal="false" :show-close="!applying" :close-on-press-escape="!applying">
      <div v-if="target" class="access-check">
        <strong>{{[target.alias||target.hostname,target.id].filter(Boolean).join(' · ')}}</strong>
        <p>{{T(block?'BlockScope':'AllowScope')}}</p>
        <template v-if="target.access_incomplete || target.network_pending || target.access_results">
          <el-alert v-if="target.network_pending || target.access_incomplete" :title="T('AccessIncomplete')" type="warning" :closable="false"/>
          <div v-for="(status,id) in target.access_results" :key="id"><code>{{id}}</code> {{T(statusKeys[status]||'Unknown')}}</div>
          <p v-if="!Object.keys(target.access_results||{}).length || Object.values(target.access_results).includes('unsupported')">{{T('AccessEnable')}}</p>
        </template>
      </div>
      <template #footer>
        <el-button :disabled="applying" @click="showAccess=false">{{T('Cancel')}}</el-button>
        <el-button v-if="target?.network_pending" :disabled="applying" @click="block=!block">{{T(block?'AccessAllow':'AccessBlock')}}</el-button>
        <el-button :loading="applying" :type="block?'danger':'primary'" @click="applyAccess">{{T(target?.network_pending&&target.network_desired===block?'AccessRetry':block?'AccessBlock':'AccessAllow')}}</el-button>
      </template>
    </el-dialog>
    <el-dialog v-model="formVisible" :title="!formData.row_id?T('Create'):T('Update')" width="min(800px, 94vw)">
      <el-form class="dialog-form" ref="form" :model="formData" label-width="120px">
        <el-form-item label="ID" prop="id" required>
          <el-input v-model="formData.id" :disabled="fixedIdentity"></el-input>
        </el-form-item>
        <el-form-item v-if="isSuperAdmin" :label="T('Group')" prop="group_id">
          <el-select v-model="formData.group_id" clearable :value-on-clear="0">
            <el-option
                v-for="item in groupListRes.list"
                :key="item.id"
                :label="item.name"
                :value="item.id"
            ></el-option>
          </el-select>
        </el-form-item>
        <template v-if="!fixedIdentity">
        <el-form-item :label="T('Username')" prop="username">
          <el-input v-model="formData.username"></el-input>
        </el-form-item>
        <el-form-item :label="T('Hostname')" prop="hostname">
          <el-input v-model="formData.hostname"></el-input>
        </el-form-item>
        <el-form-item label="CPU" prop="cpu">
          <el-input v-model="formData.cpu"></el-input>
        </el-form-item>
        <el-form-item :label="T('Memory')" prop="memory">
          <el-input v-model="formData.memory"></el-input>
        </el-form-item>
        <el-form-item :label="T('Os')" prop="os">
          <el-input v-model="formData.os"></el-input>
        </el-form-item>
        <el-form-item :label="T('Uuid')" prop="uuid">
          <el-input v-model="formData.uuid" :disabled="!!formData.row_id"></el-input>
        </el-form-item>
        <el-form-item :label="T('Version')" prop="version">
          <el-input v-model="formData.version"></el-input>
        </el-form-item>
        </template>
        <el-form-item :label="T('Alias')" prop="alias">
          <el-input v-model="formData.alias"></el-input>
        </el-form-item>
        <el-form-item>
          <el-button @click="formVisible = false">{{ T('Cancel') }}</el-button>
          <el-button @click="submit" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>

    <el-dialog v-model="ABFormVisible" width="min(720px, 94vw)" :title="T('AddToAddressBook')" destroy-on-close>
      <createABForm :peer="clickRow" @success="ABFormVisible=false" @cancel="ABFormVisible=false"></createABForm>
    </el-dialog>

    <el-dialog v-model="batchABFormVisible" width="min(800px, 94vw)" :title="T('Create')">
      <el-form class="dialog-form" ref="form" :model="batchABFormData" label-width="120px">
        <el-form-item v-if="isSuperAdmin" :label="T('Owner')" prop="user_id" required>
          <el-select v-model="batchABFormData.user_id" @change="changeUserForBatchCreateAB">
            <el-option
                v-for="item in allUsers"
                :key="item.id"
                :label="item.username"
                :value="item.id"
            ></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('AddressBookName')" required prop="collection_id">
          <el-select v-model="batchABFormData.collection_id" clearable @change="handleBatchCollectionChange">
            <el-option v-if="isSuperAdmin" :value="0" :label="T('MyAddressBook')"></el-option>
            <el-option v-for="c in collectionListResForBatchCreateAB.list" :key="c.id" :label="c.name" :value="c.id"></el-option>
          </el-select>
        </el-form-item>
        <!--        <el-form-item :label="T('Tags')" prop="tags">
                  <el-select v-model="batchABFormData.tags" multiple>
                    <el-option
                        v-for="item in tagListRes.list"
                        :key="item.name"
                        :label="item.name"
                        :value="item.name"
                    ></el-option>
                  </el-select>
                </el-form-item>-->
        <el-form-item>
          <el-button @click="batchABFormVisible = false">{{ T('Cancel') }}</el-button>
          <el-button @click="submitBatchAddToAB" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>

    <el-dialog v-model="columnSettingVisible" title="Column Setting">
      <div v-for="(row, key) in visibleColumns" :key="key" style="margin-bottom: 10px;display: flex;align-items: center">
        <div style="width: 200px">
          <el-checkbox v-model="row.visible" :label="true">{{ T(row.label) }}</el-checkbox>
        </div>
        <div @click="upColumn(key)" style="width: 100px;cursor: pointer">
          <el-icon :size="20">
            <ArrowUp/>
          </el-icon>
        </div>
        <div @click="downColumn(key)" style="width: 100px;cursor: pointer">
          <el-icon :size="20">
            <ArrowDown/>
          </el-icon>
        </div>
      </div>
      <span slot="footer" class="dialog-footer">
        <el-button @click="columnSettingVisible = false">{{ T('Cancel') }}</el-button>
        <el-button type="primary" @click="saveColumnSetting">{{ T('Save') }}</el-button>
      </span>
    </el-dialog>
  </div>
</template>

<script setup>
import {Download as DownloadFile, Monitor as DeviceIcon, Plus as AddIcon, Upload as UploadFile} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import request from '@/utils/request'
import {useRouter,useRoute as useListRoute} from 'vue-router'
const listRoute=useListRoute()
  import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
  import { batchRemove, create, list, remove, update } from '@/api/peer'
  import { list as groupList } from '@/api/device_group'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { T } from '@/utils/i18n'
  import { timeAgo } from '@/utils/time'
  import { jsonToCsv, downBlob } from '@/utils/file'
  import { loadAllUsers } from '@/global'
  import { connectByClient } from '@/utils/peer'
  import { ArrowDown, ArrowUp, CopyDocument, Setting, UploadFilled } from '@element-plus/icons-vue'
  import { handleClipboard } from '@/utils/clipboard'
  import { batchCreateFromPeers } from '@/api/address_book'
  import { useRepositories as useCollectionRepositories } from '@/views/address_book/collection'
  import createABForm from '@/views/peer/createABForm.vue'
  import { useAppStore } from '@/store/app'
  import { useUserStore } from '@/store/user'
  import IpAddress from '@/components/common/IpAddress.vue'
  import { normalizeRustDeskId } from '@/utils/rustdesk'

  const appStore = useAppStore()
  const userStore = useUserStore()
  const isSuperAdmin = computed(() => userStore.role === 'super_admin')

  //group
  const groupListRes = reactive({
    list: [], total: 0, loading: false,
  })
  const getGroupList = async () => {
    groupListRes.loading = true
    const groups = []
    try {
      for (let page = 1; ; page++) {
        const { data } = await groupList({ page, page_size: 500 })
        groups.push(...data.list)
        if (!data.list.length || groups.length >= data.total) break
      }
      groupListRes.list = groups
      groupListRes.total = groups.length
    } finally {
      groupListRes.loading = false
    }
  }
  onMounted(() => { if (isSuperAdmin.value) getGroupList() })
  //

  const listRes = reactive({
    list: [], total: 0, loading: false,
  })
  const router = useRouter()
  const protectedPeer = row => row.network_blocked || row.network_pending
  const discovered = row => !!row.uuid && ['starry_registry','native_login'].includes(row.identity_source)
  const filters = [['','HistoryAll'],['guest','AccessGuest'],['blocked','AccessBlocked'],['pending','AccessPending']]
  const statusKeys = {unavailable:'AccessTimeout',disabled:'AccessDisabled',unsupported:'AccessUnsupported',blocked:'AccessBlocked',allowed:'AccessAllowed',absent:'AccessAbsent'}
  const target=ref(null),showAccess=ref(false),applying=ref(false),block=ref(true)
  const showState=ref(false), reading=ref(false), centers=ref({})
  const stateKeys={...statusKeys,ready:'AccessReady',offline:'FleetOffline',unregistered:'AccessAbsent',awaiting_registration:'AccessWaiting',unsupported:'AccessNoRead'}
  let inspection=0
  async function inspectAccess(row){
    const attempt=++inspection
    target.value=row
    centers.value={}
    showState.value=true
    reading.value=true
    try{
      const {data}=await request({url:'/peer/access-state/'+row.row_id,method:'get',timeout:16000})
      if(attempt===inspection)centers.value=data||{}
    }catch{ /* The request interceptor reports the error. */ }
    finally{if(attempt===inspection)reading.value=false}
  }
  function openAccess(row){
    target.value=row
    block.value=row.network_pending?row.network_desired:!row.network_blocked
    showAccess.value=true
  }
  async function applyAccess(){
    if(applying.value)return
    applying.value=true
    try {
      const {data}=await request({url:'/peer/access',method:'post',timeout:38000,data:{row_id:target.value.row_id,blocked:block.value}})
      target.value=data
      if(!data.network_pending && !data.access_incomplete){
        showAccess.value=false
        ElMessage.success(T(data.network_blocked?'AccessBlocked':'AccessRestored'))
        if(!data.network_blocked)inspectAccess(data)
      }
    }catch{ /* The request interceptor reports the error. */ }
    finally{applying.value=false;getList()}
  }

  const listQuery = reactive({
    access:'',
    page: 1,
    page_size: 10,
    time_ago: null,
    id: typeof listRoute.query.id==='string'?listRoute.query.id:'',
    hostname: '',
    username: '',
    ip: '',
  })


  listQuery.group_id=Number(listRoute.query.group)||null
  watch(()=>listRoute.query.group,v=>{listQuery.group_id=Number(v)||null;handlerQuery()})
  let requestNumber = 0
  const getList = async () => {
    const request = ++requestNumber
    listRes.loading = true
    const res = await list({ ...listQuery }).catch(_ => false)
    if (request !== requestNumber) return
    listRes.loading = false
    if (res) {
      const lastPage = Math.max(1, Math.ceil(res.data.total / listQuery.page_size))
      if (listQuery.page > lastPage) {
        listQuery.page = lastPage
        return
      }
      listRes.list = res.data.list
      listRes.total = res.data.total
    }
  }
  const handlerQuery = () => {
    listQuery.id = normalizeRustDeskId(listQuery.id)
    if (listQuery.page === 1) {
      getList()
    } else {
      listQuery.page = 1
    }
  }

  const del = async (row) => {
    const cf = await ElMessageBox.confirm(T('Confirm?', { param: T('Delete') + ' · ' + row.id }), {
      confirmButtonText: T('Confirm'),
      cancelButtonText: T('Cancel'),
      type: 'warning',
    }).catch(_ => false)
    if (!cf) {
      return false
    }

    const res = await remove({ row_id: row.row_id }).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      getList()
    }
  }
  onMounted(getList)
  onActivated(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)

  const formVisible = ref(false)
  const fixedIdentity=computed(()=>!!formData.row_id && formData.identity_source!=='manual')
  const formData = reactive({
    alias:'',
    identity_source:'',
    row_id: 0,
    group_id: null,
    cpu: '',
    hostname: '',
    id: '',
    memory: '',
    os: '',
    username: '',
    uuid: '',
    version: '',
  })

  const toEdit = (row) => {
    formVisible.value = true
    //将row中的数据赋值给formData
    Object.keys(formData).forEach(key => {
      formData[key] = row[key]
    })
  }
  const toAdd = () => {
    formVisible.value = true
    //重置formData
    formData.alias = ''
    formData.identity_source = ''
    formData.group_id = null
    formData.row_id = 0
    formData.cpu = ''
    formData.hostname = ''
    formData.id = ''
    formData.memory = ''
    formData.os = ''
    formData.username = ''
    formData.uuid = ''
    formData.version = ''
  }
  const submit = async () => {
    formData.id = normalizeRustDeskId(formData.id)
    const api = formData.row_id ? update : create
    const res = await api(formData).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      formVisible.value = false
      getList()
    }
  }

  const timeFilters = computed(() => [
    { text: T('MinutesLess', { param: 1 }, 1), value: -60 },
    { text: T('HoursLess', { param: 1 }, 1), value: -3600 },
    { text: T('DaysLess', { param: 1 }, 1), value: -86400 },
    { text: '---------', value: 0 },
    { text: T('MinutesAgo', { param: 1 }, 1), value: 60 },
    { text: T('HoursAgo', { param: 1 }, 1), value: 3600 },
    { text: T('DaysAgo', { param: 1 }, 1), value: 86400 },
    { text: T('MonthsAgo', { param: 1 }, 1), value: 2592000 },
    // { text: T('YearsAgo', { param: 1 }, 1), value: 31536000 },
  ])

  const toExport = async () => {
    const q = { ...listQuery }
    q.page_size = 10000
    q.page = 1
    const res = await list(q).catch(_ => false)
    if (res) {
      const data = res.data.list.map(item => {
        item.last_online_time = item.last_online_time ? new Date(item.last_online_time * 1000).toLocaleString() : '-'
        delete item.user_id
        delete item.user
        return item
      })
      const csv = jsonToCsv(data)
      downBlob(csv, 'peers.csv')
    }
  }

  const showImport = ref(false)
  const canKeys = ['id', 'cpu', 'hostname', 'memory', 'os', 'username', 'uuid', 'version', 'group_id']
  const parseCsv = (file) => {
    const reader = new FileReader()
    reader.onload = async (e) => {
      const data = e.target.result
      //组装数据
      const rows = data.split('\n')
      const keys = rows[0].split(',')
      const values = rows.slice(1).map(row => {
        const obj = {}
        row.split(/,(?=(?:(?:[^"]*"){2})*[^"]*$)/).forEach((v, i) => {
          //去掉两边的"
          obj[keys[i]] = v.trim().replace(/^"|"$/g, '')
        })
        return obj
      }).filter(item => item.id)
      //移除不需要的key
      values.forEach(item => {
        item.id = normalizeRustDeskId(item.id)
        item.group_id = parseInt(item.group_id)
        Object.keys(item).forEach(key => {
          if (!canKeys.includes(key)) {
            delete item[key]
          }
        })
      })
      const pa = []
      values.map(item => {
        pa.push(create(item))
      })
      const res = await Promise.all(pa).catch(_ => false)
      if (res) {
        ElMessage.success(T('OperationSuccess'))
        getList()
      }

    }
    reader.readAsText(file)
    return false
  }


  const ABFormVisible = ref(false)
  const clickRow = ref({})
  const toAddressBook = (row) => {
    clickRow.value = row
    ABFormVisible.value = true
  }
  const handlePeerAction = (command, row) => {
    if (command === 'state')inspectAccess(row)
    if (command === 'access')openAccess(row)
    if (isSuperAdmin.value && ['auditConn','auditFile'].includes(command))router.push({path:'/'+command,query:{device:row.id}})
    if (command === 'address') toAddressBook(row)
    if (command === 'edit') toEdit(row)
    if (command === 'delete') del(row)
  }

  const multipleSelection = ref([])
  const handleSelectionChange = (val) => {
    multipleSelection.value = val
  }
  const toBatchDelete = async () => {
    if (!multipleSelection.value.length) {
      ElMessage.warning(T('PleaseSelectData'))
      return false
    }
    const selected = [...multipleSelection.value]
    const targets = selected.map(item => item.id).join(', ')
    const cf = await ElMessageBox.confirm(T('Confirm?', { param: T('BatchDelete') }) + ' (' + selected.length + ') ' + targets, {
      confirmButtonText: T('Confirm'),
      cancelButtonText: T('Cancel'),
      type: 'warning',
    }).catch(_ => false)
    if (!cf) {
      return false
    }

    const res = await batchRemove({ row_ids: selected.map(i => i.row_id) }).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      getList()
    }
  }

  // 批量添加到地址簿 start
  const { allUsers, getAllUsers } = loadAllUsers()
  onMounted(getAllUsers)
  const {
    listRes: collectionListResForBatchCreateAB,
    listQuery: collectionListQueryForBatchCreateAB,
    getList: getCollectionListForBatchCreateAB,
  } = useCollectionRepositories('admin')
  collectionListQueryForBatchCreateAB.page_size = 9999
  const changeUserForBatchCreateAB = (val) => {
    batchABFormData.value.collection_id = 0
    collectionListQueryForBatchCreateAB.user_id = val
    getCollectionListForBatchCreateAB()
  }
  const batchABFormVisible = ref(false)
  const batchABFormData = ref({
    collection_id: null,
    tags: [],
    peer_ids: [],
    user_id: null,
  })
  const openBatchAddToAB = () => {
    if (!multipleSelection.value.length) {
      ElMessage.warning(T('PleaseSelectData'))
      return
    }
    batchABFormData.value = { collection_id: null, tags: [], peer_ids: [], user_id: null }
    collectionListResForBatchCreateAB.list = []
    if (!isSuperAdmin.value) {
      collectionListQueryForBatchCreateAB.user_id = null
      getCollectionListForBatchCreateAB()
    }
    batchABFormVisible.value = true
  }
  const handleBatchCollectionChange = value => {
    if (isSuperAdmin.value) return
    const collection = collectionListResForBatchCreateAB.list.find(item => item.id === value)
    batchABFormData.value.user_id = collection?.user_id || null
  }
  const submitBatchAddToAB = async () => {
    if (multipleSelection.value.length === 0) {
      ElMessage.warning(T('PleaseSelectData'))
      return false
    }
    batchABFormData.value.peer_ids = multipleSelection.value.map(i => i.row_id)
    if (!batchABFormData.value.peer_ids.length) {
      ElMessage.warning(T('PleaseSelectData'))
      return false
    }
    if (!batchABFormData.value.user_id || (!isSuperAdmin.value && !batchABFormData.value.collection_id)) {
      ElMessage.warning(T('ParamRequired', { param: T('AddressBookName') }))
      return false
    }

    const res = await batchCreateFromPeers(batchABFormData.value).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      batchABFormVisible.value = false
    }
  }
  // 批量添加到地址簿 end

  const columnSettingVisible = ref(false)
  const allColumns = ref([
    { name: 'id', visible: true, label: 'Id' },
    { name: 'hostname', visible: true, label: 'Hostname' },
    { name: 'username', visible: true, label: 'Username' },
    { name: 'group_id', visible: false, label: 'Group' },
    { name: 'alias', visible: false, label: 'Alias' },
    { name: 'last_online_time', visible: true, label: 'LastOnlineTime' },
    { name: 'last_online_ip', visible: false, label: 'LastOnlineIp' },
    { name: 'os', visible: false, label: 'Os' },
    { name: 'version', visible: false, label: 'Version' },
    { name: 'uuid', visible: false, label: 'Uuid' },
    { name: 'cpu', visible: false, label: 'Cpu' },
    { name: 'memory', visible: false, label: 'Memory' },
    { name: 'created_at', visible: false, label: 'CreatedAt' },
    { name: 'updated_at', visible: false, label: 'UpdatedAt' },
  ])
  const visibleColumns = ref(JSON.parse(localStorage.getItem('peer_visible_columns_v2')) || allColumns.value)
  const showColumnSetting = () => {
    columnSettingVisible.value = true
  }
  const saveColumnSetting = () => {
    localStorage.setItem('peer_visible_columns_v2', JSON.stringify(visibleColumns.value))
    ElMessage.success(T('OperationSuccess'))
    columnSettingVisible.value = false
  }

  const upColumn = (index) => {
    if (index === 0) return
    const col = visibleColumns.value[index]
    visibleColumns.value.splice(index, 1)
    visibleColumns.value.splice(index - 1, 0, col)

  }
  const downColumn = (index) => {
    if (index === visibleColumns.value.length - 1) return
    const col = visibleColumns.value[index]
    visibleColumns.value.splice(index, 1)
    visibleColumns.value.splice(index + 1, 0, col)

  }
</script>

<style scoped lang="scss">
.peer-filters {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: 14px;
  .el-form-item { margin: 0; min-width: 0; }
  :deep(.el-input), :deep(.el-select) { width: 100%; }
  :deep(.el-form-item__label) { width: auto; line-height: 1.4; }
  .peer-actions {
    grid-column: 1 / -1;
    :deep(.el-form-item__content) { gap: 10px; }
    :deep(.el-button) { margin: 0; }
  }
}
.list-page :deep(.el-pagination) {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.last_oline_time {
  display: flex;
  justify-content: center;
  align-items: center;
}

.dot {
  width: 6px;
  height: 6px;
  display: block;
  border-radius: 50%;
  margin-left: 10px;

  &.red {
    background-color: red;
  }

  &.green {
    background-color: green;
  }
}
</style>

<style scoped>
.access-strip{display:flex;gap:7px;flex-wrap:wrap;padding:0 18px 15px}
.access-strip button{font:inherit;background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:20px;cursor:pointer;color:var(--text-secondary);padding:6px 14px}
.access-strip button[aria-pressed=true]{background:var(--primary-soft);border-color:var(--el-color-primary-light-5);color:var(--el-color-primary)}
.access-summary{display:flex;flex-direction:column;align-items:flex-start;gap:3px}
.access-summary small{color:var(--text-secondary)}
.inspection{min-height:54px}
.inspection article{display:flex;align-items:baseline;justify-content:space-between;gap:12px;padding:12px 14px;border-radius:10px;background:var(--bg-page);margin:8px 0}
.inspection article div{text-align:right}
.inspection article p{margin:.25em 0 0}
.scope-note{color:var(--text-secondary);font-size:13px}
.access-check{line-height:1.65;overflow-wrap:anywhere}
.access-check>div{margin:9px 0;display:flex;gap:10px;justify-content:space-between}
</style>
