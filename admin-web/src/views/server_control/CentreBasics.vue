<template>
  <div class="centre-basics">
    <section>
      <h3>{{T('StaticPool')}}</h3>
      <p>{{T('PoolHint')}}</p>
      <div class="relay" v-for="(address,index) in servers" :key="index">
        <el-input :model-value="address" :disabled="busy" :aria-label="T('RelayServer')+' '+(index+1)" placeholder="relay.example.com:21117" @change="edit(index,$event)" />
        <el-button :disabled="busy" :icon="Delete" :aria-label="T('Remove')+' '+address" @click="edit(index,null)"/>
      </div>
      <div class="relay">
        <el-input v-model="address" :disabled="busy" :aria-label="T('RelayServer')" placeholder="relay.example.com:21117" @keyup.enter="add"/>
        <el-button :disabled="!address||busy" :icon="Plus" @click="add">{{T('Add')}}</el-button>
      </div>
      <p v-if="problem" class="warn" role="alert">{{problem}}</p>
    </section>
    <section>
      <h3>{{T('SignalSettings')}}</h3>
      <div class="field">
        <div><b>WebSocket</b><p>{{T('SignalHelp')}}</p><small v-if="model.websocket_signal?.enabled">WSS · {{model.websocket_signal?.relay_health?.endpoints?.map(x=>x.url).join(' · ')||'—'}}</small></div>
        <el-switch :disabled="busy" aria-label="WebSocket" :model-value="model.websocket_signal?.enabled===true" @change="set('websocket_signal','enabled',$event)"/>
      </div>
      <div class="field">
        <div><b>{{T('SecureAuto')}}</b><p>{{T('SecureHelp')}}</p></div>
        <el-switch :disabled="busy" :aria-label="T('SecureAuto')" :model-value="model.secure_tcp?.mode==='auto'" @change="set('secure_tcp','mode',$event?'auto':'off')"/>
      </div>
      <div class="fields">
        <div v-for="f in timers" :key="f[1]">
          <label>{{T(f[2])}} · ms</label>
          <el-input-number :key="String(busy)" :disabled="busy" :aria-label="T(f[2])" :min="f[3]" :max="f[4]" :step="1000" :precision="0" :model-value="model[f[0]]?.[f[1]]??f[5]" @change="v=>Number.isInteger(v)&&set(f[0],f[1],v)"/>
        </div>
      </div>
    </section>
    <section>
      <h3>{{T('GeoSourcesTitle')}}</h3>
      <p>{{T('MMDBHint')}}</p>
      <div v-for="key in ['country','city','asn']" :key="key" class="database">
        <b>{{key==='asn'?'ASN':T(key==='city'?'City':'Country')}}</b>
        <el-input :disabled="busy" :aria-label="key+' MMDB URL'" :model-value="model.mmdb?.[key]?.url||''" placeholder="https://…/database.mmdb" @change="url=>set('mmdb',key,{...model.mmdb?.[key],url:url.trim()})"/>
      </div>
      <div class="field">
        <b>{{T('RefreshOnStart')}}</b><el-switch :disabled="busy" :aria-label="T('RefreshOnStart')" :model-value="!!model.mmdb?.update_on_start" @change="set('mmdb','update_on_start',$event)"/>
      </div>
      <div class="field">
        <b>{{T('GeoRefreshHours')}}</b><el-input-number :key="String(busy)" :disabled="busy" :aria-label="T('GeoRefreshHours')" :min="0" :max="8760" :precision="0" :model-value="model.mmdb?.update_interval_hours??168" @change="v=>Number.isInteger(v)&&set('mmdb','update_interval_hours',v)"/>
      </div>
    </section>
  </div>
</template>
<script setup>
import {computed, ref} from 'vue'
import {Plus, Delete} from '@element-plus/icons-vue'
import {T} from '@/utils/i18n'
import {nodeAddressOK} from './fleet'

const props=defineProps({model:{type:Object,required:true},busy:Boolean})
const emit=defineEmits(['update'])
const address=ref(''),problem=ref('')
const servers=computed(()=>Array.isArray(props.model.relay_servers)?props.model.relay_servers:[])
const timers=[
 ['secure_tcp','handshake_timeout_ms','HandshakeLimit',1000,120000,18000],
 ['websocket_signal','keepalive_interval_ms','HeartbeatEvery',1000,300000,12000],
 ['websocket_signal','idle_timeout_ms','IdleTimeout',2000,600000,45000],
]
function syncProbes(out){
 const signal=out.websocket_signal
 if(!signal?.enabled)return true
 const probes=signal.relay_health??={}
 const endpoints=probes.endpoints??=[]
 for(const relay of out.relay_servers||[]){
  if(endpoints.some(item=>item.relay===relay))continue
  const domain=relay.split(':')[0]
  const url='wss://'+domain+'/ws/relay'
  if(!domain.includes('.')||/^[0-9.]+$/.test(domain)||endpoints.some(item=>item.url===url)){
   problem.value=T('ProbeDomain')
   return false
  }
  endpoints.push({relay,url})
 }
 return true
}
function set(section,key,value){
 if(section==='websocket_signal'&&key==='enabled'&&value){
  const out=JSON.parse(JSON.stringify(props.model))
  out.websocket_signal={...out.websocket_signal,enabled:true}
  problem.value=''
  if(syncProbes(out))emit('update',out)
  return
 }
 emit('update',{...props.model,[section]:{...props.model[section],[key]:value}})
}
function add(){
 edit(servers.value.length,address.value)
 if(!problem.value)address.value=''
}
function edit(index,raw){
 problem.value=''
 const old=servers.value[index]
 const current=raw?.trim()
 if(raw!==null&&(!nodeAddressOK(current)||servers.value.some((item,i)=>i!==index&&item.toLowerCase()===current.toLowerCase()))){
  problem.value=T('StaticAddressError')
  return
 }
 const out=JSON.parse(JSON.stringify(props.model))
 out.relay_servers=[...servers.value]
 if(raw===null)out.relay_servers.splice(index,1)
 else out.relay_servers[index]=current
 if(old&&old!==current){
  const health=out.websocket_signal?.relay_health
  const rules=out.geo?.rules||[]
  if(health?.endpoints?.some(x=>x.relay===old&&x.telemetry_secret_file)||rules.some(r=>r.relays?.includes(old))){
   problem.value=T('StaticDependency')
   return
  }
  if(health?.endpoints)health.endpoints=health.endpoints.filter(x=>x.relay!==old)
 }
 if(syncProbes(out))emit('update',out)
}
</script>
<style scoped>
.centre-basics{display:grid;gap:18px}
section{padding:16px 20px;border:1px solid var(--el-border-color-lighter);border-radius:13px}
h3{font-size:16px;margin:0 0 10px}
p{font-size:14px;color:var(--el-text-color-secondary);line-height:1.6;margin:4px 0 10px}
.field,.database,.relay{display:flex;align-items:center;justify-content:space-between;gap:12px;margin:10px 0}
.relay .el-input,.database .el-input{flex:1;min-width:0}.relay .el-button{flex:none;white-space:nowrap}.relay .el-button :deep(span){white-space:nowrap}small{overflow-wrap:anywhere}.field+.field{border-top:1px solid var(--el-border-color-lighter);padding-top:12px}
.database b{min-width:100px}
.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(200px,100%),1fr));gap:16px}
.fields label{display:block;margin-bottom:8px}
.fields .el-input-number{width:100%}
.warn{color:var(--el-color-danger)}
@media(max-width:620px){.field,.database{flex-wrap:wrap}section{padding:12px}.field div{flex:1;min-width:140px}}
</style>
