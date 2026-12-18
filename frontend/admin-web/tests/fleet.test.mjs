import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import {
  nodeAddressOK, nodeWSSOK, allowedActions, canRoll, regionalTotals, validRollout, invitation, mbps, move, percentage, periodTotal, profile, rulesFrom, settings, stateOf, time, validateRules, volume,
} from '../src/views/server_control/fleet.js'

test('node wizard checks the target before enabling the next step', () => {
  for (const host of ['relay-1', 'relay.example.test:21117', '192.0.2.1', '[2001:db8::1]:443', '2001:db8::1']) assert.ok(nodeAddressOK(host), host)
  for (const host of ['', '::', 'ff02::1', 'https://relay.test', 'relay:0', 'a:65536', 'a..b', '\uFEFFrelay', 'relay\u200B.test','relay.test\n', '999.1.0', '0.0.0.0', '192.0.2.345', 'host:00443']) assert.ok(!nodeAddressOK(host), host)
  assert.ok(nodeWSSOK('wss://relay.test:443/ws/relay'))
  for (const url of ['ws://relay.test/ws/relay', 'wss://2001:db8::1/ws/relay','wss://relay.test/ws/relay\n', 'wss://relay.test/ws/id', 'wss://relay.test/ws/relay?foo', 'wss://owner@host/ws/relay']) assert.ok(!nodeWSSOK(url), url)
})

test('invitations send only allowed registration settings and omit disabled WSS endpoints', () => {
  const form = {
    ...settings({ timezone: 'Asia/Singapore', name:' Singapore ', quota_bytes: 12345678901 }),
    features: ['native', 'metrics'], address:' 192.0.2.20 ', wss_url:'wss://example.test/ws/relay',
    arbitrary: 'stale', version: 'old',
  }
  assert.deepEqual(invitation(form), {
    name:'Singapore', region:'', weight:1, reset_day:1, timezone:'Asia/Singapore', quota_bytes:12345678901,
    address:'192.0.2.20', features:['native','metrics'], wss_url:'',
  })
  form.features.push('wss')
  assert.equal(invitation(form).wss_url, form.wss_url)
  assert.equal(profile({ ...form, reset_day:31 }).reset_day, 31)
})

test('state and negotiated capabilities limit remote actions, revoked nodes only allow re-pair', () => {
  const node = { state:'active', features:['native','metrics','drain','limits'], online:true }
  assert.equal(stateOf(node), 'online')
  assert.deepEqual(allowedActions(node), ['settings','maintenance','drain','limits','delete'])
  assert.deepEqual(allowedActions({ ...node, features:['native','metrics'] }), ['settings','delete'])
  node.draining = true
  assert.equal(stateOf(node), 'draining')
  assert.ok(allowedActions(node).includes('resume'))
  node.online = false
  assert.equal(stateOf(node), 'offline')
  for (const [state, actions] of Object.entries({
    pending:['repair','delete'], failed:['repair','delete'], checking:['delete'], deleted:['repair'],
  })) {
    node.state = state
    assert.deepEqual(allowedActions(node), actions)
    assert.equal(stateOf(node), state)
  }
})

test('GEO draft preserves source and enforces one final fallback with ordered, live references', () => {
  const original = [
    { name:'A', countries:['CN','JP'], strategy:'priority', nodes:['a','b'] },
    { name:'B', countries:[], strategy:'weighted', nodes:['b'] },
  ]
  const draft = rulesFrom(original)
  move(draft[0].nodes,0,-1)
  assert.deepEqual(draft, original)
  move(draft[0].nodes,0,1)
  assert.deepEqual(draft[0].nodes, ['b','a'])
  assert.deepEqual(original[0].nodes, ['a','b'])
  const codes = () => validateRules(draft,['a','b']).map(e => e.code)
  assert.deepEqual(codes(), [])
  draft.splice(1,0,{ name:'A', countries:['JP'], strategy:'unsupported', nodes:['missing'] })
  assert.deepEqual(codes(), ['name','country','node','strategy'])
  draft.splice(1,1)
  move(draft,0,1)
  assert.deepEqual(codes(), ['default','default'])
  assert.deepEqual(validateRules([], []), [])
})

test('missing samples stay unknown and estimated traffic remains visible', () => {
  assert.equal(periodTotal({ samples:0,rx_bytes:0,tx_bytes:0 }), null)
  assert.equal(periodTotal({ samples:0,estimated:true,rx_bytes:10,tx_bytes:30 }), 40)
  assert.equal(periodTotal({ samples:1,rx_bytes:0,tx_bytes:0 }), 0)
  assert.equal(volume(null), '—')
  assert.equal(volume(1.5e9), '1.5 GB')
  assert.equal(percentage(null), '—')
  assert.equal(mbps(1e6), '1 Mbit/s')
  assert.equal(time(null), '—')
  assert.equal(time('2001-01-02T03:04:05Z', 'Invalid/Zone'), '2001-01-02T03:04:05.000Z')
})

test('management requests are scoped to a centre, every mutation carries a revision and codes remain ephemeral', async () => {
  const source = file => readFile(new URL('../src/' + file, import.meta.url), 'utf8')
  const api = await source('api/fleet.js')
  assert.match(api, /server-control\/v1\/instances\//)
  assert.equal(api.match(/method: 'post'/g).length,4)
  assert.equal(api.match(/method: 'post', data: \{ [^}]*revision/g).length,4)
  const view = await source('views/server_control/RelayFleet.vue') + await source('views/server_control/FleetForm.vue')
  assert.doesNotMatch(api + view, /localStorage|sessionStorage|v-html|document\.cookie|window\.open/)
  assert.match(view, /receipt\.value = null/)
  assert.match(view, /receipt\.value\.code = ''/)
})

import { parse } from 'yaml'
import { httpsOrigin, renderCompose, caddyDomain, runCommand } from '../src/views/server_control/install.js'

test('per-node Compose reuses bounded logs and file pairing, supports optional local proxies', async () => {
  const source = await readFile(new URL('../../../examples/managed-relay/compose.yaml',import.meta.url),'utf8')
  const origin = 'https://api.example.test:4443'
  const relay = { id:'node-a', address:'[2001:db8::123]:32117', wss_url:'wss://relay.example.test/ws/relay', code:'NOT-FOR-EXPORT' }
  for (const mode of ['native','nginx','caddy']) {
    const text = renderCompose(source,relay,origin,mode)
    assert.ok(!text.includes(relay.code))
    const config = parse(text)
    const { hbbr,caddy } = config.services
    assert.equal(hbbr.logging.options['max-file'], '5')
    assert.equal(hbbr.environment.KESSOKU_URL,origin)
    assert.equal(hbbr.environment.STARRY_PAIR_CODE_FILE,'/run/secrets/pair.code')
    assert.equal(hbbr.ports[0],'32117:21117/tcp')
    assert.equal(hbbr.ports.includes('127.0.0.1:21119:21119/tcp'),mode === 'nginx')
    if (mode === 'caddy') {
      assert.equal(caddy.environment.RELAY_DOMAIN,'relay.example.test')
      assert.ok(runCommand(origin,mode).includes('--profile caddy'))
    } else assert.equal(caddy,undefined)
  }
  assert.equal(caddyDomain('wss://192.0.2.8/ws/relay'),'')
  assert.equal(caddyDomain('wss://relay.example.test:8443/ws/relay'),'')
  assert.equal(httpsOrigin('https://[2001:db8::1]:8443/'),'https://[2001:db8::1]:8443')
  for (const url of ['http://example.com','https://user@host','https://a/b','https://a?arg','https://a#arg',"https://a'bad"]) {
    assert.equal(httpsOrigin(url),'')
    assert.equal(runCommand(url,'binary'),'')
    assert.throws(() => renderCompose(source, relay, url, 'native'))
  }
  assert.match(runCommand(origin,'binary'),/STARRY_PAIR_CODE_FILE=.* \.\/hbbr$/)
})

test('region totals normalize area codes, show version differences and omit revoked or stale traffic', () => {
  const node = { state:'active', online:true, sample:{ sessions:11, bandwidth_bps:20 }, region:'sg', version:'1.0.0' }
  const groups = regionalTotals([
    node, { ...node, online:false, region:'SG', version:'1.0.1' }, { ...node, state:'deleted' },
    { ...node, command:{ state:'failed' }, region:'', draining:true }, { state:'pending',region:'JP' },
  ])
  assert.deepEqual(groups.map(g => [g.region,g.total,g.online,g.issues,g.versions.size,g.sessions,g.bandwidth]), [
    [null,4,2,2,2,22,40], ['SG',2,1,1,2,11,20], ['',1,1,1,1,11,20], ['JP',1,0,0,0,0,0],
  ])
})

test('rollouts check unique active selected nodes, negotiated rights, spare capacity and heartbeat recency', () => {
  const now = Date.now()
  const relay = { state:'active',online:true,id:'a',features:['drain','upgrade'],last_seen:new Date(now).toISOString() }
  const spare = { ...relay,id:'b',features:['drain'] }
  const nodes = [relay,spare]
  const target = '1.1.16-patch-v1.4.0'
  assert.ok(validRollout(nodes,['a'],target,now))
  for (const ids of [[],['a','a'],['a','b'],['c']]) assert.equal(validRollout(nodes,ids,target,now),false)
  assert.equal(validRollout(nodes,['a'],'latest',now),false)
  assert.equal(validRollout([relay],['a'],target,now),false)
  assert.equal(canRoll(relay,now+75000),false)
  for (const upgrade_backend of ['approved_worker','external_image','none','negotiating','other']) {
    const n = {...relay,sample:{online:true,software:{upgrade_backend}}}
    assert.equal(canRoll(n,now),upgrade_backend==='approved_worker')
    assert.equal(allowedActions(n).includes('upgrade'),upgrade_backend==='approved_worker')
  }
  for (const tweak of [{draining:true},{state:'checking'},{online:false},{command:{state:'pending'}},{features:['upgrade']}]) {
    assert.equal(canRoll({...relay,...tweak},now),false)
  }
})
