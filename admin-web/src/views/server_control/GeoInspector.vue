<template>
 <div class="inspection">
  <template v-if="!history">
   <div class="geo-row">
    <el-radio-group v-model="mode">
     <el-radio-button value="facts">{{T('GeoScenario')}}</el-radio-button>
     <el-radio-button value="ip">IP</el-radio-button>
    </el-radio-group>
    <el-button :icon="Switch" @click="ends.reverse()">{{T('SwapSides')}}</el-button>
   </div>
   <div class="geo-pair">
    <section class="geo-side" v-for="(ep,i) in ends" :key="i">
     <h4>{{T(i?'RemoteSide':'ControlSide')}}</h4>
     <el-radio-group v-model="ep.transport" :disabled="browser&&!i">
      <el-radio-button value="native">{{T('FleetNativeRelay')}}</el-radio-button>
      <el-radio-button value="wss">WSS</el-radio-button>
     </el-radio-group>
     <el-input v-if="mode==='ip'" v-model.trim="ep.ip" :placeholder="i?'198.51.100.10':'192.0.2.10'" :aria-label="T(i?'RemoteSide':'ControlSide')+' IP'"/>
     <GeoFields v-else kind="facts" :data="ep.facts" @change="ep.facts=$event"/>
    </section>
   </div>
   <div class="geo-row">
    <el-checkbox v-model="browser">WebClient · {{T('GeoWeb')}}</el-checkbox>
    <el-button type="primary" :loading="busy" @click="simulate(true)">{{T('GeoDraftPreview')}}</el-button>
    <el-button :disabled="!applied||busy" @click="simulate(false)">{{T('GeoPreviewActive')}}</el-button>
   </div>
  </template>
  <template v-else>
   <div class="geo-row"><el-input class="grow" v-model.trim="decision" clearable :placeholder="T('GeoDecisionID')" :aria-label="T('GeoDecisionID')" @clear="read" @keyup.enter="read"/>
    <el-button :loading="busy" @click="read">{{T(decision?'GeoLookup':'Refresh')}}</el-button>
   </div>
   <p>{{T('GeoRecentHint')}}</p>
   <el-empty v-if="!busy&&!items.length" :image-size="52" :description="T('GeoNoHistory')"/>
   <div class="history" v-else>
    <div class="history-head"><span>{{T('Time')}}</span><span>{{T('GeoRuleIdentity')}}</span><span>{{T('Relay')}}</span><span>{{T('Status')}} · {{T('FleetTransport')}}</span></div>
    <button v-for="row in items" type="button" :key="row.decision_id" :aria-pressed="row.decision_id===result?.decision_id" @click="result=row">
     <span>{{time(row.decided_at)}}</span><span>{{row.rule_id||'—'}}</span><strong>{{node(row.selection.id)}}</strong>
     <span>{{why(row.stage)}} · {{why(row.transport)}}</span>
    </button>
   </div>
  </template>
  <el-alert v-if="error" type="error" :closable="false" :title="error"/>
  <section class="geo-outcome" v-if="result" aria-live="polite">
   <div class="geo-row">
    <el-tag>{{T(history?'GeoRecent':result.mode==='draft'?'GeoActiveDraft':'GeoActive')}} · {{T('GeoRevision')}} #{{result.revision}}</el-tag>
    <b>{{result.rule_id?(history||result.mode==='applied'?result.rule_id:ctx.ruleNames[result.rule_id]||result.rule_id):T('GeoDefault')}}</b>
    <span v-if="result.direction">{{result.direction==='forward'?'→':'←'}}</span>
    <strong>{{node(result.selection.id)}}</strong>
    <span>{{why(result.selection.reason)}}</span>
    <el-tag v-if="result.group_index!=null" type="info">{{result.group_index?T('GeoBackup')+' '+result.group_index:T('GeoPrimary')}}</el-tag>
   </div>
   <p>{{why(result.controller_transport)}} → {{why(result.target_transport)}} · {{why(result.source)}} {{why(result.observation)}} · {{time(result.decided_at||previewedAt)}}</p>
   <p v-for="(reason,side) in result.unknown" :key="side" v-show="reason">{{T(side==='controller'?'ControlSide':'RemoteSide')}} · {{why(reason)}}</p>
   <p v-for="warning in result.warnings" :key="warning">{{why(warning)}}</p>
   <p v-for="r in result.distribution" :key="r.id">{{node(r.id)}} · {{r.weight}}/{{r.total}}</p>
   <div class="geo-candidate" v-for="row in candidates" :key="row.id">
    <div class="geo-row">
     <el-tag :type="row.eligible?'success':'info'">{{row.rank?'#'+row.rank:T(row.eligible?'Available':'NotAvailable')}}</el-tag>
     <b>{{node(row.id)}}</b>
     <span v-if="row.tier!=null">{{T(['Geo_same_city','GeoTierCountry','GeoTierContinent','GeoWorld'][row.tier]||'Unknown')}}</span>
     <span>{{row.reasons?.map(why).join(' · ')}}</span>
     <span v-if="row.quality">{{why(row.quality.source)}} · {{why(row.quality.reason)}} <span v-if="row.quality.confidence==='estimated'">· {{why(row.quality.confidence)}}</span></span>
     <strong v-if="row.quality?.cost_x4!=null">{{T('GeoCost')}} {{row.quality.cost_x4/4}}</strong>
    </div>
    <div v-if="row.quality" class="geo-pair">
     <div v-for="(leg,i) in [row.quality.controller,row.quality.target]" :key="i">
      {{T(i?'RemoteSide':'ControlSide')}} · {{why(leg?.transport)}} · RTT {{ms(leg?.rtt_ms)}} · p95 {{ms(leg?.p95_ms)}}
      <small>{{T('GeoSamples')}} {{leg?.n??0}} · {{time(leg?.last_at)}} · {{T('GeoLoss')}} {{leg?.loss_bp==null?'—':leg.loss_bp/100+'%'}} · {{T('GeoJitter')}} {{ms(leg?.jitter_ms)}}</small>
     </div>
    </div>
   </div>
   <details>
    <summary>{{T('GeoTrace')}}</summary>
    <p v-for="(t,i) in result.trace" :key="i">{{history||result.mode==='applied'?t.rule_id:ctx.ruleNames[t.rule_id]||t.rule_id}} · {{why(t.side)}} · {{why(t.field)}} · {{why(t.result)}}</p>
    <p v-if="result.decision_id">ID · {{result.decision_id}} · {{time(result.decided_at)}}</p>
    <p v-if="result.previous_selection">{{T('GeoPrevious')}} · {{node(result.previous_selection.id)}}</p>
    <p v-for="(label,k) in snapshots" :key="k">{{T(label)}} · {{result[k]}}</p>
   </details>
  </section>
 </div>
</template>
<script setup>
import {computed,inject,ref,watch} from 'vue'
import {Switch} from '@element-plus/icons-vue'
import {T} from '@/utils/i18n'
const time=ms=>ms?new Date(ms).toLocaleString():'—'
import {getGeoV2,postGeoV2} from '@/api/fleet'
import GeoFields from './GeoFields.vue'
import {geoError,why} from './geoLabels'
const snapshots={config_generation:'GeoGeneration',geo_snapshot_id:'GeoRegionSnap',quality_snapshot_id:'GeoQualitySnap',health_snapshot_id:'GeoHealthSnap'}
const props=defineProps({history:Boolean,applied:Boolean,draft:Object,revision:Number})
const ctx=inject('geoV2')
const mode=ref('facts'),browser=ref(false),ends=ref([{facts:{},ip:'',transport:'native'},{facts:{},ip:'',transport:'native'}])
const previewedAt=ref(0)
const items=ref([]),result=ref(),busy=ref(false),decision=ref(''),error=ref('')
const node=id=>id?ctx.names[id]||id:T('None')
const candidates=computed(()=>[...(result.value?.candidates||[])].sort((a,b)=>(a.rank??999)-(b.rank??999)))
const ms=x=>x==null?'—':x+' ms'
let epoch=0
watch([browser,ends],()=>{if(browser.value)ends.value[0].transport='wss'},{deep:true})
watch([mode,browser,ends,()=>props.draft,()=>props.revision],()=>{
 if(!props.history){result.value=null;error.value='';epoch++;busy.value=false}
},{deep:true})
async function load(fn,history){
 const seq=++epoch
 busy.value=true;error.value='';result.value=null
 try{
  const {data}=await fn()
  if(seq!==epoch)return
  if(history){items.value=data.items;result.value=items.value[0]}
  else {previewedAt.value=Date.now();result.value=data}
 }catch(e){if(seq===epoch)error.value=geoError(e)}
 finally{if(seq===epoch)busy.value=false}
}
function simulate(draft){
 const [controller,target]=ends.value.map(ep=>({transport:ep.transport,[mode.value]:ep[mode.value]}))
 load(()=>postGeoV2(ctx.instance,'simulate',{controller,target,browser:browser.value,revision:props.revision,...(draft?{draft:props.draft}:{})}),false)
}
function read(){
 if(busy.value&&decision.value)return
 items.value=[]
 load(()=>getGeoV2(ctx.instance,'decisions',{limit:20,decision_id:decision.value||undefined}),true)
}
watch(()=>props.history,v=>{epoch++;busy.value=false;error.value='';result.value=null;if(v)read()},{immediate:true})
</script>
