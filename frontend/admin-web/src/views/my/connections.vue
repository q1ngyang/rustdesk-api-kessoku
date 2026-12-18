<template>
  <div class="connections">
    <RecordPanel caption="RemoteHistory" :query="query" :result="result" :search="T('SearchDevice')"
      :filters="['dates']" @search="search">
      <template #primary>
        <el-button type="primary" :icon="Clock" :disabled="!ready" @click="drawer=true">{{T('RecentBook')}}</el-button>
      </template>
      <template #actions>
        <div class="directions" role="group" :aria-label="T('RemoteHistory')">
          <button v-for="[id,name] in directions" :key="id" :aria-pressed="query.direction===id"
            @click="query.direction=id;search()">{{T(name)}}</button>
        </div>
      </template>
      <template #filters>
        <el-form-item :label="T('DateRange')"><DateRangeFilter v-model="query.dates"/></el-form-item>
      </template>
      <div v-loading="result.loading">
        <div class="history-line head" aria-hidden="true">
          <span>{{T('Time')}}</span><span>{{T('MySide')}}</span><span>{{T('HistoryDirection')}}</span>
          <span>{{T('OtherSide')}}</span><span>{{T('HistoryDuration')}}</span><span>{{T('Actions')}}</span>
        </div>
        <article v-for="row in result.list" :key="row.id" class="history-line entry">
          <DateTimeCell :value="row.started" unix class="stamp"/>
          <div class="my-side"><small>{{T('MySide')}}</small><strong>{{row.my_device || row.my_id}}</strong>
            <span v-if="row.my_device">{{row.my_id}}</span></div>
          <span class="arrow" :class="{incoming:!row.sent}">
            <el-icon><Right v-if="row.sent"/><Back v-else/></el-icon>{{T(row.sent?'HistorySent':'HistoryReceived')}}
          </span>
          <div class="their-side"><small>{{T('OtherSide')}}</small><strong v-if="row.alias">{{row.alias}}</strong>
            <button class="copy-value" :aria-label="T('Copy')+' '+row.remote_id" @click="handleClipboard(row.remote_id,$event)">
              {{row.remote_id}} <el-icon><CopyDocument/></el-icon>
            </button>
          </div>
          <span class="duration">{{duration(row)}}</span>
          <div class="save">
            <span v-if="row.saved"><el-icon><Check/></el-icon> {{T('Saved')}}</span>
            <el-button v-else link type="primary" :icon="Plus" :loading="saving===row.remote_id" :disabled="!!saving"
              @click="save(row)">{{T('AddToAddressBook')}}</el-button>
          </div>
        </article>
        <el-empty v-if="!result.list.length && !result.loading" :description="T('HistoryEmpty')" :image-size="68"/>
      </div>
    </RecordPanel>
    <p class="hint">{{T('HistoryCoverage')}}</p>
    <el-drawer v-model="drawer" size="min(440px,100vw)" :title="T('RecentBook')">
      <div class="toggle">
        <strong>{{T('RecentSync')}}</strong>
        <el-switch :model-value="sync" :loading="changing" :aria-label="T('RecentSync')" @change="toggle"/>
      </div>
      <p class="hint">{{T('RecentExplain')}}</p>
      <div v-for="item in recent" :key="item.id" class="recent">
        <el-icon><Monitor/></el-icon>
        <span><strong v-if="item.alias">{{item.alias}}</strong>{{item.id}}</span>
        <el-button v-if="appStore.webClientEnabled" type="primary" link @click="connectByClient(item.id)">{{T('Link')}}</el-button>
        <el-button :icon="CopyDocument" :aria-label="T('Copy')+' '+item.id" @click="handleClipboard(item.id,$event)">{{T('Copy')}}</el-button>
      </div>
      <el-empty v-if="!recent.length" :description="T('HistoryEmpty')" :image-size="68"/>
    </el-drawer>
  </div>
</template>

<script setup>
import { reactive,ref,watch } from 'vue'
import { Back,Check,Clock,CopyDocument,Monitor,Plus,Right } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { T } from '@/utils/i18n'
import { useAppStore } from '@/store/app'
import { connectByClient } from '@/utils/peer'
import request from '@/utils/request'
import { handleClipboard } from '@/utils/clipboard'
import { create } from '@/api/my/address_book'
import RecordPanel from '@/components/common/RecordPanel.vue'
import DateRangeFilter from '@/components/common/DateRangeFilter.vue'
import DateTimeCell from '@/components/common/DateTimeCell.vue'

const appStore=useAppStore()
const directions=[['','HistoryAll'],['sent','HistorySent'],['received','HistoryReceived']]
const query=reactive({page:1,page_size:10,direction:'',search:'',dates:[]})
const result=reactive({list:[],total:0,loading:false})
const drawer=ref(false),recent=ref([]),sync=ref(false),changing=ref(false),ready=ref(false),saving=ref('')
let current=0
async function load(){
  const version=++current
  result.loading=true
  const {dates,...params}=query
  if(dates?.length) [params.from,params.until]=dates
  try{
    const {data}=await request({url:'/my/connections',params})
    if(version!==current)return
    result.list=data.list
    result.total=data.total
    recent.value=data.recent
    if(!changing.value)sync.value=data.sync
    ready.value=true
  }catch{
    if(version===current){result.list=[];result.total=0;ready.value=false}
  }finally{
    if(version===current)result.loading=false
  }
}
function search(){
  if(query.page===1)load()
  else query.page=1
}
watch(()=>query.page,load,{immediate:true})
watch(()=>query.page_size,search)
function duration(row){
  if(!row.ended||row.ended<row.started)return T('HistoryUnclosed')
  const s=row.ended-row.started
  return [Math.floor(s/3600), Math.floor(s/60)%60, s%60].map(n=>String(n).padStart(2,'0')).join(':')
}
async function save(row){
  if(saving.value)return
  saving.value=row.remote_id
  try{
    await create({id:row.remote_id,collection_id:0,tags:[]})
    ElMessage.success(T('Saved'))
    await load()
  }catch{ /* The request interceptor reports the error. */ }
  finally{saving.value=''}
}
async function toggle(enabled){
  if(changing.value)return
  changing.value=true
  try{
    const {data}=await request({url:'/my/connections/sync',method:'post',data:{enabled}})
    sync.value=data.sync
    ElMessage.success(T('Saved'))
  }catch{ /* Keep the last confirmed value. */ }
  finally{changing.value=false}
}
</script>

<style scoped>
.connections{min-width:0}
.directions,.arrow,.recent,.toggle{display:flex;align-items:center;gap:7px}
.directions{background:var(--el-fill-color-light);border-radius:9px;padding:3px;gap:2px;flex-wrap:wrap}
.directions button{font:inherit;cursor:pointer;color:var(--text-secondary);border:none;background:none;padding:7px 10px;border-radius:7px}
.directions button[aria-pressed=true]{background:var(--surface-1);color:var(--el-color-primary);box-shadow:0 1px 4px #0001}
.history-line{display:grid;grid-template-columns:1fr 1.3fr 1.1fr 1.3fr 1fr 1.25fr;align-items:center;gap:14px;padding:17px 22px;border-top:1px solid var(--border-subtle);overflow-wrap:anywhere;font-variant-numeric:tabular-nums}
.head{color:var(--text-secondary);background:var(--el-fill-color-lighter);padding-block:12px;font-size:13px}
.entry:hover{background:var(--el-fill-color-lighter)}
.entry small{display:none}
.entry strong,.recent strong{display:block;margin-bottom:5px}
.arrow{color:var(--el-color-primary);font-weight:550}
.incoming{color:var(--el-color-success)}
.arrow i{flex-shrink:0}
.hint,.my-side span,.save span{color:var(--text-secondary);font-size:13px;line-height:1.65}
.hint{margin:13px 4px 20px}
.save :deep(.el-button){white-space:normal;text-align:start;line-height:1.45;height:auto}
.toggle{justify-content:space-between}
.recent{border-top:1px solid var(--border-subtle);padding:15px 0;gap:12px}
.recent>span{flex:1;min-width:0;overflow-wrap:anywhere}
.recent{flex-wrap:wrap}
.recent .el-button{margin:0}
@media(max-width:1090px){
  .head{display:none}
  .entry{grid-template-columns:minmax(0,1fr) minmax(0,1fr);grid-template-areas:"time direction" "my other" "duration save";gap:12px;padding:16px}
  .entry small{display:block;margin-bottom:4px;color:var(--text-secondary)}
  .stamp{grid-area:time}.my-side{grid-area:my}.their-side{grid-area:other}.arrow{grid-area:direction}.duration{grid-area:duration}.save{grid-area:save}
}
@media(max-width:520px){
  .directions{gap:0;flex:1;justify-content:space-around}
  .directions button{padding:7px 5px;font-size:13px}
  .connections :deep(.actions){gap:6px}
  .connections :deep(.actions .el-button){padding-inline:8px;margin:0}
  .connections :deep(.record-tools .lookup){width:100%}
  .entry{align-items:start}
  .save{align-self:center}
}
</style>
