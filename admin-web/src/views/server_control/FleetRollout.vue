<template>
  <el-card shadow="never">
    <h3>{{T('WorkerUpgrade')}}</h3>
    <p>{{T('WorkerWatchtower')}}</p>
    <details><summary>{{T('WorkerPrerequisites')}}</summary><p>{{T('WorkerFiles')}}</p><p>{{T('ApprovedManifest')}}</p><p>{{T('ImageUpdates')}}</p></details>
    <template v-if="job">
      <div class="row">
        <el-tag :type="colors[job.state]">{{ states[job.state] || job.state }}</el-tag>
        <b>{{ job.version }}</b>
        <small>{{ job.id }}</small>
      </div>
      <el-progress :percentage="Math.round(100 * done / job.nodes.length)" :status="job.state === 'failed' ? 'exception' : job.state === 'succeeded' ? 'success' : undefined"/>
      <p>{{ T('FleetCompleted') }} {{ done }}/{{ job.nodes.length }}　
        <template v-if="current">
          {{ current.name }} · {{ current.address }} · {{ phases[job.phase] || job.phase }}
          <template v-if="job.phase === 'empty'"> · {{ T('FleetRemainingSessions') }} {{ current.sample?.sessions ?? '—' }}</template>
        </template>
      </p>
      <div class="row">
        <el-button v-for="(id,i) in job.nodes" :key="id" plain size="small" :disabled="!byId.has(id)"
                   :type="i < done ? 'success' : i === job.index ? 'primary' : ''" @click="emit('inspect',byId.get(id))">
          {{ i+1 }} · {{ byId.get(id)?.name || id }}
        </el-button>
      </div>
      <el-alert v-if="['failed','cancelled'].includes(job.state)" type="warning" :closable="false"
                :title="job.reason || states[job.state]"
                :description="failureHint"/>
      <el-button v-if="running" plain type="danger" :disabled="busy" @click="review(true)">{{ T('FleetCancelRemainingSteps') }}</el-button>
    </template>
    <template v-if="!running">
      <h4>{{ T('FleetSelectRolloutTargets') }}</h4>
      <p>{{ T('FleetChooseOnlineActiveNodesWithDrainAnd') }}</p>
      <label class="version">{{T('FleetTargetVersion')}}<el-input v-model.trim="version" :aria-label="T('FleetTargetVersion')" placeholder="1.1.16-patch-v1.4.0" maxlength="40"/></label>
      <el-checkbox-group v-model="picked">
        <el-checkbox v-for="n in fleet.nodes.filter(n => n.state === 'active')" :key="n.id" :value="n.id" :disabled="!canRoll(n,now) && !picked.includes(n.id)">
          <span class="target"><b>{{ n.name }}</b><span>{{n.address}}</span><code>{{n.version||'—'}}</code>
            <small v-if="n.sample?.software?.upgrade_backend==='external_image'">{{ T('WorkerExternal') }}</small>
            <small v-else-if="canRoll(n,now) && !n.sample?.software">{{ T('WorkerLegacy') }}</small>
            <small v-else-if="!canRoll(n,now)">{{ T(!spareReady(n,now)?'RollNotReady':n.maintenance_until||n.command?.state==='pending'?'RollBusy':'RollPermissions') }}</small>
          </span>
        </el-checkbox>
      </el-checkbox-group>
      <p v-if="!fleet.nodes.some(n => canRoll(n,now))">{{ T('FleetNoEligibleNodes') }}</p>
      <p v-else-if="fleet.nodes.filter(n => spareReady(n,now)).length < 2">{{ T('FleetKeepAnotherOnlineRelayAvailableToAccept') }}</p>
      <p v-else-if="picked.length">{{ picked.map(id => byId.get(id)?.name || id).join(' → ') }}</p>
      <div class="row">
        <el-button :disabled="!picked.length" @click="picked = []">{{ T('FleetClear') }}</el-button>
        <el-button type="primary" :disabled="locked || !valid" @click="review(false)">{{ T('FleetReviewRollout') }} · {{ picked.length }}</el-button>
      </div>
    </template>
    <el-dialog v-if="plan" :model-value="true" width="min(550px,95vw)" :title="plan.cancel ? T('FleetCancelRemainingSteps') : T('FleetConfirmRollingUpgrade')" @close="plan = null">
      <b>{{ instance }} · {{ plan.version || job?.version }}</b>
      <ol v-if="plan.nodes">
        <li v-for="id in plan.nodes" :key="id">{{ byId.get(id)?.name }} · {{ byId.get(id)?.address }} · {{ byId.get(id)?.version }}</li>
      </ol>
      <el-alert type="warning" :closable="false" :title="plan.cancel
        ? T('FleetAlreadyIssuedCommandsMayStillRunCheck')
        : T('FleetServiceMayBeInterruptedConfirmSpareCapacity')"/>
      <p v-if="!currentPlan">{{ T('FleetInventoryOrNodeStateChangedReviewAgain') }}</p>
      <template #footer>
        <el-button @click="plan = null">{{ T('FleetBack') }}</el-button>
        <el-button type="danger" :disabled="!currentPlan" @click="submit">{{ plan.cancel ? T('FleetConfirmCancellation') : T('FleetStartRollingUpgrade') }}</el-button>
      </template>
    </el-dialog>
  </el-card>
</template>

<script setup>
import { T } from '@/utils/i18n'
import { computed, ref, watch } from 'vue'
import { canRoll, spareReady, validRollout } from './fleet.js'
const props = defineProps({ fleet:Object, instance:String, now:Number, busy:Boolean, locked:Boolean })
const emit = defineEmits(['apply','inspect'])
const picked = ref([])
const version = ref('')
const plan = ref(null)
const job = computed(() => props.fleet.rollout)
const running = computed(() => job.value?.state === 'running')
const byId = computed(() => new Map(props.fleet.nodes.map(n => [n.id,n])))
const done = computed(() => job.value.state === 'succeeded' ? job.value.nodes.length : job.value.phase === 'preflight' ? 0 : job.value.index)
const current = computed(() => job.value?.state !== 'succeeded' && byId.value.get(job.value.nodes[job.value.index]))
const valid = computed(() => validRollout(props.fleet.nodes,picked.value,version.value,props.now))
const currentPlan = computed(() => {
  if (!plan.value || props.busy || props.fleet.revision !== plan.value.revision) return false
  if (plan.value.cancel) return running.value && job.value?.id === plan.value.id
  return !props.locked && !running.value && validRollout(props.fleet.nodes,plan.value.nodes,plan.value.version,props.now)
})
const colors = {running:'primary',failed:'danger',cancelled:'warning',succeeded:'success'}
const states = computed(() => ({
  running:T('FleetRunning'), failed:T('FleetFailed88'), cancelled:T('FleetCancelled'), succeeded:T('FleetCompleted'),
}))
const failureHint = computed(() => {
  const { restored, reason, phase, state } = job.value
  if (restored) return T('WorkerRestored')
  if (reason === 'ADMISSION_UNCONFIRMED') return T('AdmissionUnavailable')
  if (reason === 'NO_OTHER_ONLINE_RELAY') return T('NoSpareHint')
  if (state === 'failed' && ['preflight','upgrade_check'].includes(phase)) return T('CheckPackageHint')
  return T('FleetInspectTheLastNodeSVersionDrain')
})
const phases = computed(() => ({
  preflight:T('BatchPreflight'), upgrade_check:T('WorkerPreflight'), rollback:T('WorkerRollback'),
  waiting:T('FleetWaiting'), drain:T('FleetDraining174'), empty:T('FleetWaitingForZeroSessions'),
  upgrade:T('FleetUpgrading'), resume:T('FleetResuming'), verify:T('FleetVerifying'),
}))
function review (cancel) {
  plan.value = { revision: props.fleet.revision, ...(cancel
    ? { cancel:true, id:job.value.id }
    : { nodes:[...picked.value], version:version.value }) }
}
function submit () {
  if (!currentPlan.value) return
  const { revision, cancel, nodes, version } = plan.value
  emit('apply',revision,cancel ? { cancel:true } : { nodes,version })
  plan.value = null
}
watch(running, value => { if (value) picked.value = [] })
</script>

<style scoped>
summary{cursor:pointer;color:var(--el-color-primary);margin-block:10px}p{line-height:1.65}
.row { display:flex; flex-wrap:wrap; gap:10px; align-items:center; margin-block:12px; overflow-wrap:anywhere; }
p { color:var(--el-text-color-regular); margin-block:12px; }
.el-button { margin:0; }
.el-checkbox-group { margin:12px 0; display:grid; gap:6px; }
.el-checkbox { white-space:normal; height:auto; margin:0; max-width:100%; line-height:1.6; }
.el-checkbox :deep(.el-checkbox__label) { overflow-wrap:anywhere; min-width:0; }
.version{display:grid;gap:8px;max-width:400px;font-size:14px;font-weight:600}
.el-checkbox{padding:12px 16px;background:var(--surface-2);border:1px solid var(--border-subtle);border-radius:12px}
.el-checkbox.is-checked{background:var(--primary-soft);border-color:var(--primary)}
.el-checkbox :deep(.el-checkbox__label){flex:auto;min-width:0}
.target{display:flex;align-items:baseline;flex-wrap:wrap;gap:6px 16px;overflow-wrap:anywhere;color:var(--text-primary)}
.target span{color:var(--text-secondary)}
.target small{margin-left:auto;color:var(--text-secondary)}
@media(max-width:700px){.target{display:grid;gap:3px}.target small{margin:0}}
</style>
