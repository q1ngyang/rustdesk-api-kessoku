// Starry sends this static note on every inventory, including healthy snapshots.
// Only these exact versions are informational. Keep all operational warnings.
const inventoryNotes = new Set([
  'Relay probes do not prove a complete two-client remote-control session.',
  'Relay probes do not prove a complete session.',
])

export function inventoryWarning (value) {
  const text = typeof value === 'string' ? value.trim() : ''
  return inventoryNotes.has(text) ? '' : text
}

// Only an explicit client-only route is exempt from the WSS checks.
// Missing capabilities, mixed routes and errors still need attention.
export function nativeRouteOnly(row) {
  return row.websocket?.configured === false && row.websocket.state === 'disabled' &&
    row.eligible_for?.length === 1 && row.eligible_for[0] === 'native'
}

export function summarize (row, stale = false) {
  const w = row.websocket || {}
  const full = w.capacity_sessions > 0 && w.active_sessions >= w.capacity_sessions
  const heartbeat = row.heartbeat
  const expired = stale || (heartbeat && !heartbeat.fresh)
  const blocked = expired || w.stale || w.draining || full || w.admission_open === false
  const mixed = !blocked && w.admission_open === true && row.native?.state === 'online' && w.state === 'healthy' && row.eligible_for?.includes('mixed')
  let state = 'healthy'
  if (expired) state = 'stale'
  else if (row.native?.state === 'offline' || heartbeat?.online === false) state = 'offline'
  else if (nativeRouteOnly(row) && row.native?.state === 'online') {
    if (w.stale) state = 'stale'
    else if (w.draining) state = 'draining'
    else if (full) state = 'full'
    else if (w.admission_open === false) state = 'closed'
    else state = 'nativeOnly'
  }
  else if (!w.configured) state = 'unconfigured'
  else if (['unknown', 'pending'].includes(w.state)) state = 'waiting'
  else if (w.state !== 'healthy' || row.native?.state !== 'online') state = 'degraded'
  else if (w.telemetry_schema == null && !heartbeat && w.stale) state = 'legacy'
  else if (w.stale) state = 'stale'
  else if (w.draining) state = 'draining'
  else if (full) state = 'full'
  else if (w.admission_open === false) state = 'closed'
  else if (w.telemetry_schema == null && !heartbeat) state = 'legacy'
  return { ...row, state, mixed: Boolean(mixed && state === 'healthy'), admission: expired || w.stale ? null : blocked || state === 'offline' ? false : w.admission_open, abnormal: !['healthy', 'legacy', 'nativeOnly'].includes(state) }
}

export function changes (points) {
  return points.filter((point, i) => point.gap || point.restart || point.rejected || point.sessions !== points[i - 1]?.sessions || point.state !== points[i - 1]?.state).reverse()
}

// Draw only sampled segments. A short line with round end caps also
// makes isolated observations visible after a gap or a process restart.
export function sessionChart (points, clock) {
  const samples = points.filter(p => p.sessions != null)
  if (!samples.length) return null
  const top = Math.max(1,...samples.map(p => p.sessions))
  const start = Date.parse(points[0].at)
  const span = Date.parse(points.at(-1).at)-start
  const x = p => span ? 478*(Date.parse(p.at)-start)/span+1 : 240
  let d = ''
  for (const [i,p] of points.entries()) {
    if (p.sessions == null) continue
    const y = 72-68*p.sessions/top
    d += p.gap || p.restart || points[i-1]?.sessions==null ? 'M'+x(p)+' '+y+'h0.1' : 'H'+x(p)+'V'+y
  }
  return { top,d,hasSegment:d.includes('H'),last:samples.at(-1).sessions,lastAt:clock(samples.at(-1).at),from:clock(points[0].at),to:clock(points.at(-1).at) }
}
