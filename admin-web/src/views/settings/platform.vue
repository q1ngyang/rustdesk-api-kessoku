<template>
  <section class="platform-page" v-loading="loading">

    <el-alert v-if="conflict" type="warning" :title="T('NewerValue')" :closable="false"/>
    <el-result v-if="failed" icon="warning" :title="T('LoadProblem')"><template #extra><el-button @click="load">{{ T('Refresh') }}</el-button></template></el-result>
    <div v-else-if="record" class="platform-grid" :class="{split:secondary.length>0}">
      <el-card shadow="never" class="main-card">
        <template #header><h3>{{T(current.title)}}</h3></template>
        <template v-for="f in primary" :key="f.key">
        <h4 v-if="sections[f.key]">{{T(sections[f.key])}}</h4>
        <SettingRow :min="0" :f="f" :source="source" :record="record" :draft="draft" :units="units" :option="option" :unit-labels="unitLabels" :change-unit="changeUnit"/>
        </template>
        <el-alert v-if="tab==='retention'" :title="T('RetentionZeroHelp')" :description="T('RetentionCleanupHelp')" :closable="false"/>
        <el-alert v-if="invalid" type="warning" :title="invalid" :closable="false">
          <el-button v-if="tab==='sessions' && draft.Limit>0 && over.length" text @click="fit">{{T('MatchLimit')}} · {{duration(draft.Limit)}}</el-button>
        </el-alert>
        <template v-if="tab==='deploy'">
          <div v-if="guided" class="setting-line"><b>{{T('GuidedMode')}}</b><a href="/_setup/" target="_blank" rel="noopener">{{T('GuidedTools')}} →</a></div>
          <h4>{{ T('SetupTitle') }}</h4><div class="setting-line"><b>{{T('IDServer')}}</b>{{record.address || '—'}}</div>
          <div class="setting-line"><b>{{T('BrowserSetup')}}</b>{{record.web_address || T('NoDataSource')}}</div>
          <div class="setting-line"><b>{{T('LogRotation')}}</b>{{T(record.file_logs?'ReadyCheck':'NoDataSource')}}</div>
          <div class="setting-line"><b>LDAP</b>{{T(record.deployment.LDAP?'OnState':'OffState')}}</div>

          <section id="certificates" ref="certificates">
          <h4>{{T('Renewal')}}</h4>
          <p>{{T('CertScope')}}</p>
          <div v-for="cert in record.deployment.Certificates" :key="cert.Instance+cert.CA" class="setting-line">
            <b>{{cert.Instance}} · {{cert.CA?'CA':'mTLS'}}</b>
            <el-tag :type="!cert.NotAfter || Date.parse(cert.NotAfter)-Date.now()<90*86400000?'warning':'success'">{{cert.NotAfter?T('ExpiresLabel')+' '+new Date(cert.NotAfter).toLocaleDateString(app.setting.lang):T('LoadProblem')}}</el-tag>
          </div>

          <p v-if="guided">{{T('GuidedCert')}}</p><template v-else>
          <p>{{T('RenewPlan')}}</p>
          <code>./maintain-control.sh renew</code>
          <p>{{T('RenewImpact')}}</p>
          <OperatorGuide topic="certificates"/></template>
          </section>
          <h4>{{T('DataGuide')}}</h4>
          <p>{{T(guided?'GuidedData':'DataHome')}}</p>
          <OperatorGuide v-if="!guided" topic="data"/>
        </template>
        <p v-if="tab==='connect'">{{T('ClientExportHelp')}}</p>
      </el-card>
      <aside>
        <el-card v-if="secondary.length" shadow="never">
          <template #header><h3>{{T(tab==='auth'?'LoginProtection':'LogRotation')}}</h3></template>
          <template v-for="f in secondary" :key="f.key"><SettingRow :min="0" :f="f" :source="source" :record="record" :draft="draft" :units="units" :option="option" :unit-labels="unitLabels" :change-unit="changeUnit"/></template>
        </el-card>
        <LinkedServices v-if="linkScope" :key="linkScope" :disabled="!!changes.length || saving" :scope="linkScope" :record="record" @updated="load"/>
        <el-card v-if="fields.length" shadow="never" class="current-values">
          <details :open="tab==='sessions'">
          <summary>{{T('SavedValues')}}</summary>
          <div class="summary" v-for="f in fields" :key="f.key"><span>{{T(f.label)}}<small v-if="!f.retention">{{T(source[f.key]===record.defaults[f.key]?'FromDeployment':'FromSite')}}</small></span><b>{{format(f,source[f.key])}}</b></div>
          <div class="summary" v-if="tab==='sessions'"><span>{{T('ActiveCount')}}</span><b>{{record.deployment.Sessions ?? '—'}}</b></div>
          <small v-if="tab==='sessions'">{{T('LoginImpact')}}</small>
          </details>
          <el-button text type="primary" @click="restore">{{T('RestoreDefault')}}</el-button>
        </el-card>
        <el-card v-if="tab==='sessions'" shadow="never">
          <el-button class="preset" @click="thirty">{{T('Login30')}}</el-button>
          <router-link to="/system/platform?view=connect">{{T('LinkTTL')}} · {{duration(draft.Connection)}} →</router-link>
        </el-card>
        <el-card v-if="tab==='auth'" shadow="never"><router-link to="/oauth">{{T('BasicSignIn')}} · OAuth →</router-link></el-card>
        <el-card v-if="tab==='deploy'" shadow="never"><OperatorGuide topic="write"/><router-link to="/system/server-control?view=config">{{T('Nav36')}} →</router-link><router-link to="/system/server-control?view=logs">{{T('Logs')}} →</router-link></el-card>
        <el-card v-if="tab==='connect'" shadow="never"><router-link to="/my/about">{{T('ConnectionServerInformation')}} →</router-link></el-card>
      </aside>
        <div v-if="fields.length" class="setting-actions" :class="{pending:changes.length}">
          <small v-if="changes.length" aria-live="polite">{{ T('PendingFields',{n:changes.length}) }}</small>
          <el-button text :disabled="!changes.length" @click="reset">{{T('RestoreValue')}}</el-button>
          <el-button type="primary" :disabled="!!invalid || !changes.length" @click="review=true">{{T('ReviewUpdate')}}</el-button>
        </div>

    </div>
    <el-dialog v-model="review" :title="T('ReviewUpdate')" width="min(500px,94vw)">
      <div class="summary" v-for="f in changes" :key="f.key"><span>{{T(f.label)}}</span><b>{{format(f,source[f.key])}} → {{format(f,draft[f.key])}}</b></div>
      <p v-if="tab==='sessions'">{{T('LoginImpact')}}</p>
      <p v-if="tab==='connect'">{{T('ClientExportHelp')}}</p>
      <template #footer><el-button @click="review=false">{{T('Cancel')}}</el-button><el-button type="primary" :loading="saving" @click="save">{{T('Save')}}</el-button></template>
    </el-dialog>

  </section>
</template>
<script setup>
import OperatorGuide from '@/components/common/OperatorGuide.vue'
import {useRoute} from 'vue-router'
import {watchPostEffect} from 'vue'
import {nodeAddressOK} from '../server_control/fleet'
import {httpsOrigin} from '../server_control/install'
import SettingRow from './SettingRow.vue'
import LinkedServices from './LinkedServices.vue'
import {computed, onMounted, ref, watch} from 'vue'
import {ElMessage,ElMessageBox} from 'element-plus'
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import {useNavigation} from '@/layout/navigation'
import {useAppStore} from '@/store/app'
import {T} from '@/utils/i18n'
import {systemSettings,updateSystemSettings} from '@/api/config'
const {current}=useNavigation()
const route=useRoute()
const certificates=ref(null)
watchPostEffect(()=>{
 if(route.hash==='#certificates')certificates.value?.scrollIntoView({block:'center'})
})
const tab=computed(()=>current.value?.id || 'sessions')
const linkScope=computed(()=>({auth:'Directory',connect:'Client',deploy:'Centers'})[tab.value])
const retentionFields=[
  { key: 'user_token_retention_days', label: 'UserTokenRetention', help: 'UserTokenRetentionHelp' },
  { key: 'login_log_retention_days', label: 'LoginLogRetention', help: 'LoginLogRetentionHelp' },
  { key: 'audit_conn_retention_days', label: 'ConnectionLogRetention', help: 'ConnectionLogRetentionHelp' },
  { key: 'audit_file_retention_days', label: 'FileLogRetention', help: 'FileLogRetentionHelp' },
  { key: 'control_audit_retention_days', label: 'ControlAuditRetention', help: 'ControlAuditRetentionHelp' },
]
const sections={Password:'BasicSignIn',WebCaptcha:'LoginProtection',Factor:'TwoFactorAuthentication',LogLevel:'LogRotation',Personal:'Compatibility',ControlReadOnly:'ServerControl'}
const app=useAppStore()
const unitLabels={86400:'DayUnit',3600:'HourUnit',60:'MinuteUnit',1:'SecondUnit'}
const record=ref(null),draft=ref({}),units=ref({}),loading=ref(false),failed=ref(false),review=ref(false),saving=ref(false),conflict=ref(false)
const source=computed(()=>({...record.value,...record.value?.workspace}))
const field=(key,label,type='bool',hint)=>({key,label,type,hint})
const count=(key,label,min,max,hint)=>({key,label,min,max,type:'number',hint})
const fields=computed(()=>({
  sessions:[field('Limit','LoginCap','time','LoginCapHint'),field('Web','LoginWeb','time'),field('Client','LoginApp','time'),field('Default','ClientDefault','time')],
  auth:[field('Register','RegOpen','bool','RegChallenge'),field('Approval','RegApproval'),field('Password','PwdSwitch'),field('SSO','SsoSwitch'),
    field('WebCaptcha','WebChallenge','bool','WebChallengeHint'),count('Captcha','CaptchaLimit',-1,1000,'CaptchaHint'),count('Ban','BanLimit',1,1000,'BanHint'),field('Window','AttemptWindow','time'),field('Duration','BlockWindow','time'),
    field('Factor','TwoFactorAuthentication','bool',record.value?.deployment.FactorReady?'':'NoDataSource'),field('Issuer','AuthenticatorName','text'),field('Challenge','FactorWindow','time')],
  retention:[...retentionFields.map(f=>({...f,retention:true,hint:f.help})),{key:'LogLevel',label:'LogDefault',options:['debug','info','warn','error']},
    count('LogSize','LogSize',1,1024),count('LogCount','LogCount',1,100),count('LogDays','LogDays',1,3650),field('LogCompress','LogCompress'),field('LogLocal','LogLocal'),field('LogCaller','LogCaller')],
  connect:[field('ClientID','IDServer','text','ClientIDHelp'),field('ClientAPI','APIServer','text','ClientAPIHelp'),field('Connection','LinkTTL','time','LimitHint'),field('Personal','LegacyBook','bool','BookHint'),count('Legacy','LegacyOnline',0,360,'LegacyDefault')],
  deploy:[{key:'Language',label:'SiteLang',options:Object.keys(app.setting.langs)},count('ImageBytes','ImageLimit',1,1048576),
    field('ControlReadOnly','ControlOnly','bool',record.value?.defaults?.ControlReadOnly?'LockedControl':''),
    count('ControlTimeoutMS','ControlWait',1,30000),count('ControlBytes','ControlMax',1,4194304)],
}[tab.value] || []))
const secondary=computed(()=>fields.value.filter(f=>tab.value==='auth'?['WebCaptcha','Captcha','Ban','Window','Duration'].includes(f.key):tab.value==='retention'&&!f.retention))
const primary=computed(()=>fields.value.filter(f=>!secondary.value.includes(f)))
const option=v=>app.setting.langs[v]?.name || v
const best=v=>[86400,3600,60,1].find(n=>v%n===0)||1
const duration=v=>String(v/best(v))+' '+T(unitLabels[best(v)])
const format=(f,v)=> f.type==='time'?duration(v):f.type==='bool'?T(v?'OnState':'OffState'): f.key==='ImageBytes'?v/1024:option(v)
const changes=computed(()=>{
 const list=fields.value.filter(f=>source.value[f.key]!==draft.value[f.key])
 if(tab.value==='sessions'&&source.value.Connection!==draft.value.Connection)list.push(field('Connection','LinkTTL','time'))
 return list
})
const over=computed(()=>['Web','Client','Default',...(record.value?.web_enabled?['Connection']:[])].filter(k=>draft.value[k]>draft.value.Limit))
function fit(){for(const key of over.value)draft.value[key]=draft.value.Limit;setUnits()}
const invalid=computed(()=>{
 if(!record.value)return ''
 const d=draft.value
 const errors=fields.value.filter(f=>(f.type==='time'||f.type==='number'||f.retention)&&(!Number.isSafeInteger(d[f.key])||d[f.key]<(f.min??(f.retention?0:1))))
 if(errors.length)return errors.map(f=>T(f.label)).join(' · ')
 if(over.value.length)return T('LoginConflict')+' '+over.value.map(k=>T(({Client:'LoginApp',Web:'LoginWeb',Default:'ClientDefault',Connection:'LinkTTL'})[k])).join(' · ')
 if(changes.value.some(f=>f.key==='ClientID')&&(!nodeAddressOK(d.ClientID)||!/^([^:]+|\[[^\]]+\]):[0-9]+$/.test(d.ClientID)))return T('ClientIDHelp')
 if(changes.value.some(f=>f.key==='ClientAPI')&&!httpsOrigin(d.ClientAPI))return T('ClientAPIHelp')
 if(d.Factor&&!d.Issuer?.trim())return T('AuthenticatorName')
 if(d.Connection>3600)return T('LimitHint')
 if(d.Legacy>0 && d.Legacy<60)return T('LegacyDefault')
 if(d.Challenge<60||d.Challenge>600)return T('FactorWindow')+' · 1–10 '+T('MinuteUnit')
 if([d.Window,d.Duration].some(n=>n<60||n>86400))return T('AttemptWindow')+' · 1–1440 '+T('MinuteUnit')
 return ''
})
function changeUnit(k,n){draft.value[k]=draft.value[k]/units.value[k]*n;units.value[k]=n}
function setUnits(){for(const f of fields.value)if(f.type==='time')units.value[f.key]=best(draft.value[f.key])}
function reset(){review.value=false;conflict.value=false;draft.value={...source.value};setUnits()}
function restore(){reset();for(const f of fields.value)draft.value[f.key]=f.retention?0:record.value.defaults[f.key];setUnits()}
function thirty(){draft.value.Limit=draft.value.Client=30*86400;setUnits()}
async function load(){
 loading.value=true;failed.value=false
 try{record.value=(await systemSettings()).data;conflict.value=false;reset()}catch{failed.value=true}finally{loading.value=false}
}
async function save(){
 if(invalid.value||saving.value||!changes.value.length)return
 const body={revision:record.value.revision,workspace:{}}
 for(const f of changes.value)(f.retention?body:body.workspace)[f.key]=draft.value[f.key]
 saving.value=true
 try{
  await updateSystemSettings(body)
  await load()
  if(!failed.value) ElMessage.success(T('Saved'))
 }catch(e){
   review.value=false
   if(e.code===409){
     // Read the latest values, keeping the operator's unsaved fields for review.
     conflict.value=true
     const pending=Object.fromEntries(changes.value.map(f=>[f.key,draft.value[f.key]]))
     const response=await systemSettings().catch(()=>null)
     if(response){
       record.value=response.data
       draft.value={...source.value,...pending}
       setUnits()
     }
   }
 }finally{saving.value=false}
}
async function canLeave(){
 if(saving.value)return false
 if(!changes.value.length)return true
 return ElMessageBox.confirm(T('DiscardSettings'),{confirmButtonText:T('Confirm'),cancelButtonText:T('Cancel')}).then(()=>true,()=>false)
}
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate(canLeave)
watch(tab,reset)
const guided=ref(false)
onMounted(load)
watch(tab,async value=>{
 if(value!=='deploy'||location.protocol!=='https:')return
 try{
  const res=await fetch('/_setup/ready',{redirect:'error',credentials:'omit'})
  guided.value=res.ok&&await res.text()==='kessoku-https:'+location.hostname
 }catch{guided.value=false}
},{immediate:true})
</script>
<style scoped>
.platform-grid{display:grid;grid-template-columns:minmax(0,1.8fr) minmax(285px,1fr);gap:20px;align-items:start}
aside{display:grid;gap:18px;min-width:0}h3{margin:0}h2{margin-top:0}
.setting-line,.summary,.setting-actions{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;overflow-wrap:anywhere}
.setting-line,.summary{padding:14px 0;border-bottom:1px solid var(--border-subtle);font-size:14px}.summary{font-size:13px}
small,.summary span,p{color:var(--text-secondary);line-height:1.6}
small{display:block;margin-top:5px}
.preset{white-space:normal;width:100%;height:auto;line-height:1.5}
a{display:block;text-decoration:none;color:var(--primary);padding:12px 0}
.platform-page h4{border-top:6px solid var(--app-bg);padding:18px 20px 0;margin:14px -20px 0;font-size:16px}
.platform-grid .el-card{container-type:inline-size}
.platform-grid.split{grid-template-columns:minmax(0,1.45fr) minmax(340px,1fr)}
.setting-actions{grid-column:1/-1;background:var(--surface-1);padding:14px 19px;border-radius:14px;border:1px solid var(--border-subtle)}
.setting-actions.pending{position:sticky;bottom:8px;z-index:4;box-shadow:0 5px 20px rgb(30 60 130 / 12%)}
.current-values summary{margin-bottom:12px;cursor:pointer}
.platform-page .summary b{overflow-wrap:anywhere}
@media(max-width:990px){.platform-grid,.platform-grid.split{grid-template-columns:minmax(0,1fr)}.platform-grid:has(.link-card) aside{display:contents}.platform-grid aside :deep(.link-card){grid-row:1}}
@media(max-width:1000px){
  .setting-actions.pending{bottom:calc(76px + env(safe-area-inset-bottom))}
  .platform-page :deep(input){scroll-margin-bottom:195px}
}
@media(max-width:580px){
  .setting-actions{padding:10px;gap:6px}
  .setting-actions small{flex-basis:100%;margin:0}
  .setting-actions .el-button{flex:1;white-space:normal;line-height:1.45;min-width:0;height:auto;min-height:42px;margin:0;padding:7px}
}
</style>
