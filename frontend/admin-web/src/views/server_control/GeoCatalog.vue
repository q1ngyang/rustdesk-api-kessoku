<template>
 <div class="geo-catalog">
  <h4>{{T('GeoSites')}}</h4>
  <p>{{T('GeoSiteHint')}}</p>
  <article v-for="n in ctx.nodes" :key="n.id" class="geo-group">
   <b>{{n.name}}</b> · {{n.address}}
   <GeoFields kind="site" :data="model.sites[n.id]||{}" @change="model.sites[n.id]=$event"/>
  </article>
  <details>
   <summary>{{T('GeoCityFiles')}}</summary>
   <p>{{T('GeoFilesHint')}}</p>
   <input type="file" accept=".tsv,.txt" :aria-label="T('GeoCityFiles')" @change="readCities"/>
   <span>{{ctx.cities.length}} · {{T('City')}}</span>
  </details>
  <h4>{{T('GeoProvider')}}</h4>
  <p>{{T('GeoNetworkHint')}}</p>
  <div v-for="(p,i) in model.policy.providers" :key="i" class="geo-row">
   <el-input :model-value="p.id" :placeholder="T('GeoProvider')" :aria-label="T('GeoProvider')" maxlength="64" @change="rename(p,$event)"/>
   <el-select class="grow" :model-value="p.asns" allow-create filterable multiple default-first-option :placeholder="'AS4134'" aria-label="ASN" @update:model-value="setNetworks(p,$event)">
    <el-option v-for="n in p.asns" :key="n" :value="n" :label="'AS'+n"/>
   </el-select>
   <el-button :icon="Delete" :disabled="references(p.id).length>0" :aria-label="T('Delete')" @click="model.policy.providers.splice(i,1)"/>
  </div>
  <el-button :icon="Plus" @click="model.policy.providers.push({id:'isp-'+newID().slice(0,6),asns:[]})">{{T('GeoAddNetwork')}}</el-button>
 </div>
</template>
<script setup>
import {inject,markRaw} from 'vue'
import {Delete,Plus} from '@element-plus/icons-vue'
import {ElMessage} from 'element-plus'
import {T} from '@/utils/i18n'
import {newID,numberToken,cityRows,starterCities} from './geoV2'
import GeoFields from './GeoFields.vue'
const ctx=inject('geoV2')
const props=defineProps({model:Object})
async function readCities(e){
 const file=e.target.files?.[0];e.target.value=''
 if(!file)return
 try{
  if(file.size>32*1024*1024)throw new Error()
  const rows=cityRows(await file.text())
  if(!rows.length)throw new Error()
  ctx.cities=markRaw(rows.concat(starterCities))
  ElMessage.success(T('City')+' · '+rows.length)
 }catch{ElMessage.error(T('GeoFilesHint'))}
}
function references(provider){
 const p=props.model.policy
 return p.forbid.map(f=>f.site).concat(p.rules.flatMap(r=>[r.controller,r.target].flatMap(s=>[s.include,s.exclude]))).filter(x=>x?.provider?.includes(provider))
}
function rename(p,name){
 if(!/^[a-z0-9_-]{1,64}$/i.test(name)||props.model.policy.providers.some(g=>g!==p&&g.id===name)){
  ElMessage.warning(T('GeoNetworkHint'));return
 }
 for(const f of references(p.id))f.provider=f.provider.map(s=>s===p.id?name:s)
 p.id=name
}
function setNetworks(p,values){
 const ns=values.map(numberToken)
 if(ns.some(n=>!n)){ElMessage.warning(T('ASNHelp'));return}
 p.asns=[...new Set(ns)]
}
</script>
