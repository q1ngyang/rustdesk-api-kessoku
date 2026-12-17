<template>
  <SettingsLoader :load="load"><div :inert="saving" class="notice-page" :class="{compact}">
    <el-card shadow="never" :key="form.revision">
      <template #header><div class="setting-heading"><span class="setting-heading__icon"><el-icon><Bell/></el-icon></span><div><strong>{{ T('Announcement') }}</strong><small>{{ T('AnnouncementHelp') }}</small></div></div></template>
      <el-radio-group v-model="audience" class="audience">
        <el-radio-button value="personal">{{T('Nav5')}}</el-radio-button>
        <el-radio-button value="team">{{T('Nav16')}}</el-radio-button>
      </el-radio-group>
      <el-radio-group v-model="form[mode]"><el-radio value="default">{{T(team?'FollowPersonal':'DefaultSetting')}}</el-radio><el-radio value="custom">{{T('CustomNotice')}}</el-radio><el-radio value="hidden">{{T('HideNotice')}}</el-radio></el-radio-group>
      <el-form-item v-if="form[mode]==='custom'" :label="T('AnnouncementContent')">
        <el-input v-model="form[body]" type="textarea" :rows="9" maxlength="16384"/><small>{{bytes}} / 16384 B</small>
      </el-form-item>
      <el-alert :title="T('MarkdownSupported')" type="info" :closable="false" show-icon/>
      <div class="settings-actions"><el-button type="primary" :loading="saving" :disabled="form.revision==null || invalid" @click="save">{{ T('Save') }}</el-button></div>

    </el-card>
    <el-card shadow="never" class="preview">
      <template #header><strong>{{T('NoticePreview')}}</strong></template>
      <p v-if="hidden">{{T('HideNotice')}}</p>
      <div v-else class="notice-copy" v-html="safeContent"/>
    </el-card>
  </div></SettingsLoader>
</template>

<script setup>
import SettingsLoader from './SettingsLoader.vue'
import DOMPurify from 'dompurify'
import {marked} from 'marked'
defineProps({compact:Boolean})
import { computed, reactive, ref } from 'vue'
import { Bell } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useUserStore } from '@/store/user'
import { useAppStore } from '@/store/app'
import { T } from '@/utils/i18n'
import { loadSystemSettingForm, saveSystemSettingForm, systemSettingDefaults } from './shared'

const appStore = useAppStore()
const userStore = useUserStore()
const form = reactive({ ...systemSettingDefaults })
const saving = ref(false)
const audience=ref('personal')
const team=computed(()=>audience.value==='team')
const mode=computed(()=>team.value?'team_announcement_mode':'announcement_mode')
const body=computed(()=>team.value?'team_announcement':'announcement')
const inherit=computed(()=>team.value && form.team_announcement_mode==='default')
const hidden=computed(()=>form[inherit.value?'announcement_mode':mode.value]==='hidden')
const safeContent=computed(()=>{
  const primary=form.announcement_mode==='custom'?form.announcement:form.default_announcement
  const text=(team.value && !inherit.value?form.team_announcement:primary) || T('EmptyNotice')
  return DOMPurify.sanitize(marked.parse(text.replaceAll('{{username}}', () => userStore.username)), { USE_PROFILES: { html: true } })
})
const size=value=>new TextEncoder().encode(value||'').length
const bytes=computed(()=>size(form[body.value]))
const invalid=computed(()=>['announcement','team_announcement'].some(k=>form[k+'_mode']==='custom' && (!form[k]?.trim() || size(form[k])>16384)))
const load=async()=>{
  await loadSystemSettingForm(form)
  if(!form.announcement_mode) form.announcement_mode=form.announcement?'custom':'default'
  if(!form.team_announcement_mode) form.team_announcement_mode='default'
}
const save = async () => {
  saving.value = true
  try {
    await saveSystemSettingForm(form)
    await Promise.all([load(), appStore.getAdminConfig()])
    ElMessage.success(T('Saved'))
  } finally { saving.value = false }
}
</script>

<style scoped lang="scss">
.settings-actions { display: flex; justify-content: flex-end; margin: -8px 4px 4px; }
.setting-heading { display: flex; min-width: 0; align-items: center; gap: 12px; }
.setting-heading > div { display: flex; min-width: 0; flex: 1; flex-direction: column; }
.setting-heading strong { color: var(--text-primary); font-size: 14px; }
.setting-heading small { margin-top: 3px; color: var(--text-tertiary); font-size: 11px; }
.setting-heading__icon { display: grid; width: 40px; height: 40px; flex: 0 0 auto; place-items: center; border-radius: 13px; background: color-mix(in srgb, var(--kessoku-pink) 15%, var(--surface-1)); color: #c35d87; font-size: 17px; }
@media (max-width: 600px) { .settings-actions { margin-top: -4px; }.settings-actions .el-button { width: 100%; } }
.notice-page{display:grid;gap:18px;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr);align-items:start;overflow-wrap:anywhere}
.compact{grid-template-columns:minmax(0,1fr)}
.settings-actions{margin:18px 0 0}
.el-radio-group{display:flex;flex-wrap:wrap;gap:6px 15px;margin-bottom:18px}.el-radio{margin-right:0}
.notice-copy{font-size:14px;line-height:1.7;max-height:320px;overflow:auto}
.notice-copy :deep(img){max-width:100%}.notice-copy :deep(pre){white-space:pre-wrap}
@media(max-width:880px){.notice-page{grid-template-columns:minmax(0,1fr)}}
</style>
