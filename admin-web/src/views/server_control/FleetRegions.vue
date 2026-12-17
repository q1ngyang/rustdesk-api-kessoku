<template>
  <div class="regions">
    <button v-for="row in groups" :key="row.region ?? 'all-regions'" type="button"
            :aria-pressed="model === row.region" @click="model = model === row.region ? null : row.region">
      <b>{{ row.region === null ? T('FleetAllRegions') : row.region || T('FleetUnassigned') }}</b>
      <span>{{ T('FleetOnline') }} {{ row.online }}/{{ row.total }}　<span :class="{ warning:row.issues }">{{ T('FleetIssues') }} {{ row.issues }}</span></span>
      <span>{{ row.online ? row.sessions : '—' }} {{ T('FleetSessions27') }} · {{ row.online ? mbps(row.bandwidth) : '—' }}</span>
      <small :class="{ drift: row.versions.size > 1 }">
        {{ row.versions.size > 1 ? T('FleetMixedVersions') + ' · ' : '' }}
        {{ Array.from(row.versions, ([version,count]) => version + ' ×' + count).join(' / ') || '—' }}
      </small>
    </button>
  </div>
</template>
<script setup>
import { T } from '@/utils/i18n'
import { computed, watch } from 'vue'
import { mbps, regionalTotals } from './fleet.js'
const props = defineProps({ nodes: Array })
const model = defineModel({ default: null })
const groups = computed(() => regionalTotals(props.nodes))
watch(groups, list => {
  if (!list.some(group => group.region === model.value)) model.value = null
})
</script>
<style scoped>
.regions { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(190px,100%), 1fr)); gap: 8px; max-height: 255px; overflow: auto; margin: 0 0 14px; }
button { display: flex; flex-direction: column; align-items: flex-start; gap: 4px; min-width: 0; text-align: left; padding: 10px 14px; overflow-wrap: anywhere; background: var(--el-bg-color); border: 1px solid var(--el-border-color-light); border-radius: 12px; cursor: pointer; font-size: 12px; color: var(--el-text-color-regular); }
button:hover { border-color: var(--el-color-primary-light-5); }
button[aria-pressed="true"] { background: var(--el-color-primary-light-9); border-color: var(--el-color-primary-light-3); }
b { color: var(--el-text-color-primary); font-size: 13px; }
small { font-size: 11px; }
.drift { color: var(--el-color-warning-dark-2); }
.warning { color: var(--el-color-danger); }
@media (max-width:660px) {
  .regions {grid-template-columns:repeat(auto-fit,minmax(min(146px,100%),1fr));max-height:none}
  button{padding:10px}
  button>*{max-width:100%}
}
</style>
