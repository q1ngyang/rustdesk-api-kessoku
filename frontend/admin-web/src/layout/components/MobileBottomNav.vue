<template>
  <nav class="mobile-nav" :aria-label="T('Nav0')">
    <button v-for="item in items" :key="item.id" class="mobile-nav__item" :class="{ 'is-active': selected === item.id }" type="button"
      :title="T(item.title)" :aria-current="selected === item.id ? 'page' : undefined" @click="go(item)">
      <el-icon><component :is="item.icon"/></el-icon><span>{{ T(shortTitles[item.id] || item.title) }}</span>
    </button>
    <button class="mobile-nav__item" type="button" :aria-expanded="appStore.setting.mobileSidebarOpen" @click="appStore.openMobileSidebar()"><el-icon><Grid/></el-icon><span>{{ T('Nav56') }}</span></button>
  </nav>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { Grid } from '@element-plus/icons-vue'
import { useRouteStore } from '@/store/router'
import { useAppStore } from '@/store/app'
import { useUserStore } from '@/store/user'
import { T } from '@/utils/i18n'
import { useNavigation } from '../navigation'

const router = useRouter()
const routeStore = useRouteStore()
const appStore = useAppStore()
const userStore = useUserStore()
// Short labels only. Roles, destinations, and selected state come from the shared menu.
const shortTitles = {
  home: 'NavShortHome', devices: 'Nav54', books: 'NavShortBooks', team: 'Nav53',
  managed: 'NavShortManaged', people: 'NavShortPeople', relays: 'Nav55',
}
const { visible, selected } = useNavigation()
const items = computed(() => {
  const isAdmin = ['admin', 'super_admin'].includes(userStore.role)
  const ids = isAdmin ? ['team','managed',userStore.role === 'admin' ? 'people' : 'relays'] : ['home','devices','books']
  return routeStore.routes.length ? ids.map(id => visible.value.flatMap(g => g.items).find(i => i.id===id)).filter(Boolean) : []
})
const go = item => router.push(item.to)
</script>

<style scoped lang="scss">
.mobile-nav { position: fixed; right: 10px; bottom: calc(10px + env(safe-area-inset-bottom)); left: 10px; z-index: 26; display: flex; min-height: 61px; align-items: center; justify-content: space-around; padding: 4px 6px; border: 1px solid color-mix(in srgb, var(--border-strong) 70%, transparent); border-radius: 20px; background: color-mix(in srgb, var(--surface-1) 91%, transparent); box-shadow: var(--shadow-lg); backdrop-filter: blur(20px); }
.mobile-nav__item { display: flex; flex: 1; min-width: 0; padding: 2px 0; overflow-wrap: anywhere; min-height: 48px; align-items: center; justify-content: center; gap: 4px; border: 0; border-radius: 14px; background: transparent; color: var(--text-tertiary); cursor: pointer; flex-direction: column; }
.mobile-nav__item .el-icon { font-size: 19px; }.mobile-nav__item span { font-size: 10px; font-weight: 700; }.mobile-nav__item.is-active { background: var(--primary-soft); color: var(--primary); }
@media(min-width:691px){.mobile-nav{display:none}}
</style>
