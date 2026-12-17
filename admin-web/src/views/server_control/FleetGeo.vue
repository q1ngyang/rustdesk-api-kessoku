<template>
  <section>
    <div class="toolbar">
      <b>{{ T('FleetRouteByRegion') }}</b>
      <el-button @click="add" :disabled="!eligible.length">{{ T('FleetAddRegion') }}</el-button>
      <el-button v-if="regions.size" :disabled="outdated || !!errors.length || busy" type="primary" @click="preset">{{ T('FleetGenerateFromRegions') }}</el-button>
    </div>
    <div v-if="!draft.length && eligible.length" class="geo-start">
      <p>{{ T(regions.size?'GeoReady':'GeoMissing') }}</p>
      <div v-if="regions.size" class="toolbar">
        <span v-for="[code,ids] in regions" :key="code">{{countries.find(c=>c.code===code)?.label}} · {{ids.map(id=>byId.get(id).name).join(', ')}}</span>
      </div>
      <router-link v-else to="/system/server-control?view=fleet">{{ T('Nav30') }} →</router-link>
    </div>
    <p>{{T('AutoRouteHelp')}}</p>
    <details><summary>{{T('StrategyHelp')}}</summary><p>{{T('FleetPriorityTriesNodesInOrderWeightedUses')}}</p></details>
    <el-alert v-if="!eligible.length" type="info" :closable="false" :title="T('FleetActivateAtLeastOnePairedNodeFirst')"/>
    <el-alert v-if="outdated" type="warning" :closable="false" :title="T('FleetTheInventoryChangedReloadBeforeEditing')"/>
    <el-card v-if="eligible.length" shadow="never" class="route-test">
      <b>{{ T('DraftPreview') }}</b>
      <p>{{ T('TwoEndRule') }}</p>
      <div class="endpoints">
        <label v-for="(label,i) in ['ControlSide','RemoteSide']" :key="label">
          <strong><el-icon><Monitor v-if="i"/><Mouse v-else/></el-icon>{{T(label)}} · {{T(i?'Receiver':'Initiator')}}</strong>
          <el-select v-model="ends[i]" default-first-option filterable clearable :aria-label="T(label)">
            <el-option v-for="c in countries" :key="c.code" :label="c.label" :value="c.code"/>
          </el-select>
        </label>
        <el-button :icon="Switch" @click="swap">{{T('SwapSides')}}</el-button>
      </div>
      <p role="status" v-if="match && ends.some(Boolean)">#{{draft.indexOf(match)+1}} {{match.name}} · {{strategies[match.strategy]}} · {{match.nodes.map(id=>byId.get(id)?.name || '—').join(' / ')}}</p>
      <p v-else-if="ends.every(Boolean) && !draft.length">{{T('FleetQuality')}} · {{T('FleetAllRegions')}}</p>
      <details class="cross">
        <summary>{{T('CompareHops')}}</summary>
        <p>{{T('CompareHint')}}</p>
        <div class="latencies">
          <span>{{T('Nav30')}}</span><span>{{T('ControlSide')}} (ms)</span><span>{{T('RemoteSide')}} (ms)</span>
        </div>
        <div v-for="n in eligible.filter(ready)" :key="n.id" class="latencies">
          <strong>{{n.name}} · {{n.region||'—'}}</strong>
          <el-input-number v-for="i in [0,1]" :key="i" :aria-label="n.name+' '+T(i?'RemoteSide':'ControlSide')" :model-value="samples[n.id]?.[i]" :min="1" :max="60000" :controls="false" @update:model-value="v=>record(n.id,i,v)"/>
        </div>
        <p v-if="ranked.length" role="status">{{T('MeasuredOrder')}} · {{ranked.map(r=>r.name+' ('+r.cost+')').join(' → ')}}</p>
      </details>
    </el-card>
    <div v-if="draft.length" class="order">
      <h3>{{T('OrderRules')}}</h3>
      <div class="readout caption"><span>#</span><span>{{T('FleetCountriesOrRegions')}}</span><span>{{T('RouteTargets')}}</span><span>{{T('FleetStrategy')}}</span><span>{{T('Actions')}}</span></div>
      <article v-for="(rule, index) in draft" :key="index">
        <button class="readout" type="button" :class="{chosen:rule===match && ends.some(Boolean)}" :aria-expanded="editing===rule" @click="editing=editing===rule?null:rule">
          <span>{{String(index+1).padStart(2,'0')}}</span>
          <span><b>{{rule.name}}</b><small>{{index===draft.length-1?T('OtherRegions'):rule.countries.slice(0,5).join(' · ')+(rule.countries.length>5?' +'+(rule.countries.length-5):'')}}</small></span>
          <span>{{rule.nodes.map(id=>byId.get(id)?.name||'—').join(' → ')||'—'}}</span>
          <span>{{strategies[rule.strategy]}}</span>
          <strong>{{T(editing===rule?'FleetHide':'Edit')}}</strong>
        </button>
        <div class="rule-editor" v-if="editing===rule">
      <div class="toolbar">
        <b>#{{ index + 1 }}</b>
        <el-input v-model="rule.name" maxlength="64" :aria-label="T('FleetRuleName')" />
        <template v-if="index < draft.length - 1">
          <el-button :disabled="index === 0" @click="move(draft, index, -1)">{{ T('FleetUp') }}</el-button>
          <el-button :disabled="index >= draft.length - 2" @click="move(draft, index, 1)">{{ T('FleetDown') }}</el-button>
        </template>
        <el-button type="danger" plain :disabled="index === draft.length - 1 && draft.length > 1" @click="draft.splice(index,1)">{{ T('FleetRemove') }}</el-button>
      </div>
      <div class="fields">
        <label v-if="index < draft.length - 1 || rule.countries.length">
          {{ T('FleetCountriesOrRegions') }}
          <el-select v-model="rule.countries" multiple collapse-tags :max-collapse-tags="4" clearable filterable :placeholder="T('FleetSearchByNameOrCode')">
            <el-option v-for="item in countries" :key="item.code" :value="item.code" :label="item.label" />
          </el-select>
          <div class="area-tools">
            <el-select v-model="area" :aria-label="T('Continent')">
              <el-option v-for="a in areas" :key="a.key" :label="a.label" :value="a.key"/>
            </el-select>
            <el-button @click="rule.countries=mergeArea(draft,rule,area)">{{T('Add')}}</el-button>
            <el-button @click="rule.countries=mergeArea(draft,rule,area,true)">{{T('Exclude')}}</el-button>
          </div>
          <p>{{T('GroupCodes')}}</p>
        </label>
        <strong v-else>{{ T('FleetFallbackIncludingUnknownLocations') }}</strong>
        <label>
          {{ T('FleetStrategy') }}
          <el-select v-model="rule.strategy">
            <el-option v-for="(name,key) in strategies" :key="key" :value="key" :label="name" />
          </el-select>
        </label>
      </div>
      <el-select v-model="rule.nodes" multiple filterable :placeholder="T('FleetSelectNodesInOrder')">
        <el-option v-for="node in eligible" :key="node.id" :value="node.id" :label="node.name + ' · ' + node.address" />
      </el-select>
      <div v-for="(id, j) in rule.nodes" :key="id" class="choice">
        <b>{{ j + 1 }}</b>
        <span>{{ byId.get(id)?.name || id }} · {{ byId.get(id)?.address }} <template v-if="rule.strategy === 'weighted'">× {{ byId.get(id)?.weight }}</template></span>
        <el-button link :disabled="!j" @click="move(rule.nodes,j,-1)">{{ T('MoveUp') }}</el-button>
        <el-button link :disabled="j === rule.nodes.length-1" @click="move(rule.nodes,j,1)">{{ T('MoveDown') }}</el-button>
      </div>
        </div>
      </article>
    </div>
    <p v-for="error in errors" :key="error.index + error.code" class="error">#{{ error.index }}　{{ problems[error.code] }}</p>
    <div v-if="dirty || draft.length || outdated" class="toolbar save">
      <el-button :disabled="busy" @click="reload">{{ T('FleetReload') }}</el-button>
      <el-button :disabled="!draft.length" @click="draft = []">{{ T('FleetClearDraft') }}</el-button>
      <el-button type="primary" :disabled="!dirty || busy || outdated || errors.length > 0" :loading="busy" @click="save">{{ T('FleetSaveRouting') }}</el-button>
    </div>
  </section>
</template>
<script setup>
import { T } from '@/utils/i18n'
import {Monitor,Mouse,Switch} from '@element-plus/icons-vue'
import {closestRegions,comparePaths,mergeArea,areaOptions} from './routePolicy'
import { computed, ref, watch } from 'vue'
import { useAppStore } from '@/store/app'
import { move, rulesFrom, validateRules, previewRule } from './fleet.js'
const props = defineProps({ fleet: Object, busy: Boolean })
const emit = defineEmits(['save', 'dirty'])
const app = useAppStore()
const problems = computed(() => ({
  name: T('FleetEnterADistinctNonEmptyName'),
  country: T('FleetInvalidCodeOrAlreadyUsedInAnother'),
  limit: T('FleetUpTo128Rules'),
  default: T('FleetOnlyTheFinalRuleMustOmitCountries'),
  node: T('FleetChooseANodeAndRemoveUnavailableReferences'),
  strategy: T('FleetSelectAStrategy'),
}))
const strategies = computed(() => ({
  priority: T('FleetPriority'), weighted: T('FleetWeighted'), quality: T('FleetQuality'),
}))
import { regionOptions } from './regionOptions'
const countries=computed(()=>regionOptions(app.setting.lang))
const eligible = computed(() => (props.fleet.nodes || []).filter(node => node.state === 'active'))
const byId = computed(() => new Map(eligible.value.map(node => [node.id, node])))
const regions = computed(() => {
  const result = new Map()
  for (const node of eligible.value) {
    const code = node.region?.trim().toUpperCase()
    if (!countries.value.some(item => item.code === code)) continue
    if (!result.has(code)) result.set(code, [])
    result.get(code).push(node.id)
  }
  return result
})
const editing=ref(null)
const draft = ref([])
const baseline = ref('[]')
const revision = ref(null)
const areas=computed(()=>areaOptions(T))
const area=ref('AS')
const samples=ref({})
function ready(n){return n.online && !n.draining && !(Date.parse(n.maintenance_until)>Date.now())}
function record(id,i,value){
 if(!samples.value[id])samples.value[id]=[]
 samples.value[id][i]=value
}
function swap(){
 ends.value.reverse()
 for(const [id,s] of Object.entries(samples.value))samples.value[id]=[s[1],s[0]]
}
const ranked=computed(()=>comparePaths(eligible.value.map(n=>({name:n.name,id:n.id,online:ready(n),a:samples.value[n.id]?.[0],b:samples.value[n.id]?.[1]}))))
const ends = ref(['',''])
const match=computed(()=>!errors.value.length && previewRule(draft.value,ends.value))
const dirty = computed(() => JSON.stringify(draft.value) !== baseline.value)
const outdated = computed(() => props.fleet.revision !== revision.value)
const errors = computed(() => validateRules(draft.value, byId.value.keys()))
function reload () {
  editing.value=null
  revision.value = props.fleet.revision
  draft.value = rulesFrom(props.fleet.geo)
  baseline.value = JSON.stringify(draft.value)
}
function fallback () {
  return { name: T('FleetDefault'), countries: [], nodes: [...byId.value.keys()], strategy: 'priority' }
}
function add () {
  if (!draft.value.length) draft.value.push(fallback())
  draft.value.splice(-1, 0, { name: T('FleetRegion') + draft.value.length, countries: [], nodes: [], strategy: 'priority' })
  editing.value=draft.value.at(-2)
}
function preset () {
  editing.value=null
  draft.value=closestRegions(regions.value,[...byId.value.keys()],fallback(),draft.value,areas.value)
}
function save () {
  emit('save', revision.value, rulesFrom(draft.value), reload)
}
watch(() => props.fleet.revision, () => { if (!dirty.value) reload() }, { immediate: true })
watch(dirty, value => emit('dirty', value))
</script>
<style scoped>
.route-test{margin-block:15px}
.endpoints{display:flex;gap:12px;align-items:end;flex-wrap:wrap}
.endpoints label{display:grid;gap:8px;flex:1 1 225px;min-width:0;background:var(--surface-2);border-radius:12px;padding:14px}
.endpoints label:nth-child(2){order:3}
.endpoints label strong{display:flex;gap:6px;align-items:center;flex-wrap:wrap}
.endpoints .el-icon{color:var(--primary);font-size:18px}
.endpoints .el-button{align-self:center}
.cross,.area-tools{margin-top:16px}
.area-tools{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.area-tools .el-button{margin:0}
.area-tools .el-select{flex:1 1 122px}
.latencies{display:grid;grid-template-columns:1.3fr 1fr 1fr;gap:12px;align-items:center;padding:7px 0;font-size:14px}
.latencies>*{min-width:0;width:100%;overflow-wrap:anywhere}
@container(max-width:660px){.endpoints{flex-direction:column;align-items:stretch;gap:6px}.endpoints label{flex-basis:auto}.latencies{grid-template-columns:repeat(3,minmax(0,1fr));font-size:12px;gap:6px}}


section{container-type:inline-size}
.geo-start{border-radius:12px;background:var(--surface-2);padding:14px 16px;margin:16px 0}
.geo-start p{margin:0 0 12px}
.geo-start span{background:var(--primary-soft);color:var(--text-primary);border-radius:9px;padding:7px 12px;font-size:13px;overflow-wrap:anywhere}
.save{margin-top:16px;padding-top:14px;border-top:1px solid var(--border-subtle)}
@container(max-width:510px){
  .toolbar .el-button{max-width:100%;height:auto;white-space:normal;line-height:1.4}
  .toolbar .el-button--primary{flex-basis:100%}
}
.order{border:1px solid var(--border-subtle);border-radius:14px;margin:16px 0;overflow:hidden}
h3{margin:16px;font-size:16px}
.readout{display:grid;width:100%;padding:15px;gap:12px;grid-template-columns:38px 1fr 1.45fr .82fr .54fr;align-items:center;text-align:left;background:var(--surface-1);color:inherit;font:inherit;font-size:14px;border:0;border-top:1px solid var(--border-subtle);overflow-wrap:anywhere}
.readout strong{justify-self:end;color:var(--primary)}
.readout small{display:block;color:var(--text-secondary)}
button.readout,summary{cursor:pointer}
.readout:hover,.chosen,.readout[aria-expanded=true]{background:var(--primary-soft)}
.readout.caption{font-size:12px;color:var(--text-secondary);background:var(--app-bg)}
.caption span:last-child{text-align:end}
.rule-editor{padding:16px;background:var(--surface-2)}
.route-test p[role]{padding:12px;background:var(--primary-soft);border-radius:10px;color:var(--primary);font-weight:600}
@container(max-width:550px){.readout.caption{display:none}.readout{grid-template-columns:26px 1fr auto}.readout span:nth-child(3),.readout span:nth-child(4){grid-column:2/-1}.readout strong{grid-column:3;grid-row:1}}

.toolbar,.choice { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.toolbar b, .toolbar .el-input, .choice span { flex: 1 1 140px; }
article .toolbar b { flex: none; }
.el-button { margin: 0; }
.fields { display: grid; align-items: center; grid-template-columns: repeat(auto-fit,minmax(min(200px,100%),1fr)); gap: 10px; margin: 12px 0; line-height: 2; }
.choice { margin-top: 8px; overflow-wrap: anywhere; padding-inline: 4px; }
p { font-size: 13px; line-height: 1.6; color: var(--el-text-color-regular); }
p.error { color: var(--el-color-danger); }
</style>
