<template>
  <section class="record-panel list-body">
    <Teleport defer v-if="hasActions" to="#workspace-primary">
      <div class="workspace-primary"><slot name="primary"/></div>
    </Teleport>
    <div class="record-tools">
      <form v-if="search" class="lookup" @submit.prevent="find">
        <el-input v-model="needle" :aria-label="search" :placeholder="search" maxlength="128" clearable @clear="resetSearch">
          <template #prefix><el-icon><Search/></el-icon></template>
        </el-input>
        <el-button native-type="submit" text :icon="Right" :aria-label="T('SearchNow')"/>
      </form>
      <strong v-else>{{T(caption)}}</strong>
      <div class="actions">
        <slot name="actions"/>
        <el-button v-if="$slots.filters" :icon="Filter" :aria-expanded="expanded" :class="{selected:expanded||filtered}" @click="expanded=!expanded">{{T('Filter')}}<span v-if="filtered"> · {{filtered}}</span></el-button>
        <div v-if="columns && (result.list?.length || technical)" class="view-switch" role="group" :aria-label="T(caption)">
          <button v-for="view in [false,true]" :key="String(view)" type="button" :aria-pressed="technical===view" @click="technical=view">
            <el-icon><Expand v-if="view"/><List v-else/></el-icon>{{T(view?'FullView':'BriefView')}}
          </button>
        </div>
        <el-button :title="T('Refresh')" :icon="Refresh" :aria-label="T('Refresh')" @click="find"/>
      </div>
    </div>
    <el-form v-if="$slots.filters" v-show="expanded" class="filters" label-position="top" @submit.prevent="find">
      <slot name="filters"/>
      <div class="actions"><el-button @click="reset">{{T('FleetReset')}}</el-button>
        <el-button native-type="submit" type="primary">{{T('SearchNow')}}</el-button>
      </div>
    </el-form>
    <div v-if="selected" class="bulk"><strong>{{T('SelectedCount',{n:selected})}}</strong><slot name="bulk"/></div>
    <slot/>
    <footer>
      <span aria-live="polite">{{T('ResultsCount',{n:result.total ?? result.list?.length ?? 0})}}</span>
      <el-button v-if="result.total===0 && (filtered || query.search)" link type="primary" @click="resetAll">{{T('ClearSearchFilters')}}</el-button>
      <el-pagination hide-on-single-page :pager-count="5" :page-size="query.page_size" :current-page="query.page" :total="result.total||0"
          layout="prev,pager,next" @update:current-page="v=>query.page=v"/>
      <el-select v-if="result.total>10" :aria-label="T('PageSize')" :model-value="query.page_size" @change="v=>query.page_size=v">
        <el-option v-for="n in [10,20,50,100]" :key="n" :value="n" :label="n+' / '+T('PageUnit')"/>
      </el-select>
    </footer>
  </section>
</template>
<script setup>
import {computed,ref,watch,useSlots} from 'vue'
import {Filter,List,Expand,Refresh,Search,Right} from '@element-plus/icons-vue'
import {T} from '@/utils/i18n'

const props=defineProps({query:{type:Object,required:true},result:{type:Object,required:true},search:String,caption:String,selected:Number,columns:Boolean,filters:Array})
const hasActions=!!useSlots().primary
const technical=defineModel('technical',{type:Boolean,default:false})
const emit=defineEmits(['search'])
const expanded=ref(false)
const needle=ref(props.query.search||'')
watch(()=>props.query.search,v=>needle.value=v||'')
const filtered=computed(()=>props.filters?.filter(k=>{
 const v=props.query[k]
 return Array.isArray(v)?v.length:v!==null&&v!==undefined&&v!==''
}).length||0)
function find(){
 if(props.search)props.query.search=needle.value.trim()
 emit('search')
}
function resetSearch(){needle.value='';find()}
function resetAll(){
 needle.value=''
 reset()
}
function reset(){
 for(const k of props.filters||[]) props.query[k]=Array.isArray(props.query[k])?[]:null
 find()
}
</script>
<style scoped>
.record-panel{--pad:clamp(14px,1.5vw,22px);padding:0;overflow:hidden;min-width:0;border:1px solid var(--border-subtle);background:var(--surface-1);border-radius:15px;margin:0;box-shadow:none}
.record-tools,.actions,.bulk,.filters,footer,.workspace-primary{display:flex;flex-wrap:wrap;align-items:center;gap:10px;min-width:0}
.record-tools,footer,.filters,.bulk{padding:17px var(--pad)}
.record-tools{justify-content:space-between;gap:14px}
.actions{margin-left:auto}
.view-switch{display:flex;max-width:100%;background:var(--surface-2);border:1px solid var(--border-subtle);border-radius:10px;padding:2px}
.view-switch button{display:inline-flex;align-items:center;gap:5px;font:inherit;font-size:13px;min-width:0;padding:6px 9px;min-height:30px;cursor:pointer;border:0;border-radius:7px;color:var(--text-secondary);background:none;overflow-wrap:anywhere}
.view-switch button[aria-pressed=true]{background:var(--surface-1);color:var(--primary);box-shadow:var(--shadow-sm);font-weight:600}
.view-switch .el-icon{flex:none}
.lookup{position:relative;width:min(330px,100%);max-width:100%}
.lookup :deep(.el-input__wrapper){min-height:38px;padding-right:36px}
.lookup button{position:absolute;right:4px;top:3px;padding:6px;color:var(--text-secondary)}
.actions :deep(.el-button),.bulk :deep(.el-button),.workspace-primary :deep(.el-button){margin:0;min-height:36px;min-width:34px}
.actions button.selected{color:var(--primary);background:var(--primary-soft);border-color:transparent}
.filters{background:var(--app-bg);gap:14px;align-items:flex-end;border-block:1px solid var(--border-subtle)}
.filters :deep(.el-form-item){margin:0;min-width:0;max-width:100%}
.filters :deep(.el-select),.filters :deep(.el-input){width:min(210px,100%)}
.filters :deep(.el-date-editor){max-width:100%;width:320px}
.bulk{background:var(--primary-soft);font-size:14px;color:var(--primary)}
footer{padding-block:13px;font-size:13px;color:var(--text-secondary)}
footer>span{margin-right:auto}
footer .el-select{width:112px}
footer :deep(.el-pagination button),footer :deep(.el-pager li){background:transparent;border-radius:8px;min-width:30px}
footer :deep(.el-pager li.is-active){color:var(--primary);background:var(--primary-soft)}
.record-panel :deep(.el-table){width:100%;--el-table-row-hover-bg-color:var(--primary-soft);--el-table-header-bg-color:var(--app-bg);--el-table-border-color:var(--border-subtle)}
.record-panel :deep(.el-table__cell){padding:12px 5px}
.record-panel :deep(.el-table th){padding-block:9px;color:var(--text-secondary)}
.record-panel :deep(.el-table .cell){line-height:1.55}
.record-panel :deep(.el-table .el-button){min-height:34px;padding:5px 9px;border-color:transparent;background:transparent;box-shadow:none;color:var(--primary);font-weight:550;margin-inline:0}
.record-panel :deep(.el-table .el-button--danger){color:var(--el-color-danger)}
.record-panel :deep(.el-table .el-button:hover){background:var(--primary-soft)}
.record-panel :deep(.el-table .el-button.is-disabled){color:var(--text-tertiary);opacity:.6}
.record-panel :deep(.el-tag){font-size:12px;border:none;font-weight:500;border-radius:6px}
.record-panel :deep(.el-table tr:last-child td){border-bottom-color:transparent}
@media(max-width:690px){
 .record-tools{padding:12px;gap:8px}.lookup{width:100%}
 .actions{margin-left:0;gap:6px}
 .actions :deep(.el-button){font-size:13px;padding-inline:9px}
 .filters :deep(.el-form-item),.filters :deep(.el-select),.filters :deep(.el-input){width:100%}
 footer .el-select{width:94px}
 footer .el-pagination{order:3;width:100%;justify-content:center}
 footer :deep(.el-pager li){min-width:25px}
}
</style>
