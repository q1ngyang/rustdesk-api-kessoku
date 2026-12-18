<template>
  <div class="web-entry">
    <header class="page-heading">
      <div><h2>{{ T('BrowserClient') }}</h2><p>{{ T('BrowserClientHint') }}</p></div>
      <a v-if="entry.targetOrigin" :href="entry.targetOrigin" class="standalone" target="_blank" rel="noopener noreferrer">
        {{ T('WebStandalone') }} <el-icon><TopRight/></el-icon>
      </a>
    </header>
    <section v-if="entry.state!=='ready'" class="panel notice">
      <el-icon><InfoFilled/></el-icon>
      <div v-if="entry.state==='switch'">
        <p>{{ T('WebSwitchHint') }}</p>
        <a :href="entry.workspace" target="_blank" rel="noopener noreferrer">{{ T('WebSwitch') }} · {{ entry.workspace }} <el-icon><TopRight/></el-icon></a>
      </div>
      <p v-else>{{ T(entry.state==='disabled'?'WebDisabled':'WebOriginInvalid') }}</p>
    </section>
    <div v-else class="columns">
      <section class="panel">
        <form @submit.prevent="connectByClient(peer)">
          <label for="web-remote-id"><el-icon><Monitor/></el-icon>{{ T('WebTarget') }}</label>
          <div class="input-row">
            <el-input id="web-remote-id" v-model="peer" size="large" clearable autocomplete="off" autocapitalize="none"
              :spellcheck="false" maxlength="256" placeholder="123 456 789"/>
            <el-button size="large" type="primary" native-type="submit" :disabled="!peer.trim()" :icon="TopRight">{{ T('Link') }}</el-button>
          </div>
          <p>{{ T('WebInputHint') }}</p>
        </form>
        <footer>
          <router-link to="/my/peer">{{ T('Nav8') }}</router-link>
          <router-link to="/my/address_book_collection">{{ T('Nav10') }}</router-link>
        </footer>
      </section>
      <section class="panel recent" v-loading="loading">
        <header><h3>{{ T('RecentBook') }}</h3><router-link to="/my/connections">{{ T('AllItems') }} ›</router-link></header>
        <div v-if="failed" class="note"><p>{{ T('ReadFailed') }}</p><el-button @click="load">{{ T('Refresh') }}</el-button></div>
        <p v-else-if="!recent.length && !loading" class="note">{{ T('HistoryEmpty') }}</p>
        <div v-for="item in recent" :key="item.id" class="device">
          <div><strong v-if="item.alias">{{ item.alias }}</strong><code>{{ item.id }}</code></div>
          <el-button link type="primary" :icon="TopRight" :aria-label="T('Link')+' '+item.id" @click="connectByClient(item.id)">{{ T('Link') }}</el-button>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue'
import { InfoFilled, Monitor, TopRight } from '@element-plus/icons-vue'
import { T } from '@/utils/i18n'
import { useAppStore } from '@/store/app'
import { connectByClient, webClientEntry } from '@/utils/peer'
import request from '@/utils/request'

const app = useAppStore()
const entry = computed(() => webClientEntry(app.setting.appConfig))
const peer = ref('')
const loading = ref(false)
const failed = ref(false)
const recent = ref([])
async function load () {
  if (entry.value.state !== 'ready' || loading.value) return
  loading.value = true
  failed.value = false
  try {
    const { data } = await request({ url: '/my/connections', params: { page: 1, page_size: 1 } })
    recent.value = (data.recent || []).slice(0, 6)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
watch(() => entry.value.state, load, { immediate: true })
</script>

<style scoped>
.web-entry{max-width:1120px;margin:auto;display:grid;gap:20px;overflow-wrap:anywhere;container-type:inline-size}
.web-entry .page-heading{margin:0}
.columns{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr);align-items:start;gap:20px}
.panel{min-width:0;background:var(--el-bg-color);border:1px solid var(--border-subtle);border-radius:16px;overflow:hidden}
a{color:var(--primary);text-decoration:none;font-size:14px}
a:hover{text-decoration:underline}
p{line-height:1.6;color:var(--text-secondary);font-size:14px;margin:0}
label,.standalone,.input-row,footer,.recent header,.device,.notice{display:flex;align-items:center;gap:10px}
label,h3{font-size:16px;font-weight:600;margin:0}
label .el-icon,.notice>.el-icon{color:var(--primary);font-size:22px;flex:none}
form,.notice{padding:26px}
.input-row{margin:20px 0 12px}
.input-row .el-input{flex:1;min-width:0}
.input-row .el-button{flex:none;white-space:nowrap;height:40px}
.device .el-button{flex:none;white-space:nowrap}
.input-row :deep(input){font:500 19px/1.3 monospace;letter-spacing:.035em}
footer,.recent header,.device,.note{padding:17px 24px}
footer{flex-wrap:wrap;gap:8px 22px;border-top:1px solid var(--border-subtle);background:var(--surface-2)}
.recent header,.device{justify-content:space-between;border-bottom:1px solid var(--border-subtle)}
.device:last-child{border:0}
.device strong{display:block;margin-bottom:4px}
.device code{font-size:15px}
.notice{align-items:start}
.notice p,.note p{margin-bottom:10px}
@container(max-width:760px){.columns{grid-template-columns:minmax(0,1fr)}}
@container(max-width:460px){form,.notice,.recent header,.device,.note,footer{padding:16px}.input-row{display:grid;grid-template-columns:minmax(0,1fr)}.input-row .el-input{width:100%}}
</style>
