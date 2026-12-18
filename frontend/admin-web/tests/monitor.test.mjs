import assert from 'node:assert/strict'
import test from 'node:test'
import { summarize, changes, inventoryWarning } from '../src/views/server_control/monitor.js'

const relay = { native: { state: 'online' }, eligible_for: ['mixed'], websocket: { configured: true, state: 'healthy', telemetry_schema: 1, admission_open: true } }
test('Mixed reachability alone never implies admission', () => {
  assert.equal(summarize(relay).mixed, true)
  assert.equal(summarize(relay, true).mixed, false)
  for (const [state, extra] of Object.entries({
    draining: { draining: true }, closed: { admission_open: false },
    full: { active_sessions: 8, capacity_sessions: 8 }, stale: { stale: true },
    legacy: { telemetry_schema: null, stale: true, admission_open: null },
    degraded: { state: 'unhealthy', stale: true }, waiting: { state: 'unknown' },
    unconfigured: { configured: false },
  })) {
    const row = summarize({ ...relay, websocket: { ...relay.websocket, ...extra } })
    assert.equal(row.state, state)
    assert.equal(row.mixed, false)
  }
  assert.equal(summarize({ ...relay, native: { state: 'offline' }, websocket: { stale: true } }).state, 'offline')
})
test('history folds repeated failures and retains recovery and gaps', () => {
  const samples = ['healthy', 'offline', 'offline', 'healthy', 'healthy'].map(state => ({ state }))
  samples[4].gap = true
  assert.deepEqual(changes(samples), [samples[4], samples[3], samples[1], samples[0]])
})

test('only known static relay notes are omitted from the warning banner', () => {
  const note='Relay probes do not prove a complete two-client remote-control session.'
  assert.equal(inventoryWarning(note),'')
  assert.equal(inventoryWarning('Relay probes do not prove a complete session.'),'')
  assert.equal(inventoryWarning(undefined),'')
  assert.equal(inventoryWarning('Partial results'),'Partial results')
  assert.equal(inventoryWarning(note+' Missing samples'),note+' Missing samples')
})

test('an online client-only relay is not a WSS failure',()=>{
  const row={native:{state:'online'},eligible_for:['native'],websocket:{state:'disabled',configured:false}}
  assert.equal(summarize(row).state,'nativeOnly')
  assert.equal(summarize(row).abnormal,false)
  assert.equal(summarize(row).mixed,false)
  assert.equal(summarize(row,true).state,'stale')
  for(const [state,meta] of Object.entries({full:{capacity_sessions:1,active_sessions:1},draining:{draining:true},closed:{admission_open:false}})){
    assert.equal(summarize({...row,websocket:{...row.websocket,...meta}}).state,state)
  }
  assert.equal(summarize({...row,native:{state:'offline'}}).state,'offline')
  assert.equal(summarize({...row,eligible_for:['native','wss']}).abnormal,true)
  assert.equal(summarize({...row,eligible_for:[]}).abnormal,true)
  assert.equal(summarize({...row,websocket:{configured:false}}).abnormal,true)
})
