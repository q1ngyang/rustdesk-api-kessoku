<template>
  <div class="editor"><header class="page-heading">
    <h2><UserAvatar v-if="item.username" :user="item"/> {{ T(route.params.id ? 'UserEdit':'UserAdd') }}<small v-if="item.username"> · {{ item.username }}</small></h2>
      <el-button @click="cancel">← {{T('UserManage')}}</el-button>
    </header>
    <el-form ref="root" :disabled="!!route.params.id && String(item.id)!==route.params.id" label-position="top"  :model="form" :rules="rules">
      <section><h3>{{T('Nav57')}}</h3>
      <el-form-item :label="T('Username')" prop="username">
        <el-input v-model.trim="form.username" autocomplete="off"></el-input>
      </el-form-item>
      <el-form-item :label="T('Email')" prop="email">
        <el-input v-model.trim="form.email" type="email"></el-input>
      </el-form-item>
      <el-form-item :label="T('Nickname')" prop="nickname">
        <el-input v-model="form.nickname"></el-input>
      </el-form-item>
      <el-form-item :label="T('Group')" prop="group_id">
        <el-select v-model="form.group_id">
          <el-option
              v-for="item in groupsList"
              :key="item.id"
              :label="item.name"
              :value="item.id"
              :disabled="item.disabled"
          ></el-option>
        </el-select>
      </el-form-item>
      <el-form-item :label="T('Role')" prop="role">
        <el-select v-if="isSuperAdmin" v-model="form.role">
          <el-option value="user" :label="T('OrdinaryUser')"/>
          <el-option value="admin" :label="T('ScopedAdministrator')"/>
          <el-option value="super_admin" :label="T('SuperAdministrator')"/>
        </el-select>
        <el-tag v-else>{{ T('OrdinaryUser') }}</el-tag>
      </el-form-item>
      <el-form-item :label="T('Remark')" prop="remark">
          <el-input v-model="form.remark" type="textarea" :rows="2"></el-input>
      </el-form-item>
      </section>
      <section class="side"><h3>{{T('AccountAndSecurity')}}</h3>
      <el-form-item v-if="!route.params.id" :label="T('Password')" prop="initial_password">
        <el-input v-model="form.initial_password" type="password" autocomplete="new-password" show-password :placeholder="T('PasswordLengthInvalid')"/>
      </el-form-item>
      <el-form-item :label="T('Status')" prop="status">
        <el-switch v-model="form.status"
                   :active-text="T(form.status===ENABLE_STATUS?'OnState':'OffState')" :active-value="ENABLE_STATUS"
                   :inactive-value="DISABLE_STATUS"
        ></el-switch>
      </el-form-item>
        <div class="summary"><span>{{T('Role')}}</span><el-tag>{{T(({admin:'ScopedAdministrator',super_admin:'SuperAdministrator'})[form.role]||'OrdinaryUser')}}</el-tag></div>
        <p v-if="form.role==='admin'">{{T('AdminAccessScopeDescription')}}</p>
      </section>
      <footer>
        <el-button @click="cancel">{{ T('Cancel') }}</el-button>
        <el-button @click="confirmSubmit" type="primary" :loading="busy">{{T(route.params.id?'Save':'UserAdd')}}</el-button>
      </footer>
    </el-form>
  </div>
</template>

<script setup>
import UserAvatar from '@/components/avatar/UserAvatar.vue'
  import { ElMessageBox } from 'element-plus'
  import { computed,ref } from 'vue'
  import { useRoute } from 'vue-router'
  import { useGetDetail, useSubmit } from '@/views/user/composables/edit'
  import { ENABLE_STATUS, DISABLE_STATUS } from '@/utils/common_options'
  import { T } from '@/utils/i18n'
  import { useUserStore } from '@/store/user'

  const route = useRoute()
  const userStore = useUserStore()
  const isSuperAdmin = computed(() => userStore.role === 'super_admin')
  const { form, item, getDetail, groupsList } = useGetDetail(route.params.id)

  const { root, rules, validate, submit, cancel } = useSubmit(form, route.params.id)

  const busy = ref(false)
  const confirmSubmit = async () => {
    if(busy.value) return
    busy.value=true
    try {
    if ((!route.params.id && form.value.role!=='user') || (route.params.id && item.value.role !== form.value.role)) {
      if(!await ElMessageBox.confirm(T('RoleChange'), item.value.username).then(()=>true,()=>false))return
    }
    await submit()
    } finally { busy.value=false }
  }
</script>

<style scoped>
.editor{container-type:inline-size;overflow-wrap:anywhere}
.el-form{display:grid;grid-template-columns:minmax(0,1.8fr) minmax(275px,1fr);gap:18px;align-items:start;margin-top:20px}
section,footer{padding:22px;background:var(--surface-1);border:1px solid var(--border-subtle);border-radius:16px}
.summary,footer{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.summary{border-top:1px solid var(--border-subtle);padding-top:16px}
h3{margin:0 0 20px;font-size:17px}
p{color:var(--text-secondary);line-height:1.7}
.el-form-item:last-child{margin-bottom:0}
footer{grid-column:1/-1;padding-block:14px}
@container(max-width:730px){.el-form{grid-template-columns:minmax(0,1fr)}section,footer{padding:16px}}
h2 small{font-size:.78em;font-weight:500;color:var(--text-secondary);overflow-wrap:anywhere}
</style>
