<template>
  <AuthLayout show-starry-logo>
    <section class="register-card" aria-labelledby="register-title">
      <el-skeleton v-if="open===null" :rows="3" animated/>
      <div v-else-if="!open" role="status">
        <h2 id="register-title">{{T(failed?'LoadProblem':'RegUnavailable')}}</h2>
        <p v-if="!failed">{{ T('RequestAccount') }}</p>
        <el-button v-else class="register-card__submit" @click="load">{{T('Refresh')}}</el-button>
        <el-button class="register-card__submit" type="primary" size="large" @click="toLogin">{{T('BackLoginAction')}}</el-button>
      </div>
      <div v-else-if="pending" role="status"><h2 id="register-title">{{pending}}</h2><el-button @click="toLogin">{{T('Login')}}</el-button></div>
      <template v-else><header><h2 id="register-title">{{ T('CreateAccount') }}</h2><p>{{ T('CreateAccountDescription') }}</p></header>
      <el-form ref="formRef" :model="form" :rules="rules" label-position="top" @submit.prevent="submit">
        <el-form-item :label="T('Username')" prop="username"><el-input v-model.trim="form.username" maxlength="32" autocomplete="username" size="large" :placeholder="T('EnterUsername')"><template #prefix><el-icon><User/></el-icon></template></el-input></el-form-item>
        <el-form-item :label="T('Email')" prop="email"><el-input v-model.trim="form.email" type="email" maxlength="254" autocomplete="email" size="large" :placeholder="T('EnterEmail')"><template #prefix><el-icon><Message/></el-icon></template></el-input></el-form-item>
        <el-form-item :label="T('Password')" prop="password"><el-input v-model="form.password" autocomplete="new-password" type="password" show-password size="large" :placeholder="T('EnterPassword')"><template #prefix><el-icon><Lock/></el-icon></template></el-input></el-form-item>
        <el-form-item :label="T('ConfirmPassword')" prop="confirm_password"><el-input v-model="form.confirm_password" :placeholder="T('ConfirmPassword')" autocomplete="new-password" type="password" show-password size="large"><template #prefix><el-icon><Key/></el-icon></template></el-input></el-form-item>
        <el-form-item v-if="required" :label="T('Captcha')" prop="captcha">
          <div class="signup-code">
            <el-input v-model.trim="form.captcha" inputmode="numeric" autocomplete="off" maxlength="4" size="large" :placeholder="T('DigitPrompt')"/>
            <button type="button" :aria-label="T('RefreshCaptcha')" :title="T('RefreshCaptcha')" :disabled="refreshing||loading" @click="newCode">
              <img v-if="image" :src="image" alt=""/><span v-else>{{T('RefreshCaptcha')}}</span>
            </button>
          </div>
        </el-form-item>
        <el-button :disabled="required && (!image || refreshing)" class="register-card__submit" type="primary" size="large" native-type="submit" :loading="loading">{{ T('CreateAccount') }}</el-button>
        <el-button class="register-card__login" text @click="toLogin">{{ T('BackLoginAction') }}</el-button>
      </el-form></template>
    </section>
  </AuthLayout>
</template>

<script setup>
import { passwordRule } from '@/utils/passwordRule'
import { loginOptions } from '@/api/login'
import { onMounted, reactive, ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { Key, Lock, Message, User } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import AuthLayout from '@/components/auth/AuthLayout.vue'
import { register, registrationCaptcha } from '@/api/user'
import { useUserStore } from '@/store/user'
import { useAppStore } from '@/store/app'
import { T } from '@/utils/i18n'

const required=ref(true)
const image=ref('')
const refreshing=ref(false)
async function newCode(){
  refreshing.value=true
  image.value=form.captcha_id=form.captcha=''
  try {
    const data=(await registrationCaptcha()).data
    image.value=data.b64
    form.captcha_id=data.id
  } catch { /* The refresh button remains available. */ }
  finally { refreshing.value=false }
}
const pending=ref('')
const open=ref(null)
const failed=ref(false)
async function load(){
  open.value=null
  const options=(await loginOptions().catch(()=>null))?.data
  failed.value=!options
  open.value=Boolean(options?.register)
  required.value=options?.register_captcha!==false
  if(open.value && required.value) await newCode()
  else image.value=form.captcha_id=form.captcha=''
}
onMounted(load)
const router = useRouter()
const userStore = useUserStore()
const formRef = ref(null)
const loading = ref(false)
const form = reactive({ captcha:'', captcha_id:'', username: '', email: '', password: '', confirm_password: '' })
const rules = computed(()=>({
  email: [{ required:true, type:'email', max:254, message:T('InvalidEmail'), trigger:'blur' }],
  captcha: [{ required:true, message:T('EnterCaptcha'), trigger:'blur' }],
  username: [{ required:true, min:2, max:32, message:T('UsernameRange'), trigger:'blur' }],
  password: [passwordRule],
  confirm_password: [
    { required: true, message: T('ConfirmPassword'), trigger: 'blur' },
    { validator: (_, value, callback) => value === form.password ? callback() : callback(new Error(T('PasswordNotMatchConfirmPassword'))), trigger: 'blur' },
  ],
}))
const submit = async () => {
  if (loading.value || (required.value && !image.value) || !await formRef.value.validate().catch(() => false)) return
  loading.value = true
  try {
    const result = await register(form)
    if(result.data?.pending_approval){
      pending.value=result.data.message
      form.password=form.confirm_password=''
      return
    }
    userStore.saveUserData(result.data)
    useAppStore().loadConfig()
    ElMessage.success(T('OperationSuccess'))
    await router.push('/')
  } catch {
    await load()
  } finally {
    loading.value = false
  }
}
const toLogin = () => router.push('/login')
</script>

<style scoped lang="scss">
.signup-code{width:100%;display:grid;grid-template-columns:minmax(0,1fr) min(46%,150px);gap:8px}
.signup-code button{cursor:pointer;border:1px solid var(--border-subtle);border-radius:8px;background:white;padding:0;color:#2844aa}
.signup-code img{display:block;width:100%}
.register-card :deep(.el-form-item__error){position:static;line-height:1.45;width:100%}
.register-card .el-button{height:auto;min-height:42px;white-space:normal;line-height:1.45}
.register-card .el-button :deep(span){min-width:0;overflow-wrap:anywhere}
.register-card :deep(.el-form-item__label){height:auto;line-height:1.5}
@media(max-width:420px){.register-card :deep(input::placeholder){text-overflow:ellipsis}}

.register-card { width: min(460px, 100%); padding: clamp(24px, 4vw, 38px); border: 1px solid var(--border-subtle); border-radius: 24px; background: color-mix(in srgb, var(--surface-1) 94%, transparent); box-shadow: var(--shadow-lg); backdrop-filter: blur(18px); }
.register-card header { margin-bottom: 25px; }.register-card header span { color: var(--primary); font-size: 10px; font-weight: 800; letter-spacing: .12em; text-transform: uppercase; }.register-card h2 { margin: 9px 0 7px; color: var(--text-primary); font-size: 30px; letter-spacing: -.045em; }.register-card header p { margin: 0; color: var(--text-tertiary); font-size: 13px; line-height: 1.6; }
.register-card :deep(.el-form-item) { margin-bottom: 16px; }.register-card__submit { width: 100%; height: 46px; margin: 4px 0 0; }.register-card__login { width: 100%; margin: 10px 0 0; color: var(--text-secondary); }
@media (max-width: 520px) { .register-card { padding: 22px 18px; border-radius: 20px; box-shadow: var(--shadow-md); }.register-card h2 { font-size: 27px; } }
.register-card [role="status"] p{line-height:1.65;color:var(--text-secondary);margin-bottom:22px}
.register-card [role="status"] .el-button + .el-button{margin:10px 0 0}
</style>
