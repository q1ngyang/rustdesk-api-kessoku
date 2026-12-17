<template>
  <section v-loading="loading">
    <div class="line">
      <b>{{ T('FleetNodeTraffic') }}</b>
      <el-button size="small" @click="refresh">{{ T('Refresh') }}</el-button>
    </div>
    <el-alert v-if="failed" type="warning" :closable="false" :title="T('FleetCouldNotFetchStatisticsRetry')"/>
    <template v-if="report">
      <p>{{ report.timezone }} · {{ T('MonthlyDay',{day:report.reset_day}) }}<br>{{ T('FleetNextReset') }} {{ at(report.current.end) }}</p>
      <div class="periods">
        <div v-for="[key, title] of periods" :key="key" :class="{ current:key === 'current' }">
          <span>{{ title }}</span>
          <strong>{{ volume(periodTotal(report[key])) }}</strong>
          <small v-if="periodTotal(report[key]) !== null">↓ {{ volume(report[key].rx_bytes) }}　↑ {{ volume(report[key].tx_bytes) }}</small>
          <small v-else>{{ T('FleetNoSamples') }}</small>
          <small>{{ at(report[key]?.start) }} <span v-if="report[key]?.gaps || report[key]?.estimated"> · {{ T('FleetEstimatesOrGaps') }}</span></small>
        </div>
      </div>
      <template v-if="quota && used !== null">
        <p>{{ T('FleetCycleUsage') }}　{{ volume(used) }} / {{ volume(quota) }}　{{ percentage(100 * used / quota) }}</p>
        <el-progress :show-text="false" :percentage="Math.min(100, 100 * used / quota)" :status="used >= quota ? 'exception' : used >= 0.8 * quota ? 'warning' : undefined" />
      </template>
      <p>{{ T('FleetTotalsAddReceivedAndSentInDecimal') }}</p>
      <div class="line">
        <b>{{ T('FleetHistory') }}</b>
        <el-radio-group v-model="span" size="small">
          <el-radio-button v-for="option of ['24h','7d','30d','90d']" :key="option" :value="option">{{ option }}</el-radio-button>
        </el-radio-group>
      </div>
      <p>{{ T('FleetAvailability') }} {{ percentage(report.availability_percent) }} · {{ T('FleetCoverage215') }} {{ percentage(report.coverage_percent) }} · {{ T('FleetGaps') }} {{ report.gaps }} · {{ T('FleetRestarts') }} {{ report.restarts }}</p>
      <p>{{ T('FleetAvailabilityOnlyCoversObservedTimeLightBars') }}</p>
      <el-select v-model="metric" :aria-label="T('FleetMetric')">
        <el-option v-for="([name], key) of metrics" :key="key" :label="name" :value="key"/>
      </el-select>
      <template v-if="bars.some(b => b.value != null)">
        <p>{{ at(point.at) }}　<b>{{ metrics[metric][1](point.value) }}</b>　{{ T('FleetCoverage') }} {{ percentage(point.coverage_percent) }}</p>
        <div class="bars" @mouseleave="cursor = -1">
          <button v-for="(item, i) in bars" :key="item.at" :aria-label="at(item.at) + ' ' + metrics[metric][1](item.value)"
                  :class="{ gap:item.gaps || item.coverage_percent < 99, selected:item === point }"
                  type="button" @focus="cursor = i" @mouseenter="cursor = i" @click="cursor = i">
            <span v-if="item.value != null" :style="{ height: Math.max(1, 100 * item.value / peak) + '%' }"></span>
          </button>
        </div>
        <div class="line"><small>{{ at(bars[0].at) }}</small><small>{{ at(bars.at(-1).at) }}</small></div>
      </template>
      <el-empty v-else :image-size="56" :description="T('FleetNoReadingsInThisRange')" />
    </template>
  </section>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { T } from '@/utils/i18n'
import { getStats } from '@/api/fleet'
import { volume, time, mbps, periodTotal, percentage } from './fleet.js'

const props = defineProps({ instance: String, node: Object })
const report = ref(null)
const cursor = ref(-1)
const span = ref('24h')
const metric = ref('tx_bytes')
const loading = ref(false)
const failed = ref(false)
const at = iso => time(iso, report.value.timezone)
const quota = computed(() => props.node.quota_bytes)
const used = computed(() => periodTotal(report.value?.current))
const periods = computed(() => [
  ['current', report.value?.reset_day === 1 ? T('FleetThisMonth') : T('FleetCurrentCycle')],
  ...(report.value?.reset_day === 1 ? [] : [['calendar_month', T('FleetCalendarMonth')]]),
  ['previous', T('FleetPreviousCycle')], ['today', T('FleetToday')], ['lifetime', T('FleetLifetime')],
])
const metrics = computed(() => ({
  tx_bytes: [T('FleetSent'), volume], rx_bytes: [T('FleetReceived'), volume],
  bandwidth_bps: [T('FleetPeakBandwidth'), mbps],
  sessions: [T('FleetPeakSessions'), value => value ?? '—'],
  availability_percent: [T('FleetAvailability'), percentage],
  ...(props.node.features?.includes('system') ? {
    cpu_percent: ['CPU', percentage], memory_percent: [T('FleetMemory'), percentage], disk_percent: [T('FleetDisk'), percentage],
  } : {}),
}))
watch(metrics, values=>{ if (!Object.hasOwn(values,metric.value)) metric.value='tx_bytes' })
const bars = computed(() => (report.value?.points || []).map(p => {
  const missing = metric.value.endsWith('_bytes') && p.samples===0 && !p.rx_bytes && !p.tx_bytes
  return { ...p, value:missing?null:p[metric.value] }
}))
const peak = computed(() => Math.max(1, ...bars.value.map(p => p.value || 0)))
const point = computed(() => bars.value[cursor.value] ?? bars.value.at(-1))

let ticket = 0
async function refresh () {
  const mine = ++ticket
  loading.value = true
  failed.value = false
  cursor.value = -1
  report.value = null
  try {
    const { data } = await getStats(props.instance, props.node.id, span.value)
    if (mine === ticket) report.value = data
  } catch {
    if (mine === ticket) failed.value = true
  } finally {
    if (mine === ticket) loading.value = false
  }
}
watch([span, () => props.node.id, () => props.node.timezone, () => props.node.reset_day], refresh, { immediate: true })
onBeforeUnmount(() => { ticket++ })
</script>

<style scoped>
section { min-height: 100px; overflow-wrap: anywhere; font-size: 13px; }
.line { display: flex; align-items: center; flex-wrap: wrap; justify-content: space-between; gap: 12px; margin: 12px 0; }
.periods { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(142px,100%), 1fr)); gap: 10px; }
.periods > div { padding: 12px; border-radius: 12px; border: 1px solid var(--el-border-color-lighter); }
@media(max-width:510px){.periods > div:last-child:nth-child(odd){grid-column:1/-1}}
.periods .current { border-color: var(--el-color-primary-light-5); background: var(--el-color-primary-light-9); }
.periods small {font-size:12px}
.periods strong { display: block; font-size: 20px; margin: 5px 0; }
small, p { display: block; color: var(--el-text-color-regular); line-height: 1.55; }
.bars { height: 120px; display: flex; align-items: stretch; border-block: 1px dashed var(--el-border-color); }
.bars button { display: flex; align-items: flex-end; flex: 1 1 0; min-width: 0; margin: 0; padding: 0; border: 0; background: transparent; cursor: pointer; }
.bars span { width: 96%; background: var(--el-color-primary-light-3); }
.bars .gap span { opacity: 0.5; }
.bars .selected { background: var(--el-fill-color); }
.bars .selected span { background: var(--el-color-primary); }
</style>
