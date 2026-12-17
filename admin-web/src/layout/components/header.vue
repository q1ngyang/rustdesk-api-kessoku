<template>
  <div class="topbar">
    <button class="topbar__menu" type="button" :aria-expanded="appStore.setting.viewportWidth<=1000 ? appStore.setting.mobileSidebarOpen : !appStore.setting.sideIsCollapse" aria-controls="workspace-navigation" :aria-label="T('ToggleNavigation')" @click="toggleNavigation"><el-icon><Menu/></el-icon></button>
    <div class="topbar__heading"><h1 v-if="appStore.setting.viewportWidth>1000">{{ pageTitle }}</h1>
      <DeploymentAsset v-else variant="logo" width="min(110px,100%)" :light-url="appStore.setting.branding.brand_logo_light_url" :dark-url="appStore.setting.branding.brand_logo_dark_url" alt="StarryDesk"/></div>
    <router-link v-if="visible.length===4" to="/system/directory" class="directory-link" :aria-label="T('Nav1')"><el-icon><ElIconGrid/></el-icon><span>{{ T('Nav1') }}</span></router-link>
    <Setting/>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { Menu } from '@element-plus/icons-vue'
import DeploymentAsset from '@/components/brand/DeploymentAsset.vue'
import Setting from '@/layout/components/setting/index.vue'
import { useAppStore } from '@/store/app'
import { T } from '@/utils/i18n'

const appStore = useAppStore()
const route = useRoute()
import { useNavigation } from '../navigation'
const { visible, section, current } = useNavigation()
const pageTitle = computed(() => current.value ? [appStore.setting.viewportWidth>1000 ? T(section.value.title) : '',T(current.value.title)].filter(Boolean).join('   /   ') : T(route.meta?.title || 'Overview'))
const toggleNavigation = () => {
  if (appStore.setting.viewportWidth <= 1000) appStore.openMobileSidebar()
  else appStore.sideCollapse()
}
</script>

<style scoped lang="scss">
.topbar { display: flex; box-sizing: border-box; height: 100%; align-items: center; gap: 12px; padding: 0 clamp(14px, 2vw, 28px); }
.topbar__menu { display: grid; width: 38px; height: 38px; flex: 0 0 auto; place-items: center; border: 0; border-radius: 12px; background: transparent; color: var(--text-secondary); cursor: pointer; transition: color var(--motion-fast), background var(--motion-fast); }
.topbar__menu:hover { background: var(--surface-3); color: var(--primary); }.topbar__menu:focus-visible { outline: 3px solid var(--focus-ring); outline-offset: 1px; }
.topbar__heading { display: flex; min-width: 0; flex-direction: column; }.topbar__heading h1 { margin: 0; color: var(--text-primary); font-size: 17px; font-weight: 760; letter-spacing: -.02em; }
@media (max-width: 520px) { .topbar { gap: 8px; padding-inline: 10px; }.topbar__heading h1 { max-width: 42vw; overflow: hidden; font-size: 15px; text-overflow: ellipsis; white-space: nowrap; } }
.topbar__heading{flex:1}.directory-link{display:flex;align-items:center;gap:8px;font-weight:600;color:var(--primary);text-decoration:none;padding:10px;background:var(--primary-soft);border-radius:8px}
@media(max-width:760px){.directory-link span{display:none}.topbar__heading h1{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:14px}.topbar{gap:3px}}
</style>
