<template>
  <SettingsLoader :load="loadGeo"><div :inert="saving" class="geo-settings">
    <el-card shadow="never">
      <template #header><div class="setting-heading"><span class="setting-heading__icon"><el-icon><Location/></el-icon></span><div><strong>{{ T('IPGeolocation') }}</strong><small>{{ T('IPGeolocationDescription') }}</small></div><el-switch :aria-label="T('IPGeolocation')" v-model="form.geoip_enabled"/></div></template>

      <el-form label-position="top">
        <el-form-item :label="T('AutomaticUpdateInterval')">
          <el-input-number v-model="form.geoip_update_hours" :precision="0" :aria-label="T('AutomaticUpdateInterval')" :min="1" :max="2160"/>
          <span class="unit">{{ T('HourUnit') }}</span>
        </el-form-item>

        <details><summary>{{T('DatabaseSource')}}</summary>
          <el-alert class="country-note" :title="T('CountryDatabaseHelp')" type="info" :closable="false" show-icon/>
        <el-form-item :label="T('CityDatabaseURL')"><el-input v-model.trim="form.geoip_city_url" placeholder="https://…/GeoLite2-City.mmdb"/></el-form-item>
        <el-form-item :label="T('CountryDatabaseURL')"><el-input v-model.trim="form.geoip_country_url" placeholder="https://…/GeoLite2-Country.mmdb"/></el-form-item>
        <el-form-item :label="T('ASNDatabaseURL')"><el-input v-model.trim="form.geoip_asn_url" placeholder="https://…/GeoLite2-ASN.mmdb"/></el-form-item>
        </details>
      </el-form>
      <footer>
        <router-link to="/system/server-control?view=geo">{{T('Nav32')}} ›</router-link>
        <el-button type="primary" :loading="saving" :disabled="!changed || !form.geoip_update_hours || form.geoip_updating" @click="save">{{T('Save')}}</el-button>
      </footer>
    </el-card>
    <el-card shadow="never">
      <template #header><strong>{{T('CurrentStatus')}}</strong></template>
      <el-tag :type="!form.geoip_enabled?'info':form.geoip_last_error?'warning':form.geoip_last_updated_at?'success':'info'">
        {{T(!form.geoip_enabled?'OffState':form.geoip_last_error?'NeedsAttention':form.geoip_last_updated_at?'Available':'DatabaseNotDownloaded')}}
      </el-tag>
      <p v-if="form.geoip_last_updated_at">{{T('LastUpdatedAt',{time:formatTime(form.geoip_last_updated_at)})}}</p>
      <div v-if="form.geoip_last_error && form.geoip_enabled">
        <el-alert :title="T('IPRefreshFailed')" type="warning" :closable="false"/>
        <details><summary>{{T('Details')}}</summary><code>{{T('GeoIPUpdateFailed',{message:form.geoip_last_error})}}</code></details>
      </div>
      <p v-if="changed">{{T('PendingSection')}}</p>
      <el-button type="primary" plain :loading="form.geoip_updating" :disabled="changed || !form.geoip_enabled || form.revision==null" @click="updateDatabase">{{T('UpdateNow')}}</el-button>
    </el-card>
  </div></SettingsLoader>
</template>
<script setup>
import SettingsLoader from './SettingsLoader.vue'
import { onBeforeUnmount, reactive, ref } from 'vue'
import { Location } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import {computed} from 'vue'
import {systemSettings} from '@/api/config'
import { updateGeoIPDatabase } from '@/api/config'
import { T } from '@/utils/i18n'
import { loadSystemSettingForm, saveSystemSettingForm, systemSettingDefaults } from './shared'

const form = reactive({ ...systemSettingDefaults })
const saving = ref(false)
const snapshot=()=>JSON.stringify([form.geoip_enabled,form.geoip_city_url,form.geoip_country_url,form.geoip_asn_url,form.geoip_update_hours])
const baseline=ref('')
const changed=computed(()=>form.revision!=null&&snapshot()!==baseline.value)
const load = async () => {await loadSystemSettingForm(form);baseline.value=snapshot()}
let updatePollTimer = 0
let updatePollDeadline = 0
let updatePollNotifies = false

const stopUpdatePolling = () => {
  if (updatePollTimer) window.clearTimeout(updatePollTimer)
  updatePollTimer = 0
}

const pollUpdateStatus = async () => {
  updatePollTimer = 0
  try {
    const {data}=await systemSettings()
    for(const k of ['geoip_last_updated_at','geoip_last_error','geoip_updating'])form[k]=data[k]
  } catch {
    form.geoip_updating = false
    stopUpdatePolling()
    return
  }
  if(disposed)return
  if (form.geoip_updating) {
    if (Date.now() >= updatePollDeadline) {
      if (updatePollNotifies) ElMessage.warning(T('GeoIPUpdateStatusTimeout'))
      stopUpdatePolling()
      return
    }
    updatePollTimer = window.setTimeout(pollUpdateStatus, 1200)
    return
  }
  if (updatePollNotifies) {
    if (form.geoip_last_error) ElMessage.error(T('IPRefreshFailed'))
    else ElMessage.success(T('GeoIPUpdateSucceeded'))
  }
  stopUpdatePolling()
}

const monitorUpdate = (notify = true) => {
  stopUpdatePolling()
  updatePollNotifies = notify
  updatePollDeadline = Date.now() + 10 * 60 * 1000
  updatePollTimer = window.setTimeout(pollUpdateStatus, 800)
}

const save = async () => {
  saving.value = true
  try {
    await saveSystemSettingForm(form)
    await load()
    ElMessage.success(T('Saved'))
  } finally { saving.value = false }
}
const formatTime = value => new Date(value * 1000).toLocaleString()
const updateDatabase = async () => {
  if(changed.value||form.geoip_updating)return
  form.geoip_updating = true
  try {
    const result = await updateGeoIPDatabase()
    if (result.data?.updating) {
      ElMessage.info(T(result.data.started ? 'GeoIPUpdateStarted' : 'GeoIPUpdateInProgress'))
      monitorUpdate(true)
    } else {
      form.geoip_updating = false
      ElMessage.warning(T('GeoIPUpdateNotStarted'))
    }
  } catch { form.geoip_updating = false }
}
let disposed=false
const loadGeo=async () => {
  await load()
  if(!disposed && form.geoip_updating)monitorUpdate(false)
}
onBeforeUnmount(()=>{disposed=true;stopUpdatePolling()})
</script>

<style scoped lang="scss">
.settings-page { max-width: 980px; margin: 0 auto; }
.settings-actions { display: flex; justify-content: flex-end; margin: -8px 4px 4px; }
.setting-heading { display: flex; min-width: 0; align-items: center; gap: 12px; }
.setting-heading > div { display: flex; min-width: 0; flex: 1; flex-direction: column; }
.setting-heading strong { color: var(--text-primary); font-size: 14px; }
.setting-heading small { margin-top: 3px; color: var(--text-tertiary); font-size: 11px; }
.setting-heading__icon { display: grid; width: 40px; height: 40px; flex: 0 0 auto; place-items: center; border-radius: 13px; background: var(--primary-soft); color: var(--primary); font-size: 17px; }
.country-note { margin-bottom: 20px; }
.unit { margin-left: 9px; color: var(--text-tertiary); font-size: 12px; }
.geo-settings{display:grid;grid-template-columns:minmax(0,1.7fr) minmax(260px,1fr);align-items:start;gap:18px;font-size:14px;overflow-wrap:anywhere}
summary{cursor:pointer;font-weight:550;margin:18px 0}
code{font-size:12px;white-space:pre-wrap}
footer{display:flex;justify-content:space-between;align-items:center;gap:12px;flex-wrap:wrap;border-top:1px solid var(--border-subtle);padding-top:15px}
footer a{color:var(--primary);text-decoration:none}
p{color:var(--text-secondary);font-size:14px}
.el-tag,.el-alert{margin-bottom:16px}
@media(max-width:940px){.geo-settings{grid-template-columns:minmax(0,1fr)}}
</style>
