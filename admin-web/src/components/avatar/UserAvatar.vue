<template>
  <span class="person-avatar" aria-hidden="true">
    <img v-if="src && failed!==src" :src="src" alt="" @error="failed=src"/>
    <template v-else>{{Array.from(user.nickname || user.username || '?')[0].toUpperCase()}}</template>
  </span>
</template>
<script setup>
import {computed,ref} from 'vue'
const props=defineProps({user:{type:Object,required:true}})
const failed=ref('')
const src=computed(()=>{
  const value=props.user.avatar || ''
  return /^\/media\/avatars\/[\w.-]+$/.test(value) && !value.includes('..') ? value : ''
})
</script>
<style scoped>
.person-avatar{display:inline-grid;place-items:center;flex:none;width:34px;height:34px;overflow:hidden;border-radius:50%;background:var(--primary-soft);color:var(--primary);vertical-align:middle;font-weight:600;font-size:15px}
.person-avatar img{display:block;width:100%;height:100%;object-fit:cover}
</style>
