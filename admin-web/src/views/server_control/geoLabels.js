import {T} from '@/utils/i18n'
import {reasonKey} from './geoV2'

const labels={
 include:'GeoInclude',transport:'FleetTransport',members:'Nav30',strategy:'FleetStrategy',on_empty:'GeoEmpty',site:'GeoSites',direction:'GeoDirection',base_revision:'GeoRevision',native:'FleetNativeRelay',mixed:'MixedConnection',auto_static:'Geo_auto_static',id:'GeoRuleIdentity',decision_id:'GeoDecisionID',forward:'GeoForward',reverse:'SwapSides',relations:'GeoRelations',groups:'Group',providers:'GeoProvider',forbid:'GeoForbidden',rules:'Rule',nodes:'Nav30',sites:'GeoSites',name:'FleetRuleName',asns:'asn',exclude:'Exclude',
 country:'Country',continent:'Continent',city_id:'City',org:'GeoOrg',provider:'GeoProvider',controller:'ControlSide',target:'RemoteSide',
 priority:'FleetPriority',quality:'FleetQuality',weighted:'FleetWeighted',static:'Geo_static',stop:'Geo_stop',auto:'Geo_auto',
 active:'GeoActive',ready:'Available',unavailable:'NotAvailable',unknown:'Unknown',missing:'GeoNoDatabase',failed:'FleetFailed74',error:'FleetFailed74',
 same_city:'Geo_same_city',same_country:'Geo_same_country',same_continent:'Geo_same_continent',same_asn:'Geo_same_asn',same_provider:'Geo_same_provider',
 browser_static:'GeoWeb',browser_static_only:'GeoWeb',scenario:'GeoScenario',none:'None',both:'GeoBoth',
 wss_not_configured:'GeoWhy_no_wss',geo_db_missing:'GeoNoDatabase',lookup_missing:'Unknown',
 unavailable_path:'NotAvailable',draining:'FleetDraining',degraded:'FleetDegraded',wss_unhealthy:'FleetDegraded',native_unhealthy:'FleetDegraded',
 transport_changed:'FleetTransport',generation_changed:'NewerValue',paired_sample:'GeoWhy_relaying',role_unknown:'Unknown',
 POLICY_INVALID:'GeoCheck',DOWNGRADE_BLOCKED:'GeoLost',FIELD_UNSUPPORTED:'GeoCheck',CONFIG_TOO_LARGE:'GeoCheck',REQUEST_INVALID:'GeoCheck',
 NODE_REFERENCE_INVALID:'FleetChooseANodeAndRemoveUnavailableReferences',GEO_DB_MISSING:'GeoNoDatabase',
 FLEET_V2_DISABLED:'GeoDisabled',REVISION_CONFLICT:'NewerValue',SNAPSHOT_CHANGED:'NewerValue',FLEET_CHANGED:'NewerValue',FLEET_CONFLICT:'NewerValue',
}
export function why(code){
 if(!code)return ''
 if(code==='wss')return 'WSS'
 if(code==='asn')return 'ASN'
 const k=Object.hasOwn(labels,code)?labels[code]:reasonKey(code)
 return T(k)===k?code:T(k)
}
export function fieldPath(path){
 if(!path)return ''
 const parts=path.split('/').filter(k=>k&&k!=='policy')
 const location=parts.map(k=>/^\d{1,3}$/.test(k)?'#'+(Number(k)+1):['asn','asns'].includes(k)?'ASN':Object.hasOwn(labels,k)?T(labels[k]):k)
 return location.join(' › ')
}
export function geoError(e){
 if(e?.status===429)return T('ControlPace')
 if(e?.status===403)return T('GeoPerm')
 if(e?.status===404&&e?.code==='REQUEST_INVALID')return T('GeoLegacyOnly')
 const detail=e?.code&&why(e.code)
 return [detail&&detail!==e.code?detail:e?.message||T('OperationFailed'),fieldPath(e?.path),e?.path,e?.code,e?.request_id].filter(Boolean).join(' · ')
}
