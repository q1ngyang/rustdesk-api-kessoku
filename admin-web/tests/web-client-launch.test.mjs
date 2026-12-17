import test from 'node:test'
import assert from 'node:assert/strict'
import { registerHooks } from 'node:module'

// Use the production launcher with a simulated two-window browser. Only the
// store, network API and notification boundary are replaced.
const modules = {
  'vue': 'export const h = (...args) => { if (args[0] === "button") globalThis.mock.copyButton = args[1]; return args }',
  '@/store/app': 'export const useAppStore = () => globalThis.mock.store',
  '@/api/web_client': 'export const createConnectionGrant = () => globalThis.mock.issue(); export const revokeConnectionGrant = t => globalThis.mock.revoked.push(t)',
  'element-plus': 'export const ElMessage = {error: t => globalThis.mock.errors.push(t)}, ElMessageBox = {alert: async m => globalThis.mock.dialogs.push(m)}',
  '@/utils/clipboard': 'export const handleClipboard = value => {globalThis.mock.copied = value}',
  '@/utils/i18n': 'export const T = k => k',
}
const hooks = registerHooks({
  resolve (name, context, next) {
    if (!Object.hasOwn(modules, name)) return next(name, context)
    return { shortCircuit: true, url: 'data:text/javascript,' + encodeURIComponent(modules[name]) }
  },
})
const { webClientEntry, connectByClient } = await import('../src/utils/peer.js')
hooks.deregister()

const api = 'https://desk.example.test'
const client = 'https://client.example.test'
const config = { web_client_mode: 'builtin', web_client_api_origin: api, web_client_public_origin: client }
function browser (origin = api) {
  const mock = globalThis.mock = {
    store: { setting: { appConfig: config }, getAppConfig: async () => config },
    opens: 0, issues: 0, revoked: [], errors: [], dialogs: [], messages: [],
    issue () { this.issues++; return { connection_token: 'ephemeral', expires_at: 123 } },
  }
  const popup = mock.popup = {
    closed: false, close () { this.closed = true },
    location: { replace (url) { mock.visit = url } },
    postMessage (payload, target) { mock.messages.push([{ ...payload }, target]) },
  }
  globalThis.window = {
    location: { origin },
    open () { mock.opens++; return mock.popup },
    addEventListener (_, f) { mock.message = f },
    removeEventListener (_, f) { assert.equal(f, mock.message); delete mock.message },
    setTimeout (f) { mock.timeout = f }, clearTimeout () { delete mock.timeout },
    setInterval (f) { mock.checkClosed = f }, clearInterval () { delete mock.checkClosed },
  }
  return mock
}

test('aliases, disabled or malformed client settings never mint a grant', async () => {
  for (const origin of ['http://127.0.0.1:34114', api + ':8443', 'https://alias.example.test']) {
    const m = browser(origin)
    await connectByClient('123')
    assert.equal(m.opens + m.issues, 0)
    assert.equal(m.dialogs.length, 1)
    m.copyButton.onClick()
    assert.equal(m.copied, '123')
    assert.ok(JSON.stringify(m.dialogs).includes(api + '/dash/#/my/web-client'))
  }
  for (const bad of ['', 'http://desk.example.test', api + '/', api + '/path', api + '?x', 'https://a@desk.example.test', client]) {
    assert.equal(webClientEntry({ ...config, web_client_api_origin: bad }, api).state, 'invalid')
  }
  const m = browser()
  m.store.setting.appConfig = { web_client_mode: 'disabled' }
  await connectByClient('123')
  assert.equal(m.opens + m.issues, 0)
  assert.deepEqual(m.errors, ['WebDisabled'])
})

test('normalizes formatted IDs and delivers once only to the exact popup', async () => {
  const m = browser()
  const task = connectByClient(' 12\u200b3 45 ')
  await new Promise(resolve => setImmediate(resolve))
  assert.equal(m.visit, client + '/')
  const ready = { source: m.popup, origin: client, data: { type: 'kessoku.web-client.ready.v1' } }
  m.message({ ...ready, origin: api })
  m.message({ ...ready, source: {} })
  assert.equal(m.messages.length, 0)
  m.message(ready)
  m.message(ready)
  m.message({ ...ready, data: { type: 'kessoku.web-client.grant-accepted.v1' } })
  await task
  assert.equal(m.messages.length, 1)
  assert.equal(m.messages[0][0].peerId, '12345')
  assert.equal(m.messages[0][1], client)
  assert.equal(m.revoked.length + m.errors.length, 0)
  assert.equal(m.message || m.timeout || m.checkClosed, undefined)
})

test('invalid IDs, popup blocking and changed configuration fail before authorization', async () => {
  const m = browser()
  for (const id of ['', 'a?b', 'a'.repeat(129)]) await connectByClient(id)
  assert.equal(m.opens, 0)
  m.popup = null
  await connectByClient('123')
  assert.equal(m.errors.at(-1), 'AllowPopups')
  const stale = browser()
  stale.store.getAppConfig = async () => ({ ...config, web_client_api_origin: 'https://new.example.test' })
  await connectByClient('123')
  assert.ok(stale.popup.closed)
  assert.equal(stale.issues, 0)
  assert.equal(stale.dialogs.length, 1)
})

test('closure and timeout revoke unused grants and remove both listeners', async () => {
  for (const failure of ['closed', 'timeout']) {
    const m = browser()
    const task = connectByClient('123')
    await new Promise(resolve => setImmediate(resolve))
    if (failure === 'timeout') m.timeout()
    else { m.popup.close(); m.checkClosed() }
    await task
    assert.deepEqual(m.revoked, ['ephemeral'])
    assert.equal(m.message || m.timeout || m.checkClosed, undefined)
    assert.deepEqual(m.errors, ['WebOpenFailed'])
  }
  const m = browser()
  m.issue = () => { throw { response: { status: 401 } } }
  await connectByClient('123')
  assert.ok(m.popup.closed)
  assert.deepEqual(m.errors, ['WebSignInAgain'])
})

test('configuration and grant failures show one actionable error and close the unused tab', async () => {
  for (const [stage, status, expected] of [
    ['config', 503, 'WebConfigReadFailed'],
    ['config', 401, 'WebSignInAgain'],
    ['config', 429, 'ControlPace'],
    ['grant', 403, 'WebGrantFailed'],
    ['grant', 429, 'ControlPace'],
  ]) {
    const m = browser()
    const fail = () => { throw { response: { status } } }
    let silent
    m.store.getAppConfig = async ({ suppressErrorMessage }) => {
      silent = suppressErrorMessage
      if (stage === 'config') fail()
      return config
    }
    if (stage === 'grant') m.issue = fail
    await connectByClient('123')
    assert.equal(silent, true)
    assert.ok(m.popup.closed)
    assert.deepEqual(m.errors, [expected])
    assert.equal(m.visit, undefined)
  }
})
