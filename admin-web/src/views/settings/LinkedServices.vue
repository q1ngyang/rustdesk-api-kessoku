<template>
  <article class="link-card">
    <header><span class="link-badge"><el-icon><Connection/></el-icon></span>
      <div><h3>{{ title }}</h3><small>{{ status }}</small></div>
    </header>
    <ul>
      <li v-for="[label,value] in overview" :key="label">
        <span>{{ label }}</span><strong>{{ value || '—' }}</strong>
      </li>
    </ul>
    <el-button class="open-links" plain type="primary" :disabled="disabled" @click="begin">{{ T('ConfigureLinks') }}<el-icon><ArrowRight/></el-icon></el-button>
    <small v-if="disabled">{{T('PendingSection')}}</small>
  </article>
  <el-dialog v-model="open" append-to-body destroy-on-close :title="title" :before-close="close"
    width="min(790px,95vw)" top="5vh" class="link-dialog" :close-on-click-modal="false">
    <section v-if="state" class="link-content" v-loading="busy">
      <div class="stages"><strong :class="{active:!review}">1 · {{T('Edit')}}</strong><span>›</span>
        <strong :class="{active:review}">2 · {{T('ReviewUpdate')}}</strong>
        <span>{{T('SavedValues')}}</span>
      </div>
      <template v-if="!review">
        <template v-if="scope==='Client'">
          <h4>{{ T('ConnectionServerInformation') }}</h4>
          <p>{{ T('RelayAutomatic') }}</p>
          <div class="link-fields">
            <label>{{ T('StaticRelay') }}<el-input v-model.trim="form.Relay" placeholder="relay.example.com:21117"/></label>
            <label>{{ T('Key') }} · Ed25519<el-input v-model.trim="form.Key" spellcheck="false"/></label>
          </div>
          <h4>{{ T('WebEntry') }}<el-switch :aria-label="T('WebEntry')" v-model="form.Mode" active-value="builtin" inactive-value="disabled"/></h4>
          <template v-if="form.Mode==='builtin'">
            <p>{{ T('OriginsHelp') }}</p>
            <div class="link-fields">
              <label>{{labels.PublicOrigin}}<el-input v-model.trim="form.PublicOrigin" placeholder="https://web.example.com"/></label>
              <label>{{labels.APIOrigin}}<el-input v-model.trim="form.APIOrigin" placeholder="https://api.example.com"/></label>
              <label class="span">{{labels.Rendezvous}}<el-input v-model.trim="form.Rendezvous" placeholder="wss://id.example.com/ws/id"/></label>
              <label class="span">{{labels.WebKey}}<el-input v-model.trim="form.WebKey" spellcheck="false">
                <template #append><el-button @click="form.WebKey=form.Key">{{T('UseNativeKey')}}</el-button></template>
              </el-input></label>
            </div>
            <h4>{{labels.Relays}}<el-button text type="primary" :disabled="maps.length>=64" @click="maps.push(['',''])">+ {{T('Add')}}</el-button></h4>
            <div v-for="(row,index) in maps" :key="index" class="map-line">
              <el-input v-model.trim="row[0]" :aria-label="T('RelayServer')" placeholder="relay.example.com:21117"/>
              <el-input v-model.trim="row[1]" :aria-label="labels.Relays" placeholder="wss://relay.example.com/ws/relay"/>
              <el-button :aria-label="T('Remove')" text :icon="Delete" @click="maps.splice(index,1)"/>
            </div>
          </template>
        </template>
        <template v-else-if="scope==='Directory'">
          <h4>{{title}}<el-switch v-model="form.Enable" :aria-label="title"/></h4>
          <p>{{T('DirectoryHelp')}}</p>
          <div class="link-fields">
            <label v-for="[key,example] in directory" :key="key">{{labels[key]}}
              <el-input v-model.trim="form[key]" :placeholder="example" autocomplete="off"/>
            </label>
            <label>{{T('BindPassword')}}<el-input v-model="secret" type="password" autocomplete="new-password" :placeholder="state.HasBind && !newTarget ? T('KeepSecret'):''"/></label>
          </div>
          <h4>{{T('DirectoryMap')}}</h4>
          <div class="link-fields">
            <label v-for="[key,example] in attrs" :key="key">{{labels['User.'+key]}}
              <el-input v-model.trim="form.User[key]" :placeholder="example" spellcheck="false"/>
            </label>
          </div>
          <h4>{{labels['User.Sync']}}<el-switch v-model="form.User.Sync" :aria-label="labels['User.Sync']"/></h4>
          <label v-if="form.Enable">{{T('DirectoryTest')}}<el-input v-model.trim="sample" :placeholder="T('Username')" autocomplete="off"/></label>
        </template>
        <template v-else>
          <p>{{T('CenterHelp')}}</p>
          <div class="center-row"><strong>{{T('Instance')}}</strong><strong>{{T('Enable')}}</strong><strong>{{T('Nav30')}}</strong></div>
          <div v-for="(mode,id) in form.Instances" :key="id" class="center-row">
            <span>{{ instanceName(id) }}</span>
            <el-switch v-model="mode.Enabled" :aria-label="instanceName(id)+' '+T('Enable')" @change="v=>{if(!v)mode.Fleet=false}"/>
            <el-switch v-model="mode.Fleet" :disabled="!mode.Enabled" :aria-label="instanceName(id)+' '+T('Nav30')"/>
          </div>
          <p v-if="!Object.keys(form.Instances).length">{{T('EmptyList')}}</p>
          <h4>{{labels.Hook}}<el-switch :aria-label="labels.Hook" v-model="form.Hook"/></h4>
          <label v-if="form.Hook">{{state.HookOrigin || 'HTTPS'}}<el-input v-model.trim="secret" type="password" autocomplete="new-password" :placeholder="state.HookOrigin?T('KeepSecret'):'https://…'"/></label>
        </template>
      </template>
      <template v-else>
        <h4>{{ T('ReviewUpdate') }} · {{title}}</h4>
        <p>{{ T(scope+'Impact') }}</p>
        <div v-for="([key,before,after],i) in difference" :key="i" class="diff">
          <span>{{key}}</span><del>{{before}}</del><b>→</b><strong>{{after}}</strong>
        </div>
        <p v-if="!difference.length">{{T('NoLinkChanges')}}</p>

        <div v-if="review.Sample" class="diff">{{sample}}<el-tag :type="review.Allowed?'success':'warning'">{{T(!review.Allowed?'Excluded':review.Admin?'Administrator':'OrdinaryUser')}}</el-tag></div>
      </template>
    </section>
    <el-alert v-if="error" type="error" role="alert" :title="error" :closable="false"/>
    <template #footer>
      <div class="link-actions" v-if="state">
        <template v-if="!review">
          <el-button text :disabled="busy" @click="check('Reset')">{{T('RestoreDefault')}}</el-button>
          <el-button v-if="state.CanUndo && state.Last===scope" text :disabled="busy" @click="check('Undo')">{{T('RestorePrevious')}}</el-button>
        </template>
        <span/>
        <el-button :disabled="busy" @click="review?back():close()">{{ T(review?'PreviousStep':'Cancel') }}</el-button>
        <el-button v-if="conflict" @click="begin">{{T('Refresh')}}</el-button>
        <el-button v-else-if="review" :loading="busy" :disabled="!difference.length && !pending?.Reset && !pending?.Undo" type="primary" @click="apply">{{T('ApplyLinks')}}</el-button>
        <el-button v-else type="primary" :loading="busy" @click="check()">{{T('CheckLinks')}}</el-button>
      </div>
    </template>
  </el-dialog>
</template>
<script setup>
import {computed,ref,watch} from 'vue'
import {ArrowRight,Connection,Delete} from '@element-plus/icons-vue'
import {ElMessage,ElMessageBox} from 'element-plus'
import {T} from '@/utils/i18n'
import {linkedServices,changeServices} from '@/api/config'
import {useAppStore} from '@/store/app'
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'

const props=defineProps({scope:String,record:Object,disabled:Boolean})
const emit=defineEmits(['updated'])
const app=useAppStore()
const title=computed(()=>T('Links'+props.scope))
const info=computed(()=>props.record.deployment)
const status=computed(()=>T(props.scope==='Directory'?(info.value.LDAP?'OnState':'OffState'):props.scope==='Client'?'ClientLinksHint':'CenterLinksHint'))
const instanceName=id=>info.value.Instances?.find(i=>i.id===id)?.name||id
const overview=computed(()=>{
 const d=info.value
 if(props.scope==='Client')return [[T('StaticRelay'),d.Relay],[T('WebEntry'),props.record.web_enabled?props.record.web_address:T('OffState')]]
 if(props.scope==='Centers')return (d.Instances||[]).map(i=>[i.name||i.id,T(i.enabled?i.available?'Available':'NotAvailable':'OffState')])
 return []
})
const directory=[['URL','ldaps://directory.example.com'],['BaseDN','dc=example,dc=com'],['BindDN','cn=reader,dc=example,dc=com']]
const attrs=[['BaseDn','ou=people,dc=example,dc=com'],['Filter','(objectClass=person)'],['Username','uid'],['Email','mail'],['FirstName','givenName'],['LastName','sn'],['EnableAttr','userAccountControl'],['EnableAttrValue','1'],['AdminGroup','cn=admins,dc=example,dc=com'],['AllowGroup','cn=staff,dc=example,dc=com']]
const labels=computed(()=>Object.fromEntries(Object.entries({
 Relay:'StaticRelay',Key:'Key',Mode:'WebEntry',PublicOrigin:'BrowserSetup',APIOrigin:'APIServer',Rendezvous:'IdWSS',Relays:'RelayWSS',WebKey:'WebKey',
 Enable:'Enable',URL:'DirectoryURL',BaseDN:'BaseDN',BindDN:'BindDN','User.BaseDn':'UsersDN','User.Filter':'Filter','User.Username':'Username','User.Email':'Email','User.FirstName':'GivenName','User.LastName':'FamilyName','User.EnableAttr':'EnabledAttr','User.EnableAttrValue':'EnabledValue','User.AdminGroup':'AdminGroupDN','User.AllowGroup':'AllowGroupDN','User.Sync':'DirectorySync',
 Hook:'AlertWebhook',Connection:'LinkTTL',Secret:'BindPassword',Sample:'DirectoryTest',Directory:'LinksDirectory',Instances:'LinksCenters',
}).map(([key,v])=>[key,T(v)])))
const state=ref(null),form=ref(null),maps=ref([]),sample=ref(''),secret=ref(''),review=ref(null),pending=ref(null)
const busy=ref(false),conflict=ref(false),error=ref(''),open=ref(false),original=ref('')
const newTarget=computed(()=>form.value?.URL!==state.value?.Directory.URL||form.value?.BindDN!==state.value?.Directory.BindDN)
const snapshot=()=>JSON.stringify([form.value,maps.value])
function back(){review.value=null;pending.value=null;error.value=''}
function clear(){back();secret.value='';sample.value='';open.value=false;form.value=null;state.value=null}
async function leave(){
 if(!open.value)return true
 if(busy.value)return false
 if((secret.value||snapshot()!==original.value)&&!await ElMessageBox.confirm(T('DiscardSettings'),{confirmButtonText:T('Confirm'),cancelButtonText:T('Cancel')}).then(()=>true,()=>false))return false
 clear()
 return true
}
async function close(){await leave()}
onBeforeRouteLeave(leave)
onBeforeRouteUpdate(leave)
watch(()=>props.scope,clear)
async function begin(){
 if(open.value&&!await leave())return
 busy.value=true
 try{
  const {data}=await linkedServices()
  state.value=data
  form.value=JSON.parse(JSON.stringify(data[props.scope]))
  maps.value=Object.entries(form.value.Relays||{})
  original.value=snapshot()
  conflict.value=false
  open.value=true
 }finally{busy.value=false}
}
function display(value){
 if(typeof value==='boolean')return T(value?'OnState':'OffState')
 if(value==='disabled'||value==='builtin')return T(value==='builtin'?'OnState':'OffState')
 return value||'—'
}
function flatten(group,key='',out={}){
 for(const [name,v] of Object.entries(group||{})){
  const k=key+name
  if(v&&typeof v==='object')flatten(v,k+'.',out)
  else if(k!=='Relays') out[k]=v
 }
 return out
}
function label(key){
 if(key.startsWith('Instances.')){
  const id=key.slice(10,key.lastIndexOf('.'))
  return instanceName(id)+' · '+T(key.endsWith('.Fleet')?'Nav30':'Enable')
 }
 return labels.value[key]||key.replace(/^Relays\./,'')
}
const difference=computed(()=>{
 if(!review.value)return []
 const a=flatten(state.value[props.scope]),b=flatten(review.value.Preview[props.scope])
 const rows=[...new Set([...Object.keys(a),...Object.keys(b)])].filter(k=>a[k]!==b[k]).map(k=>[label(k),display(a[k]),display(b[k])])
 if(pending.value?.Secret) rows.push([T(props.scope==='Directory'?'BindPassword':'AlertWebhook'),'••••',review.value.Preview.HookOrigin&&props.scope==='Centers'?review.value.Preview.HookOrigin:T('Update')])
 if(!rows.length&&(pending.value?.Reset||pending.value?.Undo))rows.push([title.value,T('EffectiveNow'),T(pending.value.Reset?'RestoreDefault':'RestorePrevious')])
 return rows
})
function report(e){
 conflict.value=e.code===409
 error.value=(e.field?label(e.field)+' · ':'')+T(conflict.value?'NewerValue':e.code===422?e.message:'OperationFailed')
}
async function check(action){
 if(busy.value)return
 back()
 let q={Scope:props.scope,Revision:state.value.Revision}
 if(action)q[action]=true
 else{
  q.Value=JSON.parse(JSON.stringify(form.value))
  if(props.scope==='Client'){
   if(maps.value.some(([k,v])=>!k||!v)||new Set(maps.value.map(([k])=>k)).size!==maps.value.length){
    error.value=T('RelayWSS')+' · '+T('LinkInvalid');return
   }
   if(maps.value.length||form.value.Relays)q.Value.Relays=Object.fromEntries(maps.value)
  }else{
   q.Secret=props.scope==='Centers'&&!form.value.Hook?'':secret.value
   q.Sample=sample.value
  }
 }
 busy.value=true
 try{
  const {data}=await changeServices(q)
  pending.value=q
  review.value=data
 }catch(e){report(e)}finally{busy.value=false}
}
async function apply(){
 if(!review.value||busy.value)return
 busy.value=true
 try{
  const {data}=await changeServices({...pending.value,Confirm:review.value.Token})
  const latest=(await linkedServices()).data
  if(latest.Applied!==pending.value.Revision+1||latest.Revision!==latest.Applied||latest.Generation!==data.Generation||JSON.stringify(latest[props.scope])!==JSON.stringify(data.Preview[props.scope]))throw {code:409}
  if(props.scope==='Client')await app.getAppConfig()
  clear()
  emit('updated')
  ElMessage.success(T('LinksApplied'))
 }catch(e){back();report(e)}finally{busy.value=false}
}
</script>
<style scoped>
.link-card{border:1px solid var(--border-subtle);border-radius:14px;background:var(--surface-1);padding:20px;min-width:0}
header,.link-actions,.stages,h4,li{display:flex;align-items:center;gap:12px}
.link-badge{background:var(--primary-soft);color:var(--primary);border-radius:10px;padding:10px;display:grid}
h3,h4,ul{margin:0;padding:0}
ul{margin-block:14px}
li,h4{justify-content:space-between;padding-block:12px;border-bottom:1px solid var(--border-subtle)}
li{font-size:13px;gap:15px;overflow-wrap:anywhere}
li strong{text-align:end}
li span,small,p,.stages{color:var(--text-secondary);line-height:1.6}
.open-links{width:100%;justify-content:space-between}
.link-content{max-height:61dvh;overflow:auto;padding:0 12px 12px 4px;overscroll-behavior:contain}
.stages{justify-content:flex-start;font-size:13px}
.stages .active,.diff strong{color:var(--primary)}
.stages span:last-child{margin-left:auto}
h4{font-size:16px;color:var(--text-primary);margin-bottom:14px}
.link-fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px;margin-bottom:18px}
label{display:grid;gap:7px;min-width:0;font-weight:500;line-height:1.4;overflow-wrap:anywhere}
.span{grid-column:1/-1}
.map-line,.diff,.center-row{display:grid;grid-template-columns:1fr 1.45fr auto;gap:10px;align-items:center;min-width:0;margin:8px 0}
.center-row{grid-template-columns:1fr 24% 24%;overflow-wrap:anywhere;border-bottom:1px solid var(--border-subtle);padding:8px 0}
.diff{grid-template-columns:minmax(0,.7fr) minmax(0,1fr) auto minmax(0,1fr);line-height:1.55;overflow-wrap:anywhere;padding:12px 0;border-bottom:1px solid var(--border-subtle)}
.diff del{color:var(--text-secondary)}.diff strong,.diff del{min-width:0;font-size:13px}
.link-actions{flex-wrap:wrap;gap:8px}
.link-actions>span{flex:1}
.link-actions .el-button{margin:0}
@media(max-width:690px){
 .link-content{max-height:54dvh;padding:0 3px 4px}
 .map-line,.link-fields{grid-template-columns:minmax(0,1fr)}
 .map-line{background:var(--surface-2);border-radius:12px;padding:10px}
 .map-line button{justify-self:end}
 .link-actions{justify-content:end}
 .link-actions>span{display:none}
 .stages span:last-child{display:none}
 .diff{grid-template-columns:1fr auto 1fr}
 .diff span{grid-column:1/-1}
}
</style>
