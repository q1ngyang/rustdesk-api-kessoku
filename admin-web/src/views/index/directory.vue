<template>
  <section class="directory">
    <h2>{{ T('Nav1') }}</h2>
    <div class="directory-intro"><p>{{ T('Nav3') }}</p><router-link :to="{name:'MyInfo',hash:'#account'}">{{T('AccountAndSecurity')}} →</router-link></div>
    <div class="groups">
      <article v-for="g in visible" :key="g.color" :style="{'--tone':'var(--kessoku-'+g.color+')'}">
        <h3><el-icon><component :is="'ElIcon'+g.icon"/></el-icon>{{ T(g.title) }}</h3>
        <router-link v-for="i in g.items" :key="i.id" :to="i.to">
          <div><b>{{ T(i.title) }}</b><small>{{ T(i.hint) }}</small></div><el-icon><ElIconArrowRight/></el-icon>
        </router-link>
      </article>
    </div>
  </section>
</template>
<script setup>
import {useNavigation} from '@/layout/navigation'
import {T} from '@/utils/i18n'
const {visible}=useNavigation()
</script>
<style scoped>
.directory-intro{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;margin:4px 0 15px}
.directory-intro a{color:var(--primary);border:none;padding:6px 0}

.groups{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));align-items:start;gap:16px;margin-top:24px}
h2{font-size:27px;margin:6px 0}p,small{color:var(--text-secondary)}
article{padding:0 19px 6px;border-radius:14px;border:1px solid var(--border-subtle);background:var(--surface-1);overflow-wrap:anywhere}
article:before{content:"";display:block;height:4px;width:54px;background:var(--tone);border-radius:0 0 4px 4px}
h3,a{display:flex;align-items:center;gap:12px}h3{font-size:16px}
h3 .el-icon{width:36px;height:36px;flex:none;background:color-mix(in srgb,var(--tone) 20%,transparent);border-radius:10px}
a{justify-content:space-between;color:inherit;text-decoration:none;padding:14px 0;border-top:1px solid var(--border-subtle)}
a:hover{color:var(--primary)}small{display:block;margin-top:6px;line-height:1.55}
@media(max-width:1200px){.groups{grid-template-columns:1fr 1fr}}
@media(max-width:690px){.groups{grid-template-columns:1fr}}
</style>
