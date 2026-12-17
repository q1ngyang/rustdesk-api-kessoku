<template>
  <section class="fleet">
    <el-alert v-if="error" type="error" :title="error" :closable="false">
      <el-button @click="load">{{ T('Refresh') }}</el-button>
    </el-alert>
    <el-skeleton v-if="!fleet && !error" :rows="4" animated/>
    <el-alert v-else-if="fleet && !fleet.enabled" type="info" :closable="false"
      :title="T('FleetNodePairingIsOffForThisCentre')"
      :description="T('FleetPairingRequiresStarry140And')"/>
    <template v-else-if="fleet?.enabled">
      <div class="bar"><div class="sync"><el-tag :type="synced?'success':'warning'">{{T(synced?'FleetCentreConfirmed':'FleetAwaitingCentre')}}</el-tag><span v-if="!synced">{{T('RevisionLabel')}} {{fleet.synced_revision}} / {{fleet.revision}}</span><span>{{time(fleet.last_sync)}}</span></div>
        <el-button :loading="fetching" :disabled="busy" @click="load">{{ T('Refresh') }}</el-button>
        <el-button v-if="page==='nodes'" type="primary" :disabled="locked" @click="open('create')">+ {{ T('NewNode') }}</el-button>
      </div>

      <el-alert v-if="fleet.sync_error" :title="fleet.sync_error" type="warning" :closable="false" />
      <el-alert v-if="dirty && page !== 'geo'" type="warning" :closable="false" :title="T('FleetSaveOrReloadYourGEODraftBefore')"/>
      <template v-if="page === 'nodes'">
        <div class="node-table">
        <div class="filters"><el-select v-if="nodes.length" v-model="region" clearable :value-on-clear="null" :placeholder="T('FleetAllRegions')" :aria-label="T('FleetRegion')">
          <el-option v-for="v in regionList" :key="v" :value="v" :label="v||T('FleetUnassigned')"/>
        </el-select>
          <el-input v-model="query" clearable :placeholder="T('FleetFindByNameAddressOrRegion')" />
          <el-select v-model="filter" :aria-label="T('FleetNodeState')">
            <el-option v-for="(text, value) in states" :key="value" :value="value" :label="text + ' · ' + (scoped.filter(n => matches(n,value)).length+(value==='current'?staticNodes.length:0))"/>
          </el-select>
        </div>
        <div v-if="visible.length||unmanaged.length" class="cards">
          <div class="columns">
            <span v-for="key in ['FleetName','FleetRegion','State','AccessPaths','FleetSessions27','PeriodVolume','Actions']" :key="key">{{T(key)}}</span>
          </div>
          <button v-for="n in visible" :key="n.id" type="button" class="tile" @click="inspect(n)">
            <span><b>{{ n.name }}</b><small>{{n.address}}</small></span>
            <span>{{n.region||T('FleetUnassigned')}}</span>
            <span><el-tag :type="color(n)">{{state(n)}}</el-tag></span>
            <span>{{paths(n)}}</span>
            <span :data-caption="T('FleetSessions27')" v-if="n.state==='active' && n.online">{{ n.sample?.sessions ?? '—' }}<small>{{mbps(n.sample?.bandwidth_bps)}}</small></span>
            <span :data-caption="T('FleetSessions27')" v-else>—</span>
            <span :data-caption="T('PeriodVolume')"><span v-if="fleet.usage?.[n.id]?.estimated">≈ </span>{{volume(periodTotal(fleet.usage?.[n.id]))}}
              <small v-if="fleet.usage?.[n.id]?.gaps">{{T('FleetEstimatesOrGaps')}}</small>
              <small v-else-if="n.quota_bytes">/ {{volume(n.quota_bytes)}}</small>
            </span>
            <strong>{{T('ManageItems')}} ›</strong>
            <span v-if="issue(n)" class="issue">{{issue(n)}}</span>
            <span v-else-if="n.state==='pending'" class="issue">{{T('FleetCodeExpires')}} {{time(n.expires_at)}}</span>
          </button>
          <router-link v-for="n in unmanaged" :key="n.id" class="tile" to="/system/server-control?view=relays">
            <span><b>{{n.id}}</b><small>{{n.version||T('VersionNotReported')}}</small></span>
            <span>—</span><span><el-tag type="info">{{T('StaticRelay')}}</el-tag></span>
            <span>{{[n.native?.state==='online'?T('ClientDesktop'):'',n.websocket?.state==='healthy'?T('WebEntry'):''].filter(Boolean).join(' · ')||'—'}}</span>
            <span>—</span><span>—</span><strong>{{T('ViewDetails')}} ›</strong>
          </router-link>
        </div>
        <el-empty v-if="!visible.length && !unmanaged.length" :description="!nodes.length ? T('FleetAddARelayThenGiveHBBRThe') : T('FleetNoMatchingNodes')"/>
        <div class="table-bottom">{{T('ResultsCount',{n:visible.length+unmanaged.length})}} <small v-if="unmanaged.length">{{T('StaticHelp')}}</small></div>
        </div>
        <div class="insights">
          <section>
            <header><b>{{T('EventFeed')}}</b><router-link to="/system/server-control?view=events">{{T('AllItems')}} ›</router-link></header>
            <p v-if="!events.length">{{T('FleetNoRecentEvents')}}</p>
            <div class="event" v-for="e in events.slice(0,3)" :key="e.id">
              <div>{{eventTitle(e)}}<small>{{byId.get(e.node_id)?.name || instance}} · {{time(e.at)}}</small></div>
              <el-button v-if="byId.has(e.node_id)" link type="primary" @click="inspect(byId.get(e.node_id))">{{T('ViewDetails')}} ›</el-button>
            </div>
          </section>
          <section v-if="count">
            <header><b>{{T('FleetRegion')}}</b><router-link to="/system/server-control?view=geo">{{T('Nav32')}} ›</router-link></header>
            <FleetRegions v-model="region" :nodes="nodes"/>
          </section>
        </div>
      </template>
      <FleetRollout v-if="page === 'rollout' && props.active" :fleet="fleet" :locked="locked" :busy="busy || !!error"
                    :instance="instance" :now="now" @apply="rollout" @inspect="inspect"/>
      <el-card shadow="never" v-show="page === 'geo'">
        <FleetRouting :synced="!!synced" :fleet="fleet" :instance="instance" :active="props.active && page === 'geo'" :busy="busy || !!error"
          @dirty="dirty = $event" @save="save" @running="busy = $event" @updated="routeUpdated"/>
      </el-card>
      <el-card shadow="never" v-if="page === 'events'">
        <header><b>{{T('EventFeed')}}</b><el-input v-model="eventSearch" clearable :placeholder="T('FleetFindEventsNodesOrErrorCodes')" /></header>
        <el-empty v-if="!events.length" :description="T('FleetNoRecentEvents')"/>
        <article v-for="event in events" :key="event.id" class="event">
          <div><b>{{eventTitle(event)}}</b><small>{{byId.get(event.node_id)?.name || event.node_id || instance}} · {{time(event.at)}}</small>
            <details v-if="event.message && !['route_draft','route_publish'].includes(event.kind) && eventTitle(event)!==event.message"><summary>{{T('Details')}}</summary>{{event.kind}} · {{event.message}}</details>
          </div>
          <el-button v-if="byId.has(event.node_id)" link type="primary" @click="inspect(byId.get(event.node_id))">{{T('ManageItems')}} ›</el-button>
        </article>
      </el-card>

      <el-drawer v-if="selected" :model-value="true" :title="selected.name" size="min(740px,97vw)" @close="focus = ''">
        <div class="drawer">
          <div class="sync"><el-tag :type="color(selected)">{{ state(selected) }}</el-tag>{{ selected.address }}　{{ selected.region }}　{{ selected.version }}</div>
          <nav class="node-pages">
            <button v-for="[key,label] in nodeTabs" :key="key" type="button" :aria-pressed="key===nodePage" @click="nodePage=key">{{T(label)}}</button>
          </nav>
          <template v-if="nodePage==='overview'">
          <p>{{ T('FleetLastSeen') }} · {{ time(selected.last_seen) }}<small class="node-id">{{ T('NodeIdentifier') }} · {{ selected.id }}</small></p>
          <p v-if="selected.wss_url">{{ selected.wss_url }}</p>
          <el-alert v-if="!synced" type="warning" :closable="false" :title="fleet.sync_error || T('FleetAwaitingCentreAcknowledgementCheckRoutingAgainLater')"/>
          <el-alert v-if="error" type="error" :closable="false" :title="error"/>
          <div class="checks">
            <el-tag v-for="check in checks" :key="check.feature" :type="check.ok == null ? 'info' : check.ok ? 'success' : 'danger'">
              {{ features[check.feature] ? T(features[check.feature]) : check.feature }} · {{ check.ok == null ? T('FleetPending106') : check.ok ? T('FleetPassed') : T('FleetFailed74') }}
            </el-tag>
          </div>
          <p v-for="problem in checks.filter(item => item.ok === false)" :key="problem.feature" class="issue">{{features[problem.feature]?T(features[problem.feature]):problem.feature}} · {{ problem.reason }}</p>
          <p v-if="issue(selected)" class="issue">{{ issue(selected) }}</p>
          <el-button v-if="selected.state==='failed'" type="primary" :disabled="locked||inRollout" @click="open('repair',selected)">{{T('FleetPairAgain')}}</el-button>
          <el-alert v-if="inRollout" :closable="false" type="warning" :title="T('FleetThisNodeIsInARolloutRevoking')"/>
          <p v-if="selected.command">{{ T('FleetLastAction') }}　{{ commandSummary(selected.command) }}　{{ selected.command.reason }}</p>
          <p v-if="Date.parse(selected.maintenance_until) > now">{{ T('FleetMaintenanceUntil') }}　{{ time(selected.maintenance_until) }}</p>
          <dl v-if="selected.state === 'active'" class="node-readings">
            <template v-if="software">
              <div><dt>{{T('WorkerMethod')}}</dt><dd>{{T(backendLabel[software.upgrade_backend] || 'FleetWaiting')}}</dd></div>
              <div v-if="software.supervisor_version"><dt>{{T('WorkerSupervisor')}}</dt><dd>{{software.supervisor_version}}</dd></div>
              <div v-if="software.worker_version"><dt>{{T('WorkerRunning')}}</dt><dd>{{software.worker_version}}</dd></div>
              <div v-if="software.recovery && software.recovery!=='NONE'"><dt>{{T('WorkerRecovery')}}</dt><dd>{{software.recovery}}</dd></div>
            </template>
            <div><dt>{{T('FleetSessionsLimit')}}</dt><dd>{{selected.online ? selected.sample?.sessions ?? '—' : '—'}} / {{selected.max_sessions || '—'}}</dd></div>
            <div><dt>{{T('NodeLiveRate')}}</dt><dd>{{selected.online ? mbps(selected.sample?.bandwidth_bps) : '—'}}</dd></div>
            <div><dt>{{T('FleetTotalSingleBandwidth')}}</dt><dd>{{selected.bandwidth_mbps||'—'}} / {{selected.single_mbps||'—'}} Mbit/s</dd></div>
            <template v-if="selected.online && selected.features.includes('system')">
              <div><dt>CPU</dt><dd>{{percentage(selected.sample?.cpu_percent)}}</dd></div>
              <div><dt>{{T('FleetMemory')}}</dt><dd>{{percentage(selected.sample?.memory_percent)}}</dd></div>
              <div><dt>{{T('FleetDisk')}}</dt><dd>{{percentage(selected.sample?.disk_percent)}}</dd></div>
            </template>
          </dl>
          <el-button type="primary" plain @click="nodePage='control'">{{T('NodeManagement')}} →</el-button>
          </template>
          <template v-if="nodePage==='control'">
          <el-alert v-if="inRollout" :title="T('FleetThisNodeIsInARolloutRevoking')" type="warning" :closable="false"/>
          <p v-if="pending">{{T('FleetLastAction')}} · {{commandSummary(selected.command)}}</p>
          <p v-if="allowedActions(selected).includes('upgrade')">{{T('SingleUpgrade')}}</p>
          <div v-for="group in actionGroups" :key="group.label" class="control-group">
            <h3>{{T(group.label)}}</h3>
            <div class="checks">
            <el-button v-for="action in group.list" :key="action" plain :type="action === 'delete' ? 'danger' : 'primary'"
                       :disabled="locked || (action==='upgrade' && (!selected.draining || !selected.online || !selected.sample?.online || selected.sample.sessions!==0 || now-Date.parse(selected.last_seen)>=75000)) || (inRollout && action !== 'delete') || (pending && !['delete','settings'].includes(action))" @click="open(action,selected)">{{ T(actions[action]) }}</el-button>
          </div>
          </div>
          </template>
          <template v-if="nodePage==='logs' && selected.features.includes('logs') && selected.state === 'active'">
            <div class="checks">
              <el-button @click="readLogs" :loading="readingLogs">{{ T('FleetReadLogSnapshot') }}</el-button>
              <el-button :disabled="locked || pending || inRollout" @click="open('logs',selected)">{{ T(actions.logs) }}</el-button>
              <el-button v-if="logs" link @click="logs = null">{{ T('FleetHide') }}</el-button>
            </div>
            <template v-if="logs">
              <small>{{ time(logs.at) }}</small>
              <pre>{{ logs.lines?.join('\n') || T('FleetNoSnapshotRequestFreshLogsAndWait') }}</pre>
            </template>
          </template>
          <el-collapse v-if="nodePage==='control' && selected.state !== 'deleted'">
            <el-collapse-item :title="T('FleetDownloadDeploymentFilesAndLaunchCommands')">
              <FleetInstall :node="selected" :key="selected.id" />
            </el-collapse-item>
          </el-collapse>
          <FleetStats v-if="nodePage==='stats' && ['active','deleted'].includes(selected.state)" :key="selected.id" :instance="instance" :node="selected" />
        </div>
      </el-drawer>
      <FleetForm v-if="form" v-bind="form" :now="now" :busy="busy" :receipt="receipt" :outdated="form.revision !== fleet.revision || !!error" @close="closeForm" @submit="submit"/>
    </template>
  </section>
</template>

<script setup>
import { nextTick, computed, onBeforeUnmount, onDeactivated, onActivated, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { T } from '@/utils/i18n'
import { getFleet, actOnNode, addNode, getNodeLogs, setRoutes, setRollout } from '@/api/fleet'
import { volume, periodTotal, allowedActions, actions, features, time, percentage, mbps, stateOf, regionOf } from './fleet.js'
import FleetRegions from './FleetRegions.vue'
import FleetRollout from './FleetRollout.vue'
import FleetInstall from './FleetInstall.vue'
import FleetStats from './FleetStats.vue'
import FleetRouting from './FleetRouting.vue'
import {useRoute} from 'vue-router'
import FleetForm from './FleetForm.vue'

const props = defineProps({ instance: String, inventory: Array, panel: String, active: Boolean, now: Number })
const emit = defineEmits(['dirty','busy'])
const page = ref('nodes')
watch(()=>props.panel, v=>{page.value=['events','geo','rollout'].includes(v)?v:'nodes'}, {immediate:true})
const query = ref('')
const filter = ref('current')
const region = ref(null)
const fleet = ref(null)
const dirty = ref(false)
const fetching = ref(false)
const busy = ref(false)
const error = ref('')
const focus = ref('')
const form = ref(null)
const receipt = ref(null)
const logs = ref(null)
const readingLogs = ref(false)
const locked = computed(() => busy.value || dirty.value || !!error.value)
const nodes = computed(() => fleet.value?.nodes || [])
const rolling = computed(() => fleet.value?.rollout?.state === 'running')
const staticNodes = computed(()=>{
  if(region.value!==null)return []
  const registered = new Set(nodes.value.filter(n=>n.state!=='deleted').map(n=>n.address.toLowerCase()))
  return (props.inventory||[]).filter(n=>!registered.has(n.id.toLowerCase()))
})
const unmanaged = computed(()=>filter.value!=='current'?[]:staticNodes.value.filter(n=>n.id.toLowerCase().includes(query.value.trim().toLowerCase())))
const scoped = computed(() => region.value === null ? nodes.value : nodes.value.filter(n => regionOf(n) === region.value))
const byId = computed(() => new Map(nodes.value.map(n => [n.id,n])))
const eventSearch = ref('')
const events = computed(() => (fleet.value?.events || []).filter(e => [e.kind,e.node_id,e.message,byId.value.get(e.node_id)?.name]
  .join(' ').toLowerCase().includes(eventSearch.value.trim().toLowerCase())))
const selected = computed(() => byId.value.get(focus.value))
const inRollout = computed(() => rolling.value && fleet.value.rollout.nodes.includes(focus.value))
const regionList = computed(()=>[...new Set(nodes.value.map(regionOf))].sort())
const paths = n=>['native','wss'].filter(k=>n.features.includes(k)).map(k=>T(k==='native'?'ClientDesktop':'WebEntry')).join(' · ')||'—'
function commandSummary({action,state}) {
 const command=actions[action]
 const label=({pending:'WaitingState',expired:'Expired',failed:'FleetFailed74',succeeded:'Success',success:'Success',confirmed:'OperationConfirmed'})[state]
 return [command?T(command):action,label?T(label):state].join(' · ')
}
function eventTitle(e) {
 if(e.kind==='expired' && e.message==='pairing code expired')return T('FleetCodeExpiredPairAgain')
 const map={create:'CodeIssued',paired:'NodePaired',sync_restored:'FleetCentreConfirmed',sync_failed:'FleetAwaitingCentre',online:'FleetOnline',offline:'FleetOffline',activated:'NodeActivated',checks_failed:'FleetReviewFailedChecksAndPairAgain',geo:'RouteSaved',route_draft:'GeoDraftSaved',route_publish:'GeoPending',quota:'QuotaReached',...actions}
 if(e.kind.endsWith('_confirmed'))return T('OperationConfirmed')
 if(e.kind.endsWith('_failed')&&!map[e.kind])return T('FleetFailed')
 return map[e.kind]?T(map[e.kind]):e.message||e.kind
}
const actionGroups=computed(()=>{
 const available=allowedActions(selected.value)
 const routine=['settings','drain','resume','maintenance','limits']
 return [
  {label:'RoutineActions',list:available.filter(a=>routine.includes(a))},
  {label:'ServiceActions',list:available.filter(a=>!routine.includes(a)&&a!=='delete')},
  {label:'NodePairing',list:available.filter(a=>a==='delete')}
 ].filter(g=>g.list.length)
})
const nodePage = ref('overview')
const nodeTabs=computed(()=>[
 ['overview','CurrentStatus'],['stats','FleetNodeTraffic'],['logs','Logs'],['control','ManageItems']
].filter(([key])=> key==='stats'?['active','deleted'].includes(selected.value?.state):key!=='logs'||(selected.value?.state==='active'&&selected.value.features.includes('logs'))))
watch(()=>selected.value?.state,()=>{if(!nodeTabs.value.some(t=>t[0]===nodePage.value))nodePage.value='overview'})
const count = computed(() => nodes.value.filter(n => n.state !== 'deleted').length)
const synced = computed(() => fleet.value?.last_sync && props.now - Date.parse(fleet.value.last_sync) < 60000 && !fleet.value.sync_error && fleet.value.revision === fleet.value.synced_revision)
const states = computed(() => ({
  current: T('FleetAllRegistered'), pending: T('FleetPending'), checking: T('FleetVerifying'),
  failed: T('FleetFailed'), online: T('FleetOnline'), offline: T('FleetOffline'),
  draining: T('FleetDraining122'), deleted: T('FleetRevoked'),
}))
const state = n => states.value[stateOf(n)] || n.state
const color = n => ({online:'success', failed:'danger', offline:'danger', deleted:'info'})[stateOf(n)] || 'warning'
const matches = (n, mode) => mode === 'current' ? n.state !== 'deleted' : stateOf(n) === mode
const visible = computed(() => scoped.value.filter(n => matches(n,filter.value) &&
  [n.address,n.name,n.region,n.version].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const checks = computed(() => {
  const checks = selected.value?.checks || []
  if(checks.some(c=>c.reason==='CODE_EXPIRED')) return []
  const required = selected.value?.features || []
  return [...required.map(feature => checks.find(c => c.feature === feature) ?? { feature }),
    ...checks.filter(c => !required.includes(c.feature))]
})
const software = computed(() => selected.value?.sample?.software)
const backendLabel = { approved_worker:'WorkerApproved', external_image:'WorkerExternal', none:'OffState' }
const pending = computed(() => selected.value?.command?.state === 'pending' && Date.parse(selected.value.command.expires_at) > props.now)
function issue (n) {
  if (n.state === 'failed' && n.checks?.some(c=>c.reason==='CODE_EXPIRED')) return T('FleetCodeExpiredPairAgain')
  if (n.state === 'deleted') return synced.value ? '' : T('FleetRevocationAwaitingSync')
  if (n.state === 'pending' && Date.parse(n.expires_at) <= props.now) return T('FleetCodeExpiredPairAgain')
  if (n.state === 'failed') return T('FleetReviewFailedChecksAndPairAgain')
  if (n.state === 'active' && !n.online) return T('FleetCheckServiceAndHeartbeat')
  if (n.command?.state === 'failed' || n.command?.state === 'expired') return commandSummary(n.command)
  return ''
}

let ticket = 0
let disposed = false
let active = true
let timer
let logsTicket = 0
function schedule () {
  clearTimeout(timer)
  if (disposed || !active || document.hidden || !props.active || busy.value || fetching.value || error.value || !fleet.value?.enabled) return
  timer = setTimeout(load, receipt.value || pending.value || rolling.value ? 5000 : 15000)
}
async function load () {
  if (disposed) return
  const mine = ++ticket
  clearTimeout(timer)
  fetching.value = true
  try {
    const { data } = await getFleet(props.instance,page.value==='nodes')
    if (mine !== ticket) return
    fleet.value = data
    if (receipt.value && byId.value.get(receipt.value.node.id)?.state !== 'pending') receipt.value.code = ''
    error.value = ''
  } catch (e) {
    if (mine === ticket) error.value = e?.message || T('FleetInventoryUnavailable')
  } finally {
    if (mine === ticket) {
      fetching.value = false
      schedule()
    }
  }
}
const route=useRoute()
watch(()=>[props.active && page.value==='nodes' && route.query.node,byId.value.has(route.query.node)].join(':'),()=>{
  const target=byId.value.get(route.query.node)
  if(props.active && page.value==='nodes' && target)inspect(target)
},{immediate:true})
function inspect (n) {
  nodePage.value="overview"
  focus.value = n.id
  logs.value = null
}
async function readLogs () {
  const id = focus.value
  const mine = ++logsTicket
  readingLogs.value = true
  logs.value = null
  try {
    const { data } = await getNodeLogs(props.instance,id)
    if (!disposed && mine === logsTicket && selected.value?.id === id && selected.value?.state === 'active') logs.value = data
  } catch {
    // The shared request client reports errors.
  } finally {
    if (mine === logsTicket) readingLogs.value = false
  }
}
function open (action, node) {
  form.value = { action, node, revision: fleet.value.revision }
}
function closeForm () {
  const received = receipt.value?.node.id
  form.value = null
  receipt.value = null
  if (received && byId.value.has(received)) {
    page.value = 'nodes'
    filter.value = 'current'
    region.value = null
    query.value = ''
    inspect(byId.value.get(received))
  }
}
async function write (fn) {
  if (disposed || busy.value || error.value) return
  busy.value = true
  ticket++
  fetching.value = false
  clearTimeout(timer)
  try {
    await fn()
  } catch {
    // Errors, including revision conflicts, are shown by the shared client.
    if (!disposed) await load()
  } finally {
    busy.value = false
    schedule()
  }
}
function submit (data) {
  if (!form.value || receipt.value || dirty.value) return
  const { action, node, revision } = form.value
  if (revision !== fleet.value.revision) return
  return write(async () => {
    const result = action === 'create' ? await addNode(props.instance, revision, data)
      : await actOnNode(props.instance,node.id,revision,action,data)
    if (disposed || !active) return
    if (result.data.code) {
      receipt.value = result.data
    } else {
      closeForm()
      if (action === 'delete') {
        filter.value = 'deleted'
        logs.value = null
      }
      ElMessage.info(T('FleetRequestRecordedCheckTheNodeAcknowledgementAnd'))
    }
    await load()
  })
}
function routeUpdated(data) {
  if (data) {
    ticket++
    fetching.value = false
    fleet.value = data
  }
  load()
}
async function save (revision, geo, reset) {
  const confirmed = await ElMessageBox.confirm(
    T('FleetThisSubmitsRoutingToTheCentreAnd'),
    T('FleetSaveGEORouting') + ' · ' + props.instance,
    { type:'warning', cancelButtonText:T('Cancel') }
  ).catch(() => false)
  if (!confirmed || !active || revision !== fleet.value?.revision) return
  await write(async () => {
    const result = await setRoutes(props.instance,revision,geo)
    if (disposed) return
    fleet.value = result.data
    await nextTick()
    reset()
    ElMessage.info(T('FleetSavedCheckCentreSync'))
  })
}
function rollout (revision, plan) {
  if (revision !== fleet.value?.revision || (!plan.cancel && locked.value)) return
  return write(async () => {
    const { data } = await setRollout(props.instance,revision,plan)
    if (!disposed) fleet.value = data
  })
}
function suspend () {
  clearTimeout(timer)
  logsTicket++
  readingLogs.value = false
  logs.value = null
  focus.value = ''
  receipt.value = null
  form.value = null
}
watch(page,(next,prev)=>{if (props.active && next==='nodes' && prev && !busy.value) load()})
watch(() => props.active, value => { if (value) load(); else suspend() }, { immediate:true })
watch(() => props.now, now => {
  if (receipt.value && Date.parse(receipt.value.expires_at) <= now) receipt.value.code = ''
})
watch(() => selected.value?.state, value => { if (value !== 'active') logs.value = null })
watch(dirty, value => emit('dirty', value))
watch(busy, value => emit('busy', value), { flush:'sync' })
document.addEventListener('visibilitychange',schedule)
onDeactivated(() => { active = false; suspend() })
onActivated(() => {
  if (!active && props.active) load()
  active = true
})
onBeforeUnmount(() => {
  disposed = true
  ticket++
  suspend()
  document.removeEventListener('visibilitychange',schedule)
})
</script>
<style scoped>
.fleet,.drawer { color: var(--el-text-color-primary); font-size: 13px; line-height: 1.6; overflow-wrap: anywhere; }
.bar,.sync,.checks,.row,.filters { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 14px; }
.el-button { margin: 0; }
.filters .el-input { flex: 1 1 240px; }
.filters .el-select { flex: 0 1 190px; }
.fleet{container-type:inline-size}
.node-table,.insights>section{background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:16px;min-width:0;overflow:hidden}
.filters,.table-bottom,.insights>section{padding:16px 18px;margin:0}
.table-bottom,header,.event,.bar{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
header{margin-bottom:14px;font-size:16px}
header .el-input{flex:1 1 200px;max-width:390px}
a{color:var(--primary);text-decoration:none;font-size:14px}
.insights{display:grid;grid-template-columns:minmax(0,1.35fr) minmax(0,1fr);gap:16px;margin-top:16px}
.tile,.columns{display:grid;width:100%;grid-template-columns:minmax(0,1.8fr) .65fr .95fr 1.2fr 1fr 1fr .85fr;align-items:center;gap:14px;padding:16px 19px;text-align:left;font:inherit;font-size:14px;background:none;border:0;border-block:1px solid var(--border-subtle);color:inherit;overflow-wrap:anywhere}
.columns{background:var(--app-bg);padding-block:10px;font-size:12px}
.tile{border-top:0;cursor:pointer}
.tile:hover,.tile:focus-visible{background:var(--primary-soft)}
.tile .issue{grid-column:1/-1}
.tile strong,.columns span:last-child{text-align:end;justify-self:end}
.tile small,.event small{display:block;color:var(--text-secondary);margin-top:3px;font-size:12px}
.node-pages{display:flex;flex-wrap:wrap;gap:5px 18px;border-bottom:1px solid var(--border-subtle);margin-bottom:17px}
.node-pages button{border:none;border-bottom:3px solid transparent;background:none;cursor:pointer;color:var(--text-secondary);padding:10px 2px;font-size:14px}
.node-pages button[aria-pressed=true]{color:var(--primary);border-color:var(--primary)}
.control-group{padding:8px 0;margin:12px 0;border-bottom:1px solid var(--border-subtle)}
.control-group .checks{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(145px,100%),1fr));gap:10px}
.control-group .el-button{min-height:44px;height:auto;white-space:normal;line-height:1.45}
.node-id{display:block;user-select:all;color:var(--text-secondary);margin-top:4px}
.node-readings{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(148px,100%),1fr));gap:10px;margin:18px 0}
.node-readings div{background:var(--surface-2);border-radius:12px;padding:12px}
.node-readings div:last-child:nth-child(odd){grid-column:1/-1}
.node-readings dt{color:var(--text-secondary);font-size:12px}
.node-readings dd{margin:5px 0 0;font-size:16px;font-weight:600}
.drawer .checks .el-tag{max-width:100%;white-space:normal;line-height:1.55;height:auto;padding-block:4px}
.drawer .node-pages button{min-height:44px}
.drawer .el-collapse{border-top:none}
.control-group h3{margin:4px 0 14px;font-size:14px}
.event>div{min-width:0;flex:1 1 200px}
.event details{font-size:12px;color:var(--text-secondary);cursor:pointer}
@container(max-width:850px){
 .insights{grid-template-columns:minmax(0,1fr)}
 .tile,.columns{padding:12px;gap:10px;font-size:13px}
 .tile :deep(.el-tag){white-space:normal;text-align:center;height:auto;min-height:24px;overflow-wrap:anywhere}
}
@container(max-width:680px){
 .columns{display:none}
 .filters{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;padding:12px}
 .filters .el-input{grid-column:1/-1;grid-row:1}
 .tile{grid-template-columns:repeat(2,minmax(0,1fr));gap:8px 12px;align-items:start}
 .tile>:first-child{grid-area:1/1/2/2}
 .tile>:nth-child(3){grid-area:1/2/2/3;justify-self:end}
 .tile>:nth-child(4){text-align:end}
 .tile>:nth-child(5),.tile>:nth-child(6){padding:8px 10px;background:var(--surface-2);border-radius:10px}
 .tile>:nth-child(5)::before,.tile>:nth-child(6)::before{display:block;color:var(--text-secondary);font-size:12px;content:attr(data-caption);margin-bottom:5px}
 .tile strong{grid-column:1/-1}
 a.tile>:nth-child(2),a.tile>:nth-child(5),a.tile>:nth-child(6){display:none}
 a.tile>:nth-child(4){grid-area:2/1;text-align:start}
 a.tile strong{grid-area:2/2}
}
@container(min-width:681px) and (max-width:850px){
 .tile,.columns{grid-template-columns:minmax(0,2.25fr) .55fr .95fr 1.2fr .92fr 1fr .92fr}
 a.tile b{font-size:13px}
}
.tile b { font-size: 15px; color: var(--el-text-color-primary); }
.tile strong { color: var(--el-color-primary); }
.row { margin: 0; justify-content: space-between; }
.event { padding-block: 8px; border-bottom: 1px solid var(--el-border-color-light); }
small,.sync { color: var(--el-text-color-regular); }
.issue { color: var(--el-color-danger); }
.el-alert { margin-bottom: 12px; }
pre { white-space: pre-wrap; max-height: 25em; overflow: auto; padding: 15px; border-radius: 10px; background: var(--el-fill-color); }
@media (max-width: 660px) {

  .bar > .el-button { flex: 1 0 max-content; min-width:max-content; white-space:nowrap; }
  .bar .sync { flex:1 1 240px; min-width:0; gap:6px 10px; }
  .filters .el-input,.filters .el-select { flex: 1 1 100%; }
}
.bar .sync{margin:0 auto 0 0}
</style>
