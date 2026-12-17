<template>
  <div class="criteria">
    <label>{{T('Continent')}}
      <el-select v-model="values.continent" clearable :placeholder="T('FleetAllRegions')">
        <el-option v-for="a in areas" :key="a.key" :value="a.key" :label="a.label"/>
      </el-select>
    </label>
    <label>{{T('Country')}}
      <el-select v-model="values.country" clearable filterable :placeholder="T('FleetAllRegions')">
        <el-option v-for="c in countries" :key="c.code" :value="c.code" :label="c.label"/>
      </el-select>
    </label>
    <label>{{T('City')}}<el-input v-model="values.city" maxlength="96" placeholder="Shanghai"/></label>
    <label>ASN<el-input v-model="values.asn" maxlength="12" placeholder="AS4134"/></label>
    <label>{{T('ISPName')}}<el-input v-model="values.isp" maxlength="96" placeholder="China Telecom"/></label>
  </div>
</template>
<script setup>
import {computed} from 'vue'
import {T} from '@/utils/i18n'
import {useAppStore} from '@/store/app'
import {regionOptions} from './regionOptions'
import {areaOptions} from './routePolicy'
const app=useAppStore()
const props=defineProps({point:Object})
const values=computed(()=>props.point)
const countries=computed(()=>regionOptions(app.setting.lang))
const areas=computed(()=>areaOptions(T))
</script>
<style scoped>
.criteria{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(158px,100%),1fr));gap:10px}
.criteria label{font-size:13px;display:grid;gap:6px;min-width:0;line-height:1.5}
.criteria label:last-child{grid-column:1/-1}
</style>
