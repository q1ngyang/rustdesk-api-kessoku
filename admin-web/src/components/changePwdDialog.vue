<template>
  <el-dialog v-model="v" width="min(420px, calc(100vw - 28px))" :title="T(userStore.has_password?'ChangePassword':'FirstPassword')" :close-on-click-modal="false" append-to-body destroy-on-close @closed="resetForm">
    <p class="change-password-note">{{ T('PasswordChangeNote') }}</p>
    <el-form ref="cpwd" class="dialog-form" :model="changePwdForm" :rules="changePwdRules" label-position="top">
      <el-form-item v-if="userStore.has_password" :label="T('OldPassword')" prop="old_password">
        <el-input v-model="changePwdForm.old_password" type="password" autocomplete="current-password" show-password></el-input>
      </el-form-item>
      <el-form-item :label="T('NewPassword')" prop="new_password">
        <el-input aria-describedby="new-password-guidance" v-model="changePwdForm.new_password" type="password" autocomplete="new-password" show-password></el-input>
        <small id="new-password-guidance">{{ T('PasswordLengthInvalid') }}</small>
      </el-form-item>
      <el-form-item :label="T('ConfirmPassword')" prop="confirmPwd">
        <el-input v-model="changePwdForm.confirmPwd" type="password" autocomplete="new-password" show-password></el-input>
      </el-form-item>
      <div class="change-password-actions"><el-button @click="cancelChangePwd">{{ T('Cancel') }}</el-button><el-button type="primary" :loading="saving" @click="changePassword">{{ T('Confirm') }}</el-button></div>
    </el-form>
  </el-dialog>
</template>

<script setup>

  import { passwordRule } from '@/utils/passwordRule'
  import { computed, reactive, ref } from 'vue'
  import { ElMessage } from 'element-plus'
  import { changeCurPwd } from '@/api/user'
  import { useUserStore } from '@/store/user'
  import { T } from '@/utils/i18n'

  const props = defineProps({
    visible: Boolean,
  })
  const v = computed({
    get: () => props.visible,
    set: (val) => {
      emit('update:visible', val)
    },
  })
  const emit = defineEmits(['update:visible'])

  const changePwdForm = reactive({
    old_password: '',
    new_password: '',
    confirmPwd: '',
  })
  const changePwdRules = computed(_ => ({
    old_password: [{ required: true, message: T('ParamRequired', { param: T('OldPassword') }), trigger: 'blur' }],
    new_password: [
      passwordRule,
      {
        validator: (rule, value, callback) => {
          if (value === changePwdForm.old_password) {
            callback(new Error(T('NewPasswordEqualOldPassword'))) //'新密码不能与旧密码相同'
          } else {
            callback()
          }
        },
        trigger: 'blur',
      }],
    confirmPwd: [
      { required: true, message: T('ParamRequired', { param: T('ConfirmPassword') }), trigger: 'blur' },
      {
        validator: (rule, value, callback) => {
          if (value !== changePwdForm.new_password) {
            callback(new Error(T('PasswordNotMatchConfirmPassword')))
          } else {
            callback()
          }
        },
        trigger: 'blur',
      },
    ],
  }))
  const cpwd = ref(null)
  const saving = ref(false)
  const resetForm = () => {
    changePwdForm.old_password = ''
    changePwdForm.new_password = ''
    changePwdForm.confirmPwd = ''
  }
  const cancelChangePwd = () => {
    emit('update:visible', false)
  }

  const userStore = useUserStore()

  const changePassword = async () => {
    //验证
    const valid = await cpwd.value.validate().catch(_ => false)
    if (!valid) {
      return
    }
    saving.value = true
    try {
      const { old_password, new_password } = changePwdForm
      const res = await changeCurPwd({ old_password, new_password }).catch(_ => false)
      if (!res) return
      ElMessage.success(T('OperationSuccess'))
      emit('update:visible', false)
      userStore.logout()
      window.setTimeout(() => window.location.reload(), 450)
    } finally { saving.value = false }
  }
</script>

<style scoped lang="scss">
.change-password-note { margin: -4px 0 18px; color: var(--text-secondary); font-size: 14px; line-height: 1.6; }
.change-password-actions { display: flex; justify-content: flex-end; gap: 8px; padding-top: 4px; }
@media (max-width: 520px) { .change-password-actions .el-button { flex: 1; margin: 0; } }
#new-password-guidance { color:var(--text-secondary); line-height:1.5; margin-top:6px }
.dialog-form :deep(.el-form-item.is-error #new-password-guidance){display:none}
.dialog-form :deep(.el-form-item__error){position:static;line-height:1.5;overflow-wrap:anywhere}
</style>
