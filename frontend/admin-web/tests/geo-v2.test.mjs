import test from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {
  codes,copy,cityRows,citySearch,diffRoute,emptyRoute,fromV1,initialRoute,newRule,
  numberToken,relations,routeProblems,routingWarnings,starterCities,
} from '../src/views/server_control/geoV2.js'

const nodes=[{id:'one',name:'Tokyo',region:'cn',state:'active'},{id:'two',region:'',state:'active'},{id:'no',state:'deleted'}]
test('G01 the initial draft follows operator labels only, with no implicit static fallback',()=>{
  const a=initialRoute({nodes})
  assert.deepEqual(a.sites,{one:{country:'CN',continent:'AS'},two:{}})
  assert.equal(a.policy.default,'auto')
  assert.equal(new Set(codes).size,249)
  assert.ok(!codes.includes('XK'))
  const b=initialRoute({nodes,routing:a})
  b.sites.one.country='JP'
  assert.equal(a.sites.one.country,'CN')
  assert.deepEqual(diffRoute(a,b),['sites'])
  const blank=emptyRoute()
  assert.deepEqual(initialRoute({nodes,routing:blank}),blank)
})
test('G01 v1 countries match either role, manual fallback is reviewed separately',()=>{
  const old=[{name:'local',countries:['CN','US'],nodes:['two','one'],strategy:'weighted'},{name:'rest',countries:[],nodes:['one'],strategy:'priority'}]
  const next=fromV1({geo:old,nodes}).policy
  assert.equal(next.rules.length,1)
  const [rule]=next.rules
  assert.equal(rule.direction,'bidirectional')
  assert.equal(rule.groups[0].strategy,'weighted')
  assert.deepEqual(rule.controller.include.country,['CN','US'])
  assert.deepEqual(rule.target,{})
  rule.groups[0].nodes.reverse()
  assert.equal(old[0].nodes[0],'two')
})
test('G03 reference, relationship and carrier conflicts block applying a draft',()=>{
  const d=emptyRoute()
  const r=newRule('Local')
  d.policy.rules=[r]
  const errors=()=>routeProblems(d,nodes)
  assert.deepEqual(errors(),['/policy/rules/0/relations','/policy/rules/0/groups/0/nodes'])
  r.relations=['same_country']
  r.groups[0].nodes=['one']
  assert.deepEqual(errors(),[])
  r.groups.push({nodes:['one']})
  d.policy.providers=[{id:'a',asns:[64500]},{id:'b',asns:[64500]}]
  assert.deepEqual(errors(),['/policy/providers/1/asns','/policy/rules/0/groups/1/nodes'])
  assert.equal(numberToken('AS64501'),64501)
  for(const x of [0,1.25,-9,'AS1e3','3\u200b','4294967296'])assert.equal(numberToken(x),undefined)
})
test('G05 GeoNames search disambiguates by country, region and id and preserves unknown ids',()=>{
  assert.equal(citySearch(starterCities,'Shanghai CN')[0].value,1796236)
  const local=cityRows('123\tA\tFR\tNE\n456\tA\tCN\tSE\ninvalid\n0\tx\tFR')
  assert.deepEqual(citySearch(local,'A SE',[333]).map(row=>row.value),[456,333])
  assert.equal(citySearch(local,'A FR')[0].value,123)
})
test('G06 explicit overlap tracking preserves direction and only flags proven coverage',()=>{
  const doc=emptyRoute()
  const a={...newRule('A'),controller:{include:{country:['CN','US']}},target:{include:{country:['JP']}}}
  const b={...newRule('B'),controller:copy(a.target),target:copy(a.controller)}
  b.target.include.country.reverse()
  doc.policy.rules=[a,b]
  assert.deepEqual(routingWarnings(doc),[])
  a.direction='bidirectional'
  assert.deepEqual(routingWarnings(doc),[['GeoCovered',2,1]])
  b.controller.exclude={country:['JP']}
  assert.deepEqual(routingWarnings(doc),[['GeoImpossible',2]])
  assert.equal(diffRoute(emptyRoute(),doc).length,2)
})
test('G14 eight catalogs cover all literal GEO labels, relations and localized reason keys',()=>{
  const read=path=>readFileSync(new URL('../src/'+path,import.meta.url),'utf8')
  const source=['FleetRouting','GeoFields','GeoInspector','GeoCatalog','GeoRule'].map(n=>read('views/server_control/'+n+'.vue')).join('\n')
  const keys=[...source.matchAll(/T\('(\w+)'/g)].map(m=>m[1]).filter(k=>k!=='Geo_')
  const en=JSON.parse(read('utils/i18n/en.json'))
  keys.push(...relations.map(k=>'Geo_'+k),...Object.keys(en).filter(k=>k.startsWith('Geo')))
  for(const lang of ['en','fr','ko','es','ja','ru','zh_CN','zh_TW']){
    const tr=JSON.parse(read('utils/i18n/'+lang+'.json'))
    for(const k of keys)assert.ok(tr[k]?.One?.trim(),lang+' '+k)
  }
})
