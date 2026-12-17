import { createRouter, createWebHashHistory } from 'vue-router'

const constantRoutes = [
  {
    path: '/login',
    name: 'Login',
    meta: { title: 'Login' },
    component: () => import('@/views/login/login.vue'),
  },
  {
    path: '/register',
    name: 'Register',
    meta: { title: 'Register' },
    component: () => import('@/views/register/index.vue'),
  },
  {
    path: '/404',
    meta:{title:'PageNotFound'},
    component: () => import('@/views/error-page/404.vue'),
    hidden: true,
  },
  {
    path: '/oauth/:code',
    component: () => import('@/layout/index.vue'),
    children:[{path:'',name:'OauthLoginRequest',meta:{title:'OauthLogin',hide:true},component:()=>import('@/views/oauth/login.vue')}],
    hidden: true,
  },
  {
    path: '/oauth/bind/:code',
    component: () => import('@/layout/index.vue'),
    children:[{path:'',name:'OauthBindRequest',meta:{title:'OauthBind',hide:true},component:()=>import('@/views/oauth/bind.vue')}],
    hidden: true,
  },
  {
    path: '/about',
    name: 'AboutRoot',
    component: () => import('@/layout/index.vue'),
    meta: { hide: true },
    children: [
      {
        path: '',
        name: 'About',
        meta: { title: 'About', hide: true },
        component: () => import('@/views/about/index.vue'),
      },
    ],
  },
  // Keep links created by earlier Kessoku releases usable while the new
  // super-administrator settings area gets a clearer URL hierarchy.
  { path: '/my/settings', redirect: '/system/announcement', hidden: true },
  { path: '/server-control', redirect: '/system/server-control', hidden: true },
  { path: '/branding', redirect: '/system/branding', hidden: true },
]
export const asyncRoutes = [
  {
    path: '/my',
    name: 'My',
    redirect: '/',
    meta: { title: 'Workspace', icon: 'UserFilled' },
    component: () => import('@/layout/index.vue'),
    children: [
      {
        path: '/',
        name: 'MyInfo',
        meta: { title: 'Overview', icon: 'User' /*keepAlive: true*/ },
        component: () => import('@/views/my/info.vue'),
      },
      {
        path: 'web-client',
        name: 'MyWebClient',
        meta: { title: 'BrowserClient', icon: 'Platform' },
        component: () => import('@/views/my/WebClient.vue'),
      },
      {
        path: 'peer',
        name: 'MyPeer',
        meta: { title: 'MyPeer', icon: 'Monitor' /*keepAlive: true*/ },
        component: () => import('@/views/my/peer/index.vue'),
      },
      {
        path: 'address_book_collection',
        name: 'MyAddressBookCollection',
        meta: { title: 'AddressBookName', icon: 'Collection' /*keepAlive: true*/ },
        component: () => import('@/views/my/address_book/collection.vue'),
      },
      {
        path: 'address_book',
        name: 'MyAddressBookList',
        meta: { title: 'AddressBooks', icon: 'Notebook' /*keepAlive: true*/ },
        component: () => import('@/views/my/address_book/index.vue'),
      },
      {
        path: 'tag',
        name: 'MyTagList',
        meta: { title: 'Tags', icon: 'CollectionTag' /*keepAlive: true*/ },
        component: () => import('@/views/my/tag/index.vue'),
      },
      {
        path: 'connections',
        name: 'MyConnections',
        meta: { title: 'RemoteHistory', icon: 'Clock' },
        component: () => import('@/views/my/connections.vue'),
      },
      {
        path: 'loginLog',
        name: 'MyLoginLog',
        meta: { title: 'LoginLog', icon: 'List' /*keepAlive: true*/ },
        component: () => import('@/views/my/login_log/index.vue'),
      },
      {
        path: 'about',
        name: 'AboutService',
        meta: { title: 'AboutService', icon: 'InfoFilled' },
        component: () => import('@/views/about/index.vue'),
      },
    ],
  },
  {
    path: '/user',
    name: 'User',
    redirect: '/user/index',
    meta: { title: 'ConnectionManagement', icon: 'Connection' },
    component: () => import('@/layout/index.vue'),
    children: [
      {
        path: 'overview', name: 'TeamOverview', meta: { title:'Nav17' }, component: () => import('@/views/my/info.vue'),
      },
      {
        path: 'peer',
        name: 'Peer',
        meta: { title: 'PeerManage', icon: 'Monitor' /*keepAlive: true*/ },
        component: () => import('@/views/peer/index.vue'),
      },
      {
        path: 'group',
        name: 'UserGroup',
        meta: { title: 'GroupManage', icon: 'ChatRound' /*keepAlive: true*/ },
        component: () => import('@/views/group/index.vue'),
      },
      {
        path: 'deviceGroup',
        name: 'DeviceGroup',
        meta: { title: 'DeviceGroupManage', icon: 'ChatRound' /*keepAlive: true*/ },
        component: () => import('@/views/group/deviceGroupList.vue'),
      },
      {
        path: 'index',
        name: 'UserList',
        meta: { title: 'UserManage', icon: 'User' /*keepAlive: true*/ },
        component: () => import('@/views/user/index.vue'),
      },
      {
        path: 'add',
        name: 'UserAdd',
        meta: { title: 'UserAdd', hide: true },
        component: () => import('@/views/user/edit.vue'),
      },
      {
        path: 'edit/:id',
        name: 'UserEdit',
        meta: { title: 'UserEdit', hide: true },
        component: () => import('@/views/user/edit.vue'),
      },
      {
        path: 'access/:id',
        name: 'AdminAccess',
        meta: { title: 'AdminAccessScope', hide: true },
        component: () => import('@/views/user/access.vue'),
      },
      {
        path: 'addressBookName',
        name: 'UserAddressBookName',
        meta: { title: 'AddressBookNameManage', icon: 'Collection' /*keepAlive: true*/ },
        component: () => import('@/views/address_book/collection.vue'),
      },
      {
        path: 'addressBook',
        name: 'UserAddressBook',
        meta: { title: 'AddressBookManage', icon: 'Notebook' /*keepAlive: true*/ },
        component: () => import('@/views/address_book/index.vue'),
      },
      {
        path: 'tag',
        name: 'UserTag',
        meta: { title: 'TagsManage', icon: 'CollectionTag' /*keepAlive: true*/ },
        component: () => import('@/views/tag/index.vue'),
      },
      {
        path: '/oauth',
        name: 'Oauth',
        meta: { title: 'OauthManage', icon: 'Link' /*keepAlive: true*/ },
        component: () => import('@/views/oauth/index.vue'),
      },
      {
        path: '/userToken',
        name: 'UserToken',
        meta: { title: 'UserToken', icon: 'Ticket' /*keepAlive: true*/ },
        component: () => import('@/views/user/token.vue'),
      },
      {
        path: '/loginLog',
        name: 'LoginLog',
        meta: { title: 'LoginLog', icon: 'List' /*keepAlive: true*/ },
        component: () => import('@/views/login/log.vue'),
      },
      {
        path: '/auditConn',
        name: 'AuditConn',
        meta: { title: 'AuditConnLog', icon: 'Tickets' /*keepAlive: true*/ },
        component: () => import('@/views/audit/connList.vue'),
      },
      {
        path: '/auditFile',
        name: 'AuditFile',
        meta: { title: 'AuditFileLog', icon: 'Files' /*keepAlive: true*/ },
        component: () => import('@/views/audit/fileList.vue'),
      },
    ],
  },
  {
    path: '/system',
    name: 'SystemManagement',
    redirect: '/system/announcement',
    meta: { title: 'SystemManagement', icon: 'Setting' },
    component: () => import('@/layout/index.vue'),
    children: [
      {
        path: 'directory', name: 'Directory', meta: { title:'Nav1' }, component: () => import('@/views/index/directory.vue'),
      },
      {
        path: 'platform',
        name: 'PlatformSettings',
        meta: { title: 'PlatformSettings', icon: 'Tools' },
        component: () => import('@/views/settings/platform.vue'),
      },
      {
        path: 'announcement',
        name: 'AnnouncementSettings',
        meta: { title: 'AnnouncementSettings', icon: 'Bell' },
        component: () => import('@/views/settings/announcement.vue'),
      },
      {
        path: 'geoip',
        name: 'GeoIPSettings',
        meta: { title: 'IPGeolocation', icon: 'Location' },
        component: () => import('@/views/settings/geoip.vue'),
      },
      {
        path: 'server-control',
        name: 'ServerControl',
        meta: { title: 'ServerControl', icon: 'Operation' },
        component: () => import('@/views/server_control/index.vue'),
      },
      {
        path: 'branding',
        name: 'Branding',
        meta: { title: 'Branding', icon: 'Brush' },
        component: () => import('@/views/branding/index.vue'),
      },
    ],
  },
]
export const lastRoutes = [
  { path: '/:catchAll(.*)', name:'NotFoundFallback', redirect: '/404', meta: { hide: true } },
]

export const router = createRouter({
  history: createWebHashHistory(),
  routes: constantRoutes,
  scrollBehavior (to) {
    if (to.hash) return { el: to.hash, top: 18, behavior: 'smooth' }
    return { top: 0 }
  },
})
