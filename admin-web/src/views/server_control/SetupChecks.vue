<template>
  <section id="setup-checks" ref="checks" class="checks" tabindex="-1">
    <h3>{{T('SetupTitle')}} <small>{{rows.filter(r=>r[1]===true).length}} / {{rows.length}}</small></h3>
    <div v-for="row in rows" :key="row[0]" class="check-row">
      <span>{{row[0]}}</span>
      <el-tag :type="row[1]==null?'info':row[1]?'success':'warning'">{{T(row[1]==null?'FleetChecking':row[1]?'FleetPassed':failures[row[2]]?'ReadFailed':row[2]==='relays' && stale?'StaleReading':'FleetUnavailable')}}</el-tag>
      <el-button link type="primary" @click="emit('retry',row[2])">{{T('Refresh')}}</el-button>
    </div>
    <div class="actions">
      <el-button text type="primary" @click="details=true">{{T('FleetOfficialClientSettingsForThisAPI')}}</el-button>
      <el-button text @click="download">{{T('FleetExportRedactedChecks')}}</el-button>
    </div>
    <el-dialog v-model="details" :title="T('FleetOfficialClientSettingsForThisAPI')" width="min(540px,94vw)" append-to-body>
      <div class="client-check">
        <p>{{connection.id_server || '—'}} · {{connection.api_server || '—'}}</p>
        <p>SHA-256 · {{fingerprint || T('ClientConfigurationIncomplete')}}</p>
        <p>{{T('FleetVerifyDNSAndTLSProxyWsId')}}</p>
        <el-button :disabled="!fingerprint" @click="copy">{{T('FleetCopyClientSettings')}}</el-button>
        <el-button @click="load">{{T('Refresh')}}</el-button>
      </div>
    </el-dialog>
  </section>
</template>
<script setup>
import { useRoute } from "vue-router"
import { onMounted, computed, ref, watchPostEffect } from 'vue'
import { ElMessage } from 'element-plus'
import { about } from '@/api/config'
import { downBlob } from '@/utils/file'
import { T } from '@/utils/i18n'
const route=useRoute()
const checks=ref(null)
const details=ref(false)
const requested=computed(()=>route.hash==='#setup-checks')
watchPostEffect(()=>{
  if(requested.value && checks.value){
    checks.value.focus({preventScroll:true})
    checks.value.scrollIntoView({block:'start'})
  }
})
const props = defineProps({ capabilities:Object, status:Object, report:Object, stale:Boolean, failures:Object })
const emit = defineEmits(['retry'])
const connection = ref({})
const fingerprint = ref('')
let ticket = 0
async function load () {
  const current = ++ticket
  fingerprint.value = ''
  connection.value = {}
  try {
    const data = (await about(true)).data.client_connection
    const bytes = Uint8Array.from(atob(data.key), c => c.charCodeAt(0))
    if (bytes.length !== 32 || !data.id_server || !data.api_server) return
    const hash = await crypto.subtle.digest('SHA-256',bytes)
    if (ticket !== current) return
    connection.value = data
    fingerprint.value = Array.from(new Uint8Array(hash), b => b.toString(16).padStart(2,'0')).join('')
  } catch { ElMessage.warning(T('FleetCheckClientConfigurationAndHTTPS')) }
}
async function copy () {
  try {
    await navigator.clipboard.writeText(connection.value.config_string)
    ElMessage.success(T('FleetCopied'))
  } catch { ElMessage.warning(T('FleetAllowClipboardAccess')) }
}
const rows=computed(()=>{
 const result=(key,ready,ok)=>props.failures[key]?false:!ready?null:Boolean(ok)
 const relays=props.report.relays||[]
 const probe=ok=>result('relays',Array.isArray(props.report.relays),!props.stale && ok)
 return [
  [T('FleetAgentIdentityAndCapabilities'),result('capabilities',Object.keys(props.capabilities).length,props.capabilities.instance),'capabilities'],
  [T('FleetRuntimeReady'),result('status',props.status.ready!=null,props.status.ready),'status'],
  [T('FleetNativePathProbe'),probe(relays.some(r=>r.native?.state==='online')),'relays'],
  ...(relays.some(r=>r.websocket?.configured)?[['WSS '+T('FleetPathProbe'),probe(relays.some(r=>r.websocket?.configured && r.websocket.state==='healthy' && !r.websocket.stale)),'relays']]:[]),
 ]
})
function download () {
  const data = { at:new Date(), checks:rows.value.map(([check,passed]) => ({check,passed})), desktop:'unverified' }
  downBlob(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}),'checks.json')
}
onMounted(load)
</script>
<style scoped>
.checks{scroll-margin-top:90px;padding:19px;overflow-wrap:anywhere;background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:15px}
h3{display:flex;align-items:center;justify-content:space-between;font-size:16px;gap:8px;margin:0 0 12px}
h3 small{font-weight:500;color:var(--text-secondary)}
.check-row,.actions{display:flex;align-items:center;gap:6px 12px;flex-wrap:wrap;min-height:42px;border-top:1px solid var(--border-subtle);padding:6px 0;font-size:14px}
.check-row span:first-child{flex:1 1 134px}
.actions{padding:8px 0 0;justify-content:space-between}
.actions .el-button{margin:0;padding:4px;white-space:normal;height:auto;text-align:start;line-height:1.4}
.client-check{overflow-wrap:anywhere;line-height:1.65}
.client-check .el-button{white-space:normal;height:auto;line-height:1.5;margin:0 8px 8px 0}
</style>
