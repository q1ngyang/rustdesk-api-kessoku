<template>
  <div>
    <RecordPanel :result="listRes" :query="listQuery" caption="AddressBooks" @search="handlerQuery" :filters="['user_id', 'collection_id', 'id', 'username', 'hostname']" columns v-model:technical="technical">
      <template #primary>
        <el-button type="primary" :icon="AddIcon" @click="openAdd">{{T('Add')}}</el-button>
      </template>
      <template #filters>
        <el-form-item v-if="isSuperAdmin" :label="T('Owner')">
          <el-select v-model="listQuery.user_id" clearable @change="changeQueryUser">
            <el-option
                v-for="item in allUsers"
                :key="item.id"
                :label="item.username"
                :value="item.id"
            ></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('AddressBookName')">
          <el-select v-model="listQuery.collection_id" clearable>
            <el-option v-if="isSuperAdmin" :value="0" :label="T('MyAddressBook')"></el-option>
            <el-option v-for="c in collectionListRes.list" :key="c.id" :label="c.name" :value="c.id"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('Id')">
          <el-input v-model="listQuery.id" clearable></el-input>
        </el-form-item>
        <el-form-item :label="T('Username')">
          <el-input v-model="listQuery.username" clearable></el-input>
        </el-form-item>
        <el-form-item :label="T('Hostname')">
          <el-input v-model="listQuery.hostname" clearable></el-input>
        </el-form-item>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading">
        <el-table-column prop="id" label="ID" align="center" width="200">
          <template #default="{row}">
            <div>
              <PlatformIcons :name="platformList.find(p=>p.label===row.platform)?.icon" style="width: 20px;height: 20px;display: inline-block" color="var(--basicBlack)"/>
              {{ row.id }}
              <el-icon @click="handleClipboard(row.id, $event)">
                <CopyDocument/>
              </el-icon>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="T('Owner')" align="center" width="200">
          <template #default="{row}">
            <span v-if="row.user_id"> <el-tag>{{ allUsers?.find(u => u.id === row.user_id)?.username || `#${row.user_id}` }}</el-tag> </span>
          </template>
        </el-table-column>
        <el-table-column prop="collection_id" :label="T('AddressBookName')" align="center" width="150">
          <template #default="{row}">
            <span v-if="row.collection_id === 0">{{ T('MyAddressBook') }}</span>
            <span v-else>{{ row.collection?.name }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="technical" prop="username" :label="T('Username')" align="center" width="150"/>
        <el-table-column prop="hostname" :label="T('Hostname')" align="center" width="150"/>
        <el-table-column prop="tags" :label="T('Tags')" align="center"/>


        <el-table-column prop="alias" :label="T('Alias')" align="center" width="150"/>
        <el-table-column v-if="technical" prop="peer.version" :label="T('Version')" align="center" width="100"/>
        <el-table-column v-if="technical" prop="hash" :label="T('Hash')" align="center" width="150" show-overflow-tooltip/>
        <el-table-column :label="T('Actions')" align="center" class-name="table-actions" width="230" fixed="right">
          <template #default="{row}">
            <el-button v-if="appStore.webClientEnabled" type="primary" text @click="connectByClient(row.id)">{{ T('Link') }}</el-button>
            <el-button @click="toEdit(row)">{{ T('Edit') }}</el-button>
            <el-button type="danger" @click="del(row)">{{ T('Delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
    <el-dialog v-model="formVisible" width="800" :title="!formData.row_id?T('Create') :T('Update') ">
      <el-form class="dialog-form" ref="form" :model="formData" label-width="120px">
        <el-form-item v-if="isSuperAdmin" :label="T('Owner')" prop="user_id" required>
          <el-select v-model="formData.user_id" @change="changeUserForUpdate">
            <el-option
                v-for="item in allUsers"
                :key="item.id"
                :label="item.username"
                :value="item.id"
            ></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('AddressBookName')">
          <el-select v-model="formData.collection_id" clearable :disabled="!isSuperAdmin && !!formData.row_id" @change="handleCollectionChange">
            <el-option v-if="isSuperAdmin" :value="0" :label="T('MyAddressBook')"></el-option>
            <el-option v-for="c in collectionListResForUpdate.list" :key="c.id" :label="c.name" :value="c.id"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item label="ID" prop="id" required>
          <el-input v-model="formData.id"></el-input>
        </el-form-item>
        <el-form-item :label="T('Username')" prop="username">
          <el-input v-model="formData.username"></el-input>
        </el-form-item>
        <el-form-item :label="T('Alias')" prop="alias">
          <el-input v-model="formData.alias"></el-input>
        </el-form-item>
        <el-form-item :label="T('Hash')" prop="hash">
          <el-input v-model="formData.hash"></el-input>
        </el-form-item>
        <el-form-item :label="T('Hostname')" prop="hostname">
          <el-input v-model="formData.hostname"></el-input>
        </el-form-item>
        <!--        <el-form-item :label="T('LoginName')" prop="loginName">
                  <el-input v-model="formData.loginName"></el-input>
                </el-form-item>
                <el-form-item :label="T('Password')" prop="password">
                  <el-input v-model="formData.password"></el-input>
                </el-form-item>-->
        <el-form-item :label="T('Platform')" prop="platform">
          <el-select v-model="formData.platform">
            <el-option
                v-for="item in platformList"
                :key="item.value"
                :label="item.label"
                :value="item.value"
            ></el-option>
          </el-select>
        </el-form-item>

        <el-form-item :label="T('Tags')" prop="tags">
          <el-select v-model="formData.tags" multiple>
            <el-option
                v-for="item in tagListRes.list"
                :key="item.name"
                :label="item.name"
                :value="item.name"
            ></el-option>
          </el-select>
        </el-form-item>
        <!-- <el-form-item label="强制中继" prop="forceAlwaysRelay" required>
                <el-switch v-model="formData.forceAlwaysRelay"></el-switch>
              </el-form-item>
         <el-form-item label="在线" prop="online">
                <el-switch v-model="formData.online"></el-switch>
              </el-form-item>
              <el-form-item label="rdp端口" prop="rdpPort">
                <el-input v-model="formData.rdpPort"></el-input>
              </el-form-item>
              <el-form-item label="rdp用户名" prop="rdpUsername">
                <el-input v-model="formData.rdpUsername"></el-input>
              </el-form-item>
              <el-form-item label="同一服务器" prop="sameServer">
                <el-switch v-model="formData.sameServer"></el-switch>
              </el-form-item>-->

        <el-form-item>
          <el-button @click="formVisible = false">{{ T('Cancel') }}</el-button>
          <el-button @click="submit" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>
  </div>
</template>

<script setup>
  import { useAppStore } from '@/store/app'
  import {useRouter} from 'vue-router'
  const router=useRouter()
import {Plus as AddIcon} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import {ref as makeFlag} from 'vue'
const technical=makeFlag(false)
  import { computed, onActivated, onMounted, watch } from 'vue'
  import { useRepositories } from '@/views/address_book/index'
  import { T } from '@/utils/i18n'
  import { useRoute } from 'vue-router'
  import { connectByClient } from '@/utils/peer'
  import { handleClipboard } from '@/utils/clipboard'
  import { CopyDocument } from '@element-plus/icons-vue'
  import PlatformIcons from '@/components/icons/platform.vue'
  import { loadAllUsers } from '@/global'
  import { useUserStore } from '@/store/user'
  const appStore = useAppStore()

  const route = useRoute()
  const userStore = useUserStore()
  const isSuperAdmin = computed(() => userStore.role === 'super_admin')
  const { allUsers, getAllUsers } = loadAllUsers()

  const {
    listRes,
    listQuery,
    getList,
    handlerQuery,
    collectionListRes,
    getCollectionList,

    del,
    formVisible,
    platformList,
    formData,
    toEdit,
    toAdd,
    submit,
    changeUserForUpdate,
    changeCollectionForUpdate,
    getCollectionListForUpdate,
    collectionListQueryForUpdate,
    collectionListResForUpdate,
    tagListRes,

    changeQueryUser,
  } = useRepositories('admin')

  if (route.query?.user_id) {
    listQuery.user_id = parseInt(route.query.user_id)
  }
  onMounted(getAllUsers)
  onMounted(()=>{
    if(route.query.add!=='1'||!listQuery.collection_id)return
    openAdd()
    const owner=Number(route.query.owner)
    if(isSuperAdmin.value&&owner){formData.user_id=owner;changeUserForUpdate(owner)}
    formData.collection_id=listQuery.collection_id
    if(!isSuperAdmin.value)formData.user_id=owner
    changeCollectionForUpdate(formData.collection_id)
    router.replace({query:{book:route.query.book}})
  })
  onMounted(() => { if (!isSuperAdmin.value) getCollectionList() })
  onMounted(getList)
  onActivated(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)

  const openAdd = () => {
    toAdd()
    if (!isSuperAdmin.value) {
      collectionListQueryForUpdate.user_id = null
      getCollectionListForUpdate()
    }
  }
  const handleCollectionChange = value => {
    if (!isSuperAdmin.value) {
      const collection = collectionListResForUpdate.list.find(item => item.id === value)
      if (collection) formData.user_id = collection.user_id
    }
    changeCollectionForUpdate(value)
  }


</script>

<style scoped lang="scss">
.list-query .el-select {
  --el-select-width: 160px;
}

.colors {
  display: flex;
  justify-content: center;
  align-items: center;

  .colorbox {
    width: 50px;
    height: 30px;
    display: flex;
    justify-content: center;
    align-items: center;

    .dot {
      width: 10px;
      height: 10px;
      display: block;
      border-radius: 50%;
    }
  }

}

</style>
