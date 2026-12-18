<template>
 <section class="routing">
  <el-skeleton v-if="discovering&&!cap" :rows="3" animated/>
  <template v-else>
   <el-alert v-if="discoveryError" :title="discoveryError" type="warning" :closable="false"><el-button @click="discover">{{T('Refresh')}}</el-button></el-alert>
   <div v-if="cap?.sync_enabled&&!fleet.routing" class="geo-switch">
    <div><strong>{{T('GeoTwoEnds')}}</strong><p>{{T('GeoUpgrade')}}</p></div>
    <el-button :disabled="dirty||legacyDirty||working" :type="v2?'default':'primary'" @click="previewV2=!previewV2">{{T(v2?'GeoLegacy':'GeoTry')}}</el-button>
   </div>
   <FleetGeo v-if="!v2" :fleet="fleet" :busy="busy||cap?.active_version===2" @save="(...args)=>emit('save',...args)" @dirty="v=>{legacyDirty=v;emit('dirty',v)}"/>
   <template v-else>
    <div class="geo-row">
     <h3>{{T('GeoTwoEnds')}}</h3>
     <el-tag :type="confirmed?'success':'info'">{{T(confirmed?'GeoActive':fleet.routing?'FleetAwaitingCentre':'GeoActiveDraft')}}</el-tag>
     <span v-if="dirty">{{T('DraftDirty')}}</span>
     <el-button :icon="Refresh" :loading="discovering" :aria-label="T('Refresh')" @click="discover"/>
    </div>
    <div class="geo-dbs">
     <span v-for="(v,k) in cap?.databases" :key="k" :class="{missing:v!=='ready'}">{{k==='asn'?'ASN':T(k==='city'?'City':'Country')}} · {{why(v)}}</span>
     <span>{{T('GeoSources')}} · {{cap?.quality_sources?.map(why).join(' / ')||'—'}}</span>
    </div>
    <el-alert v-if="cap?.active_version===2 && fleet.routing && cap.revision>fleet.revision" :title="T('NewerValue')" type="warning" :closable="false"/>
    <el-alert v-if="outdated" type="warning" :closable="false" :title="T('FleetTheInventoryChangedReloadBeforeEditing')"/>
    <el-alert v-for="w in fleet.route_warnings" :key="w" type="warning" :closable="false" :title="why(w)"/>
    <div class="geo-nav" role="group" :aria-label="T('FleetGEORouting')">
     <button type="button" v-for="t in tabs" :key="t[0]" :aria-pressed="tab===t[0]" @click="tab=t[0]"><el-icon><component :is="t[2]"/></el-icon>{{T(t[1])}}</button>
    </div>
    <fieldset :disabled="working" class="geo-panel" @focusin="focusSearch">
     <template v-if="tab==='rules'">
      <div class="geo-default">
       <div class="grow"><b>{{T('GeoDefault')}}</b><p>{{T('GeoAutoHint')}}</p></div>
       <el-button :icon="Location" @click="policy.default='auto_static'">{{T('GeoUseDefault')}}</el-button>
       <el-select v-model="policy.default" :aria-label="T('GeoDefault')"><el-option v-for="k in fallback" :key="k" :value="k" :label="T('Geo_'+k)"/></el-select>
      </div>
      <p v-if="['auto','auto_static'].includes(policy.default)">{{T('GeoWeightHelp')}} <el-button link type="primary" @click="tab='sites'">{{T('GeoSites')}} →</el-button></p>
      <details class="shortcut">
       <summary>{{T('GeoBridge')}}</summary>
       <p>{{T('GeoBridgeHelp')}}</p>
       <div class="geo-row">
        <el-select v-for="(label,i) in ['Controller','ControlledDevice']" :key="label" v-model="bridge.ends[i]" filterable :aria-label="T(label)" :placeholder="T(label)">
         <el-option v-for="c in ctx.countries" :key="c.value" :label="c.label" :value="c.value"/>
        </el-select>
        <el-select multiple filterable v-model="bridge.nodes" :aria-label="T('GeoSelectNodes')" :placeholder="T('GeoSelectNodes')">
         <el-option v-for="n in ctx.nodes" :key="n.id" :value="n.id" :label="n.name"/>
        </el-select>
        <el-button :disabled="!bridge.ends[0]||!bridge.ends[1]||!bridge.nodes.length||policy.rules.length>=128" @click="addBridge">{{T('AddRule')}}</el-button>
       </div>
      </details>
      <el-alert v-if="!fleet.routing&&fleet.geo?.length" :closable="false" type="warning" :title="T('GeoMigration')">
       <p v-for="r in fleet.geo" :key="r.name">{{r.name}} · {{r.countries?.join(', ')||T('GeoDefault')}} → {{r.nodes.map(id=>ctx.names[id]||id).join(' / ')}}</p>
       <el-button @click="convert">{{T('GeoConvert')}}</el-button>
      </el-alert>
      <div class="geo-row">
       <h4>{{T('OrderRules')}} · {{policy.rules.length}}</h4>
       <el-button :icon="Plus" type="primary" plain :disabled="policy.rules.length>=128" @click="addRule">{{T('AddRule')}}</el-button>
      </div>
      <p>{{T('GeoOrderHint')}}</p>
      <el-alert v-for="(w,i) in warnings" :key="i" :closable="false" type="warning" :title="T('Rule')+' '+w[1]+' · '+T(w[0])+(w[2]?' #'+w[2]:'')"/>
      <article v-for="(r,i) in policy.rules" :key="r.id+'-'+i" class="geo-rule" :class="{open:opened===i}">
       <div class="geo-rule-row">
        <button type="button" :aria-expanded="opened===i" @click="opened=opened===i?-1:i">
         <b>{{i+1}} · {{r.name}}</b><span>{{sideLabel(r.controller)}} {{r.direction==='forward'?'→':'⇄'}} {{sideLabel(r.target)}}</span>
         <small>{{r.groups.map(g=>g.nodes.map(n=>ctx.names[n]||'—').join(' / ')||'—').join(' → ')}}</small>
        </button>
        <div class="geo-actions">
         <el-button :icon="ArrowUp" :aria-label="T('MoveUp')" :disabled="!i" @click="reorder(i,-1)"/>
         <el-button :icon="ArrowDown" :aria-label="T('MoveDown')" :disabled="i===policy.rules.length-1" @click="reorder(i,1)"/>
         <el-button :icon="EditPen" :aria-label="T('Edit')" @click="opened=opened===i?-1:i"/>
         <el-button :icon="Delete" :aria-label="T('Delete')" @click="removeRule(i)"/>
        </div>
       </div>
       <GeoRule v-if="opened===i" :rule="r"/>
      </article>
      <details :open="policy.forbid.length>0" class="geo-blocks">
       <summary>{{T('GeoForbidden')}} · {{policy.forbid.length}}</summary>
       <p>{{T('GeoForbidHint')}}</p>
       <div v-for="(ban,i) in policy.forbid" :key="i" class="geo-group">
        <div class="geo-row">
         <b>{{T(ban.nodes?'Nav30':'GeoSites')}}</b>
         <el-select v-if="ban.nodes" class="grow" v-model="ban.nodes" multiple filterable :placeholder="T('GeoSelectNodes')">
          <el-option v-for="n in ctx.nodes" :key="n.id" :label="n.name" :value="n.id"/>
         </el-select>
         <el-button :icon="Delete" :aria-label="T('Delete')" @click="policy.forbid.splice(i,1)"/>
        </div>
        <GeoFields v-if="ban.site" kind="ban" :data="ban.site" @change="ban.site=$event"/>
       </div>
       <div class="geo-row">
        <el-button :icon="Plus" @click="policy.forbid.push({nodes:[]})">{{T('Nav30')}}</el-button>
        <el-button :icon="Plus" @click="policy.forbid.push({site:{}})">{{T('GeoSites')}}</el-button>
       </div>
      </details>
     </template>
     <GeoCatalog v-else-if="tab==='sites'" :model="draft"/>
     <GeoInspector v-else :draft="draft" :revision="base" :history="tab==='history'" :applied="confirmed"/>
    </fieldset>
    <div class="geo-foot" v-if="tab!=='history'">
     <el-alert v-if="problem" :title="problem" type="error" :closable="false"/>
     <el-alert v-else-if="verified" type="success" :closable="false" :title="verified"/>
     <el-alert v-else-if="issues.length" type="warning" :closable="false" :title="T('GeoCheck')+' · '+issues.map(fieldPath).join(' · ')"/>
     <div class="geo-row">
      <el-button v-if="dirty||outdated" @click="reset" :disabled="working">{{T('DiscardAndReload')}}</el-button>
      <el-button v-if="dirty" @click="submit('draft')" :disabled="blocked||!dirty">{{T('GeoSaveDraft')}}</el-button>
      <el-button @click="submit('validate')" :disabled="blocked||!canEdit">{{T('Validate')}}</el-button>
      <el-button type="primary" :loading="working" :disabled="blocked||!canEdit||issues.length>0||unchanged" @click="submit('apply')">{{T('GeoApply')}}</el-button>
     </div>
     <div class="geo-row">
      <el-button v-if="fleet.routing_draft" link type="primary" :disabled="working" @click="restore(fleet.routing_draft)">{{T('GeoRestore')}}</el-button>
      <el-button v-if="fleet.previous_routing" link :disabled="working" @click="restore(fleet.previous_routing)">{{T('GeoPrevious')}}</el-button>
      <el-button link @click="download">{{T('Export')}}</el-button>
      <el-button link :disabled="working" @click="file.click()">{{T('Import')}}</el-button>
      <input ref="file" type="file" hidden accept=".json" @change="upload"/>
     </div>
    </div>
   </template>
  </template>
 </section>
</template>
<script setup>
import {computed,markRaw,provide,reactive,ref,watch} from 'vue'
import {ElMessageBox,ElMessage} from 'element-plus'
import {ArrowUp,ArrowDown,Plus,Delete,EditPen,Location,Guide,Refresh,Monitor,Clock} from '@element-plus/icons-vue'
import {T} from '@/utils/i18n'
import {useAppStore} from '@/store/app'
import {getGeoV2,postGeoV2,importGeoV2} from '@/api/fleet'
import {areaOptions} from './routePolicy'
import {regionOptions} from './regionOptions'
import {move} from './fleet'
import {geoError,why,fieldPath} from './geoLabels'
import {copy,keyOf,emptyRoute,initialRoute,fromV1,newRule,routingWarnings,routeProblems,diffRoute,codes,starterCities,fallback} from './geoV2'
import GeoFields from './GeoFields.vue'
import GeoCatalog from './GeoCatalog.vue'
import GeoInspector from './GeoInspector.vue'
import GeoRule from './GeoRule.vue'
import FleetGeo from './FleetGeo.vue'

// Pointer clicks on the padding of a filterable Element Plus select can
// leave focus on its non-editable wrapper, swallowing the first keystroke.
function focusSearch(event){
 const el=event.target
 if(el.matches('.el-select__wrapper.is-filterable'))el.querySelector('input:not([disabled]):not([readonly])')?.focus({preventScroll:true})
}
const props=defineProps({fleet:Object,busy:Boolean,instance:String,active:Boolean,synced:Boolean})
const emit=defineEmits(['dirty','save','updated','running'])
const app=useAppStore()
const cap=ref(null),discovering=ref(false),discoveryError=ref('')
const previewV2=ref(false),legacyDirty=ref(false)
const v2=computed(()=>!!props.fleet.routing||previewV2.value||cap.value?.active_version===2)
const confirmed=computed(()=>props.fleet.v2_confirmed&&props.synced)
const canEdit=computed(()=>cap.value?.sync_enabled&&(!cap.value.active_version||cap.value.active_version===1||!!props.fleet.routing))
const tabs=[['rules','Rules',Guide],['sites','GeoSites',Location],['simulate','GeoPreview',Monitor],['history','GeoRecent',Clock]]
const tab=ref('rules'),draft=ref(emptyRoute()),base=ref(0),baseline=ref(''),file=ref()
const policy=computed(()=>draft.value.policy)
const opened=ref(-1),working=ref(false),verified=ref(''),problem=ref('')
const dirty=computed(()=>v2.value&&keyOf(draft.value)!==baseline.value)
const unchanged=computed(()=>!!props.fleet.routing&&confirmed.value&&!diffRoute(props.fleet.routing,draft.value).length)
const outdated=computed(()=>props.fleet.revision!==base.value)
const blocked=computed(()=>props.busy||working.value||outdated.value||cap.value?.revision>props.fleet.revision)
const ctx=reactive({
 instance:computed(()=>props.instance),
 countries:computed(()=>regionOptions(app.setting.lang).filter(c=>codes.includes(c.code)).map(c=>({...c,value:c.code}))),
 continents:computed(()=>areaOptions(T).map(a=>({label:a.label,value:a.key}))),
 nodes:computed(()=>props.fleet.nodes.filter(n=>n.state==='active')),
 names:computed(()=>Object.fromEntries(props.fleet.nodes.map(n=>[n.id,n.name]))),
 ruleNames:computed(()=>Object.fromEntries(policy.value.rules.map(r=>[r.id,r.name]))),
 providers:computed(()=>policy.value.providers),
 fields:computed(()=>cap.value?.fields||[]),
 strategies:computed(()=>({priority:T('FleetPriority'),weighted:T('FleetWeighted'),quality:T('FleetQuality')})),
 cities:markRaw(starterCities)
})
provide('geoV2',ctx)
const warnings=computed(()=>routingWarnings(draft.value))
const issues=computed(()=>routeProblems(draft.value,ctx.nodes))
function sideLabel(s){
 const labels=Object.values(s.include||{}).flat()
 return (labels.join(', ')||T('GeoAny'))+(s.exclude?' − '+Object.values(s.exclude).flat().join(', '):'')
}
function reload(fleet=props.fleet){
 draft.value=initialRoute(fleet)
 if(!fleet.routing&&!fleet.geo?.length)draft.value.policy.default='auto_static'
 base.value=fleet.revision
 baseline.value=keyOf(draft.value)
 opened.value=-1
}
const confirm=message=>ElMessageBox.confirm(message,T('GeoTwoEnds')+' · '+props.instance,{confirmButtonText:T('Confirm'),cancelButtonText:T('Cancel'),type:'warning'}).catch(()=>false)
async function reset(){
 if(!dirty.value||await confirm(T('DiscardDraft')))reload()
}
async function convert(){
 if(!dirty.value||await confirm(T('GeoMigration')))draft.value=fromV1(props.fleet)
}
async function removeRule(index){
 const rule=policy.value.rules[index]
 if(await confirm(T('GeoRemoveRule')+' '+rule.name)&&policy.value.rules[index]===rule){
  policy.value.rules.splice(index,1)
  opened.value=-1
 }
}
async function restore(doc){
 if(doc.revision!=null&&doc.revision!==base.value&&!await confirm(T('GeoDraftChanged')))return
 if(!dirty.value||await confirm(T('DiscardDraft'))){
  draft.value=copy({policy:doc.policy,sites:doc.sites})
  opened.value=-1;tab.value='rules'
 }
}
const bridge=reactive({ends:['',''],nodes:[]})
function addBridge(){
 const [left,right]=bridge.ends
 const r=newRule(left+' ↔ '+right+' · '+T('FleetQuality'))
 r.direction='bidirectional'
 r.controller.include={country:[left]}
 r.target.include={country:[right]}
 r.groups=[{strategy:'quality',nodes:[...bridge.nodes]}]
 r.on_empty=policy.value.default
 policy.value.rules.push(r)
 opened.value=policy.value.rules.length-1
 bridge.nodes=[]
}
function addRule(){
 policy.value.rules.push(newRule(T('Rule')+' '+(policy.value.rules.length+1)))
 opened.value=policy.value.rules.length-1
}
function reorder(i,dir){
 move(policy.value.rules,i,dir);opened.value=i+dir
}
async function discover(){
 if(discovering.value)return
 discovering.value=true;discoveryError.value=''
 try{
  cap.value=(await getGeoV2(props.instance,'capabilities')).data
  if(!cap.value.sync_enabled)discoveryError.value=T('GeoDisabled')
  else if(!props.fleet.routing&&!props.fleet.geo?.length&&!legacyDirty.value&&cap.value.versions?.includes(2))previewV2.value=true
  else if(cap.value.active_version===2&&!props.fleet.routing)discoveryError.value=T('NewerValue')
 }catch(e){
  cap.value=null
  discoveryError.value=e?.status===404?T(props.fleet.routing?'GeoLost':'GeoLegacyOnly'):geoError(e)
 }finally{discovering.value=false}
}
async function submit(op){
 if(blocked.value)return
 if(op==='apply'){
  const changes=diffRoute(props.fleet.routing||emptyRoute(),draft.value).map(k=>k.startsWith('#')||k.startsWith('−')?k:({providers:T('GeoProvider'),sites:T('GeoSites'),default:T('GeoDefault'),forbid:T('GeoForbidden')})[k])
  if(!await confirm([T('GeoCommitHint'),...(!props.fleet.routing&&props.fleet.geo?.length?[T('GeoMigration'),T('Geo_'+policy.value.default)]:[]),...changes].join(' · '))||blocked.value)return
 }
 working.value=true;problem.value='';verified.value=''
 try{
  const {data}=await postGeoV2(props.instance,op,{revision:base.value,...draft.value})
  if(op==='apply'){
   emit('updated',data)
   reload(data)
   if(data.sync_error||data.synced_revision!==data.revision)problem.value=why(data.sync_error)||T('FleetAwaitingCentre')
   else ElMessage.success(T('FleetCentreConfirmed'))
   discover()
  }else if(op==='draft'){
   baseline.value=keyOf(draft.value)
   ElMessage.success(T('Saved'))
   emit('updated')
  }else verified.value=[T('GeoChecked'),...data.warnings.map(why)].join(' · ')
 }catch(e){
   problem.value=geoError(e)
   if(op==='apply')emit('updated')
 }
 finally{working.value=false}
}
function download(){
 const link=document.createElement('a')
 link.href=URL.createObjectURL(new Blob([JSON.stringify(draft.value,null,2)],{type:'application/json'}))
 link.download='fleet-geo-v2.json';link.click();setTimeout(()=>URL.revokeObjectURL(link.href),1000)
}
async function upload(e){
 const input=e.target, f=input.files?.[0];input.value=''
 if(!f)return
 working.value=true
 try{
  if(f.size>1048576)throw new Error()
  const {data}=await importGeoV2(props.instance,base.value,await f.arrayBuffer())
  await restore(data)
 }catch(err){problem.value=geoError(err)}
 finally{working.value=false}
}
watch(()=>props.active,active=>{if(active)discover()},{immediate:true})
watch(()=>props.fleet.revision,()=>{if(!baseline.value||!dirty.value)reload()},{immediate:true})
watch(draft,()=>{problem.value='';verified.value=''},{deep:true})
watch(dirty,x=>emit('dirty',x))
watch(working,x=>emit('running',x),{flush:'sync'})
</script>
<style>
.routing{container-type:inline-size;min-width:0;color:var(--el-text-color-regular)}
.routing h3,.routing h4{color:var(--text-primary);display:flex;align-items:center;gap:8px;margin:12px 0;line-height:1.45;font-weight:650;overflow-wrap:anywhere}
.routing h3{font-size:18px}
.routing h4{font-size:15px}
.routing p,.routing small{color:var(--text-secondary);line-height:1.6;font-size:13px;margin:6px 0;overflow-wrap:anywhere}
.routing small{display:block}
.routing .geo-switch,.routing .geo-default,.routing .geo-row,.routing .geo-nav,.routing .geo-actions,.routing .geo-dbs{display:flex;align-items:center;gap:10px;flex-wrap:wrap;min-width:0}
.routing .geo-row{margin:12px 0}
.routing .geo-row h4,.routing .geo-row h3{flex:1 1 auto;margin:0}
.routing .geo-row>.el-select,.routing .geo-row>.geo-field,.routing .geo-row>.el-input{width:auto;flex:1 1 156px;min-width:0}
.routing .geo-row>.grow,.routing .grow{flex:3 1 250px;min-width:0}
.routing .geo-switch,.routing .geo-default{justify-content:space-between;padding:16px;border:1px solid var(--border-subtle);border-radius:12px;background:var(--primary-soft);margin:0 0 16px}
.routing .geo-switch>div{flex:1 1 245px}
.routing .geo-default .el-select{width:min(100%,260px)}
.routing .geo-dbs{font-size:13px;color:var(--text-secondary);margin:6px 0 16px}
.routing .geo-dbs .missing{color:var(--el-color-warning)}
.routing .geo-nav{border-bottom:1px solid var(--border-subtle);gap:2px;margin-bottom:18px}
.routing .geo-nav button,.routing .geo-rule-row>button:first-child,.routing .history button,.routing .node-priority button{font:inherit;cursor:pointer;background:none;color:inherit;border:none;min-width:0;text-align:start;word-break:normal;overflow-wrap:anywhere}
.routing .geo-nav button{display:flex;align-items:center;gap:7px;padding:10px 14px;border-bottom:3px solid transparent;font-size:14px}
.routing .geo-nav button[aria-pressed=true]{border-bottom-color:var(--primary);color:var(--primary);font-weight:650}
.routing .geo-panel{min-width:0;min-inline-size:0;padding:0;border:none;margin:0}
.routing .geo-panel:disabled{pointer-events:none;opacity:.74}
.routing .geo-panel .geo-field{display:grid;gap:6px;font-size:13px;min-width:0}
.routing .geo-side .el-radio-group{margin-block:0 10px}
.routing .geo-panel label.el-checkbox{gap:6px;display:inline-flex;height:auto;min-height:30px;white-space:normal}
.routing .geo-panel .el-checkbox__label{padding-left:0;font-size:13px}
.routing .geo-rule,.routing .geo-group,.routing .geo-outcome,.routing .geo-side{border:1px solid var(--border-subtle);padding:14px;border-radius:12px;margin:12px 0;min-width:0;overflow-wrap:anywhere}
.routing .geo-rule.open{border-color:var(--el-color-primary-light-5)}
.routing .geo-rule-row{display:flex;align-items:center;justify-content:space-between;gap:12px}
.routing .geo-rule-row>button:first-child{flex:1;display:grid;gap:5px;padding:0;line-height:1.5}
.routing .geo-rule-row>button:first-child span{font-size:14px}
.routing .geo-actions{gap:4px}
.routing .geo-actions .el-button{padding:7px}
.routing .el-button+.el-button{margin-inline-start:0}
.routing .geo-pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
.routing .geo-side{background:var(--surface-2);margin:0}
.routing .geo-side h4{margin-top:0}
.routing .geo-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,160px),1fr));gap:12px;margin:13px 0}
.routing .geo-panel .el-button{min-height:32px;height:auto;max-width:100%;white-space:normal;line-height:1.35}
.routing .geo-rule-row>button:first-child{display:grid}
.routing .geo-fields .el-select,.routing .geo-fields .el-input{width:100%;min-width:0}
.routing .geo-panel summary{cursor:pointer;color:var(--primary);font-size:14px;padding:10px 0}
.routing .geo-panel details{margin-block:10px;border-top:1px solid var(--border-subtle)}
.routing .geo-panel .geo-blocks summary{color:var(--text-primary);font-weight:600}
.routing .geo-panel .node-priority{padding:5px 8px;border-radius:6px;font-size:13px;background:var(--surface-2)}
.routing .geo-panel .node-priority button:disabled{opacity:.4;cursor:default}
.routing .geo-foot{border-top:1px solid var(--border-subtle);padding-top:10px;margin-top:8px}
.routing .geo-foot .geo-row{justify-content:flex-end}
.routing .geo-foot .el-button{max-width:100%;white-space:normal;min-height:32px;height:auto;line-height:1.35}
.routing .history{max-height:245px;overflow:auto;overflow-wrap:anywhere}
.routing .history-head{position:sticky;top:0;background:var(--surface-1);font-weight:600;z-index:1}
.routing .history-head,.routing .history button{width:100%;display:grid;grid-template-columns:1.3fr 1fr 1fr 1fr;gap:12px;padding:12px;border-bottom:1px solid var(--border-subtle);font-size:14px}
.routing .history button:hover,.routing .history button[aria-pressed=true]{background:var(--primary-soft);color:var(--primary)}
.routing .geo-candidate{padding:5px 0;border-top:1px solid var(--border-subtle);font-size:14px}
.routing .geo-candidate .geo-pair{font-size:13px;line-height:1.6}
.routing .geo-panel input[type=file]{max-width:100%}
@container(max-width:680px){
 .routing .geo-pair{grid-template-columns:1fr}
 .routing .history-head{display:none}
 .routing .geo-outcome .el-tag{height:auto;min-height:24px;max-width:100%;white-space:normal}
 .routing .geo-rule-row{align-items:flex-start;flex-direction:column}
 .routing .geo-nav,.routing .history button{display:grid;grid-template-columns:repeat(2,minmax(0,1fr))}
 .routing .geo-nav button{padding:9px 6px}
 .routing .geo-panel .geo-rule,.routing .geo-panel .geo-side,.routing .geo-group{padding:10px}
 .routing .geo-row>.el-select,.routing .geo-row>.geo-field{flex-basis:100%}
 .routing .geo-foot .geo-row{justify-content:start}
}
.shortcut{padding:12px;border:1px solid var(--el-border-color);border-radius:10px;margin:12px 0}.shortcut summary{cursor:pointer;font-weight:600}.shortcut .el-select{flex:1;min-width:min(175px,100%)}
</style>
