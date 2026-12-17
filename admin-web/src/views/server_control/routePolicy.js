// These editable groups expand into country codes on the fleet/v1 wire.
// They do not require a new matcher on the controller.
export const areas = {
 AS:'AF AE AM AZ BD BH BN BT CN CY GE HK ID IL IN IO IQ IR JO JP KG KH KP KR KW KZ LA LB LK MM MN MO MV MY NP OM PH PK PS QA SA SG SY TH TJ TL TM TR TW UZ VN YE',
 EU:'AD AL AT AX BA BE BG BY CH CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SJ SK SM UA VA XK',
 NA:'AG AI AW BB BL BM BQ BS BZ CA CR CU CW DM DO GD GL GP GT HN HT JM KN KY LC MF MQ MS MX NI PA PM PR SV SX TC TT US VC VG VI',
 SA:'AR BO BR CL CO EC FK GF GY PE PY SR UY VE',
 AF:'AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG EH ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SH SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW',
 OC:'AS AU CC CK CX FJ FM GU KI MH MP NC NF NR NU NZ PF PG PN PW SB TK TO TV UM VU WF WS',
 AN:'AQ BV GS HM TF',
}
export function areaOptions(translate){
 return Object.keys(areas).map(key=>({key,label:translate('AreaName'+key)+' · '+key}))
}
export function areaOf(country){
 return Object.keys(areas).find(area=>areas[area].split(' ').includes(country))
}
export function mergeArea(rules, rule, area, remove=false){
 const used=new Set(rules.filter(r=>r!==rule).flatMap(r=>r.countries))
 const codes=areas[area].split(' ')
 return remove ? rule.countries.filter(c=>!codes.includes(c)) : [...new Set([...rule.countries,...codes.filter(c=>!used.has(c))])]
}
export function closestRegions(regions, nodes, fallback, existing=[], labels=[]){
 const result=existing.filter(r=>r.countries.length)
 const taken=new Set(result.flatMap(r=>r.countries))
 const names=new Set([...existing.map(r=>r.name),fallback.name])
 const add=(code,countries,ids)=>{
  const actual=countries.filter(c=>!taken.has(c))
  if(!actual.length)return
  const ordered=[...new Set([...ids,...nodes])]
  let name=code
  for(let n=2;names.has(name);n++)name=code+' '+n
  result.push({name,countries:actual,nodes:ordered,strategy:'priority'})
  actual.forEach(c=>taken.add(c))
  names.add(name)
 }
 const groups=new Map()
 for(const [code,local] of regions){
  const a=areaOf(code)
  if(!a)continue
  if(!groups.has(a))groups.set(a,[])
  groups.get(a).push(...local)
 }
 for(const [code,local] of regions)add(code,[code],[...local,...(groups.get(areaOf(code))||[])])
 for(const [key,local] of groups)add(labels.find(item=>item.key===key)?.label || key+' · *',areas[key].split(' '),local)
 return [...result,existing.find(r=>!r.countries.length)||{...fallback,strategy:'quality'}]
}

// A two-leg estimate for planning. The selected rule and live transport checks
// stay with Starry. Never substitute center RTT for either endpoint's RTT.
export function comparePaths(paths){
 const valid=n=>Number.isFinite(n) && n>0 && n<=60000
 return paths.filter(p=>p.online && valid(p.a)&&valid(p.b)).map(p=>({
  ...p,cost:Math.round((p.a+p.b+Math.abs(p.a-p.b)*0.25)*10)/10,
 })).sort((a,b)=>a.cost-b.cost || a.id.localeCompare(b.id))
}

export function endpointExpression(filters){
 const result=[]
 for(const [key,raw] of Object.entries(filters)){
  const input=String(raw??'').trim()
  if(!input)continue
  if(!['continent','country','city','asn','isp'].includes(key) || /[\p{Cc}\p{Cf}]/u.test(input)||input.length>96) throw Error(key)
  if(key==='country'&&!/^[A-Z]{2}$/.test(input))throw Error(key)
  if(key==='continent'&&!Object.hasOwn(areas,input))throw Error(key)
  if(key==='asn'){
   const n=input.replace(/^AS/i,'')
   if(!/^[1-9][0-9]*$/.test(n)||Number(n)>4294967295)throw Error(key)
   result.push('asn:'+n)
  }else result.push(key+':'+(['country','continent'].includes(key)?input:JSON.stringify(input)))
 }
 return result.join('+')||'*'
}

// Starry static rules use the first matching pair, with optional reversal.
// Compile exclusions to earlier, explicit routes. Never emit an unsupported NOT.
export function buildPairRules(form,servers,existing){
 const used=new Set(existing.map(r=>r.name))
 const base=form.name.trim()
 if(!base||base.length>60||used.has(base))throw Error('name')
 const pair=form.ends.map(endpointExpression)
 if(pair.every(p=>p==='*'))throw Error('match')
 const result=[]
 const make=(name,match,relays)=>{
   if(!relays.length||relays.some(r=>!servers.includes(r))||used.has(name))throw Error('node')
   used.add(name)
   result.push({name,symmetric:form.symmetric,match:{client_a:match[0],client_b:match[1]},relays:[...relays]})
 }
 if(form.except){
  const filters=endpointExpression(form.exclude)
  if(filters==='*')throw Error('exclude')
  if(JSON.stringify(form.nodes)===JSON.stringify(form.alternate)) throw Error('same')
  for(const i of form.side==='both'?[0,1]:[Number(form.side)]){
   const match=[...pair]
   match[i]=match[i]==='*'?filters:match[i]+'+'+filters
   make(base+' / '+(i===0?'A':'B'),match,form.alternate)
  }
 }
 make(base,pair,form.nodes)
 return result
}
