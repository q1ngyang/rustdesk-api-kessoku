<template>
  <section id="static-routes" ref="anchor" class="route-builder">
    <button type="button" class="open-builder" :aria-expanded="expanded" @click="expanded=!expanded">
      <el-icon><MapLocation/></el-icon><strong>{{T('RouteBuilder')}}</strong><span>{{T(expanded?'FleetHide':'Edit')}}</span>
    </button>
    <div v-if="expanded">
      <p>{{T('StaticScope')}}</p>
      <el-alert v-if="!servers.length" :title="T('NoStaticNodes')" type="info" :closable="false"/>
      <template v-else>
        <div class="bar">
          <el-input v-model="form.name" maxlength="60" :placeholder="T('FleetRuleName')" :aria-label="T('FleetRuleName')"/>
          <el-button @click="form.ends.reverse()">{{T('SwapSides')}}</el-button>
          <el-button @click="form.ends[1]={...form.ends[0]}">{{T('SameArea')}}</el-button>
        </div>
        <div class="pair">
          <fieldset v-for="(entry,i) in form.ends" :key="i">
            <legend>{{T(i?'RemoteSide':'ControlSide')}} · {{i?'B':'A'}}</legend>
            <EndpointFields :point="entry"/>
          </fieldset>
        </div>
        <el-checkbox v-model="form.symmetric">{{T('MatchReverse')}}</el-checkbox>
        <label>{{T('RouteTargets')}}<el-select v-model="form.nodes" multiple :placeholder="T('FleetSelectNodesInOrder')">
          <el-option v-for="s in servers" :key="s" :value="s"/>
        </el-select></label>
        <el-checkbox v-model="form.except">{{T('AddException')}}</el-checkbox>
        <fieldset v-if="form.except">
          <legend>{{T('AddException')}}</legend>
          <p>{{T('ExceptionHint')}}</p>
          <el-radio-group v-model="form.side">
            <el-radio value="0">{{T('ControlSide')}}</el-radio>
            <el-radio value="1">{{T('RemoteSide')}}</el-radio>
            <el-radio value="both">{{T('EitherSide')}}</el-radio>
          </el-radio-group>
          <EndpointFields :point="form.exclude"/>
          <label>{{T('OtherTargets')}}<el-select v-model="form.alternate" multiple :placeholder="T('FleetSelectNodesInOrder')">
            <el-option v-for="s in servers" :key="s" :value="s"/>
          </el-select></label>
        </fieldset>
        <p v-if="error" role="status">{{error}}</p>
        <template v-else>
          <strong>{{T('RulePreview')}}</strong>
          <div v-for="r in rules" :key="r.name" class="expression">
            <b>{{r.name}}</b>
            <code>{{r.match.client_a}} {{r.symmetric?'↔':'→'}} {{r.match.client_b}}</code>
            <span>{{r.relays.join(' → ')}}</span>
          </div>
        </template>
        <p>{{T('DraftOnly')}}</p>
        <el-button type="primary" :disabled="!!error || busy" @click="append">{{T('AddToConfig')}}</el-button>
      </template>
    </div>
  </section>
</template>
<script setup>
import {computed,ref,reactive,watch,nextTick} from 'vue'
import {useRoute} from 'vue-router'
import {MapLocation} from '@element-plus/icons-vue'
import {ElMessage} from 'element-plus'
import {T} from '@/utils/i18n'
import {buildPairRules} from './routePolicy'
import EndpointFields from './EndpointFields.vue'
const props=defineProps({model:Object,busy:Boolean})
const emit=defineEmits(['update'])
const route=useRoute()
const anchor=ref(null)
const expanded=ref(false)
watch(()=>route.hash,async hash=>{
 if(hash==='#static-routes'){
   expanded.value=true
   await nextTick()
   anchor.value?.scrollIntoView({block:'start'})
 }
},{immediate:true})
const servers=computed(()=>Array.isArray(props.model.relay_servers)?props.model.relay_servers.filter(s=>typeof s==='string'):[])
const existing=computed(()=>props.model.geo?.rules||[])
const form=reactive({name:'',ends:[{},{}],nodes:[],symmetric:true,except:false,exclude:{},side:'both',alternate:[]})
const candidate=computed(()=>{
 try{return {value:buildPairRules(form,servers.value,existing.value)}}
 catch(err){return {error:err.message}}
})
const rules=computed(()=>candidate.value.value)
const error=computed(()=>{
 if(rules.value)return ''
 return T(({name:'FleetEnterADistinctNonEmptyName',match:'ChooseEndpoints',node:'FleetSelectNodesInOrder',same:'ChooseAlternative',exclude:'ChooseEndpoints',asn:'ASNHelp'})[candidate.value.error]||'ParamsError')
})
function append(){
 if(!rules.value || props.busy)return
 const updated={...props.model,geo:{...props.model.geo,enabled:true,rules:[...rules.value,...existing.value]}}
 emit('update',updated)
 expanded.value=false
 form.name=''
 ElMessage.success(T('DraftDirty'))
}
</script>
<style scoped>
.route-builder{border:1px solid var(--border-subtle);background:var(--surface-1);border-radius:14px;padding:12px 16px;margin:12px 0;scroll-margin-top:96px;overflow-wrap:anywhere;container-type:inline-size}
.open-builder,.bar{display:flex;gap:10px;flex-wrap:wrap;align-items:center}
.open-builder{width:100%;background:none;border:0;font:inherit;cursor:pointer;color:var(--text-primary);text-align:start;padding:5px}
.open-builder span{color:var(--primary);margin-left:auto;font-size:14px}
.bar .el-input{flex:1 1 230px}
.bar .el-button{margin:0}
p,label,.expression{font-size:14px;line-height:1.65;color:var(--text-secondary);display:block}
.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
fieldset{min-width:0;margin:12px 0 0;padding:12px 14px;border-radius:12px;border:1px solid var(--border-subtle)}
legend{font-size:14px;color:var(--primary);font-weight:600}
.el-checkbox{display:flex;height:auto;margin:16px 0;white-space:normal}
.expression{background:var(--surface-2);padding:12px;margin-top:8px;border-radius:10px}
.expression code{display:block;line-height:1.8}
@container(max-width:720px){.pair{grid-template-columns:1fr}.route-builder .el-button{max-width:100%;height:auto;white-space:normal}}
</style>
