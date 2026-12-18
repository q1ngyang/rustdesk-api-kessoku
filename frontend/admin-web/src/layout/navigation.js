import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useAppStore } from '@/store/app'
import { useUserStore } from '@/store/user'
import { useRouteStore } from '@/store/router'

// The directory, rail, breadcrumbs and phone shortcuts share these destinations.
const layout = [
  ['pink', 5, 'User', [
    ['home', 'House', '/'], ['devices', 'Monitor', '/my/peer'],
    ['books', 'Notebook', '/my/address_book_collection', ['/my/address_book','/my/tag']],
    ['mine','Clock','/my/connections',['/my/loginLog']], ['about','InfoFilled','/my/about',['/about']],
    ['web','Platform','/my/web-client',[], 'BrowserClient', 'BrowserClientHint'],
  ]],
  ['red', 16, 'Avatar', [
    ['team','DataAnalysis','/user/overview'], ['people','User','/user/index',['/user/group','/user/add','/user/edit/','/user/access/']],
    ['managed','Monitor','/user/peer',['/user/deviceGroup']],
    ['shared','Collection','/user/addressBookName',['/user/addressBook','/user/tag']],
    ['audit','DocumentChecked','/auditConn',['/auditFile','/loginLog','/userToken']],
  ]],
  ['yellow', 27, 'Connection', [
    ['status','Odometer','/system/server-control?view=status'],
    ['relays','Share','/system/server-control?view=fleet'],
    ['geo','MapLocation','/system/server-control?view=geo'],
    ['events','Bell','/system/server-control?view=events'],
    ['config','SetUp','/system/server-control?view=config'],
  ]],
  ['blue', 38, 'Setting', [
    ['auth','Lock','/system/platform?view=auth',['/oauth']],
    ['sessions','Timer','/system/platform'], ['retention','Document','/system/platform?view=retention'],
    ['connect','Link','/system/platform?view=connect'], ['brand','Brush','/system/branding',['/system/announcement']],
    ['ip','Location','/system/geoip'], ['deploy','Tools','/system/platform?view=deploy'],
  ]],
]
export const groups = layout.map(([color, start, icon, items]) => ({
  color, icon, title:'Nav'+start, items: items.map(([id, symbol, to, aliases=[], title, hint], i) => ({
    id, to, aliases, icon:'ElIcon'+symbol, title:title || 'Nav'+(start+1+i*2), hint:hint || 'Nav'+(start+2+i*2),
  })),
}))
export function useNavigation () {
  const route = useRoute()
  const user = useUserStore()
  const app = useAppStore()
  const routeStore = useRouteStore()
  const visible = computed(() => {
    const names = new Set(routeStore.routes.flatMap(parent => parent.children.map(c => c.name)))
    return groups.map((g,i) => ({ ...g, items:g.items.filter(item => {
      if (item.id==='web') return app.webClientEnabled && names.has('MyWebClient')
      if (!i) return true
      if (i===1 && item.id !== 'audit') return names.has('UserList')
      return user.role==='super_admin' && names.has('PlatformSettings')
    }) })).filter(g => g.items.length)
  })
  const selected = computed(() => {
    const q = route.query.view
    if (route.name==='ServerControl') return ({fleet:'relays',rollout:'relays',relays:'relays',geo:'geo',preview:'geo',events:'events',logs:'events',audit:'events',config:'config'})[q] || 'status'
    if (route.name==='PlatformSettings') return ['auth','retention','connect','deploy'].includes(q) ? q : 'sessions'
    return groups.flatMap(g=>g.items).find(x=>x.to===route.path || x.aliases.some(a=>a.endsWith('/') ? route.path.startsWith(a) : route.path===a))?.id
  })
  const section = computed(()=>visible.value.find(g=>g.items.some(i=>i.id===selected.value)))
  const current = computed(()=>section.value?.items.find(i=>i.id===selected.value))
  return {visible,selected,section,current}
}
