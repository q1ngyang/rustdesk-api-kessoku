<template>
  <div class="operations">
    <div class="operation headings" aria-hidden="true">
      <span v-for="key in labels" :key="key">{{ T(key) }}</span>
    </div>
    <el-empty v-if="!entries.length" :image-size="66"/>
    <article v-for="row in entries" :key="row.target_type+'-'+row.id" class="operation">
      <span :data-label="T('ServerTime')">{{row.created_at}}</span>
      <span :data-label="T('Actor')">{{ row.actor_username || (row.actor_user_id ? T('PastAccount') + ' #' + row.actor_user_id : T('System')) }}</span>
      <span :data-label="T('SampleSource')">{{ sourceLabel(row.component) }}</span>
      <span :data-label="T('Action')" :title="row.action">{{ actionName(row.action) }}</span>
      <span :data-label="T('Instance')">{{ row.target_type==='peer'?T('Device')+' · '+(row.target_name||'#'+row.target_id):row.target_id==='*'?T('EveryInstance'):[row.target_id,row.target_name].filter(Boolean).join(' · ') }}</span>
      <span :data-label="T('Result')"><template v-if="row.result==='recorded'">{{T('EventRecorded')}}</template><template v-else-if="row.result==='warning'">{{T('EventWarning')}}</template><StatusValue v-else :value="row.result"/><small v-if="row.error_code">{{ row.error_code }}</small></span>
      <span :data-label="T('RequestID')" class="request">
        <button v-if="row.request_id" :title="T('Copy')+' · '+row.request_id" @click="copy(row.request_id)">
          <code>{{ row.request_id }}</code><el-icon :aria-label="T('Copy')"><CopyDocument/></el-icon>
        </button>
        <template v-else>—</template>
      </span>
    </article>
  </div>
</template>
<script setup>
import {actions} from './fleet.js'
import { auditActions } from './auditActions'
import { CopyDocument } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { T } from '@/utils/i18n'
import StatusValue from '@/components/common/StatusValue.vue'
defineProps({entries:{type:Array,required:true}})

const labels=['ServerTime','Actor','SampleSource','Action','Instance','Result','RequestID']
const sourceLabel=k=>({kessoku:'Kessoku',starry:'Starry',relay:'Relay'})[k]||'—'
function actionName(raw) {
  if(raw?.startsWith('fleet.')){
    const name=raw.slice(6).replace(/_(failed|confirmed)$/,'')
    const key=({...actions,create:'CodeIssued',paired:'NodePaired',sync_restored:'FleetCentreConfirmed',sync:'FleetAwaitingCentre',online:'FleetOnline',offline:'FleetOffline',activated:'NodeActivated',checks:'ViewChecks',geo:'RouteSaved',route_default:'Geo_auto_static',route_draft:'GeoDraftSaved',route_publish:'GeoPending',quota:'QuotaReached',expired:'Expired',rollout_rollback:'WorkerRollback',rollout_checked:'BatchPreflight',rollout_complete:'FleetCompleted',rollout_started:'WorkerUpgrade',rollout:'WorkerUpgrade',rollout_upgrade_check:'WorkerPreflight'})[name]||actions[name.replace(/^rollout_/,'')]
    return key?T(key):name.replaceAll('_',' ')
  }
  const label=auditActions.get(raw?.replace(/^server_control\./,''))
  return label?T(label):raw
}
async function copy(id) {
  try {
    await navigator.clipboard.writeText(id)
    ElMessage.success(T('CopySuccess'))
  } catch { ElMessage.warning(T('CopyFailed')) }
}
</script>
<style scoped>
.operations{container-type:inline-size;margin-block:12px;line-height:1.55}
.operation{display:grid;grid-template-columns:1.4fr 1fr .83fr 1.4fr 1.1fr .8fr 1.7fr;gap:15px;padding:14px 12px;border-bottom:1px solid var(--border-subtle);align-items:center}
.operation>span{min-width:0;overflow-wrap:anywhere}
.headings{background:var(--surface-2);color:var(--text-secondary);font-size:13px}
article:hover{background:var(--surface-2)}
small{display:block;color:var(--el-color-danger)}
button{background:none;border:0;display:flex;align-items:center;gap:8px;max-width:100%;min-height:36px;padding:0;color:var(--text-secondary);text-align:start;cursor:pointer}
button:hover,button i{color:var(--primary)}
code{font-size:12px;overflow-wrap:anywhere;user-select:all}
@container(max-width:875px){
  .headings{display:none}
  article.operation{grid-template-columns:1fr;gap:8px;padding:16px 0}
  article>span{display:grid;grid-template-columns:minmax(0,30%) minmax(0,1fr);gap:12px;align-items:center}
  article>span:before{content:attr(data-label);color:var(--text-secondary);font-size:12px}
  small{grid-column:2}
}
</style>
