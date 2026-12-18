import assert from 'node:assert/strict'
import {readFile,readdir} from 'node:fs/promises'
import test from 'node:test'
import {previewRule} from '../src/views/server_control/fleet.js'
import {regionOptions} from '../src/views/server_control/regionOptions.js'

const languages = ['zh_CN','zh_TW','en','ja','ko','fr','es','ru']
const strings = async lang => JSON.parse(await readFile(new URL('../src/utils/i18n/'+lang+'.json',import.meta.url),'utf8'))

test('all workspace locales have the same complete messages and placeholders',async()=>{
  const reference=await strings('en')
  const markers=s=>s.match(/\{\w+\}/g)?.sort() || []
  for(const lang of languages){
    const data=await strings(lang)
    assert.deepEqual(Object.keys(data).sort(),Object.keys(reference).sort())
    for(const [k,v] of Object.entries(data)){
      assert.ok(v.One.trim(),lang+' '+k)
      assert.deepEqual(markers(v.One),markers(reference[k].One),lang+' '+k)
    }
    for(let i=1;i<=3;i++)assert.ok(data['NodeStep'+i]?.One)
    assert.equal(regionOptions(lang.replace('_','-')).filter(c=>['JP','SG'].includes(c.code)).length,2)
  }
})
test('all literal UI labels resolve and the service editor has localized groups',async()=>{
  const data = await strings('en')
  const root = new URL('../src/', import.meta.url)
  for(const file of await readdir(root,{recursive:true})) {
    if(!/\.(js|vue)$/.test(file))continue
    const src = await readFile(new URL(file, root), 'utf8')
    for(const m of src.matchAll(/\bT\(\s*['"]([^'"]+)['"]\s*[,)]/g)) {
      assert.ok(Object.hasOwn(data,m[1]),file+' '+m[1])
    }
  }
  for(const name of ['version','relay_servers','secure_tcp','mmdb','geo','websocket_signal','connection_auth','relay_quality','fast_mode']) {
    assert.ok(data['SchemaKey_'+name])
  }
})

test('both endpoint regions compete in rule order with a final fallback',()=>{
  const rules=[{countries:['JP']},{countries:['SG']},{countries:[]}]
  assert.equal(previewRule(rules,['JP','SG']),rules[0])
  assert.equal(previewRule(rules,['SG','JP']),rules[0])
  assert.equal(previewRule(rules,['SG','SG']),rules[1])
  assert.equal(previewRule(rules,['BR','AU']),rules[2])
  assert.equal(previewRule(rules,['','JP']),null)
})

test('localized actions and node states do not fall back to unrelated labels',async()=>{
  for(const lang of languages){
    const data=await strings(lang)
    for(const keys of [['NavShortHome','Nav54','NavShortBooks','Nav56'],['Nav53','NavShortManaged','NavShortPeople','Nav55','Nav56'],['Enable','Disable'],['NodeStep1','NodeStep2','NodeStep3'],['FleetOnline','FleetOffline','FleetPending','FleetFailed'],['FleetUp','FleetDown'],['RegOpen','PwdSwitch']]){
      assert.equal(new Set(keys.map(k=>data[k].One)).size,keys.length,lang+' '+keys)
    }
    if(lang!=='en')assert.notEqual(data.AddressBookCollection.One,'Address book')
    if(lang==='ru'){
      assert.deepEqual(['Enable','Disable','Invalid','State','Instance'].map(k=>data[k].One),['Включить','Отключить','Недействительно','Состояние','Экземпляр'])
    }
    if(lang==='ko')assert.doesNotMatch(JSON.stringify(data),/뚱 베어|자주 묻는 질문|팟캐스트|제품정보|이름 \*|\(주\)|⁇/)
    if(lang==='es'||lang==='ru')assert.doesNotMatch(JSON.stringify(data),/troncos|бревна|бревен|duraciónes/i)
  }
})

test('connection metrics and quality policies have localized names and help', async () => {
  for (const lang of languages) {
    const data=await strings(lang)
    for (const metric of ['Attempts','Allowed','Denied','AuditWouldDeny','CacheHits','IntrospectionRequests','IntrospectionFailures']) {
      const key='AuthMetric'+metric
      assert.ok(data[key]?.One && data[key+'Help']?.One,lang+' '+key)
    }
    assert.notEqual(data.QualityAdaptive.One,data.QualityEager.One)
    if (lang.startsWith('zh')) {
      for(const key of ['RelaysAndSimulation','PrimaryAcceptedRatio','ExpansionTriggeredRatio','P2PCancelled','PossibleAdaptiveFlow','EagerCandidate','TelemetryFreshness']){
        assert.doesNotMatch(data[key].One,/primary|adaptive|eager|cancelled|expansion|新鲜度|新鮮度/i)
      }
    }
  }
})

test('each server operation has an audit label in every language', async () => {
  const {auditActions}=await import('../src/views/server_control/auditActions.js')
  const service=await readFile(new URL('../../../backend/service/starryControl.go',import.meta.url),'utf8')
  const keys=[...service.matchAll(/"server_control\.([a-z_.]+)"/g)].map(m=>m[1])
  assert.ok(keys.length>0)
  for(const action of keys)assert.ok(auditActions.has(action),action)
  for(const lang of languages) {
    const data=await strings(lang)
    for(const label of auditActions.values())assert.ok(data[label]?.One.trim(),lang+' '+label)
  }
})

test('the relay form separates pausing new connections from the current drain state', async () => {
  const {actions}=await import('../src/views/server_control/fleet.js')
  for(const lang of languages){
    const data=await strings(lang)
    for(const key of Object.values(actions))assert.ok(data[key]?.One,lang+' '+key)
    assert.notEqual(data[actions.resume].One,data[actions.drain].One)
  }
})

test('account forms count Unicode characters and respect the storage size', async () => {
  const {passwordLengthError:check}=await import('../src/utils/passwordLength.js')
  assert.equal(check('a'.repeat(11)), 'PasswordLengthInvalid')
  assert.equal(check('🌙'.repeat(11)), 'PasswordLengthInvalid')
  assert.equal(check('字'.repeat(12)), '')
  assert.equal(check('a'.repeat(128)), '')
  assert.equal(check('字'.repeat(43)), 'PasswordByteLimit')
  assert.equal(check('a'.repeat(129)), 'PasswordLengthInvalid')
})
