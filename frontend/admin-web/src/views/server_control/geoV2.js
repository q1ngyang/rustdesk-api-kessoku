import {areaOf,areas} from './routePolicy.js'

export const fields=['country','continent','city_id','asn','provider','org']
export const fallback=['auto','auto_static','static','stop']
export const relations=['same_city','same_country','same_continent','same_asn','same_provider']
export const copy=x=>JSON.parse(JSON.stringify(x))
export const keyOf=x=>JSON.stringify(x)
export const newID=()=>globalThis.crypto?.randomUUID?.() || 'r-'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,9)
export const emptyRoute=()=>({sites:{},policy:{providers:[],forbid:[],rules:[],default:'auto'}})
export function newRule(name){
 return {id:newID(),name,direction:'forward',controller:{},target:{},relations:[],groups:[{strategy:'priority',nodes:[]}],on_empty:'auto'}
}
export function initialRoute(fleet){
 // Preserve the exact applied document on export and rollback. A newly
 // enrolled node has no routing tags until the operator adds them.
 if(fleet.routing)return copy(fleet.routing)
 const out=emptyRoute()
 for(const node of fleet.nodes.filter(n=>n.state==='active')){
  const code=node.region?.trim().toUpperCase()
  const continent=areaOf(code)
  out.sites[node.id]??=continent&&code&&code!=='XK'?{country:code,continent}:{}
 }
 return out
}
export function fromV1(fleet){
 const out=initialRoute(fleet)
 const rules=fleet.geo||[]
 out.policy.rules=rules.map((old,i)=>{
  const rule=newRule(old.name)
  rule.direction='bidirectional'
  rule.groups=[{strategy:old.strategy,nodes:[...old.nodes]}]
  rule.on_empty='static'
  if(old.countries?.length)rule.controller.include={country:old.countries.slice()}
  else {
   // v2 has no catch-all rule with an ordered node list. Require an
   // explicit fallback choice instead of broadening a custom last group.
   return null
  }
  rule.id='v1-'+i
  return rule
 }).filter(Boolean)
 return out
}
export const codes=Object.values(areas).flatMap(list=>list.split(' ')).filter(c=>c!=='XK')
export function numberToken(v){
 const x=String(v).trim().replace(/^AS/i,'')
 if(!/^\d+$/.test(x)||!Number(x)||Number(x)>4294967295)return
 return Number(x)
}
// Read only the operator's local GeoNames export. Never upload the directory.
export function cityRows(text){
 const rows=[]
 for(const line of text.split(/\r?\n/)){
  if(!line)continue
  const c=line.split('\t'),id=numberToken(c[0])
  if(!id||!c[1])continue
  const standard=c.length>=15
  const country=standard?c[8]:c[2]
  if(!/^[A-Z]{2}$/.test(country))continue
  rows.push({id,name:c[1].slice(0,100),country,region:(standard?c[10]:c[3]||'').slice(0,80),aliases:(standard?c[2]+','+c[3]:c[4]||'').slice(0,350)})
 }
 return rows
}
export const starterCities=cityRows([
 '1796236\t上海\tCN\tSH\tShanghai,上海市','1816670\t北京\tCN\tBJ\tBeijing,北京市',
 '1795565\t深圳\tCN\tGD\tShenzhen,深圳市','1809858\t广州\tCN\tGD\tGuangzhou,廣州',
 '1850147\t東京\tJP\t13\tTokyo,东京','1880252\tSingapore\tSG\t01\t新加坡',
 '5391959\tSan Francisco\tUS\tCA\t旧金山,舊金山,三藩市','5128581\tNew York City\tUS\tNY\t纽约,紐約',
 '1819729\tHong Kong\tHK\t\t香港','1668341\t臺北\tTW\t\t台北,Taipei'
].join('\n'))
export function citySearch(rows,term,selected=[]){
 const words=String(term||'').trim().toLowerCase().split(/\s+/)
 const result=new Map()
 for(const x of rows){
  if(result.size>=50)break
  const label=[x.country,x.region,x.name,x.aliases,x.id].join(' ').toLowerCase()
  if(words.every(w=>label.includes(w)))result.set(x.id,x)
 }
 for(const id of selected)if(!result.has(id))result.set(id,rows.find(r=>r.id===id)||{id})
 return [...result.values()].map(x=>({value:x.id,label:[x.country,x.region,x.name,x.id].filter(Boolean).join(' · ')}))
}
export function routeProblems(route,nodes){
 const issues=[]
 const owns=new Set(nodes.map(n=>n.id))
 const ids=new Set()
 const asns=new Set()
 const providers=new Set()
 for(const [i,p] of route.policy.providers.entries()){
  if(!/^[A-Za-z0-9_-]{1,64}$/.test(p.id)||providers.has(p.id))issues.push('/policy/providers/'+i+'/id')
  if(!p.asns.length||p.asns.some(n=>asns.has(n)))issues.push('/policy/providers/'+i+'/asns')
  p.asns.forEach(n=>asns.add(n));providers.add(p.id)
 }
 for(const [i,r] of route.policy.rules.entries()){
  const path='/policy/rules/'+i
  if(!r.name.trim()||ids.has(r.id))issues.push(path+'/name')
  ids.add(r.id)
  if(![r.controller,r.target].some(s=>Object.keys(s).length)&&!r.relations.length)issues.push(path+'/relations')
  const used=new Set()
  for(const [j,g] of r.groups.entries()){
   if(!g.nodes.length||g.nodes.some(n=>!owns.has(n)||used.has(n)))issues.push(path+'/groups/'+j+'/nodes')
   g.nodes.forEach(n=>used.add(n))
  }
 }
 return issues
}
export function diffRoute(before,after){
 const out=[]
 for(const k of ['default','providers','forbid'])if(keyOf(before.policy[k])!==keyOf(after.policy[k]))out.push(k)
 if(keyOf(before.sites)!==keyOf(after.sites))out.push('sites')
 const old=before.policy.rules
 after.policy.rules.forEach((r,i)=>{if(keyOf(r)!==keyOf(old[i]))out.push('#'+(i+1)+' '+r.name)})
 for(const r of old)if(!after.policy.rules.some(n=>n.id===r.id))out.push('− '+r.name)
 return out
}
export function reasonKey(code){
 if(!code)return ''
 return 'GeoWhy_'+code
}

// Conservative warnings. Only flag a provable overlap or identical match,
// never infer a carrier or a city from an endpoint's name.
export function routingWarnings(route){
 const warnings=[]
 const match=new Map()
 const normalize=side=>['include','exclude'].map(k=>Object.entries(side[k]||{}).sort(([a],[b])=>a.localeCompare(b)).map(([f,vs])=>[f,[...vs].sort()]))
 for(const [i,r] of route.policy.rules.entries()){
  const sides=[normalize(r.controller),normalize(r.target)].map(keyOf)
  const rel=keyOf([...r.relations].sort())
  const keys=[keyOf([...sides,rel])]
  if(r.direction==='bidirectional')keys.push(keyOf([sides[1],sides[0],rel]))
  if(keys.every(k=>match.has(k)))warnings.push(['GeoCovered',i+1,match.get(keys[0])])
  for(const k of keys)if(!match.has(k))match.set(k,i+1)
  for(const side of [r.controller,r.target]){
   if(Object.entries(side.include||{}).some(([k,v])=>v.length&&v.every(x=>side.exclude?.[k]?.includes(x))))warnings.push(['GeoImpossible',i+1])
  }
 }
 return warnings
}
