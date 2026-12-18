import { systemSettings, updateSystemSettings } from '@/api/config'

export const systemSettingDefaults = Object.freeze({
  announcement: '', team_announcement: '', team_announcement_mode: '',
  geoip_enabled: true,
  geoip_city_url: 'https://github.com/P3TERX/GeoLite.mmdb/raw/download/GeoLite2-City.mmdb',
  geoip_country_url: 'https://github.com/P3TERX/GeoLite.mmdb/raw/download/GeoLite2-Country.mmdb',
  geoip_asn_url: 'https://github.com/P3TERX/GeoLite.mmdb/raw/download/GeoLite2-ASN.mmdb',
  geoip_update_hours: 168,
  geoip_last_updated_at: null,
  geoip_last_error: '',
  geoip_updating: false,
  web_login_hours: 168,
  client_login_hours: 168,
  login_maximum_hours: 168,
  user_token_retention_days: 0,
  login_log_retention_days: 0,
  audit_conn_retention_days: 0,
  audit_file_retention_days: 0,
  control_audit_retention_days: 0,
})


const originals = new WeakMap()
export const loadSystemSettingForm = async form => {
  const {data} = await systemSettings()
  Object.assign(form,systemSettingDefaults,data)
  originals.set(form,{...form})
}
export const saveSystemSettingForm = async form => {
  const base=originals.get(form)
  if(!base) throw new Error('Settings unavailable')
  const patch={revision:base.revision}
  for(const key of ['announcement','announcement_mode','team_announcement','team_announcement_mode','geoip_enabled','geoip_city_url','geoip_country_url','geoip_asn_url','geoip_update_hours']){
    if(form[key]!==base[key])patch[key]=form[key]
  }
  if(Object.keys(patch).length>1)await updateSystemSettings(patch)
}
