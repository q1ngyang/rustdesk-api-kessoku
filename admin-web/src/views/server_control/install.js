import { nodeAddressOK, nodeWSSOK } from './fleet.js'
import { parseDocument } from 'yaml'

// Only validated public endpoint values enter downloadable files and commands.
// The pairing code stays in a separate, operator-provided file.
export function httpsOrigin (input) {
  try {
    const match = /^https:\/\/([^/?#@]+)\/?$/i.exec(input)
    if (!match || !nodeWSSOK('wss://' + match[1] + '/ws/relay') || /[^\x21-\x7e]/.test(input)) return ''
    return new URL(input).origin
  } catch {
    return ''
  }
}

export function caddyDomain (wss) {
  try {
    const url = new URL(wss)
    if (url.protocol === 'wss:' && !url.port && /^[a-z0-9.-]+\.[a-z0-9-]+$/i.test(url.hostname) &&
      !/^[\d.]+$/.test(url.hostname)) return url.hostname
  } catch { /* use the external proxy guide */ }
  return ''
}

// Only explicit operator choices can grant local permissions.
export function localAccess(node) {
  const allowed = ['limits','drain','logs','system','service','upgrade'].filter(name=>node.features?.includes(name))
  if (allowed.includes('upgrade') && !allowed.includes('drain')) throw new Error('Upgrade requires drain')
  return allowed.join(',')
}

export function workerEnvironment(node, directory) {
  const permissions = localAccess(node)
  const env = {}
  if (node.generation>1) env.STARRY_FLEET_REPAIR='1'
  if (permissions) env.STARRY_FLEET_ALLOW = permissions
  if (node.features?.includes('upgrade')) env.STARRY_FLEET_RELEASES = directory
  return env
}

export function renderCompose (template, node, origin, mode, placeholder = false) {
  const domain = caddyDomain(node.wss_url)
  const port = Number(node.address.split(':').at(-1))
  if ((!httpsOrigin(origin) && !(placeholder && origin === '')) || !nodeAddressOK(node.address) || !Number.isInteger(port) || port < 1 || port > 65535 || !/^[a-z0-9-]{1,64}$/.test(node.id)) {
    throw new Error('Invalid public endpoint')
  }
  if (mode === 'caddy' && !domain) throw new Error('Caddy requires a domain and port 443')
  const doc = parseDocument(template)
  if (doc.errors.length) throw doc.errors[0]
  doc.set('name', 'starry-relay-' + node.id)
  if (origin) doc.setIn(['services','hbbr','environment','KESSOKU_URL'], httpsOrigin(origin))
  const env = workerEnvironment(node,'/approved')
  env.STARRY_FLEET_UPGRADE_BACKEND = env.STARRY_FLEET_RELEASES ? 'approved_worker' : 'external_image'
  for (const [key,value] of Object.entries(env)) doc.setIn(['services','hbbr','environment',key],value)
  if (env.STARRY_FLEET_RELEASES) {
    doc.setIn(['services','hbbr','labels'], doc.createNode({'com.centurylinklabs.watchtower.enable':'false'}))
    doc.addIn(['services','hbbr','volumes'], doc.createNode({
      type:'bind',source:'./approved',target:env.STARRY_FLEET_RELEASES,read_only:true,bind:{create_host_path:false},
    }))
  }
  const ports = [port + ':21117/tcp']
  if (mode === 'nginx') ports.push('127.0.0.1:21119:21119/tcp')
  doc.setIn(['services','hbbr','ports'], doc.createNode(ports))
  if (mode === 'caddy') {
    doc.setIn(['services','caddy','environment','RELAY_DOMAIN'], domain)
  } else {
    doc.deleteIn(['services','caddy'])
    doc.delete('volumes')
  }
  return doc.toString({ lineWidth: 0 })
}

export function runCommand (origin, mode, node={}) {
  if (!httpsOrigin(origin)) return ''
  if (mode === 'binary') {
    const env=Object.entries(workerEnvironment(node,'"$PWD/approved"')).map(([k,v])=>k+'='+v+' ').join('')
    return env+"KESSOKU_URL='" + httpsOrigin(origin) + "' STARRY_PAIR_CODE_FILE=\"$PWD/pair.code\" ./hbbr"
  }
  const compose = mode === 'caddy' ? 'docker compose --profile caddy' : 'docker compose'
  return 'mkdir -p data && ' + compose + ' config --quiet && ' + compose + ' up -d'
}
