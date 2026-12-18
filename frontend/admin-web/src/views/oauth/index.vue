<template>
  <div>

    <RecordPanel :result="listRes" :query="listQuery" caption="OauthManage" @search="handlerQuery" columns v-model:technical="technical">
      <template #actions><router-link class="return-auth" to="/system/platform?view=auth">← {{T('Nav39')}}</router-link></template>
      <template #primary>
        <el-button type="primary" :icon="AddIcon" @click="toAdd">{{T('Add')}}</el-button>
      </template>
      <el-table :data="listRes.list" v-loading="listRes.loading">
        <el-table-column v-if="technical" prop="id" label="ID" align="center"/>
        <el-table-column prop="op" :label="T('IdP')" align="center"/>
        <el-table-column prop="oauth_type" :label="T('Type')" align="center"/>
        <el-table-column prop="auto_register" :label="T('AutoRegister')" align="center"><template #default="{row}"><el-tag :type="row.auto_register?'success':'info'">{{T(row.auto_register?'OnState':'OffState')}}</el-tag></template></el-table-column>
        <el-table-column prop="pkce_enable" :label="T('PkceEnable')" align="center"><template #default="{row}"><el-tag :type="row.pkce_enable?'success':'info'">{{T(row.pkce_enable?'OnState':'OffState')}}</el-tag></template></el-table-column>
        <el-table-column v-if="technical" prop="pkce_method" :label="T('PkceMethod')" align="center"/>
        <el-table-column v-if="technical" prop="created_at" :label="T('CreatedAt')" align="center"/>
        <el-table-column v-if="technical" prop="updated_at" :label="T('UpdatedAt')" align="center"/>
        <el-table-column :label="T('Actions')" align="center">
          <template #default="{row}">
            <el-button @click="toEdit(row)">{{ T('Edit') }}</el-button>
            <el-button type="danger" @click="del(row)">{{ T('Delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </RecordPanel>
    <el-dialog v-model="formVisible" :title="!formData.id?T('Create') :T('Update')" width="min(640px,94vw)" destroy-on-close>
      <el-form class="dialog-form" ref="form" :model="formData" :rules="rules" label-position="top">
        <el-form-item :label="T('Type')" prop="oauth_type">
          <el-radio-group v-model="formData.oauth_type" :disabled="!!formData.id">
            <el-radio v-for="item in types" :key="item.value" :value="item.value" style="display: block">
              {{ item.label }}
            </el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="formData.oauth_type === 'oidc'" :label="T('IdP')" prop="op">
          <el-input v-model="formData.op" :placeholder="T('Your IdP Name')"></el-input>
        </el-form-item>
        <el-form-item v-if="formData.oauth_type === 'oidc'" :label="T('OIDCIssuer')" prop="issuer">
          <el-input v-model="formData.issuer" :placeholder="`${T('Check your IdP docs, without')} '/.well-known/openid-configuration'`"></el-input>
        </el-form-item>
        <el-form-item v-show="formData.oauth_type === 'oidc'" :label="T('OIDCScopes')" prop="scopes">
          <el-input v-model="formData.scopes" :placeholder="`${T('Optional, default is')} 'openid,profile,email'`"></el-input>
        </el-form-item>
        <el-form-item :label="T('AppID')" prop="client_id">
          <el-input v-model="formData.client_id"></el-input>
        </el-form-item>
        <el-form-item :label="T('AppSecret')" prop="client_secret">
          <el-input
              v-model="formData.client_secret"
              type="password" autocomplete="new-password"
              :show-password="!formData.id"
          >
          </el-input>
        </el-form-item>
        <el-form-item :label="T('RedirectUrl')" prop="redirect_url">
          <el-input :model-value="defaultRedirect()" readonly><template #append><el-button @click="copyRedirectUrl" :icon="CopyDocument">{{T('Copy')}}</el-button></template></el-input>
        </el-form-item>
        <el-form-item :label="T('PkceEnable')" prop="pkce_enable">
          <el-switch v-model="formData.pkce_enable"
                     :active-value="true"
                     :inactive-value="false">
          </el-switch>
        </el-form-item>

        <el-form-item v-if="formData.pkce_enable" :label="T('PkceMethod')" prop="pkce_method">
          <el-select v-model="formData.pkce_method" :placeholder="T('PkceMethod')">
            <el-option label="S256" value="S256"></el-option>
            <el-option label="Plain" value="plain"></el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="T('AutoRegister')" prop="auto_register">
          <el-switch v-model="formData.auto_register"
                     :active-value="true"
                     :inactive-value="false"
          ></el-switch>
          <div style="display: block;margin-left: 10px">{{ T('AutoRegisterNote') }}</div>
        </el-form-item>
        <el-alert type="info" :title="T('VerifyLogin')" :closable="false"/>
        <el-form-item class="confirm">
          <el-button @click="formVisible = false">{{ T('Cancel') }}</el-button>
          <el-button :loading="submitting" @click="submit" type="primary">{{ T('Submit') }}</el-button>
        </el-form-item>
      </el-form>
    </el-dialog>
  </div>
</template>

<script setup>
import {Plus as AddIcon} from '@element-plus/icons-vue'
import RecordPanel from '@/components/common/RecordPanel.vue'
import {ref as makeFlag} from 'vue'
const technical=makeFlag(false)
  import { onMounted, reactive, watch, ref, onActivated } from 'vue'
  import { list, create, update, detail, remove } from '@/api/oauth'
  import { ElMessage, ElMessageBox } from 'element-plus'
  import { T } from '@/utils/i18n'
  import { handleClipboard } from '@/utils/clipboard'
  import { useAppStore } from '@/store/app'
  import { CopyDocument } from '@element-plus/icons-vue'

  const app = useAppStore()

  const copyRedirectUrl = (e) => {
    handleClipboard(defaultRedirect(), e)
  }

  const listRes = reactive({
    list: [], total: 0, loading: false,
  })
  const listQuery = reactive({
    page: 1,
    page_size: 10,
  })
  const types = [
    { value: 'github', label: 'GitHub' },
    { value: 'google', label: 'Google' },
    { value: 'oidc', label: 'OIDC' },
  ]
  const getList = async () => {
    listRes.loading = true
    const res = await list(listQuery).catch(_ => false)
    listRes.loading = false
    if (res) {
      listRes.list = res.data.list
      listRes.total = res.data.total
    }
  }
  const handlerQuery = () => {
    if (listQuery.page === 1) {
      getList()
    } else {
      listQuery.page = 1
    }
  }

  const del = async (row) => {
    const cf = await ElMessageBox.confirm(T('Confirm?', { param: T('Delete') }), {
      confirmButtonText: T('Confirm'),
      cancelButtonText: T('Cancel'),
      type: 'warning',
    }).catch(_ => false)
    if (!cf) {
      return false
    }

    const res = await remove({ id: row.id }).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      getList()
    }
  }
  onMounted(getList)
  onActivated(getList)

  watch(() => listQuery.page, getList)

  watch(() => listQuery.page_size, handlerQuery)

  const formVisible = ref(false)
  const formData = reactive({
    id: 0,
    op: '',
    oauth_type: '',
    issuer: '',
    client_id: '',
    client_secret: '',
    redirect_url: '',
    scopes: '',
    auto_register: false,
    pkce_enable: false,
    pkce_method: 'S256',
  })
  const rules = {
    client_id: [{ required: true, message: T('ParamRequired', { param: 'client_id' }), trigger: 'blur' }],
    client_secret: [{ required: true, message: T('ParamRequired', { param: 'client_secret' }), trigger: 'blur' }],
    // redirect_url: [{ required: true, message: T('ParamRequired', { param: 'redirect_url' }), trigger: 'blur' }],
    oauth_type: [{ required: true, message: T('ParamRequired', { param: 'oauth_type' }), trigger: 'blur' }],
    issuer: [{ required: true, message: T('ParamRequired', { param: 'issuer' }), trigger: 'blur' }],
    pkce_method: [
      { required: false, message: T('ParamRequired', { param: 'pkce_method' }), trigger: 'blur' },
      {
        validator: (rule, value, callback) => {
          const allowedValues = ['S256', 'plain']
          if (!allowedValues.includes(value)) {
            callback(new Error(T('InvalidParam', { param: 'pkce_method' })))
          } else {
            callback() // 校验通过
          }
        },
        trigger: 'change',
      },
    ],
  }

  const defaultRedirect = () => {
    return `${window.location.origin}/api/oidc/callback`
  }

  const toEdit = (row) => {
    formVisible.value = true
    formData.id = row.id
    formData.op = row.op
    formData.oauth_type = row.oauth_type
    formData.issuer = row.issuer
    formData.client_id = row.client_id
    formData.client_secret = row.client_secret
    // formData.redirect_url = row.redirect_url || defaultRedirect()
    formData.scopes = row.scopes
    formData.auto_register = row.auto_register
    formData.pkce_enable = row.pkce_enable
    formData.pkce_method = row.pkce_method
  }
  const toAdd = () => {
    formVisible.value = true
    formData.id = 0
    formData.op = ''
    formData.oauth_type = ''
    formData.issuer = ''
    formData.client_id = ''
    formData.client_secret = ''
    // formData.redirect_url = defaultRedirect()
    formData.scopes = ''
    formData.auto_register = false
    formData.pkce_enable = false
    formData.pkce_method = 'S256'
  }
  const form = ref(null)
  const submitting=ref(false)
  const submit = async () => {
    if(submitting.value)return
    submitting.value=true
    try {
    const v = await form.value.validate().catch(err => false)
    if (!v) {
      return
    }
    const api = formData.id ? update : create
    const res = await api(formData).catch(_ => false)
    if (res) {
      ElMessage.success(T('OperationSuccess'))
      formVisible.value = false
      getList()
    }
    }finally{submitting.value=false}
  }

</script>

<style scoped lang="scss">

.return-auth{font-size:14px;text-decoration:none;color:var(--primary)}
.confirm{margin:18px 0 0}.confirm :deep(.el-form-item__content){justify-content:space-between}
</style>
