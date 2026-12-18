<template>
  <div class="setting-line" :class="{stack:f.type==='text',changed:source[f.key]!==draft[f.key]}">
          <div><strong>{{T(f.label)}}</strong><small v-if="f.hint">{{T(f.hint)}}</small></div>
          <div class="control">
            <el-switch v-if="f.type==='bool'" v-model="draft[f.key]" :disabled="(f.key==='ControlReadOnly' && record.defaults.ControlReadOnly)||(f.key==='Factor' && !record.deployment.FactorReady)" :aria-label="T(f.label)"/>
            <el-select v-else-if="f.options" v-model="draft[f.key]" :disabled="(f.key==='ControlReadOnly' && record.defaults.ControlReadOnly)||(f.key==='Factor' && !record.deployment.FactorReady)" :aria-label="T(f.label)">
              <el-option v-for="v in f.options" :key="v" :value="v" :label="option(v)"/>
            </el-select>
            <el-input v-else-if="f.type==='text'" v-model="draft[f.key]" :aria-label="T(f.label)" :maxlength="f.key==='Issuer'?80:300"/>
            <template v-else-if="f.type==='time'">
              <el-input-number :model-value="draft[f.key]/units[f.key]" :min="1" :controls="false" :aria-label="T(f.label)" @update:model-value="n=>draft[f.key]=n*units[f.key]"/>
              <el-select :model-value="units[f.key]" :aria-label="T(unitLabels[units[f.key]])" @change="u=>changeUnit(f.key,u)">
                <el-option v-for="(label,n) in unitLabels" :key="n" :value="Number(n)" :label="T(label)"/>
              </el-select>
            </template>
            <template v-else-if="f.retention">
              <el-input-number v-model="draft[f.key]" :min="min" :max="3650" :precision="0" :aria-label="T(f.label)"/>
              <small>{{ T(draft[f.key] ? 'DayUnit':'NeverCleanup') }}</small>
            </template>
            <el-input-number v-else-if="f.key==='ImageBytes'" :model-value="draft.ImageBytes/1024" :min="1/1024" :max="1024" :aria-label="T(f.label)" @update:model-value="n=>draft.ImageBytes=Math.round(n*1024)"/>
            <el-input-number v-else v-model="draft[f.key]" :min="f.min" :max="f.max" :precision="0" :aria-label="T(f.label)"/>
          </div>
        </div>

</template>
<script setup>
import {T} from '@/utils/i18n'
defineProps({f:Object,record:Object,units:Object,source:Object,draft:Object,unitLabels:Object,option:Function,changeUnit:Function,min:Number})
</script>
<style scoped>
.setting-line,.control{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;overflow-wrap:anywhere}
.setting-line{font-size:14px;padding:15px 0;border-bottom:1px solid var(--border-subtle)}
.setting-line>div:first-child{flex:1;min-width:min(160px,100%)}
small{display:block;margin-top:5px;color:var(--text-secondary);line-height:1.65;font-size:12px}
.control{width:min(100%,212px);flex-wrap:nowrap}.control>*{min-width:0;flex:1}.control .el-switch{flex:none}
.setting-line.changed strong::after{content:' •';color:var(--primary)}
.setting-line.stack{display:grid;grid-template-columns:minmax(0,1fr);gap:8px}
.control .el-input{width:100%;flex:1 1 auto}
.setting-line.stack .control{width:100%}
.control:has(.el-switch){width:auto}
@container(max-width:420px){.setting-line:not(:has(.el-switch))>.control{width:100%}}
</style>
