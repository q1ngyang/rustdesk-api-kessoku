<template>
  <section class="monitor">
    <el-alert v-if="stale" type="warning" :closable="false" :title="T('FleetCurrentStateUnconfirmedShowingLastReadings')" />
    <el-alert v-if="warning" :title="warning" type="warning" :closable="false" />
    <div class="overview">
      <div v-for="(count, label) in counts" :key="label">{{ label }}<strong>{{ count }}</strong></div>
    </div>
    <el-card shadow="never" class="list-body">
      <div class="filters">
        <el-input v-model="query" clearable :placeholder="T('FleetFindARelayOrGEORule')" />
        <el-select v-model="filter" :aria-label="T('FleetStatus')"><el-option v-for="(v, k) in labels" :key="k" :value="k" :label="v"/></el-select>
        <el-select v-model="transport" :aria-label="T('FleetTransport')"><el-option v-for="v in ['All','native','wss','mixed']" :key="v" :value="v" :label="pathLabel(v)"/></el-select>
        <el-select v-model="order" :aria-label="T('FleetSort')"><el-option v-for="(v,k) in sorts" :key="k" :value="k" :label="v"/></el-select>
        <el-button @click="paused = !paused">{{ paused ? T('FleetResume204') : T('FleetPause') }}</el-button>
        <el-button @click="emit('refresh')">{{ T('Refresh') }}</el-button>
      </div>
      <p class="sample" :title="report.health_snapshot_id">
        {{ T('ProbeHint') }} · hbbs · {{ time(report.sampled_at) }} · {{ T('Generation') }} {{ report.config_generation ?? '—' }}
      </p>
      <div class="inventory">
        <div class="grid heading"><span v-for="title in headers" :key="title">{{title}}</span></div>
        <article v-for="row in visible" :key="row.id" :class="{open:expanded===row.id}">
          <button type="button" class="grid line" :aria-expanded="expanded===row.id" @click="expand(row.id)">
            <span class="identity"><el-icon><ArrowRight/></el-icon><span><b v-if="row.heartbeat">{{row.heartbeat.name}}</b>{{row.id}}</span></span>
            <span><el-tag :type="row.abnormal?'warning':row.mixed?'success':'info'">{{labels[row.state]}}</el-tag></span>
            <span v-for="(value,index) in values(row)" :key="index" :data-label="headers[index+2]" :aria-label="headers[index+2]+' '+value">{{value}}</span>
          </button>
          <div v-if="expanded===row.id" class="details">
            <header>
              <svg class="rack" viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
                <rect x="2" y="3" width="20" height="7" rx="2"/><rect x="2" y="14" width="20" height="7" rx="2"/>
                <path d="M15 6.5h.1M18 6.5h.1M15 17.5h.1M18 17.5h.1"/>
              </svg>
              <b>{{row.heartbeat?.name || row.id}}</b>
              <el-tag effect="plain">{{T(row.heartbeat?'ManagedNode':'StaticRelay')}}</el-tag>
              <span v-if="row.version">{{T('Version')}} · {{row.version}}</span>
              <router-link v-if="row.heartbeat" :to="{query:{view:'fleet',node:row.heartbeat.node_id}}">{{T('ManageNode')}} →</router-link>
            </header>
            <p v-if="guidance[row.state] || row.websocket.error_code" class="advice">{{guidance[row.state]}} {{row.websocket.error_code}}</p>
            <div class="panels">
              <section>
                <h4>{{T('PathAdmission')}}</h4>
                <dl>
                  <div><dt>{{T('EligibleFor')}}</dt><dd><template v-if="row.eligible_for?.length && !row.abnormal && row.admission!==false"><span v-for="path in row.eligible_for" :key="path" class="path"><el-icon><CircleCheckFilled/></el-icon>{{pathLabel(path)}}</span></template><template v-else>—</template></dd></div>
                  <div v-if="row.websocket.configured && row.websocket.latency_ms!=null"><dt>{{T('CentreLatency')}}</dt><dd>{{row.websocket.latency_ms}} ms</dd></div>
                  <div v-if="row.heartbeat"><dt>{{T('FleetLastSeen')}}</dt><dd>{{time(row.heartbeat.last_seen)}}</dd></div>
                  <div v-else-if="row.websocket.last_probe_at"><dt>{{T('FleetProbe')}}</dt><dd>{{time(row.websocket.last_probe_at)}}</dd></div>
                  <div><dt>{{T('SampleSource')}}</dt><dd>{{row.heartbeat ? T('NodeHeartbeat') : 'hbbs · '+T('FleetProbe')}}</dd></div>
                </dl>
                <p v-if="row.state==='nativeOnly'">{{T('ClientRelayHint')}}</p>
              </section>
              <section>
                <h4>{{T('HourSessions')}}</h4>
                <div v-if="trend && !trend.hasSegment" class="first-sample">
                  <span><time>{{trend.lastAt}}</time><b>{{trend.last}}</b> {{T('FleetSessions27')}}</span>
                  <small>{{T('FirstReading')}}</small>
                </div>
                <div v-else-if="trend" class="chart" :title="T('FleetSessionsOverTheLastHourSamplesReset')">
                  <small>{{trend.top}}</small>
                  <svg viewBox="0 0 480 76" preserveAspectRatio="none" role="img" :aria-label="T('FleetSessionTrend')">
                    <path d="M0 4H480 M0 38H480 M0 72H480" stroke="var(--el-border-color-light)" />
                    <path :d="trend.d" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" vector-effect="non-scaling-stroke"/>
                  </svg>
                  <small>0</small>
                  <div><time>{{trend.from}}</time><time v-if="trend.to!==trend.from">{{trend.to}}</time></div>
                </div>
                <p v-else>{{T('FleetNoSamples')}}</p>
                <h5 v-if="events.length">{{T('LatestChanges')}}</h5>
                <ol><li v-for="e in events.slice(0,3)" :key="e.at"><time>{{clock(e.at)}}</time><span>{{eventLabel(e)}}</span></li></ol>
              </section>
            </div>
            <details>
              <summary>{{T('TechDetails')}}</summary>
              <dl class="technical">
                <div v-for="pair in diagnostics(row)" :key="pair[0]"><dt>{{pair[0]}}</dt><dd>{{pair[1]}}</dd></div>
              </dl>
              <p>{{ T('FleetSessionsOverTheLastHourSamplesReset') }}</p>
              <ol v-if="events.length>3"><li v-for="e in events.slice(3,eventLimit)" :key="e.at"><time>{{time(e.at)}}</time><span>{{eventLabel(e)}}</span></li></ol>
              <el-button v-if="events.length>eventLimit" link type="primary" @click="eventLimit+=20">{{T('MoreEvents')}}</el-button>
            </details>
          </div>
        </article>
        <el-empty v-if="!visible.length" :description="T('FleetNoMatchingNodes')"/>
      </div>
    </el-card>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue'
import { T } from '@/utils/i18n'
import { ArrowRight, CircleCheckFilled } from '@element-plus/icons-vue'
import { summarize, changes, inventoryWarning, sessionChart } from './monitor.js'
const props = defineProps({ report: Object, stale: Boolean, now: Number })
const warning = computed(() => inventoryWarning(props.report.warning))
const paused = defineModel('paused', { type: Boolean })
const emit = defineEmits(['refresh', 'detail'])
const labels = computed(() => ({
  all: T('FleetAllStates'), healthy: T('FleetHealthy'), offline: T('FleetOffline'),
  stale: T('FleetStale'), degraded: T('FleetDegraded'), draining: T('FleetDraining122'),
  legacy: T('FleetNoTelemetry'), waiting: T('FleetWaiting200'), closed: T('FleetClosed'),
  nativeOnly: T('ClientRelayOnly'), full: T('FleetFull'), unconfigured: T('FleetNotConfigured'),
}))
const stateLabel = value => labels.value[value] || T(({online:'FleetOnline',pending:'WaitingState',unknown:'FleetNotProvided',unhealthy:'FleetDegraded',disabled:'OffState'})[value] || 'FleetNotProvided')
const pathLabel = value => T(({All:'FleetAllPaths',native:'ClientDesktop',wss:'FleetWSSRelay',mixed:'MixedConnection'})[value] || 'FleetNotProvided')
const guidance = computed(() => ({
  stale: T('FleetCheckAgentAndSampleTime'), degraded: T('FleetCheckTheWSSProxyAndNativePort'),
  offline: T('FleetCheckHBBRAndPorts'), draining: T('FleetWaitForActiveSessionsToFinish'),
  legacy: T('FleetCheckTelemetryEndpointAndVersion'), unconfigured: T('FleetConfigureWSS'),
}))
const sorts = computed(() => ({ faults:T('FleetIssuesFirst'), load_basis_points:T('FleetHighestLoad'), latency_ms:T('FleetHighestProbeLatency') }))
const query = ref('')
const filter = ref('all')
const transport = ref('All')
const order = ref('faults')
const expanded = ref('')
const eventLimit = ref(23)
function expand (id) {
  expanded.value = expanded.value === id ? '' : id
  eventLimit.value = 23
  emit('detail', expanded.value)
}
const time = value => value ? new Date(value).toLocaleString() : '—'
const clock = value => new Date(value).toLocaleTimeString()
const headers = computed(()=>[T('Relay'),T('Status'),T('ClientDesktop'),'WSS',T('MixedConnection'),T('FleetAdmission'),T('FleetSessionsLimit'),'Mbit/s',T('LastSample')])
function values (row) {
  const w=row.websocket
  const when=row.heartbeat?.last_seen || w.observed_at
  const age=when ? (props.now-Date.parse(when))/1000 : w.age_seconds==null ? NaN : w.age_seconds+(props.now-Date.parse(props.report.sampled_at))/1000
  const unknown=row.state==='stale' || row.state==='offline'
  return [stateLabel(row.native?.state),stateLabel(w.state),row.mixed?T('Available'):'—',
    row.admission==null?'—':T(row.admission?'FleetYes':'FleetNo'),
    unknown || w.active_sessions==null?'—':w.active_sessions+(w.capacity_sessions>0?' / '+w.capacity_sessions:''),
    unknown || w.bandwidth_bps==null?'—':(w.bandwidth_bps/1e6).toFixed(2),
    Number.isFinite(age)?Math.max(0,Math.floor(age))+' s':'—']
}
function diagnostics(row){
  const w=row.websocket
  return [
    [T('Order'),row.configured_order],
    [T('ProbeProtocol'),row.capabilities?.relay_probe_protocol],
    [T('LoadProtocol'),row.capabilities?.relay_load_protocol],
    [T('QualityCandidate'),row.heartbeat || props.stale || row.quality_candidate==null ? null : T(row.quality_candidate?'FleetYes':'FleetNo')],
    ['GEO',row.referenced_by_rules?.join(', ')],
    [T('FleetProbe'),w.configured && w.last_probe_at ? time(w.last_probe_at):null],
    [T('FleetPending'),w.pending_pairs],[T('FleetRejected'),w.admission_rejections],
    [T('FleetRestarts'),row.heartbeat?null:w.telemetry_restarts],
    [T('FleetRestarts')+' · '+T('LastSample'),w.last_restart_at && time(w.last_restart_at)],
    [T('FleetLastHealthySample'),lastHealthy.value && time(lastHealthy.value)],
    [T('FleetLastIssueSample'),lastIssue.value && time(lastIssue.value)],
  ].filter(pair=>pair[1]!=null && pair[1]!=='')
}
const rows = computed(() => (props.report.relays || []).map(row =>
  summarize({...row, heartbeat:props.report.managed?.[row.id]}, props.stale)))
const counts = computed(() => ({
  [T('FleetTotal')]:rows.value.length,
  [T('FleetMixedReady')]:rows.value.filter(r => r.mixed).length,
  [T('FleetIssues')]:rows.value.filter(r => r.abnormal).length,
  ...(rows.value.some(r=>r.state==='stale')?{[labels.value.stale]:rows.value.filter(r=>r.state==='stale').length}:{}),
  [labels.value.nativeOnly]:rows.value.filter(r=>r.state==='nativeOnly').length,
  ...(rows.value.some(r=>r.state==='draining')?{[labels.value.draining]:rows.value.filter(r=>r.state==='draining').length}:{}),
  ...(rows.value.some(r=>r.state==='legacy')?{[labels.value.legacy]:rows.value.filter(r=>r.state==='legacy').length}:{}),
}))
const visible = computed(() => rows.value.filter(r => (filter.value === 'all' || r.state === filter.value) &&
  (transport.value === 'All' || r.eligible_for?.includes(transport.value)) &&
  [r.id, r.heartbeat?.name, ...(r.referenced_by_rules || [])].join(' ').toLowerCase().includes(query.value.trim().toLowerCase()))
  .sort((a,b) => order.value === 'faults' ? Number(b.abnormal)-Number(a.abnormal) : (b.websocket[order.value] ?? -1)-(a.websocket[order.value] ?? -1)))
const points = computed(()=> props.report.history_for===expanded.value ? props.report.history || [] : [])
const normal = ['healthy','nativeOnly']
const lastHealthy = computed(() => points.value.findLast(p => normal.includes(p.state))?.at)
const lastIssue = computed(() => points.value.findLast(p => ![...normal,'legacy'].includes(p.state))?.at)
const events = computed(() => changes(points.value))
const eventLabel = e=>[labels.value[e.state],e.sessions!=null && T('FleetSessions27')+' '+e.sessions,e.restart && T('FleetRestarts'),e.gap && T('FleetGap'),e.rejected>0 && T('FleetNewRejections')+' +'+e.rejected].filter(Boolean).join(' · ')
const trend = computed(()=>sessionChart(points.value,clock))
</script>

<style scoped>
.monitor{margin-bottom:16px}
.sample{font-size:13px;margin:14px 0 8px}
.overview,.filters{display:flex;gap:12px;flex-wrap:wrap;align-items:center}
.overview{padding:16px;background:var(--el-bg-color);border:1px solid var(--el-border-color-light);border-radius:14px;margin-bottom:12px}
.overview div{flex:1 1 110px;border-inline-start:2px solid var(--el-color-primary-light-7);padding-inline:12px;color:var(--el-text-color-secondary)}
strong{display:block;color:var(--el-text-color-primary);margin-top:6px;font-size:18px}
.filters .el-input{flex:2 1 170px}.filters .el-select{flex:1 1 125px}.filters .el-button{margin:0}
.inventory{container-type:inline-size;color:var(--el-text-color-regular);font-size:14px}
.grid{display:grid;grid-template-columns:minmax(0,2.3fr) 1.45fr .9fr .9fr 1fr 1fr 1.25fr .85fr .9fr;gap:10px;text-align:start;align-items:center;padding:14px 12px}
.heading{border-radius:10px 10px 0 0;background:var(--el-fill-color-light);font-weight:600}
.line{font:inherit;line-height:1.5;width:100%;color:inherit;border:none;background:transparent;cursor:pointer}
.line:hover,.open .line{background:var(--el-color-primary-light-9)}
.line:focus-visible,summary:focus-visible{outline:2px solid var(--el-color-primary);outline-offset:-2px}
article{border-bottom:1px solid var(--el-border-color-light);overflow-wrap:anywhere}
.identity,header,.path,li{display:flex;align-items:center;gap:9px}
.identity b{display:block;color:var(--el-text-color-primary)}
.open .identity i{transform:rotate(90deg)}
.line :deep(.el-tag){white-space:normal;height:auto;min-height:23px;padding-block:3px;max-width:100%;line-height:1.3}
.details{padding:16px;margin:10px 4px 16px;border-radius:9px;border-inline-start:3px solid var(--el-color-primary);background:color-mix(in srgb,var(--el-color-primary) 5%,var(--el-bg-color));line-height:1.55}
header{flex-wrap:wrap;padding:0 0 14px}
header b{font-size:17px;color:var(--el-text-color-primary)}
header i,header a,svg{color:var(--el-color-primary)}
header a{margin-inline-start:auto;text-decoration:none;font-weight:600}
.panels,.technical{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
.panels section{background:var(--el-bg-color);border:1px solid var(--el-border-color-light);border-radius:12px;padding:14px 18px}
h4,h5,dl,ol,dd{margin:0;padding:0}
h4,h5{font-size:15px;color:var(--el-text-color-primary);padding-bottom:9px}
h5{margin-top:10px;font-size:14px}
dl div,li{display:flex;flex-wrap:wrap;gap:10px;align-items:center;border-top:1px solid var(--el-border-color-lighter);padding:11px 0}
dt{flex:1 1 110px}
dd{display:flex;flex-wrap:wrap;gap:8px;flex:1.7 1 165px;color:var(--el-text-color-primary);min-width:0}
.path{gap:4px}.path i{color:var(--el-color-success)}
ol{list-style:none}
li{font-size:13px;padding:6px 0}
time{font-variant-numeric:tabular-nums;color:var(--el-text-color-regular)}
li:before{content:'';border-radius:50%;width:7px;height:7px;background:var(--el-color-primary)}
.chart{display:grid;grid-template-columns:auto minmax(0,1fr);grid-template-rows:38px 38px auto;column-gap:8px}
.chart small:nth-of-type(2){align-self:end}
.first-sample{display:flex;align-items:center;gap:16px;flex-wrap:wrap;padding:10px 12px;background:var(--el-fill-color-lighter);border-radius:8px}
.first-sample time{display:block;font-size:12px}
.first-sample b{font-size:23px;color:var(--el-color-primary);margin-inline-end:5px}
.first-sample small{flex:1 1 150px;font-size:13px}
.rack{width:25px;height:25px;flex:none}
.chart svg{grid-column:2;grid-row:1/3;width:100%;height:76px;overflow:visible}
.chart div{grid-column:2;display:flex;justify-content:space-between;font-size:12px}
details{margin-top:14px;border-top:1px solid var(--el-border-color-light)}
summary{cursor:pointer;font-weight:600;padding:12px 0 0}
.technical{margin-top:10px;gap:0 20px}
p{line-height:1.6;overflow-wrap:anywhere;margin:8px 0}
.advice{color:var(--el-text-color-primary)}
@container(max-width:930px){
 .heading{display:none}
 .line{grid-template-columns:repeat(4,minmax(0,1fr));gap:12px}
 .identity{grid-column:span 3}
 .line [data-label]::before{display:block;content:attr(data-label);font-size:12px;color:var(--el-text-color-regular)}
}
@container(max-width:690px){
 .panels,.technical{grid-template-columns:minmax(0,1fr)}
 .line{grid-template-columns:repeat(2,minmax(0,1fr));padding-inline:4px}
 .identity{grid-column:span 2}
 .details{margin-inline:0;padding:10px}
 .panels section{padding:12px}
 dt,dd{flex-basis:100%}
 dl div{gap:3px}
}
</style>
