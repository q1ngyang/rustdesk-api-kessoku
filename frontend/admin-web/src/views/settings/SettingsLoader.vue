<template>
  <!-- Route transitions must retain one element when a skeleton becomes slot content. -->
  <div class="settings-loader" :aria-busy="state==='loading'">
  <el-skeleton v-if="state==='loading'" :rows="5" animated/>
  <el-result v-else-if="state==='failed'" icon="warning" :title="T('LoadProblem')">
    <template #extra><el-button @click="read">{{T('Refresh')}}</el-button></template>
  </el-result>
  <slot v-else/>
  </div>
</template>

<script setup>
import {onMounted,ref} from 'vue'
import {T} from '@/utils/i18n'
const props=defineProps({load:{type:Function,required:true}})
const state=ref('loading')
async function read(){
  state.value='loading'
  try{
    await props.load()
    state.value='ready'
  }catch{
    state.value='failed'
  }
}
onMounted(read)
</script>
<style scoped>.settings-loader{min-width:0}</style>
