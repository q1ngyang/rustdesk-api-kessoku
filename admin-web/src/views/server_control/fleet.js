export const features = {
  native: 'FleetNativeRelay', wss: 'FleetWSSRelay',
  metrics: 'FleetTrafficSessions', system: 'FleetHostMetrics',
  drain: 'FleetDrainResume', limits: 'FleetBandwidthCapacity',
  logs: 'FleetReadLogs', service: 'FleetServiceControl', upgrade: 'FleetRemoteUpgrades',
}

export const actions = {
  settings: 'FleetSettings', drain: 'PauseAssignments', resume: 'RestoreAssignments',
  maintenance: 'FleetMaintenance', limits: features.limits,
  restart: 'FleetRestarts', stop: 'FleetStop', start: 'FleetStart',
  upgrade: features.upgrade, upgrade_check: 'WorkerPreflight', logs: 'FleetRequestFreshLogs',
  delete: 'FleetDeleteRevoke', repair: 'FleetPairAgain',
}

function workerUpdate(node) {
  const sw = node.sample?.software
  return !sw || (sw.upgrade_backend === 'approved_worker' && node.sample.online === true)
}

export function allowedActions (node) {
  if (node.state === 'deleted') return ['repair']
  if (node.state !== 'active') return node.state === 'checking' ? ['delete'] : ['repair', 'delete']
  const has = name => node.features?.includes(name)
  return [
    'settings',
    ...(has('drain') ? ['maintenance', node.draining ? 'resume' : 'drain'] : []),
    ...(has('limits') ? ['limits'] : []),
    ...(has('service') ? ['start', 'restart', 'stop'] : []),
    ...(has('upgrade') && workerUpdate(node) ? ['upgrade'] : []), 'delete',
  ]
}

export function time (iso, timezone) {
  if (!iso || iso.startsWith('0001-') || !Number.isFinite(Date.parse(iso))) return '—'
  try {
    return new Date(iso).toLocaleString(undefined, { timeZone: timezone })
  } catch {
    return new Date(iso).toISOString()
  }
}
export const percentage = value => Number.isFinite(value) ? Number(value.toFixed(2)) + '%' : '—'
export const mbps = bps => Number.isFinite(bps) ? Number((bps / 1e6).toFixed(2)) + ' Mbit/s' : '—'
export const volume = bytes => {
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  const index = Math.min(5, Math.floor(Math.log10(Math.max(bytes, 1)) / 3))
  return Number((bytes / (1000 ** index)).toFixed(2)) + ' ' + ['B', 'kB', 'MB', 'GB', 'TB', 'PB'][index]
}

export const settings = (node = {}) => ({
  name: node.name || '', region: node.region || '', weight: node.weight ?? 1,
  timezone: node.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC',
  reset_day: node.reset_day || 1, quotaGB: (node.quota_bytes || 0) / 1e9,
})

export function profile (data) {
  return {
    name: data.name.trim(), region: (data.region || '').trim(), weight: data.weight, timezone: data.timezone,
    reset_day: data.reset_day, quota_bytes: Math.round(data.quotaGB * 1e9),
  }
}

// Match the hbbr registration format. Bare IPv6 has the default port.
export function nodeAddressOK (raw) {
  if (!raw || /[^\x21-\x7e]/.test(raw)) return false
  const value = raw.toLowerCase()
  const parts = value.match(/^(?:\[([a-f\d:.]+)\]|([^:]+)):(\d+)$/)
  if (parts && (!/^[1-9]\d{0,4}$/.test(parts[3]) || Number(parts[3]) > 65535)) return false
  const host = parts ? parts[1] || parts[2] : value
  if (!host || host.length > 253) return false
  if (host.includes(':')) {
    if (!/^[a-f\d:.]+$/.test(host)) return false
    try {
      const ip = new URL('http://[' + host + ']').hostname
      return ip !== '[::]' && !/^\[ff[a-f\d]{2}:/.test(ip)
    } catch { return false }
  }
  if (/^\d+(\.\d+){3}$/.test(host)) {
    const octets = host.split('.').map(Number)
    return octets.every(n => n < 256) && octets.join('.') === host && host !== '0.0.0.0' && (octets[0] < 224 || octets[0] > 239)
  }
  if (/^[0-9.]+$/.test(host)) return false
  return host.split('.').every(s => /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(s))
}

export function nodeWSSOK (raw) {
  if (!raw || /[^\x21-\x7e]/.test(raw)) return false
  const parts = raw.match(/^wss:\/\/([^/?#@]+)\/ws\/relay$/)
  if (!parts) return false
  const host = parts[1]
  if (/^\[[a-f\d:.]+\]$/i.test(host)) return nodeAddressOK(host + ':443')
  return (!host.includes(':') || host.startsWith('[') || host.indexOf(':') === host.lastIndexOf(':')) && nodeAddressOK(host)
}

export function invitation (data) {
  return {
    ...profile(data), address: data.address.trim(), features: [...data.features],
    wss_url: data.features.includes('wss') ? data.wss_url.trim() : '',
  }
}

export function stateOf (node) {
  if (node.state !== 'active') return node.state
  if (!node.online) return 'offline'
  return node.draining ? 'draining' : 'online'
}

export function rulesFrom (rules) {
  return (rules || []).map(rule => ({
    name: rule.name, countries: [...(rule.countries || [])], nodes: [...(rule.nodes || [])], strategy: rule.strategy,
  }))
}

// HBBS evaluates an ordered, symmetric list. A blank final country
// list is the fallback. Return the rule, not a simulated allocation.
export function previewRule (rules, ends) {
  if (ends.length !== 2 || !ends.every(Boolean)) return null
  return rules.find(rule => !rule.countries.length || ends.some(code => rule.countries.includes(code))) || null
}

export function validateRules (rules, activeIDs) {
  const known = new Set(activeIDs)
  const names = new Set()
  const countries = new Set()
  const errors = []
  if (rules.length > 128) errors.push({ index: 129, code:'limit' })
  for (const [i, rule] of rules.entries()) {
    const problem = code => errors.push({ index: i + 1, code })
    const name = rule.name.trim()
    if (!name || name !== rule.name || names.has(name)) problem('name')
    names.add(name)
    if ((rule.countries.length === 0) !== (i === rules.length - 1)) problem('default')
    if (rule.countries.some(code => !/^[A-Z]{2}$/.test(code) || countries.has(code))) problem('country')
    rule.countries.forEach(code => countries.add(code))
    if (!rule.nodes.length || new Set(rule.nodes).size !== rule.nodes.length || rule.nodes.some(id => !known.has(id))) problem('node')
    if (!['priority', 'quality', 'weighted'].includes(rule.strategy)) problem('strategy')
  }
  return errors
}

export function move (list, index, direction) {
  const dest = index + direction
  if (dest >= 0 && dest < list.length && index >= 0 && index < list.length) {
    list.splice(dest, 0, list.splice(index, 1)[0])
  }
}

export function periodTotal (period) {
  if (!period || (!period.samples && !period.estimated && !period.rx_bytes && !period.tx_bytes)) return null
  return period.rx_bytes + period.tx_bytes
}

export const regionOf = node => (node.region || '').trim().toUpperCase()

export function regionalTotals (nodes) {
  const groups = new Map()
  function accumulate (region, node) {
    if (!groups.has(region)) groups.set(region, {
      region, total: 0, online: 0, issues: 0, sessions: 0, bandwidth: 0, versions: new Map(),
    })
    const group = groups.get(region)
    group.total++
    const state = stateOf(node)
    if (state === 'online' || state === 'draining') {
      group.online++
      group.sessions += node.sample?.sessions || 0
      group.bandwidth += node.sample?.bandwidth_bps || 0
    }
    if (['offline','failed'].includes(state) || ['failed','expired'].includes(node.command?.state)) group.issues++
    if (node.version) group.versions.set(node.version, (group.versions.get(node.version) || 0) + 1)
  }
  for (const node of nodes) {
    if (node.state === 'deleted') continue
    accumulate(null, node)
    accumulate(regionOf(node), node)
  }
  return [...groups.values()]
}

export function spareReady (node, now) {
  return node?.state === 'active' && node.online === true && !node.draining && now - Date.parse(node.last_seen) < 75000
}

export function canRoll (node, now) {
  return workerUpdate(node) && spareReady(node, now) && !node.maintenance_until &&
    node.command?.state !== 'pending' && ['upgrade','drain'].every(feature => node.features?.includes(feature))
}

export function validRollout (nodes, picked, version, now) {
  if (nodes.filter(node => spareReady(node,now)).length < 2) return false
  const allowed = new Set(nodes.filter(node => canRoll(node, now)).map(node => node.id))
  return picked.length > 0 && picked.length === new Set(picked).size && picked.every(id => allowed.has(id)) &&
    /^v?\d{1,4}\.\d{1,4}\.\d{1,4}(-patch-v\d{1,4}\.\d{1,4}\.\d{1,4})?$/.test(version)
}
