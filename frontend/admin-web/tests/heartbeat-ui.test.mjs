import assert from 'node:assert/strict'
import test from 'node:test'
import { readFile } from 'node:fs/promises'
import { parse } from 'yaml'
import { renderCompose, runCommand } from '../src/views/server_control/install.js'
import { summarize, sessionChart, changes } from '../src/views/server_control/monitor.js'

test('fresh managed heartbeats supply readings without advertising a static telemetry schema',()=>{
  const row={native:{state:'online'},eligible_for:['native','wss','mixed'],heartbeat:{fresh:true,online:true},
    websocket:{configured:true,state:'healthy',admission_open:true}}
  assert.equal(summarize(row).mixed,true)
  assert.equal(summarize({...row,heartbeat:undefined}).state,'legacy')
  assert.equal(summarize({...row,heartbeat:{fresh:false,online:true}}).state,'stale')
  assert.equal(summarize({...row,heartbeat:{fresh:true,online:false}}).state,'offline')
  for(const [key,value] of Object.entries({draining:true,stale:true,admission_open:false})){
    assert.equal(summarize({...row,websocket:{...row.websocket,[key]:value}}).mixed,false)
  }
})
test('history never joins across missing or restarted readings',()=>{
  const samples=[0,0,1,null,0,1,0].map((sessions,i)=>({at:new Date(1000*i).toISOString(),sessions,state:'healthy',gap:i===2,restart:i===5}))
  assert.equal((sessionChart(samples,t=>t).d.match(/M/g)||[]).length,4)
  assert.equal(changes(samples).length,6)
  assert.equal(sessionChart([],t=>t),null)
})
test('sparse readings show the time of the last value even when the relay has since gone offline',()=>{
  const points=[{at:'2026-12-16T10:00:00Z',sessions:7,state:'healthy'},
    {at:'2026-12-16T10:06:00Z',sessions:0,state:'healthy',gap:true},
    {at:'2026-12-16T10:06:10Z',sessions:null,state:'offline'}]
  const chart=sessionChart(points,v=>v)
  assert.equal(chart.lastAt,points[1].at)
  assert.equal(chart.last,0)
  assert.equal(chart.hasSegment,false)
  assert.equal(changes(points)[1].state,'healthy')
})
test('worker and image updates have separate owners',async()=>{
  const template=await readFile(new URL('../../../examples/managed-relay/compose.yaml',import.meta.url),'utf8')
  const url='https://api.example.org'
  const node={id:'node-1',address:'relay.example.org:21117',features:['native','metrics','system','service','other']}
  const config=()=>parse(renderCompose(template,node,url,'native')).services.hbbr
  const image=config()
  assert.equal(image.environment.STARRY_FLEET_UPGRADE_BACKEND,'external_image')
  assert.equal(image.environment.STARRY_FLEET_ALLOW,'system,service')
  assert.equal(image.environment.STARRY_FLEET_RELEASES,undefined)
  assert.equal(image.labels,undefined)
  assert.equal(image.environment.STARRY_FLEET_REPAIR,undefined)
  node.generation=2
  assert.equal(config().environment.STARRY_FLEET_REPAIR,'1')
  node.features.push('upgrade')
  assert.throws(config)
  node.features.push('drain')
  const worker=config()
  assert.equal(worker.environment.STARRY_FLEET_UPGRADE_BACKEND,'approved_worker')
  assert.equal(worker.environment.STARRY_FLEET_ALLOW,'drain,system,service,upgrade')
  assert.equal(worker.labels['com.centurylinklabs.watchtower.enable'],'false')
  assert.equal(worker.environment.STARRY_FLEET_RELEASES,'/approved')
  assert.ok(worker.volumes.some(vol=>vol.target==='/approved'&&vol.read_only && vol.bind.create_host_path===false))
  assert.ok(!JSON.stringify(worker).includes('docker.sock'))
  assert.match(runCommand(url,'binary',node),/STARRY_FLEET_RELEASES=.*approved/)
})
