<template>
  <div class="book-space">
    <Teleport v-if="!shared||isSuperAdmin" to="#workspace-primary"><el-button type="primary" :icon="Plus" @click="toAdd">{{T('AddBook')}}</el-button></Teleport>
    <aside>
      <section v-loading="listRes.loading">
        <header><h3>{{T('AddressBooks')}}</h3><el-button :icon="Refresh" circle :aria-label="T('Refresh')" @click="refresh"/></header>
        <div v-if="shared&&isSuperAdmin" class="owner">
          <el-select v-model="listQuery.user_id" filterable clearable :placeholder="T('Owner')" :aria-label="T('Owner')" @change="handlerQuery">
            <el-option v-for="item in allUsers" :key="item.id" :label="item.username" :value="item.id"/>
          </el-select>
        </div>
        <button v-for="(row,i) in list" :key="row.id" type="button" :aria-pressed="row.id===current?.id" @click="select(row)">
          <el-icon :class="'accent-'+i%4"><Collection/></el-icon><strong>{{row.name}}<small v-if="shared">{{ownerName(row)}}</small></strong><el-icon><ArrowRight/></el-icon>
        </button>
        <el-pagination v-if="listRes.total>listQuery.page_size" small layout="prev, next" :total="listRes.total" :page-size="listQuery.page_size" v-model:current-page="listQuery.page"/>
      </section>
      <section v-if="current">
        <header><h3>{{T('Tags')}}</h3><router-link :to="{name:shared?'UserTag':'MyTagList',query:{book:current.id}}">{{T('ManageItems')}} →</router-link></header>
        <div class="chips"><el-tag v-for="tag in tags" :key="tag.id"><i :style="{backgroundColor:tagColor(tag.color)}"/>{{tag.name}}</el-tag>
        <small v-if="!tags.length">{{T('EmptyList')}}</small></div>
      </section>
    </aside>
    <section v-if="!current"><el-skeleton v-if="listRes.loading" :rows="3"/><el-empty v-else :image-size="98" :description="T('EmptyList')">
      <el-button v-if="isSuperAdmin" plain type="primary" @click="toAdd">{{T('AddBook')}}</el-button>
    </el-empty></section>
    <section v-else>
      <header>
        <div><h3>{{current.name}}</h3><small v-if="!current.id">{{T('MyAddressBookTips')}}</small></div>
        <div class="actions">
          <template v-if="current.id">
            <el-button @click="showRules(current)">{{ T('ShareRules') }}</el-button>
            <el-button text @click="toEdit(current)">{{ T('Edit') }}</el-button>
            <el-button v-if="!shared||isSuperAdmin" text type="danger" @click="del(current)">{{ T('Delete') }}</el-button>
          </template>
          <router-link class="book-link" :to="{name:shared?'UserAddressBook':'MyAddressBookList',query:{book:current.id}}">{{T('ManageItems')}} →</router-link>
        </div>
      </header>
      <el-alert v-if="failed" :closable="false" :title="T('ReadFailed')" type="warning"/>
      <el-skeleton v-else-if="pending" :rows="3" animated/>
      <el-empty v-else-if="!entries.length" :image-size="78" :description="T('EmptyList')">
        <el-button type="primary" plain @click="router.push({name:shared?'UserAddressBook':'MyAddressBookList',query:{book:current.id,add:'1',owner:current.user_id}})">{{T('AddToAddressBook')}}</el-button>
      </el-empty>
      <template v-else>
        <div class="entry captions"><span>{{T('Name')}}</span><span>ID</span><span>{{T('Tags')}}</span><span>{{T('Actions')}}</span></div>
        <div v-for="row in entries" :key="row.row_id" class="entry">
          <strong>{{row.alias||row.hostname||row.id}}</strong><code>{{row.id}}</code>
          <span>{{Array.isArray(row.tags)?row.tags.join(' · '):row.tags||'—'}}</span>
          <el-button v-if="appStore.webClientEnabled" link type="primary" @click="connectByClient(row.id)">{{T('Link')}}</el-button>
        </div>
        <footer>{{T('ResultsCount',{n:total})}}<el-pagination v-if="total>10" layout="prev,next" v-model:current-page="entryPage" :total="total"/></footer>
      </template>
    </section>
    <el-dialog v-model="formVisible" width="min(440px,95vw)" :title="!formData.id?T('Create') :T('Update') ">
      <el-form class="dialog-form" ref="form" :model="formData" label-position="top">
        <el-form-item v-if="shared" :label="T('Owner')" prop="user_id" required>
          <el-select filterable v-if="isSuperAdmin" v-model="formData.user_id">
            <el-option
                v-for="item in allUsers"
                :key="item.id"
                :label="item.username"
                :value="item.id"
            ></el-option>
          </el-select>
          <span v-else>{{ allUsers?.find(u => u.id === formData.user_id)?.username || `#${formData.user_id}` }}</span>
        </el-form-item>
        <el-form-item :label="T('Name')" prop="name" required>
          <el-input v-model.trim="formData.name" maxlength="100"></el-input>
        </el-form-item>
        <el-form-item>
          <el-button @click="formVisible = false">{{ T('Cancel') }}</el-button>
          <el-button :disabled="!formData.name?.trim() || (shared && !formData.user_id)" :loading="submitting" @click="saveBook" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>
    <el-dialog v-model="rulesVisible" :title="T('ShareRules')" destroy-on-close top="5vh" width="80%">
      <Rule :collection="clickRow" :is_my="shared?0:1"></Rule>
    </el-dialog>

  </div>
</template>

<script setup>
  import { useAppStore } from '@/store/app'
  import {Collection,Refresh,ArrowRight,Plus} from '@element-plus/icons-vue'
  import {useRouter,useRoute} from 'vue-router'
  import {useUserStore} from '@/store/user'
  import {loadAllUsers} from '@/global'
  import {list as adminEntries} from '@/api/address_book'
  import {list as adminTags} from '@/api/tag'
  import {list as personalEntries} from '@/api/my/address_book'
  import {list as personalTags} from '@/api/my/tag'
  import {connectByClient} from '@/utils/peer'
  import { T } from '@/utils/i18n'
  import { computed, ref } from 'vue'
  import { useRepositories } from '@/views/address_book/collection'
  import { onMounted, watch } from 'vue'
  import Rule from '@/views/address_book/rule.vue'
  const appStore = useAppStore()

  const {shared}=defineProps({shared:Boolean})
  const user=useUserStore()
  const isSuperAdmin=computed(()=>user.role==='super_admin')
  const {allUsers,getAllUsers}=loadAllUsers()
  const ownerName=row=>allUsers.value?.find(u=>u.id===row.user_id)?.username || '#'+row.user_id
  if(shared)onMounted(getAllUsers)
  const getEntries=shared?adminEntries:personalEntries
  const getTags=shared?adminTags:personalTags
  const {
    listRes,
    listQuery,
    getList,
    handlerQuery,
    del,
    formVisible,
    formData,
    toEdit,
    toAdd,
    submit,
  } = useRepositories(shared?'admin':'my')
  if(shared)listQuery.is_my=0

  onMounted(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)

  const submitting=ref(false)
  async function saveBook() {
    if(submitting.value)return
    submitting.value=true
    try{await submit()}finally{submitting.value=false}
  }
  const tagColor=color=>typeof color==='number'?'#'+(color>>>0).toString(16).padStart(8,'0').slice(-6):color
  const list = computed(()=>shared?listRes.list:[{id:0,name:T('MyAddressBook')},...listRes.list])
  const router=useRouter(),route=useRoute()
  const current=computed(()=>list.value.find(row=>row.id===Number(route.query.book))||list.value[0])
  const entries=ref([]),tags=ref([]),entryPage=ref(1),total=ref(0)
  const pending=ref(false),failed=ref(false)
  function select(row) {
    router.replace({query:{book:row.id}})
  }
  let task=0
  async function loadEntries() {
    const token=++task
    if(!current.value){pending.value=false;return}
    const params={collection_id:current.value.id,page:entryPage.value,page_size:10}
    pending.value=true
    tags.value=[]
    failed.value=false
    try {
      const [records,labels]=await Promise.all([getEntries(params),getTags({...params,page:1,page_size:20})])
      if(token!==task)return
      entries.value=records.data.list||[]
      total.value=records.data.total
      tags.value=labels.data.list||[]
    } catch { if(token===task)failed.value=true }
    finally{if(token===task)pending.value=false}
  }
  function refresh(){ getList();loadEntries() }
  watch(()=>current.value?.id,()=>{if(entryPage.value!==1)entryPage.value=1;else loadEntries()},{immediate:true})
  watch(entryPage,loadEntries)
  const clickRow = ref({})
  const rulesVisible = ref(false)
  const showRules = (row) => {
    clickRow.value = row
    rulesVisible.value = true
  }

</script>

<style scoped>
.book-space,aside{display:grid;align-items:start;gap:18px;grid-template-columns:minmax(0,1fr);container-type:inline-size;overflow-wrap:anywhere}
.book-space{grid-template-columns:minmax(225px,1fr) minmax(0,3fr)}
section{background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:16px;overflow:hidden;container-type:inline-size}
header,.actions,footer,.chips{display:flex;gap:10px;align-items:center;flex-wrap:wrap}
header,footer{padding:16px 20px;justify-content:space-between}
h3{font-size:16px;margin:0}
small,footer{color:var(--text-secondary)}
.chips{padding:4px 20px 18px}.chips i{display:inline-block;width:8px;height:8px;border-radius:50%;margin-right:6px}
button[aria-pressed],.entry{width:100%;display:grid;grid-template-columns:auto 1fr auto;text-align:start;align-items:center;gap:12px;padding:14px 20px;background:none;border:0;border-top:1px solid var(--border-subtle);font:inherit;color:inherit;font-size:14px}
button[aria-pressed]{cursor:pointer}
button[aria-pressed=true],button[aria-pressed]:hover{background:var(--primary-soft);color:var(--primary)}
button .el-icon:first-child{display:grid;width:36px;height:36px;place-items:center;font-size:18px;border-radius:10px;background:var(--surface-1)}
.accent-0{color:#c48a0f}.accent-1{color:#ef5797}.accent-2{color:var(--primary)}.accent-3{color:var(--el-color-danger)}
.entry{grid-template-columns:1.5fr 1fr 1fr .72fr}.entry>:last-child{justify-self:end}
.captions{background:var(--app-bg);font-size:12px;color:var(--text-secondary)}
a{color:var(--primary);font-size:14px;text-decoration:none}.el-skeleton{padding:16px}
@container(max-width:510px){.entry{grid-template-columns:1fr 1fr}.captions{display:none}}
@media(max-width:985px){.book-space{grid-template-columns:minmax(0,1fr)}.book-space aside{grid-template-columns:repeat(auto-fit,minmax(min(265px,100%),1fr))}}
.owner{padding:0 15px 12px}strong small{display:block;font-weight:400;margin-top:4px}
</style>
