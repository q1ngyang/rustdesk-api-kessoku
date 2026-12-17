<template>
 <div class="geo-fields">
  <div class="geo-field" v-for="field in visible" :key="field">
   <span>{{label(field)}}</span>
   <el-input v-if="field==='org' && !multiple" :model-value="data.org" maxlength="128" :aria-label="label(field)" clearable @update:model-value="set(field,$event)"/>
   <el-select v-else :model-value="data[field]" :multiple="multiple||field==='asns'" :filterable="field!=='continent'"
    :aria-label="label(field)" clearable collapse-tags collapse-tags-tooltip :max-collapse-tags="3" default-first-option
    :allow-create="['org','asn','asns'].includes(field)||(field==='city_id'&&!!numberToken(query))" :placeholder="placeholder(field)"
    :filter-method="field==='city_id'?searchCity:undefined" :disabled="isMissing(field)"
    @visible-change="open=>{if(!open)query=''}" @update:model-value="set(field,$event)">
    <el-option v-for="o in options(field)" :key="o.value" :value="o.value" :label="o.label"/>
   </el-select>
   <small v-if="isMissing(field)">{{T('GeoNoDatabase')}}</small>
  </div>
 </div>
</template>
<script setup>
import {computed, inject, ref} from 'vue'
import {ElMessage} from 'element-plus'
import {T} from '@/utils/i18n'
import {fields,numberToken,citySearch} from './geoV2'
import {areaOf} from './routePolicy'
const props=defineProps({data:Object,kind:{type:String,default:'filter'}})
const emit=defineEmits(['change'])
const ctx=inject('geoV2')
const query=ref('')
const multiple=computed(()=>['filter','ban'].includes(props.kind))
const visible=computed(()=>({
 site:['country','continent','city_id','asns'],
 facts:fields.filter(f=>f!=='provider'),
 ban:fields.filter(f=>f!=='org')
}[props.kind]||fields))
const list=x=>Array.isArray(x)?x:x?[x]:[]
const label=k=>k==='country'?T('FleetCountriesOrRegions'):k==='continent'?T('Continent'):k==='city_id'?T('City')+' · GeoNames ID':k==='org'?T('GeoOrg'):k==='provider'?T('GeoProvider'):'ASN'
const placeholder=k=>['asn','asns'].includes(k)?'AS4134':k==='city_id'?T('GeoCityHint'):k==='org'?'China Telecom':k==='provider'&&!ctx.providers.length?T('GeoAddNetwork'):T('GeoAny')
const searchCity=s=>{query.value=s}
const isMissing=k=>props.kind==='filter'&&!ctx.fields.includes(k)&&!props.data[k]
function options(field){
 if(field==='country')return ctx.countries
 if(field==='continent')return ctx.continents
 if(field==='city_id')return citySearch(ctx.cities,query.value,list(props.data.city_id))
 const values=field==='provider'?ctx.providers.map(p=>p.id).filter(Boolean):list(props.data[field])
 return [...new Set(values)].map(value=>({value,label:String(value)}))
}
function set(field,value){
 const next={...props.data}
 let items=list(value)
 if(['city_id','asn','asns'].includes(field)){
  items=items.map(numberToken)
  if(items.some(n=>!n)){ElMessage.warning(T(field==='city_id'?'GeoCityHint':'ASNHelp'));return}
 }
 if(items.length)next[field]=(multiple.value||field==='asns')?[...new Set(items)]:items[0]
 else delete next[field]
 if(field==='country'&&!multiple.value){
  const area=areaOf(next.country)
  if(area)next.continent=area
  else delete next.continent
 }
 if(field==='city_id'&&items.length&&!multiple.value){
  const city=ctx.cities.find(c=>c.id===next.city_id)
  if(city){next.country=city.country;next.continent=areaOf(city.country)}
 }
 emit('change',next)
}
</script>
