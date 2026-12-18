<template>
  <div class="rail" :class="{mini}">
    <router-link class="brand" :to="visible.length > 1 ? '/user/overview' : '/'" @click="emit('navigate')">
      <DeploymentBrand v-if="mini || custom" :compact="mini"/>
      <template v-else><DeploymentAsset variant="logo" width="90%" :light-url="app.setting.branding.brand_logo_light_url" :dark-url="app.setting.branding.brand_logo_dark_url" alt="StarryDesk"/></template>
      <i v-if="!mini" class="band"></i>
    </router-link>
    <nav :aria-label="T('Nav0')">
      <section v-for="g in visible.slice(0,3)" :key="g.color" :style="{'--tone':'var(--kessoku-'+g.color+')'}">
        <strong v-if="!mini">{{ T(g.title) }}</strong>
        <router-link v-for="i in g.items" :key="i.id" :class="{chosen:selected===i.id}" :to="i.to" :title="T(i.title)" :aria-label="T(i.title)" @click="emit('navigate')">
          <el-icon><component :is="i.icon"/></el-icon><span v-if="!mini">{{ T(i.title) }}</span>
        </router-link>
      </section>
    </nav>
    <footer v-if="visible.length===4">
      <router-link to="/system/platform" :class="{chosen:section?.color==='blue'}" :title="T('Nav38')" :aria-label="T('Nav38')" @click="emit('navigate')">
        <el-icon><ElIconSetting/></el-icon><span v-if="!mini">{{ T('Nav38') }}</span>
      </router-link>
    </footer>
  </div>
</template>
<script setup>
import { computed } from 'vue'
import { useAppStore } from '@/store/app'
import DeploymentBrand from '@/components/brand/DeploymentBrand.vue'
import DeploymentAsset from '@/components/brand/DeploymentAsset.vue'
import { useNavigation } from '../navigation'
import { T } from '@/utils/i18n'
const emit = defineEmits(['navigate'])
const {visible,section,selected} = useNavigation()
const app = useAppStore()
const mini = computed(()=>app.setting.viewportWidth>1000 && app.setting.sideIsCollapse)
const custom = computed(()=>{
  const b = app.setting.branding
  return b.brand_icon_light_url || b.brand_icon_dark_url ||
    (b.admin_title && !['RustDesk API','StarryDesk','Kessoku Admin'].includes(b.admin_title)) || (b.admin_subtitle && b.admin_subtitle!=='KESSOKU')
})
</script>
<style scoped>
.rail{display:flex;flex-direction:column;height:100%;color:var(--text-secondary)}
nav{min-height:0;flex:1;overflow:auto;scrollbar-width:thin;padding:0 12px}
section{margin:18px 0}
strong{display:flex;align-items:center;gap:9px;font-weight:500;font-size:13px;padding:4px 12px 7px}
strong:before{content:"";width:6px;height:13px;flex:none;border-radius:9px;background:var(--tone)}
a{display:flex;align-items:center;position:relative;min-height:39px;padding:5px 13px;gap:13px;border-radius:8px;color:inherit;text-decoration:none;font-size:14px;overflow-wrap:anywhere}
.el-icon{flex:none;font-size:18px}
a:not(.brand):hover{background:var(--surface-2)}
.chosen{background:var(--primary-soft);color:var(--primary);font-weight:600}
.chosen:before{content:"";position:absolute;left:0;width:3px;height:18px;background:currentColor;border-radius:6px}
.brand{min-height:var(--header-height);justify-content:center;border-bottom:1px solid var(--border-subtle);border-radius:0;gap:9px}
.band{position:absolute;bottom:-2px;left:50%;transform:translateX(-50%);width:65%}
footer{padding:10px 12px;border-top:1px solid var(--border-subtle)}
footer .el-icon{color:var(--primary)}
.mini a{justify-content:center}
@media(max-height:830px){section{margin:9px 0}a{min-height:34px}strong{padding-block:3px}}
@media(max-width:1000px){a{min-height:44px}}
</style>
