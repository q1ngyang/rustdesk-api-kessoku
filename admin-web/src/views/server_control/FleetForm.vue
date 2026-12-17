<template>
  <el-dialog class="node-form-dialog" :model-value="true" :title="title" width="min(600px, 94vw)" top="5vh" :close-on-click-modal="false" :show-close="!busy" :close-on-press-escape="!busy" @close="emit('close')">
    <section v-if="receipt" class="ticket">
      <el-alert :closable="false" type="warning" :title="T('FleetShownOnceSaveToAPrivateFile')"/>
      <b>{{ receipt.node.name }} · {{ receipt.node.address }}</b>
      <template v-if="remaining && receipt.code">
        <div class="pair"><code>{{ receipt.code }}</code><el-button @click="copy">{{ T('FleetCopyCode') }}</el-button></div>
        <small>{{ T('FleetExpires') }} {{ time(receipt.expires_at) }} · {{ remaining }} s</small>
      </template>
      <el-alert v-else type="warning" :closable="false" :title="T('FleetCodeExpiredOrUsedPairAgainIf')"/>
      <FleetInstall :node="receipt.node"/>
    </section>
    <el-form v-else :model="form" label-position="top" @submit.prevent>
      <template v-if="creating">
        <div ref="progress" class="node-progress" tabindex="-1" aria-live="polite">
          <b>{{step+1}} / 3 · {{T('NodeStep'+(step+1))}}</b>
          <div aria-hidden="true"><i v-for="n in 3" :key="n" :class="{filled:n<=step+1}"/></div>
        </div>
        <p>{{T(['NodeHint','NodeHint2','NodeHint3'][step])}}</p>
        <p v-if="step===2"><b>{{form.name}}</b> · {{form.address}} · {{form.features.map(k=>T(features[k])).join(' / ')}}</p>
      </template>
      <p v-if="node"><b>{{ node.name }}</b> · {{ node.address }} · {{ node.id }}</p>
      <template v-if="creating || action === 'settings'">
        <div class="fields" v-show="!creating || step===0">
          <el-form-item required :label="T('FleetName')"><el-input v-model="form.name" maxlength="60" :placeholder="countries.find(c=>c.code==='SG')?.label || 'SG'" /></el-form-item>
          <el-form-item :label="T('FleetRegionTwoLetterCode')"><el-select v-model="form.region" filterable clearable :value-on-clear="''" :placeholder="T('FleetSearchByNameOrCode')"><el-option v-for="c in countries" :key="c.code" :label="c.label" :value="c.code"/></el-select></el-form-item>
        </div>
        <template v-if="creating">
          <el-form-item v-show="step===0" :error="form.address && !addressOK ? T('CheckNodeHost') : ''" required :label="T('FleetHBBRHostnameOrIPDefaultPort21117')">
            <el-input v-model="form.address" placeholder="relay.example.com:21117" />
          </el-form-item>
          <el-form-item v-show="step===1" :label="T('FleetEnabledFeaturesEachMustPass')">
            <el-checkbox-group v-model="form.features" class="choices">
              <el-checkbox v-for="(labels,key) in features" :key="key" :value="key" :disabled="['metrics','native'].includes(key) || (key==='drain' && form.features.includes('upgrade'))">{{ T(labels) }}<em v-if="['metrics','native'].includes(key)">{{T('RequiredFeature')}}</em></el-checkbox>
            </el-checkbox-group>
          </el-form-item>
          <el-form-item v-if="step===1 && form.features.includes('wss')" :error="form.wss_url && !wssOK ? T('CheckNodeWSS') : ''" required :label="T('FleetWSSRelayURL')">
            <el-input v-model="form.wss_url" placeholder="wss://relay.example.com/ws/relay" />
          </el-form-item>
          <p v-if="step===1">{{T('UpgradeChoice')}}</p>
          <p v-if="step===1 && form.features.includes('upgrade')" class="warn">{{T('WorkerWatchtower')}}</p>
        </template>
        <div v-show="!creating || step===2" class="fields">
          <el-form-item :label="T('FleetResetDayDefaultCalendarMonth')">
            <el-input-number v-model="form.reset_day" :min="1" :max="31" :precision="0"/>
          </el-form-item>
          <el-form-item :label="T('FleetBillingTimeZone')">
            <el-select v-model="form.timezone" filterable allow-create default-first-option>
              <el-option v-for="tz in timezones" :key="tz" :value="tz" />
            </el-select>
          </el-form-item>
          <el-form-item :label="T('FleetQuotaGB0ForNone')">
            <el-input-number v-model="form.quotaGB" :min="0" :max="9007199" :step="100"/>
          </el-form-item>
          <el-form-item :label="T('FleetRoutingWeight')">
            <el-input-number v-model="form.weight" :min="1" :max="100" :precision="0"/>
          </el-form-item>
        </div>
        <p v-show="!creating || step===2" class="weight-help">{{T('WeightHelp')}}</p>
        <small v-show="!creating || step===2">{{ T('FleetShortMonthsUseTheFinalDayChanging') }}</small>
      </template>
      <template v-else-if="action === 'limits'">
        <el-form-item :label="T('FleetSessionLimit')"><el-input-number v-model="form.max_sessions" :max="1000000" :min="1" :precision="0" /></el-form-item>
        <el-form-item :label="T('FleetTotalMbitS')"><el-input-number v-model="form.bandwidth_mbps" :max="1000000" :min="1" :precision="0" /></el-form-item>
        <el-form-item :label="T('FleetPerSessionMbitS')"><el-input-number v-model="form.single_mbps" :min="1" :max="form.bandwidth_mbps" :precision="0" /></el-form-item>
      </template>
      <el-form-item v-else-if="action === 'upgrade'" :label="T('FleetTargetVersion')">
        <el-input v-model="form.version" placeholder="1.1.16-patch-v1.4.0" maxlength="80" />
      </el-form-item>
      <el-form-item v-else-if="action === 'maintenance'" :label="T('FleetUntilBrowserTimeZone')">
        <el-date-picker type="datetime" v-model="form.until" />
      </el-form-item>
      <el-alert v-if="notice" type="warning" :closable="false" :title="notice" />
      <el-alert v-if="outdated" type="warning" :closable="false" :title="T('FleetInventoryChangedCloseAndCheckTheLatest')"/>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="emit('close')">{{ receipt ? T('FleetViewNode') : T('Cancel') }}</el-button>
      <el-button v-if="creating && step && !receipt" :disabled="busy" @click="step--">{{T('PreviousStep')}}</el-button>
      <el-button v-if="creating && step<2 && !receipt" type="primary" :disabled="!form.name.trim() || !addressOK || (step===1 && !valid)" @click="step++">{{T('NextStep')}}</el-button>
      <el-button v-else-if="!receipt" :type="danger ? 'danger' : 'primary'" :disabled="!valid || outdated" :loading="busy" @click="submit">
        {{ creating ? T('FleetCreateCode') : title }}
      </el-button>
    </template>
  </el-dialog>
</template>
<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import FleetInstall from './FleetInstall.vue'
import { T } from '@/utils/i18n'
import { useAppStore } from '@/store/app'
import { settings, profile, actions, features, invitation, time, nodeAddressOK, nodeWSSOK } from './fleet.js'

const props = defineProps({ node: Object, action: String, busy: Boolean, receipt: Object, now: Number, outdated: Boolean })
const emit = defineEmits(['submit', 'close'])
const app = useAppStore()
import { regionOptions } from './regionOptions'
const countries=computed(()=>regionOptions(app.setting.lang))
const step=ref(0)
const progress=ref(null)
watch(step,()=>{
  const body=progress.value?.closest('.el-dialog__body')
  if(body) body.scrollTop=0
  progress.value?.focus({preventScroll:true})
},{flush:'post'})
const creating = props.action === 'create'
const title = computed(() => props.receipt ? T('FleetInstallPair') : creating ? T('NewNode') : T(actions[props.action]))
const danger = ['delete','repair','stop','restart','upgrade'].includes(props.action)
const remaining = computed(() => Math.max(0, Math.ceil((Date.parse(props.receipt.expires_at) - props.now) / 1000)))
const notice = computed(() => {
  if (props.action === 'delete') return T('FleetRevokeThisPairingGEOReferencesWillBe')
  if (props.action === 'repair') return T('FleetThisReplacesPreviousCodesAndCredentialsRepeat')
  if (props.action === 'drain') return T('FleetStopAdmittingNewConnectionsWaitForExisting')
  if (danger) return T('FleetThisCanInterruptLiveSessionsDrainFirst')
  return ''
})
const form = reactive({
  ...settings(props.node), address: '', wss_url: '', features: ['native','metrics'],
  max_sessions: props.node?.max_sessions || 10000, bandwidth_mbps: props.node?.bandwidth_mbps || 1024,
  single_mbps: props.node?.single_mbps || 128, until: null, version: '',
})
const timezones = [...new Set(['UTC',form.timezone,...(Intl.supportedValuesOf?.('timeZone') || [])])]
watch(()=>form.features.includes('upgrade'),enabled=>{
  if(enabled && !form.features.includes('drain'))form.features.push('drain')
})
const addressOK = computed(() => nodeAddressOK(form.address))
const wssOK = computed(() => !form.features.includes('wss') || nodeWSSOK(form.wss_url))
const valid = computed(() => {
  if (creating && (!addressOK || !wssOK)) return false
  if (creating || props.action === 'settings') return form.name.trim() && form.timezone && Number.isInteger(form.weight) && form.weight>=1 && form.weight<=100 && form.reset_day && Number.isFinite(form.quotaGB)
  if (props.action === 'maintenance') return form.until && form.until.getTime() > props.now
  if (props.action === 'upgrade') return /^v?\d{1,4}\.\d{1,4}\.\d{1,4}(-patch-v\d{1,4}\.\d{1,4}\.\d{1,4})?$/.test(form.version.trim())
  if (props.action === 'limits') return form.max_sessions && form.single_mbps && form.bandwidth_mbps >= form.single_mbps
  return true
})
function submit () {
  if (props.outdated || !valid.value || props.busy) return
  const make = {
    create: () => invitation(form), settings: () => profile(form), maintenance: () => ({ until: form.until.toISOString() }),
    limits: () => ({ max_sessions: form.max_sessions, single_mbps: form.single_mbps, bandwidth_mbps: form.bandwidth_mbps }),
    upgrade: () => ({ version: form.version.trim() }),
  }
  emit('submit', make[props.action]?.() || {})
}
async function copy () {
  try {
    await navigator.clipboard.writeText(props.receipt.code)
    ElMessage.success(T('FleetCopied'))
  } catch { ElMessage.warning(T('FleetCopyTheCodeManually')) }
}
</script>
<style scoped>
.fields, .choices { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(200px,100%),1fr)); gap: 0 12px; width: 100%; }
.choices{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(210px,100%),1fr));gap:9px}
.choices .el-checkbox{display:flex;align-items:center;margin:0;padding:12px;min-height:54px;height:auto;white-space:normal;line-height:1.5;border:1px solid var(--border-subtle);border-radius:10px}
.choices .el-checkbox.is-checked{border-color:var(--primary);background:var(--primary-soft)}
.choices :deep(.el-checkbox__input){display:grid;place-items:center;flex:none}
.choices :deep(.el-checkbox__input .el-checkbox__inner){display:grid;place-items:center;width:20px;height:20px;border-radius:5px}
.choices :deep(.is-checked .el-checkbox__inner){background:var(--primary);border-color:var(--primary)}
.choices :deep(.el-checkbox__inner::after){display:none}
.choices :deep(.is-checked .el-checkbox__inner::before){content:"";display:block;width:11px;height:6px;border:solid #fff;border-width:0 0 2px 2px;transform:translateY(-1px) rotate(-45deg);box-sizing:border-box;position:static}
.choices :deep(.el-checkbox__input.is-focus .el-checkbox__inner){outline:3px solid var(--focus-ring);outline-offset:2px}
.choices :deep(.el-checkbox .el-checkbox__label){color:var(--text-primary);white-space:normal;line-height:1.5;overflow-wrap:anywhere}
.choices em{display:inline-block;color:var(--primary);font-style:normal;font-size:12px;margin-inline-start:6px;font-weight:600}
.weight-help{background:var(--surface-2);padding:12px;border-radius:10px}
:deep(.el-form-item__error){position:static;line-height:1.5;overflow-wrap:anywhere}
.node-progress {color:var(--primary);line-height:1.5;outline:none}
.node-progress div{display:flex;gap:5px;margin-top:10px}
.node-progress i{flex:1;height:4px;border-radius:3px;background:var(--border-subtle)}
.node-progress .filled{background:var(--primary)}
.fields .el-input-number { width: 100%; }
.ticket { display: grid; gap: 16px; grid-template-columns: minmax(0,1fr); overflow-wrap: anywhere; }
.pair { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
code { user-select: all; padding: 10px; font-size: 17px; border-radius: 10px; background: var(--el-fill-color); }
p, small { color: var(--el-text-color-regular); line-height: 1.6; overflow-wrap: anywhere; }
.fields :deep(.el-form-item__error){position:static;line-height:1.5;overflow-wrap:anywhere}
</style>
