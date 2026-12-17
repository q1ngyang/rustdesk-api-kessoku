<template>
 <div class="geo-edit">
  <div class="geo-row">
   <div class="geo-field grow">{{T('FleetRuleName')}}<el-input v-model="rule.name" :aria-label="T('FleetRuleName')" maxlength="64"/></div>
   <div class="geo-field">{{T('GeoDirection')}}<el-select v-model="rule.direction" :aria-label="T('GeoDirection')">
    <el-option value="forward" :label="T('GeoForward')"/><el-option value="bidirectional" :label="T('GeoBoth')"/>
   </el-select></div>
   <el-button :icon="Switch" @click="swap">{{T('SwapSides')}}</el-button>
  </div>
  <div class="geo-pair">
   <section v-for="side in ['controller','target']" :key="side" class="geo-side">
    <h4><el-icon><Mouse v-if="side==='controller'"/><Monitor v-else/></el-icon>{{T(side==='controller'?'ControlSide':'RemoteSide')}}</h4>
    <GeoFields :data="rule[side].include||{}" @change="change(side,'include',$event)"/>
    <details :open="!!rule[side].exclude">
     <summary>{{T('Exclude')}} · {{T('GeoSkipRule')}}</summary>
     <GeoFields :data="rule[side].exclude||{}" @change="change(side,'exclude',$event)"/>
    </details>
   </section>
  </div>
  <div class="geo-field">{{T('GeoRelations')}}
   <el-checkbox-group v-model="rule.relations" :aria-label="T('GeoRelations')"><el-checkbox v-for="k in relations" :key="k" :value="k" :disabled="blocked(k)">{{T('Geo_'+k)}}</el-checkbox></el-checkbox-group>
  </div>
  <p>{{T('GeoMatchHint')}}</p>
  <div v-for="(g,j) in rule.groups" :key="j" class="geo-group">
   <div class="geo-row">
    <b>{{j?T('GeoBackup')+' '+j:T('GeoPrimary')}}</b>
    <el-select v-model="g.nodes" class="grow" multiple filterable :placeholder="T('GeoSelectNodes')" :aria-label="T('GeoSelectNodes')">
     <el-option v-for="n in ctx.nodes" :key="n.id" :value="n.id" :label="n.name" :disabled="rule.groups.some(q=>q!==g&&q.nodes.includes(n.id))"/>
    </el-select>
    <el-select v-model="g.strategy" :aria-label="T('FleetStrategy')">
     <el-option v-for="(label,key) in ctx.strategies" :key="key" :label="label" :value="key"/>
    </el-select>
    <el-button v-if="rule.groups.length>1" :icon="Delete" :aria-label="T('Delete')" @click="rule.groups.splice(j,1)"/>
   </div>
   <div class="geo-row" v-if="g.strategy==='priority'&&g.nodes.length>1">
    <span class="node-priority" v-for="(id,n) in g.nodes" :key="id">{{n+1}} · {{ctx.names[id]}}
     <button type="button" :disabled="n===0" :aria-label="T('MoveUp')" @click="move(g.nodes,n,-1)">←</button>
     <button type="button" :disabled="n===g.nodes.length-1" :aria-label="T('MoveDown')" @click="move(g.nodes,n,1)">→</button>
    </span>
   </div>
   <p v-if="g.strategy==='weighted'">{{T('GeoWeights')}} · {{g.nodes.map(id=>ctx.names[id]+' × '+ctx.nodes.find(n=>n.id===id)?.weight).join(' / ')}}</p>
  </div>
  <div class="geo-row">
   <el-button :icon="Plus" @click="rule.groups.push({strategy:'priority',nodes:[]})">{{T('GeoBackup')}}</el-button>
   <div class="geo-field grow">{{T('GeoEmpty')}}<el-select v-model="rule.on_empty" :aria-label="T('GeoEmpty')">
    <el-option v-for="k in fallback" :key="k" :value="k" :label="T('Geo_'+k)"/>
   </el-select></div>
  </div>
 </div>
</template>
<script setup>
import {inject} from 'vue'
import {Plus,Switch,Delete,Monitor,Mouse} from '@element-plus/icons-vue'
import {T} from '@/utils/i18n'
import {relations,fallback} from './geoV2'
import {move} from './fleet'
import GeoFields from './GeoFields.vue'
const props=defineProps({rule:Object})
const ctx=inject('geoV2')
function blocked(k){
 return !props.rule.relations.includes(k)&&(!ctx.fields.includes(k==='same_city'?'city_id':k.slice(5))||(k==='same_provider'&&!ctx.providers.length))
}
function swap(){
 const rule=props.rule
 ;[rule.target,rule.controller]=[rule.controller,rule.target]
}
function change(side,key,value){
 if(Object.keys(value).length)props.rule[side][key]=value
 else delete props.rule[side][key]
}
</script>
