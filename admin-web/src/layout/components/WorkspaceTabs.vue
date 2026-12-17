<template>
  <div v-if="section?.color==='blue'" class="workspace-heading">
    <div><h2>{{T('Nav38')}}</h2><p>{{T('PlatformIntro')}}</p></div>
    <router-link to="/system/server-control?view=status#setup-checks" class="tool-link">{{T('SetupTitle')}} →</router-link>
  </div>
  <div v-else-if="listing || section?.color==='yellow'" class="workspace-heading">
    <div><h2>{{T(current.title)}}</h2><p>{{T(current.hint)}}</p></div>
  </div>
  <div id="workspace-primary"/>
  <nav v-if="links.length > 1 && !editing" class="workspace-tabs" :aria-label="T(current.title)">
    <div ref="strip" class="tab-links">
    <router-link v-for="[to,label] in links" :key="to" v-slot="{href,navigate}" :to="bookTarget(to)" custom>
      <a :href="href" :class="{on:active(to)}" :aria-current="active(to)?'page':undefined" @click="navigate">{{T(label)}}</a>
    </router-link>
    </div>
    <label v-if="overflow" class="tab-picker">
      <el-icon aria-hidden="true"><ArrowDown/></el-icon>
      <select :aria-label="T('Nav56')+' · '+T(current.title)" :value="links.find(([to])=>active(to))?.[0]" @change="router.push(bookTarget($event.target.value))">
        <option v-for="[to,label] in links" :key="to" :value="to">{{T(label)}}</option>
      </select>
    </label>
  </nav>
</template>
<script setup>
import {ArrowDown} from '@element-plus/icons-vue'
import {computed,ref,watchPostEffect} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {T} from '@/utils/i18n'
import {useNavigation,groups} from '../navigation'
const {selected,section,current}=useNavigation()
const router=useRouter()
const route=useRoute()
const editing=computed(()=>/^\/user\/(add|edit|access)(\/|$)/.test(route.path))
const listing=computed(()=>!editing.value&&['devices','people','managed','audit','mine','shared','books'].includes(selected.value))
const tabs={
  mine:[['/my/connections','RemoteHistory'],['/my/loginLog','LoginLog']],
  books:[['/my/address_book_collection','Nav10'],['/my/address_book','DeviceEntry'],['/my/tag','Tags']],
  people:[['/user/index','UserManage'],['/user/group','GroupManage']],
  managed:[['/user/peer','Nav21'],['/user/deviceGroup','DeviceGroupManage']],
  shared:[['/user/addressBookName','Nav23'],['/user/addressBook','DeviceEntry'],['/user/tag','Tags']],
  audit:[['/auditConn','AuditConnLog'],['/auditFile','AuditFileLog'],['/loginLog','LoginLog'],['/userToken','UserToken']],
  relays:[['fleet','Nav30'],['relays','RelaysAndSimulation'],['rollout','RolloutTab']],
  geo:[['geo','GeoManaged'],['preview','GeoLegacyPreview']],
  events:[['events','EventsTab'],['audit','Audit'],['logs','Logs']],
}
const links=computed(()=>{
 if(section.value?.color==='blue') return groups[3].items.map(i=>[i.to,i.title])
 const links=tabs[selected.value] || []
 if(section.value?.color==='yellow')return links.map(([v,l])=>['/system/server-control?view='+v,l])
 return links.filter(([to])=>router.resolve(to).name && router.hasRoute(router.resolve(to).name) && router.resolve(to).matched.length>1)
})
const bookTarget=to=>['books','shared'].includes(selected.value)&&route.query.book?{path:to,query:{book:route.query.book}}:to
const active=to=>section.value?.color==='blue'?groups[3].items.find(i=>i.to===to)?.id===selected.value : to===route.path||(route.query.view && to.endsWith('?view='+route.query.view))||(!route.query.view&&to.endsWith('view=fleet')&&selected.value==='relays')
const strip=ref(null)
const overflow=ref(false)
function revealSelected(nav){
  const item=nav.querySelector('.on')
  if(!item) return
  const box=item.getBoundingClientRect()
  const bounds=nav.getBoundingClientRect()
  if(box.left<bounds.left || box.right>bounds.right){
    nav.scrollLeft+=(box.left+box.right-bounds.left-bounds.right)/2
  }
}
watchPostEffect(cleanup=>{
  const nav=strip.value
  if(!nav || !route.fullPath) return
  const measure=()=>{
    // Measure against the whole bar so the picker never causes its own overflow.
    const last=nav.lastElementChild
    if(!last) return
    const contentWidth=last.getBoundingClientRect().right-nav.getBoundingClientRect().left+nav.scrollLeft
    overflow.value=contentWidth>nav.parentElement.clientWidth+1
    revealSelected(nav)
  }
  const observer=new ResizeObserver(measure)
  observer.observe(nav)
  Array.from(nav.children).forEach(a=>observer.observe(a))
  measure()
  cleanup(()=>observer.disconnect())
})
</script>
<style scoped>
nav{display:flex;min-width:0;margin:12px 2.2vw 0;padding:0 2px;border-bottom:1px solid var(--border-subtle)}
.tab-links{min-width:0;display:flex;gap:24px;overflow-x:auto;overscroll-behavior-inline:contain;scrollbar-width:thin}
.tab-picker{position:relative;display:grid;place-items:center;flex:none;width:44px;background:var(--surface-1);border-radius:10px;color:var(--primary)}
.tab-picker:focus-within{outline:2px solid var(--primary);outline-offset:-3px}
.tab-picker select{position:absolute;inset:0;opacity:0;width:100%;height:100%;cursor:pointer}
a{flex:none;white-space:nowrap;font-size:14px;padding:11px 0;color:var(--text-secondary);text-decoration:none;border-bottom:3px solid transparent}
a:focus-visible{outline-offset:-2px}a:hover,.on{color:var(--primary);border-color:currentColor}
@media(max-width:690px){nav{margin-inline:14px}.tab-links{gap:15px}a{font-size:13px}}
</style>
