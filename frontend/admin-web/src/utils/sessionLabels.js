import { T } from '@/utils/i18n'

const clients = new Map([
  ['webadmin','AdminBrand'], ['webclient','WebClientBrand'],
  ['app','LoginApp'], ['client','LoginApp'],
])

export function clientName(client) {
  const label=clients.get(client)
  return label ? T(label) : client || '—'
}

export function signInMethod(type) {
  if(type==='account') return T('Account')
  if(type==='grant') return T('AccountGrant')
  return type==='oauth' ? 'OAuth' : type || '—'
}
