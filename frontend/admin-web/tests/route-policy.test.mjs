import test from 'node:test'
import assert from 'node:assert/strict'
import { closestRegions, areaOptions, areaOf, mergeArea, comparePaths, endpointExpression, buildPairRules } from '../src/views/server_control/routePolicy.js'
import { validateRules, previewRule } from '../src/views/server_control/fleet.js'

test('keep explicit routes first and expand only unused country codes', () => {
  const nodes=['tokyo','singapore','paris']
  const regions=new Map([['JP',['tokyo']],['SG',['singapore']],['FR',['paris']]])
  const preferred={name:'custom',countries:['JP','US'],nodes:['tokyo'],strategy:'priority'}
  const last={name:'other',countries:[],strategy:'weighted',nodes}
  const existing=[preferred,last]
  const rules=closestRegions(regions,nodes,last,existing,areaOptions(key=>key))
  assert.deepEqual(validateRules(rules,nodes),[])
  assert.equal(rules[0],preferred)
  assert.equal(rules.at(-1),last)
  assert.deepEqual(previewRule(rules,['CN','SG']).nodes,['singapore','tokyo','paris'])
  assert.deepEqual(previewRule(rules,['DE','NL']).nodes,['paris','tokyo','singapore'])
  assert.equal(previewRule(rules,['SG','JP']),preferred)
  assert.equal(previewRule(rules,['BR','CO']),last)
  assert.deepEqual(closestRegions(regions,nodes,last,rules),rules)
  assert.equal(closestRegions(regions,nodes,last).at(-1).strategy,'quality')
  assert.deepEqual(existing,[preferred,last])
  assert.equal(areaOf('SG'),'AS')
  assert.equal(areaOf('AS'),'OC')
  const tmp={countries:['FR']}
  const expanded=mergeArea([...existing,tmp],tmp,'AS')
  assert.ok(expanded.includes('SG')&&!expanded.includes('JP'))
  assert.deepEqual(mergeArea([],{countries:expanded},'AS',true),['FR'])
})
test('a third country can win with two measured legs, missing values cannot win', () => {
  const result=comparePaths([
    {id:'CN',a:9,b:255,online:true},{id:'US',a:220,b:12,online:true},
    {id:'JP',a:48,b:98,online:true},{id:'DE',a:1,b:1,online:false},
    {id:'AU',a:3,online:true},{id:'SG',a:3,b:0,online:true},
  ])
  assert.deepEqual(result.map(r=>r.id),['JP','US','CN'])
  assert.equal(result[0].cost,158.5)
})
test('compile paired endpoint filters with quoted values, and earlier exceptions', () => {
  assert.equal(endpointExpression({continent:'AS',country:'CN',city:'上海',asn:'AS4134',isp:'A/B+T'}),'continent:AS+country:CN+city:"上海"+asn:4134+isp:"A/B+T"')
  for(const bad of [{country:'XXX'},{continent:'XX'},{asn:0},{asn:'AS4294967296'},{city:'a\u200bb'},{isp:'a\nb'}])assert.throws(()=>endpointExpression(bad))
  const form={name:'city',ends:[{city:'上海'},{city:'上海'}],symmetric:true,nodes:['regular'],except:true,side:'both',exclude:{asn:'4134'},alternate:['alternate']}
  const servers=['regular','alternate']
  const rules=buildPairRules(form,servers,[])
  assert.equal(rules.length,3)
  assert.equal(rules[0].match.client_a,'city:"上海"+asn:4134')
  assert.equal(rules[1].match.client_b,'city:"上海"+asn:4134')
  assert.deepEqual(rules.map(r=>r.relays[0]),['alternate','alternate','regular'])
  assert.throws(()=>buildPairRules(form,servers,rules))
  assert.throws(()=>buildPairRules({...form,alternate:form.nodes},servers,[]))
  assert.throws(()=>buildPairRules({...form,ends:[{},{}]},servers,[]))
  assert.throws(()=>buildPairRules(form,['regular'],[]))
})
