import request from '@/utils/control_request'

const root = id => '/server-control/v1/instances/' + encodeURIComponent(id) + '/fleet'
const node = (id, key) => root(id) + '/nodes/' + encodeURIComponent(key)

export const getFleet = (id,usage=false) => request({ url: root(id),params:usage?{usage:usage==='30d'?'30d':1}:undefined })
export const addNode = (id, revision, data) => request({
  url: root(id) + '/nodes', method: 'post', data: { ...data, revision },
})
export const actOnNode = (id, key, revision, action, data = {}) => request({
  url: node(id, key) + '/action', method: 'post', data: { ...data, revision, action },
})
export const getStats = (id, key, span) => request({ url: node(id, key) + '/stats', params: { span } })
export const getNodeLogs = (id, key) => request({ url: node(id, key) + '/logs' })
export const setRoutes = (id, revision, geo) => request({
  url: root(id) + '/geo', method: 'post', data: { revision, geo },
})
export const setRollout = (id, revision, plan) => request({
  url: root(id) + '/rollout', method: 'post', data: { revision, ...plan },
})

const geo = (id, operation) => root(id) + '/geo/v2/' + operation
export const getGeoV2 = (id, operation, params) => request({ url:geo(id, operation), params, inlineProblem:true })
export const postGeoV2 = (id, operation, data) => request({ url:geo(id, operation), method:'post', data, inlineProblem:true })

// Preserve the uploaded bytes for the strict decoder, including duplicate keys.
export const importGeoV2 = (id, revision, data) => request({
  url:geo(id, 'import'), method:'post', params:{revision}, data, inlineProblem:true,
  headers:{'Content-Type':'application/json'},
})
