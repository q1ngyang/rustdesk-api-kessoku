<template>
  <section class="install">
    <h3>{{T('FleetStartHBBROnTheRelayHost')}}</h3>
    <ol>
      <li>
        <b>{{T('APIOriginLabel')}}</b>
        <p>{{T('FleetVerifyThatHBBRCanReachThisAPI')}}</p>
        <el-input v-model="input" placeholder="https://api.example.com" aria-label="KESSOKU_URL"/>
        <p v-if="!origin" :class="{warn:input}">{{T('FleetEnterTheHTTPSOriginWithoutDashQuery')}} {{T('TemplateHint')}}</p>
      </li>
      <li>
        <b>{{T('InstallFiles')}}</b>
        <el-radio-group v-model="mode">
          <el-radio-button v-if="!node.wss_url" value="native">Docker</el-radio-button>
          <el-radio-button v-else value="nginx">Docker + Nginx</el-radio-button>
          <el-radio-button v-if="domain" value="caddy">Docker + Caddy</el-radio-button>
          <el-radio-button value="binary">{{T('FleetBinary')}}</el-radio-button>
        </el-radio-group>
        <template v-if="mode!=='binary'">
          <p>{{T('FleetSaveTheFilesInADedicatedFolder')}}</p>
          <p v-if="mode==='nginx'">{{T('FleetInstallTheLocationInTheExistingHTTPS')}}</p>
          <p v-if="mode==='caddy'">{{T('FleetPointTheDomainAtThisNodeAnd')}}</p>
        </template>
        <template v-else>
          <p>{{T('FleetForDirectLaunchPlaceHbbrAndPrivate')}}</p>
          <p v-if="!node.address.endsWith(':21117')">{{T('FleetMapTheAdvertisedPortToLocalTCP')}}</p>
          <p v-if="node.wss_url">{{T('FleetProxyWsRelayToLocal21119And')}}</p>
        </template>
        <aside v-if="node.features?.includes('upgrade')" class="worker">
          <b>{{T('WorkerUpgrade')}}</b>
          <p>{{T('WorkerFiles')}}</p>
          <pre>./approved/
  approved.json
  hbbr-1.1.16-patch-v1.4.0</pre>
          <p>{{T('ApprovedManifest')}}</p>
          <pre v-pre>{"1.1.16-patch-v1.4.0":"&lt;SHA-256&gt;"}</pre>
          <p>{{T(mode==='binary'?'UnitPackage':'WorkerWatchtower')}}</p>
        </aside>
        <p v-else-if="mode!=='binary'">{{T('ImageUpdates')}}</p>
        <p v-if="guarded" class="worker">{{T('GuardedImage')}}</p>
        <p class="warn" v-if="!files.length">{{T('FleetCheckTheRelayAddressAndAPIOrigin')}}</p>
        <div v-for="file in files" :key="file.name" class="file">
          <a :download="file.name" :href="file.href">{{T('FleetDownload')}} {{file.name}}</a>
          <el-button link type="primary" @click="opened=opened===file.name?'':file.name">{{T(opened===file.name?'FleetHide':'ViewDetails')}}</el-button>
          <template v-if="opened===file.name">
            <pre>{{file.text}}</pre>
            <el-button @click="copy(file.text)">{{T('Copy')}}</el-button>
          </template>
        </div>
      </li>
      <li>
        <b>{{T('RunRelay')}}</b>
        <p v-if="node.generation>1" class="warn">{{T('RepairInstall')}}</p>
        <p>{{T('PairShell')}}</p>
        <details v-if="mode==='binary' && origin"><summary>{{T('GuideSteps')}} · Linux / systemd</summary><p>{{T('BinaryFresh')}}</p><pre>umask 077
install -d -m 0700 /etc/starry-relay
cat &gt; /etc/starry-relay/relay.env &lt;&lt;'ENV'
KESSOKU_URL={{origin}}
{{unitEnv}}
ENV
{{binaryGuide}}</pre></details>
        <pre>{{pair}}</pre>
        <el-button @click="copy(pair)">{{T('Copy')}}</el-button>
        <template v-if="command">
          <pre>{{command}}</pre>
          <el-button @click="copy(command)">{{T('FleetCopyLaunchCommand')}}</el-button>
        </template>
        <p v-else class="warn">{{T('FleetEnterTheHTTPSOriginWithoutDashQuery')}}</p>
      </li>
      <li>
        <b>{{T('ViewChecks')}}</b>
        <pre v-if="mode!=='binary'">docker compose logs --tail 80 hbbr</pre>
        <p>{{T('FleetReviewFailedChecksAndPairAgain')}} {{T('FleetAfterActivationAndIdentityPersistenceEmptyThe')}}</p>
        <pre>: &gt; pair.code</pre><pre v-if="mode==='binary'">: &gt; /etc/starry-relay/pair.code</pre>
      </li>
    </ol>
  </section>
</template>
<script setup>
import { T } from '@/utils/i18n'
import { computed, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { onMounted, onBeforeUnmount, watch } from 'vue'
import { about } from '@/api/config'
const binaryGuide = "install -m 0755 hbbr /usr/local/bin/hbbr\nread -rsp 'pair.code: ' code && printf '%s\\n' \"$code\" > /etc/starry-relay/pair.code\nunset code\ninstall -m 0644 starry-relay.service /etc/systemd/system/\ninstall -m 0644 journald@starry-relay.conf /etc/systemd/\nsystemctl daemon-reload\nsystemctl enable --now starry-relay\nsystemctl status starry-relay"
import compose from '../../../../examples/managed-relay/compose.yaml?raw'
import caddy from '../../../../examples/managed-relay/Caddyfile?raw'
import nginx from '../../../../examples/managed-relay/nginx.conf.example?raw'
import service from '../../../../examples/managed-relay/starry-relay.service?raw'
import journal from '../../../../examples/managed-relay/journald@starry-relay.conf?raw'
import guardGuide from '../../../../examples/managed-relay/WATCHTOWER.md?raw'
import guard from '../../../../examples/managed-relay/guarded-update.py?raw'
import overlay from '../../../../examples/managed-relay/compose.watchtower.yaml?raw'
import { caddyDomain, localAccess, httpsOrigin, renderCompose, runCommand, workerEnvironment } from './install.js'
const props = defineProps({ node: Object })
const mode = ref(props.node.wss_url ? 'nginx' : 'native')
const input = ref('')
onMounted(async()=>{
  const data=(await about(true).catch(()=>null))?.data
  if(!input.value) input.value=httpsOrigin(data?.client_connection?.api_server) || httpsOrigin(window.location.origin)
})
const origin = computed(() => httpsOrigin(input.value))
const domain = computed(() => caddyDomain(props.node.wss_url))
const command = computed(() => runCommand(origin.value, mode.value, props.node))
const guarded=computed(()=>mode.value!=='binary' && props.node.features?.includes('drain') && !props.node.features.includes('upgrade'))
const unitEnv=computed(()=>Object.entries(workerEnvironment(props.node,'/opt/starry-relay/approved')).map(([k,v])=>k+'='+v).join('\n'))
const pair="umask 077\nread -rsp 'pair.code: ' code && printf '%s\\n' \"$code\" > pair.code\nunset code\nprintf '\\n'"
const opened=ref('')
const files=ref([])
function dispose(){
  for (const file of files.value) URL.revokeObjectURL(file.href)
}
watch([mode,origin,()=>props.node],()=>{
  dispose()
  opened.value=''
  const entries=[]
  if(mode.value==='binary') entries.push(['starry-relay.service',service],['journald@starry-relay.conf',journal])
  else{
    try{
      entries.push(['compose.yaml',renderCompose(compose,props.node,origin.value,mode.value,true)])
      let env='STARRY_IMAGE=\nKESSOKU_URL='+origin.value+'\n'
      if(guarded.value){
        env+='STARRY_NODE_ID='+props.node.id+'\nSTARRY_EXTERNAL_ALLOW='+localAccess(props.node)+'\n'
        entries.push(['WATCHTOWER.md',guardGuide],['compose.watchtower.yaml',overlay],['guarded-update.py',guard])
      }
      entries.push(['env.example',env])
      if(mode.value==='nginx')entries.push(['nginx.conf.example',nginx])
      if(mode.value==='caddy')entries.push(['Caddyfile',caddy])
    }catch{entries.length=0}
  }
  files.value=entries.map(([name,text])=>({name,text,href:URL.createObjectURL(new Blob([text],{type:'application/octet-stream'}))}))
},{immediate:true})
onBeforeUnmount(dispose)
async function copy(text){
  try { await navigator.clipboard.writeText(text); ElMessage.success(T('FleetCopied')) }
  catch { ElMessage.warning(T('FleetCopyTheCommandManually')) }
}
</script>
<style scoped>
.worker{padding:14px;border-radius:10px;background:var(--el-fill-color-light);overflow-wrap:anywhere}
ol{margin:0;padding:0;list-style:none;counter-reset:step}
li{position:relative;padding:0 0 20px 36px;line-height:1.6;counter-increment:step}
li:before{position:absolute;left:0;top:-2px;content:counter(step);width:26px;line-height:26px;text-align:center;border-radius:50%;background:var(--primary);color:var(--el-color-white);font-weight:600}
b{color:var(--text-primary);display:block}
p{margin:8px 0;line-height:1.65;color:var(--text-secondary)}
.warn{color:var(--el-color-danger)}
.el-radio-group{margin-top:10px;gap:6px}
.el-radio-group :deep(.el-radio-button__inner){white-space:normal;line-height:1.35;border:1px solid var(--border-subtle);border-radius:8px}
.file{display:flex;gap:8px;align-items:center;justify-content:space-between;flex-wrap:wrap;padding:9px 0;border-bottom:1px solid var(--border-subtle)}
a,summary{color:var(--primary);cursor:pointer;font-weight:600;text-decoration:none}
a:hover{text-decoration:underline}
pre{display:block;width:100%;max-height:260px;overflow:auto;padding:12px;margin:10px 0;user-select:all;white-space:pre-wrap;overflow-wrap:anywhere;background:var(--surface-2);border-radius:8px;font-size:13px}
.install .el-button{white-space:normal;line-height:1.5;height:auto;max-width:100%;min-height:32px}
</style>
