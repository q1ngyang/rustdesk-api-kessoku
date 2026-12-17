<template>
  <div class="overview-page">
    <header class="page-heading">
      <div><h2>{{ isAdmin ? T('Nav17') : T('HelloUser', { name: userStore.nickname || userStore.username || T('User') }) }}</h2><p>{{overviewDescription}}</p></div>
      <div v-if="!isAdmin" class="overview-actions">
        <el-button :icon="Connection" @click="go('AboutService','#client-connection')">{{T('QuickSetup')}}</el-button>
        <el-button v-if="appStore.webClientEnabled" type="primary" :icon="Platform" @click="go('MyWebClient')">{{T('BrowserClient')}}</el-button>
      </div>
      <el-button v-else-if="router.hasRoute('UserAdd')" type="primary" :icon="Plus" @click="go('UserAdd')">{{T('UserAdd')}}</el-button>
    </header>
    <section v-if="isAdmin" class="metrics">
      <button v-for="m in metrics" :key="m.label" type="button" class="panel" @click="router.push(m.target)">
        <span>{{T(m.label)}}</span><i :class="'quick-card__icon--'+m.tone"><el-icon><component :is="m.icon"/></el-icon></i>
        <strong>{{ stats.loading ? '—' : m.value }}</strong>
      </button>
    </section>
    <div class="overview-grid">
      <div class="feed">
        <section class="panel">
          <header><h3>{{T('RecentDevices')}}</h3><el-button text type="primary" @click="go(isAdmin?'Peer':'MyPeer')">{{T('AllItems')}} ›</el-button></header>
          <el-skeleton v-if="stats.loading" :rows="3" animated/>
          <div v-else-if="stats.error" class="empty"><p>{{T('ReadFailed')}}</p><el-button @click="loadStats">{{T('Refresh')}}</el-button></div>
          <div v-else-if="!devices.length" class="empty">
            <img src="@/assets/workspace-devices.webp" alt=""/>
            <p>{{T(isAdmin?'EmptyList':'NoLinkedDevices')}}</p>
            <el-button v-if="!isAdmin" link type="primary" @click="go('AboutService')">{{T('GuideSteps')}} ›</el-button>
          </div>
          <template v-else>
            <div class="line device captions"><span>{{T('Device')}}</span><span>{{T('Id')}}</span><span>{{T('State')}}</span><span>{{T('LastOnlineTime')}}</span><span>{{T('Actions')}}</span></div>
            <div v-for="row in devices" :key="row.id" class="line device">
              <div class="identity"><el-icon><Monitor/></el-icon><div><b>{{row.alias || row.hostname || row.id}}</b><small>{{row.os}}</small></div></div>
              <code>{{row.id}}</code><span><el-tag :type="row.online?'success':'info'">{{T(row.online?'FleetOnline':'FleetOffline')}}</el-tag></span>
              <span>{{row.last_online_time ? timeAgo(row.last_online_time*1000) : '—'}}</span>
              <el-button v-if="!isAdmin && row.online && appStore.webClientEnabled" link type="primary" @click="connectByClient(row.id)">{{T('Link')}}</el-button>
              <el-button v-else link type="primary" @click="router.push({name:isAdmin?'Peer':'MyPeer',query:{id:row.id}})">{{T('ViewDetails')}}</el-button>
            </div>
          </template>
        </section>
        <section v-if="!isAdmin || isSuperAdmin" class="panel">
          <header><h3>{{T('RecentSignIns')}}</h3><el-button text type="primary" @click="go(isAdmin?'LoginLog':'MyLoginLog')">{{T('AllItems')}} ›</el-button></header>
          <div v-if="!recent.length" class="line">{{T(stats.activityError?'ReadFailed':'EmptyList')}}</div>
          <div v-for="item in recent" :key="item.id" class="line activity">
            <DateTimeCell :value="item.created_at"/>
            <div><b>{{clientName(item.client)}}</b><small>{{item.platform}}</small></div>
            <span>{{isAdmin ? item.user?.username || item.username || (item.user_id?'#'+item.user_id:item.ip) : item.ip}}</span>
            <span>{{signInMethod(item.type)}}</span>
          </div>
        </section>

      </div>
      <aside>
        <section v-if="sanitizedAnnouncement" class="panel notice-panel">
          <header><h3><el-icon><Promotion/></el-icon> {{T('Announcement')}}</h3><small>{{T('FromAdministrator')}}</small></header>
          <div class="announcement" v-html="sanitizedAnnouncement"></div>
        </section>
        <section v-if="isAdmin && isSuperAdmin" class="panel">
          <header><h3>{{T(fleetIssues.length?'NeedsAttention':'CurrentStatus')}}</h3><el-button text type="primary" @click="router.push(fleetTarget)">{{T('Nav30')}} ›</el-button></header>
          <div v-for="(node,i) in fleetIssues.slice(0,4)" :key="i" class="line split">
            <b>{{node.name||node.id}}</b><el-tag type="warning">{{T(node.failed?'ReadFailed':node.online?'NeedsAttention':'FleetOffline')}}</el-tag>
          </div>
          <div v-if="!fleetIssues.length" class="line split">{{T('LiveRelays')}}<strong>{{stats.relays}}</strong></div>
        </section>
        <section v-if="!isAdmin" class="panel">
          <header><h3>{{T('AccountAndSecurity')}}</h3><el-button text type="primary" @click="openSecurity">{{T('ManageItems')}} ›</el-button></header>
          <div class="line split"><span>{{ T('TwoFactorAuthentication') }}</span><el-tag :type="twoFactor.enabled?'success':'info'">{{T(twoFactor.enabled?'OnState':'OffState')}}</el-tag></div>
          <div class="line split"><span>{{T('Password')}}</span><el-button link type="primary" @click="showChangePwd">{{T('Change')}}</el-button></div>
        </section>
        <section v-if="!isAdmin" class="panel">
          <header><h3>{{T('AddressBooks')}}</h3><el-button text type="primary" @click="go('MyAddressBookCollection')">{{T('AllItems')}} ›</el-button></header>
          <button v-for="(book,i) in books" :key="book.id" class="line route" type="button" @click="router.push({name:'MyAddressBookList',query:{book:book.id}})">
            <i :class="i%2?'quick-card__icon--pink':'quick-card__icon--yellow'"><el-icon><Collection/></el-icon></i>
            <b>{{book.name || T('MyAddressBook')}}</b><el-icon><ArrowRight/></el-icon>
          </button>
        </section>
        <section v-else class="panel">
          <header><h3>{{T('QuickAccess')}}</h3></header>
          <button v-for="link in quickLinks" :key="link.route" type="button" class="line route" @click="go(link.route)">
            <i :class="'quick-card__icon--'+link.tone"><el-icon><component :is="link.icon"/></el-icon></i>
            <div><b>{{T(link.label)}}</b><small>{{T(link.description)}}</small></div><el-icon><ArrowRight/></el-icon>
          </button>
        </section>
      </aside>
    </div>
    <el-drawer :model-value="route.hash==='#account'" :title="T('AccountAndSecurity')" size="min(490px,98vw)" @close="router.replace({path:route.path,hash:''})">
        <article class="profile-card">
        <div class="profile-card__identity">
		<el-upload class="profile-avatar-upload" :show-file-list="false" accept="image/png,image/jpeg,image/webp" :http-request="queueAvatarCrop">
		  <span class="profile-card__avatar-frame"><UserAvatar class="profile-card__avatar" :user="userStore"/><span class="profile-card__avatar-edit"><el-icon><EditPen/></el-icon></span></span>
		</el-upload>
          <div class="profile-card__copy"><span>{{ roleLabel }}</span><h3>{{ userStore.username }}</h3><p>{{ userStore.email || T('EmailNotSet') }}</p></div>
        </div>
      <el-button class="signed-in-card" :icon="Edit" @click="openProfileEditor">{{T("Nav57")}}</el-button></article>
      <div class="security-row">
          <span class="security-row__icon"><el-icon><Lock/></el-icon></span><div><strong>{{ T('Password') }}</strong><small>{{ T(userStore.has_password?'PasswordSecurityDescription':'PasswordChangeNote') }}</small></div><el-button plain @click="showChangePwd">{{ T(userStore.has_password?'Change':'FirstPassword') }}</el-button>
        </div>
		<div class="security-row">
		  <span class="security-row__icon"><el-icon><Key/></el-icon></span><div><strong>{{ T('TwoFactorAuthentication') }}</strong><small>{{ twoFactor.enabled ? T('TwoFactorEnabledDescription') : T('TwoFactorDisabledDescription') }}</small></div>
		  <el-button v-if="twoFactor.enabled" type="danger" plain @click="openTwoFactor('disable')">{{ T('Disable') }}</el-button>
		  <el-button v-else type="primary" plain :disabled="!twoFactor.available" @click="openTwoFactor('enable')">{{ T('Enable') }}</el-button>
		</div>
        <div v-for="item in oidcData" :key="item.op" class="security-row">
          <span class="security-row__icon"><el-icon><Key/></el-icon></span><div><strong>{{ item.op }}</strong><small>{{ item.status === 1 ? T('IdentityProviderConnected') : T('IdentityProviderNotConnected') }}</small></div>
          <el-button v-if="item.status === 1" type="danger" plain @click="toUnBind(item)">{{ T('UnBind') }}</el-button>
          <el-button v-else type="primary" plain @click="toBind(item)">{{ T('ToBind') }}</el-button>
        </div>

    </el-drawer>
    <AvatarCropDialog ref="avatarCrop" @cropped="handleAvatarUpload"/>
    <changePwdDialog v-model:visible="changePwdVisible"/>
	<el-dialog v-model="profileDialog" :title="T('EditPersonalInformation')" width="min(420px, calc(100vw - 28px))">
	  <el-form label-position="top"><el-form-item :label="T('Nickname')"><el-input v-model.trim="profile.nickname" maxlength="64"/></el-form-item><el-form-item :label="T('Email')"><el-input v-model.trim="profile.email" type="email" maxlength="254"/></el-form-item></el-form>
	  <template #footer><el-button @click="profileDialog = false">{{ T('Cancel') }}</el-button><el-button type="primary" :loading="profile.saving" @click="saveProfile">{{ T('SaveProfile') }}</el-button></template>
	</el-dialog>
	<el-dialog v-model="twoFactorDialog" :title="T(twoFactorMode === 'enable' ? 'EnableTwoFactor' : 'DisableTwoFactor')" width="min(420px, calc(100vw - 28px))" destroy-on-close @closed="twoFactor.secret=twoFactor.uri=twoFactor.code=''">
	  <template v-if="twoFactorMode === 'enable'">
		<el-alert :title="T('TwoFactorSetupNotice')" type="info" :closable="false"/>
		<div v-if="twoFactor.uri" class="otp-code"><QrcodeVue :value="twoFactor.uri" :size="176" level="M" render-as="svg" :margin="3"/></div>
        <details><summary>{{T('ManualSetup')}}</summary>
        <el-form-item :label="T('AuthenticatorSecret')"><el-input :model-value="twoFactor.secret" readonly><template #append><el-button @click="copySecret">{{ T('Copy') }}</el-button></template></el-input></el-form-item>
		<el-form-item :label="T('OTPAuthURI')"><el-input :model-value="twoFactor.uri" type="textarea" :rows="3" readonly/></el-form-item></details>
	  </template>
	  <el-form-item :label="T('AuthenticatorCode')"><el-input v-model.trim="twoFactor.code" inputmode="numeric" autocomplete="one-time-code" maxlength="6"/></el-form-item>
	  <template #footer><el-button @click="twoFactorDialog = false">{{ T('Cancel') }}</el-button><el-button :type="twoFactorMode === 'enable' ? 'primary' : 'danger'" :loading="twoFactor.loading" @click="submitTwoFactor">{{ T('Confirm') }}</el-button></template>
	</el-dialog>
  </div>
</template>

<script setup>
import UserAvatar from '@/components/avatar/UserAvatar.vue'
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowRight, ChatDotRound, Collection, Connection, Edit, EditPen, Plus, Key, Lock, Monitor, Promotion, UserFilled } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import DOMPurify from 'dompurify'
import { marked } from 'marked'
import changePwdDialog from '@/components/changePwdDialog.vue'
import AvatarCropDialog from '@/components/avatar/AvatarCropDialog.vue'
import { useUserStore } from '@/store/user'
import { useAppStore } from '@/store/app'
import { bind, unbind } from '@/api/oauth'
import { beginTwoFactor, confirmTwoFactor, disableTwoFactor, myOauth, twoFactorStatus, updateCurrentProfile, uploadAvatar } from '@/api/user'
import { list as peerList } from '@/api/my/peer'
import { list as collections } from '@/api/my/address_book_collection'
import { list as adminLoginList } from '@/api/login_log'
import { listInstances } from '@/api/server_control'
import { getFleet } from '@/api/fleet'
import { Platform } from '@element-plus/icons-vue'
import { connectByClient } from '@/utils/peer'
import { timeAgo } from '@/utils/time'
import { list as adminPeerList } from '@/api/peer'
import { list as adminUserList } from '@/api/user'
import { list as adminGroupList } from '@/api/group'
import { T } from '@/utils/i18n'

import { list as loginList } from '@/api/my/login_log'
import QrcodeVue from 'qrcode.vue'
import {clientName,signInMethod} from '@/utils/sessionLabels'
import DateTimeCell from '@/components/common/DateTimeCell.vue'
const recent=ref([])
const appStore = useAppStore()
const userStore = useUserStore()
const router = useRouter()
const changePwdVisible = ref(false)
const profileDialog = ref(false)
const avatarCrop = ref(null)
const profile = reactive({ nickname: '', email: '', saving: false })
const oidcData = ref([])
const twoFactorDialog = ref(false)
const twoFactorMode = ref('enable')
const twoFactor = reactive({ available: false, enabled: false, secret: '', uri: '', code: '', loading: false })
const stats = reactive({ peers: '—', relays: '—', error:false, activityError:false, users: '—', groups: '—', loading: true })
import {useRoute} from 'vue-router'
const route = useRoute()
const isAdmin = computed(() => route.name === 'TeamOverview')
const isSuperAdmin = computed(() => userStore.role === 'super_admin')
const roleLabel = computed(() => ({ admin: T('ScopedAdministrator'), super_admin: T('SuperAdministrator') }[userStore.role] || T('PersonalWorkspace')))
const overviewDescription = computed(() => T(isAdmin.value ? 'AdminOverviewDescription' : 'OverviewDescription'))
const sanitizedAnnouncement = computed(() => {
  const rendered = marked.parse((isAdmin.value ? appStore.setting.teamHello : appStore.setting.hello) || '')
  return DOMPurify.sanitize(rendered, { USE_PROFILES: { html: true } })
})

const devices = ref([])
const books = ref([])
const fleetIssues = ref([])
const openSecurity = () => router.push({hash:'#account'})
const fleetTarget = {name:'ServerControl',query:{view:'fleet'}}
const metrics = computed(() => [
  { label:'TotalUsers',value:stats.users,target:{name:'UserList'},icon:UserFilled,tone:'pink' },
  { label:'Nav21',value:stats.peers,target:{name:'Peer'},icon:Monitor,tone:'red' },
  ...(isSuperAdmin.value ? [{label:'LiveRelays',value:stats.relays,target:fleetTarget,icon:Connection,tone:'yellow'}] : []),
  { label:'GroupManage',value:stats.groups,target:{name:'UserGroup'},icon:ChatDotRound,tone:'blue' },
].filter(m=>router.hasRoute(m.target.name)))
const quickLinks = computed(() => [
  { route:'UserList',label:'UserManage',description:'AllUsersDescription',icon:UserFilled,tone:'pink' },
  { route:'Peer',label:'ManageDevices',description:'AllDevicesDescription',icon:Monitor,tone:'blue' },
  { route:'ServerControl',label:'ServerControl',description:'ServerControlDescription',icon:Connection,tone:'yellow' },
].filter(link => router.hasRoute(link.route)))

const showChangePwd = () => { changePwdVisible.value = true }
const openProfileEditor = () => {
  profile.nickname = userStore.nickname || ''; profile.email = userStore.email || ''; profileDialog.value = true
}
const saveProfile = async () => {
  profile.saving = true
  try {
    const result = await updateCurrentProfile({ nickname: profile.nickname, email: profile.email })
    userStore.$patch(result.data || {})
    profileDialog.value = false
    ElMessage.success(T('ProfileUpdated'))
  } finally { profile.saving = false }
}
const go = (name, hash = '') => { if (router.hasRoute(name)) router.push({ name, hash }) }
const getMyOauth = async () => {
  const result = await myOauth().catch(() => false)
  if (result) oidcData.value = result.data || []
}
const loadTwoFactor = async () => Object.assign(twoFactor, (await twoFactorStatus()).data || {})
const openTwoFactor = async mode => {
	 twoFactorMode.value = mode; twoFactor.code = ''; twoFactor.secret = ''; twoFactor.uri = ''
	 if (mode === 'enable') {
	   const reauthentication = await ElMessageBox.prompt(T('TwoFactorReauthentication'), T('EnableTwoFactor'), {
		 confirmButtonText: T('Confirm'), cancelButtonText: T('Cancel'), inputType: 'password', inputAutocomplete: 'current-password', customClass: 'compact-message-box',
	   }).catch(() => null)
	   if (!reauthentication) return
	   const data = (await beginTwoFactor(reauthentication.value || '')).data
	   twoFactor.secret = data.secret; twoFactor.uri = data.otpauth_uri
	 }
	 twoFactorDialog.value = true
}
const copySecret = async () => { await navigator.clipboard.writeText(twoFactor.secret); ElMessage.success(T('Copied')) }
const queueAvatarCrop = ({ file }) => avatarCrop.value?.open(file)
const handleAvatarUpload = async file => {
	try {
	  const result = await uploadAvatar(file)
	  userStore.avatar = result.data.avatar
	  ElMessage.success(T('AvatarUpdated'))
	} catch { ElMessage.error(T('AvatarUploadFailed')) }
}
const submitTwoFactor = async () => {
	if (!/^\d{6}$/.test(twoFactor.code)) { ElMessage.warning(T('EnterAuthenticatorCode')); return }
	twoFactor.loading = true
	try {
	  if (twoFactorMode.value === 'enable') await confirmTwoFactor(twoFactor.code)
	  else await disableTwoFactor(twoFactor.code)
	  ElMessage.success(T('TwoFactorChangedRelogin'))
	  userStore.logout()
	  window.location.reload()
	} finally { twoFactor.loading = false }
}
const toBind = async row => {
  const result = await bind({ op: row.op }).catch(() => false)
  if (result?.data?.url) {
    const popup = window.open(result.data.url, '_blank', 'noopener,noreferrer')
    if (popup) popup.opener = null
  }
}
const toUnBind = async row => {
  const confirmed = await ElMessageBox.confirm(T('Confirm?', { param: T('UnBind') }), { confirmButtonText: T('Confirm'), cancelButtonText: T('Cancel'), type: 'warning' }).catch(() => false)
  if (confirmed && await unbind({ op: row.op }).catch(() => false)) await getMyOauth()
}

async function loadFleet() {
  const centers = (await listInstances()).data || []
  const reports = await Promise.allSettled(centers.map(c=>getFleet(c.id)))
  const nodes = reports.flatMap((r,i)=>r.status==='fulfilled'?r.value.data.nodes||[]:[{name:centers[i].name,failed:true}])
  const active = nodes.filter(n=>n.state!=='deleted')
  fleetIssues.value = active.filter(n=>!n.online || n.state!=='active')
  const count = active.filter(n=>n.online && n.state==='active').length
  stats.relays = active.some(n=>n.failed)?'—':count+' / '+active.length
}
async function loadStats() {
  const admin = isAdmin.value
  stats.loading = true
  stats.error = stats.activityError = false
  const query = {page:1,page_size:1}
  const tasks = [
    (admin?adminPeerList:peerList)({...query,page_size:4,recent:true})
      .then(({data})=>{devices.value=data.list||[];stats.peers=data.total??devices.value.length})
      .catch(()=>{stats.error=true}).finally(()=>{stats.loading=false}),
  ]
  if (!admin || isSuperAdmin.value) {
    tasks.push((admin?adminLoginList:loginList)({...query,page_size:3})
      .then(r=>{recent.value=r.data.list||[]}).catch(()=>{stats.activityError=true}))
  }
  if (admin) {
    tasks.push(adminUserList(query).then(r=>{stats.users=r.data.total}),adminGroupList(query).then(r=>{stats.groups=r.data.total}))
    if(isSuperAdmin.value) tasks.push(loadFleet())
  } else {
    books.value=[{id:0}]
    tasks.push(collections({...query,page_size:3}).then(r=>{books.value=[{id:0},...(r.data.list||[])]}))
  }
  await Promise.allSettled(tasks)
}
onMounted(() => { if(!isAdmin.value){ getMyOauth();loadTwoFactor() } loadStats() })
</script>

<style scoped lang="scss">
.overview-page {container-type:inline-size;display:grid;grid-template-columns:minmax(0,1fr);gap:18px;overflow-wrap:anywhere}
.overview-grid,.overview-grid .feed,.overview-grid aside,.metrics {display:grid;gap:18px;align-items:start;grid-template-columns:minmax(0,1fr)}
.overview-grid {grid-template-columns:minmax(0,1.95fr) minmax(280px,1fr)}
.panel {min-width:0;border:1px solid var(--border-subtle);background:var(--el-bg-color);border-radius:16px;overflow:hidden;box-shadow:0 3px 8px rgb(29 56 119 / 3%)}
header,.split,.profile-card__identity,.security-row,.route,.identity {display:flex;align-items:center;gap:12px}
header,.split {justify-content:space-between;flex-wrap:wrap}
.panel header {min-height:62px;padding:12px 19px}
h3,p {margin:0} h3{font-size:16px}
small,p {display:block;color:var(--text-secondary);font-size:13px;line-height:1.6}
button:not(.el-button) {color:inherit;font:inherit;cursor:pointer;text-align:start}
.line {padding:14px 20px;border:0;border-top:1px solid var(--border-subtle);font-size:14px;min-height:56px;gap:10px}
button.line {width:100%;background:none}
button.line:hover,button.panel:hover {background:var(--primary-soft)}
.overview-actions {display:flex;gap:8px;flex-wrap:wrap}
.overview-actions .el-button {margin:0}
.device,.activity {display:grid;align-items:center;grid-template-columns:1.65fr 1.1fr .94fr 1fr .95fr}
.device>:last-child,.activity>:last-child {justify-self:end;text-align:end}
.activity {grid-template-columns:1.5fr 1.1fr 1.15fr .7fr}
.captions {font-size:12px;background:var(--app-bg);color:var(--text-secondary);padding-block:9px;min-height:38px}
.route>:last-child {margin-inline-start:auto}
i[class*="quick-card"],.security-row__icon,.identity>.el-icon {display:grid;place-items:center;flex:none;width:36px;height:36px;border-radius:11px;background:var(--primary-soft);color:var(--primary);font-size:18px}
i.quick-card__icon--pink {background:var(--el-color-danger-light-9);color:#ec5ca4}
i.quick-card__icon--yellow {background:var(--el-color-warning-light-9);color:var(--el-color-warning)}
i.quick-card__icon--red {background:var(--el-color-danger-light-9);color:var(--el-color-danger)}
.empty,.el-skeleton {padding:18px 24px 26px;text-align:center}.empty img{max-width:200px;width:76%;margin-bottom:8px}.empty p{margin-bottom:8px}
.metrics {grid-auto-flow:column;grid-template-columns:none;grid-auto-columns:minmax(0,1fr);align-items:stretch}
.metrics button {padding:18px;display:grid;grid-template-columns:1fr auto;align-items:center;gap:9px}
.metrics strong {font-size:30px;grid-column:1/-1}
.announcement {overflow-wrap:anywhere;padding:0 20px 12px;max-height:320px;overflow:auto}.announcement :deep(img){max-width:100%}.announcement :deep(pre){white-space:pre-wrap}
.security-row,.profile-card {padding:18px 0;border-bottom:1px solid var(--border-subtle);overflow-wrap:anywhere;flex-wrap:wrap}
.security-row div {flex:1;min-width:116px}
.profile-card {display:grid;gap:12px;grid-template-columns:1fr auto;align-items:center}
.signed-in-card { justify-self: end; margin-top: 0; }
.profile-card__avatar-frame {position:relative;display:block}
.profile-card__avatar {display:grid;place-items:center;border-radius:50%;width:56px;height:56px;overflow:hidden;background:var(--primary);color:white;font-size:22px}
.profile-card__avatar img {width:100%;height:100%;object-fit:cover}
.profile-card__avatar-edit {position:absolute;bottom:0;right:0;background:var(--el-bg-color);border-radius:50%;padding:2px}
.otp-code {display:grid;place-items:center;margin:16px auto}
@container (max-width: 970px){.overview-grid aside:has(.notice-panel){display:contents}.notice-panel{order:-1}.announcement{max-height:220px}.overview-grid{grid-template-columns:minmax(0,1fr)}.overview-grid aside{grid-template-columns:repeat(auto-fit,minmax(min(275px,100%),1fr))}}
@container (max-width: 670px){.metrics{grid-auto-flow:row;grid-template-columns:repeat(2,minmax(0,1fr))}.device,.activity{grid-template-columns:1fr 1fr}.device .identity{grid-column:1/-1}.captions{display:none}.device>:nth-child(3){justify-self:end}.activity>:nth-child(2){text-align:end}.metrics button{padding:12px}.metrics strong{font-size:23px}}
@container (max-width: 400px){.line,.panel header{padding:12px}.metrics{gap:8px}.metrics button{grid-template-columns:1fr}.metrics i{display:none}}
@container (max-width:670px) {
  .metrics button:last-child:nth-child(odd) {grid-column:1/-1;grid-template-columns:minmax(0,1fr) auto auto}
  .metrics button:last-child:nth-child(odd) strong {grid-column:-2/-1}
}
@container (max-width:400px) {
  .metrics button {padding:12px 10px;align-content:space-between}
  .metrics button span {font-size:13px;line-height:1.45}
}
@media(max-width:500px){.profile-card{grid-template-columns:minmax(0,1fr)}}
</style>
