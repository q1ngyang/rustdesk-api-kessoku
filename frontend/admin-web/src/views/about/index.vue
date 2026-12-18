<template>
  <div class="about-page">
    <header class="page-heading"><div><h2>{{T('Nav14')}}</h2><p>{{T('Nav15')}}</p></div></header>
    <section id="client-connection" class="quick" v-loading="loading">
      <div>
        <h3>{{T('QuickSetup')}}</h3>
        <template v-if="connectionReady">
          <p>{{T('ConfigurationString')}}</p>
          <div class="copy-all">
            <code>{{connection.config_string}}</code>
            <el-button type="primary" :icon="CopyDocument" @click="copy(connection.config_string)">{{T('CopyConfig')}}</el-button>
          </div>
          <ol><li v-for="step in ['One','Two','Three']" :key="step">{{T('ClientConfigurationStep'+step)}}</li></ol>
        </template>
        <el-alert v-else-if="!loading" type="warning" :title="T('ClientConfigurationIncomplete')" :closable="false"/>
      </div>
      <button v-if="connectionReady" type="button" class="scan" @click="showGuide=true">
        <strong>{{T('ScanToConfigure')}} <el-icon><ZoomIn/></el-icon></strong>
        <QrcodeVue :value="connection.config_string" :size="190" level="M" render-as="svg" :margin="4"/>
      </button>
    </section>
    <section class="manual">
      <h3>{{T('ManualFields')}}</h3>
      <p>{{T('OfficialClientConfigurationRequiredDescription')}}</p>
      <dl>
        <div v-for="field in fields" :key="field.key">
          <dt>{{T(field.key)}}</dt>
          <dd v-if="field.auto"><el-tag type="info">{{T('UseAutomatic')}}</el-tag> {{T('RelayLeaveBlankHelp')}}</dd>
          <dd v-else><code>{{field.value||T('NotConfigured')}}</code><small v-if="field.key==='StaticRelay'">{{T('RelayAutomatic')}}</small></dd>
          <el-button v-if="field.value" :icon="CopyDocument" :aria-label="T('Copy')+' '+T(field.key)" :title="T('Copy')" text @click="copy(field.value)"/>
        </div>
      </dl>
    </section>
        <details :open="userStore.role==='super_admin' && relayCount>0 && relayCount<=8" id="deployment-versions" class="versions-section"><summary>{{ T('DeploymentVersions') }} <span v-if="info.instances?.length">{{ T('ServiceTotals',{centers:info.instances.length,relays:relayCount}) }}</span></summary>
      <div class="section-heading"><p>{{ T('DeploymentVersionsDescription') }}</p><el-button :loading="loading" @click="load">{{ T('Refresh') }}</el-button></div>
      <el-empty v-if="!loading && !(info.instances || []).length" :description="T('NoVisibleStarryInstances')"/>
      <el-card v-for="instance in info.instances || []" :key="instance.id" class="instance-card" shadow="never">
        <template #header><div class="instance-heading"><div><strong>{{ instance.name }}</strong><code>{{ instance.id }}</code></div><StatusValue :value="instance.available" :text="instance.available ? T('Available') : T('NotAvailable')"/></div></template>
        <el-descriptions :column="columns" border>
          <el-descriptions-item label="Starry">{{ instance.starry_version || '-' }}</el-descriptions-item>
          <el-descriptions-item :label="T('UpstreamVersion')">{{ instance.upstream_version || '-' }}</el-descriptions-item>
          <el-descriptions-item :label="T('ControlProtocol')">{{ instance.protocol_version || '-' }}</el-descriptions-item>
          <el-descriptions-item v-if="instance.error" :label="T('State')"><StatusValue :value="instance.error"/></el-descriptions-item>
        </el-descriptions>
        <el-table size="small" v-if="instance.relays?.length" :data="instance.relays" class="relay-table">
          <el-table-column prop="id" :label="T('Relay')" min-width="220"><template #default="{row}"><b v-if="row.name">{{row.name}}</b> <span>{{row.id}}</span></template></el-table-column>
          <el-table-column :label="T('Version')" min-width="170"><template #default="{ row }"><span :title="row.last_seen ? T('FleetLastSeen')+' · '+new Date(row.last_seen).toLocaleString():''">{{ row.version === 'not_reported' ? T('VersionNotReported') : row.version }}</span></template></el-table-column>
          <el-table-column :label="T('ClientDesktop')" width="140"><template #default="{ row }"><StatusValue :value="row.native_state"/></template></el-table-column>
          <el-table-column label="WSS" width="140"><template #default="{ row }"><StatusValue :value="row.wss_state"/></template></el-table-column>
        </el-table>
      </el-card>
    </details>

    <details class="projects"><summary>{{T('About')}} · Kessoku {{info.kessoku?.version}} &amp; Starry</summary>
      <section class="project-grid">
      <article class="project-card">
        <DeploymentAsset variant="icon" width="46" :light-url="branding.brand_icon_light_url" :dark-url="branding.brand_icon_dark_url" alt=""/><div><small>KESSOKU</small><h3>RustDesk API Kessoku</h3><p>{{ T('KessokuProjectIntroduction') }}</p><a :href="info.kessoku?.github" target="_blank" rel="noopener noreferrer">GitHub ↗</a></div>
        <el-tag>{{ T('Version') }} {{ info.kessoku?.version || '-' }}</el-tag>
      </article>
      <article class="project-card project-card--starry">
        <StarryIcon :size="46"/><div><small>STARRY</small><h3>RustDesk Server Starry</h3><p>{{ T('StarryProjectIntroduction') }}</p><a :href="info.starry?.github" target="_blank" rel="noopener noreferrer">GitHub ↗</a></div>
      </article>
    </section>


    </details>
    <el-dialog v-model="showGuide" width="min(470px,94vw)" destroy-on-close :title="T('ScanToConfigure')">
      <div v-if="connectionReady" class="qr"><QrcodeVue :value="connection.config_string" :size="360" level="M" render-as="svg" :margin="4"/><p>{{T('ScanToConfigureDescription')}}</p></div>
    </el-dialog>
  </div>
</template>
<script setup>
import { computed, onMounted, ref } from 'vue'
import { CopyDocument, ZoomIn } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import QrcodeVue from 'qrcode.vue'
import { about } from '@/api/config'
import DeploymentAsset from '@/components/brand/DeploymentAsset.vue'
import StarryIcon from '@/components/brand/StarryIcon.vue'
import StatusValue from '@/components/common/StatusValue.vue'
import { useUserStore } from '@/store/user'
import { useAppStore } from '@/store/app'
import { T } from '@/utils/i18n'

const info = ref({ kessoku: {}, starry: {}, client_connection: {}, instances: [] })
const loading = ref(false)
const userStore = useUserStore()
const appStore = useAppStore()
const branding = computed(() => appStore.setting.branding)
const connection = computed(() => info.value.client_connection || {})
const connectionReady = computed(() => Boolean(connection.value.id_server && connection.value.api_server && connection.value.key && connection.value.config_string))
const relayCount=computed(()=>(info.value.instances || []).reduce((total,item)=>total+(item.relays?.length||0),0))
const columns = computed(() => appStore.setting.viewportWidth < 700 ? 1 : 3)
const showGuide = ref(false)
const fields=computed(()=>[
  {key:'IDServer',value:connection.value.id_server},
  {key:'APIServer',value:connection.value.api_server},
  {key:'RelayServer',auto:true},
  {key:'Key',value:connection.value.key},
  ...(info.value.manual_relay?[{key:'StaticRelay',value:info.value.manual_relay}]:[]),
])
const copy = async value => {
  if (!value) return
  try {
    await navigator.clipboard.writeText(value)
    ElMessage.success(T('CopySuccess'))
  } catch {
    const input = document.createElement('textarea')
    input.value = value
    input.setAttribute('readonly', '')
    input.style.position = 'fixed'
    input.style.opacity = '0'
    document.body.appendChild(input)
    input.select()
    let copied = false
    try { copied = document.execCommand('copy') } catch { copied = false } finally { input.remove() }
    copied ? ElMessage.success(T('CopySuccess')) : ElMessage.error(T('CopyFailed'))
  }
}
const load = async () => {
  loading.value = true
  try { info.value = (await about()).data || info.value } finally { loading.value = false }
}
onMounted(load)
</script>


<style scoped>
.about-page{display:grid;gap:16px;grid-template-columns:minmax(0,1fr);container-type:inline-size;overflow-wrap:anywhere}
.about-page>.page-heading{margin-bottom:0}
.quick,.manual,.versions-section,.projects{background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:16px;padding:clamp(16px,2vw,24px)}
.quick{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:24px;align-items:center}
h3,dl,p{margin:0}
h3{font-size:17px}
p,small,ol,dd{color:var(--text-secondary);line-height:1.65;font-size:14px}
p{margin:9px 0 14px}
code{font-size:13px;line-height:1.6;user-select:all;display:block;white-space:pre-wrap;overflow-wrap:anywhere;color:var(--text-primary)}
.copy-all{display:flex;gap:12px;align-items:center;flex-wrap:wrap}
.copy-all code{flex:1 1 310px;min-width:0;max-height:132px;overflow:auto;background:var(--primary-soft);padding:12px 16px;border-radius:10px}
ol{padding:0;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));list-style:none;gap:14px;counter-reset:step;margin:20px 0 0}
li{display:flex;align-items:baseline;gap:8px;counter-increment:step;font-size:13px}
li::before{content:counter(step);text-align:center;color:var(--primary);background:var(--primary-soft);border-radius:50%;font-weight:600;min-width:23px}
.scan{border:none;border-inline-start:1px solid var(--border-subtle);color:inherit;background:none;font-size:14px;display:grid;gap:12px;place-items:center;cursor:zoom-in;padding:4px 10px 4px 30px;max-width:246px}
.scan strong{display:flex;gap:10px;align-items:center}
.scan .el-icon{color:var(--primary);font-size:18px}
.scan svg,.qr svg{max-width:100%;height:auto;display:block;margin:auto;background:white;border-radius:6px}
dl>div{display:grid;grid-template-columns:minmax(150px,25%) minmax(0,1fr) 42px;gap:10px;align-items:center;min-height:50px;padding:7px 0;border-top:1px solid var(--border-subtle)}
dt{font-size:14px;font-weight:600}
dd{margin:0}
dl .el-button{font-size:17px;color:var(--primary)}
summary{font-size:15px;cursor:pointer;font-weight:600}
details[open] summary{margin-bottom:16px}
.versions-section{scroll-margin-top:84px}
.versions-section summary span{color:var(--text-secondary);font-size:13px;font-weight:400;margin-left:8px}
.section-heading,.instance-heading,.project-card{display:flex;flex-wrap:wrap;align-items:center;gap:10px;justify-content:space-between}
.project-grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,360px),1fr));gap:20px}
.project-card{align-items:start}
.project-card div{flex:1 1 180px}
.instance-card,.relay-table{margin-top:12px}
.qr{text-align:center}
@container(max-width:850px){ol{grid-template-columns:1fr;gap:9px}}
@container(max-width:610px){
 .quick{grid-template-columns:minmax(0,1fr);gap:20px}
 .scan{border:0;padding:12px 0 0;justify-self:center}
 dl>div{grid-template-columns:minmax(0,1fr) 42px}
 dl .el-button{grid-area:1/2/3}
 dd{grid-column:1}
 .copy-all .el-button{width:100%}
}
</style>
