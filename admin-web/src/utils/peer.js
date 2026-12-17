import { T } from '@/utils/i18n'
import { handleClipboard } from '@/utils/clipboard'
import { h } from 'vue'
import { useAppStore } from '@/store/app'
import { createConnectionGrant, revokeConnectionGrant } from '@/api/web_client'
import { ElMessage, ElMessageBox } from 'element-plus'

const messageType = 'kessoku.web-client.grant.v1'
const readyMessageType = 'kessoku.web-client.ready.v1'
const acceptedMessageType = 'kessoku.web-client.grant-accepted.v1'
const deliveryDeadlineMs = 10000

function exactOrigin (value) {
  const url = new URL(value)
  if (url.protocol !== 'https:' || url.origin !== value || url.username || url.password) {
    throw new Error('Invalid web client public origin')
  }
  return url.origin
}

// The API checks the browser's actual Origin, not the proxy's upstream Host.
// Do not request a grant from an alias or transfer a session between origins.
export function webClientEntry (appConfig, origin = window.location.origin) {
  if (appConfig?.web_client_mode !== 'builtin') return { state: 'disabled' }
  try {
    const targetOrigin = exactOrigin(appConfig.web_client_public_origin)
    const apiOrigin = exactOrigin(appConfig.web_client_api_origin)
    if (targetOrigin === apiOrigin) return { state: 'invalid' }
    return {
      state: apiOrigin === origin ? 'ready' : 'switch',
      targetOrigin,
      workspace: apiOrigin + '/dash/#/my/web-client',
    }
  } catch {
    return { state: 'invalid' }
  }
}

function explainEntry (entry, peerId) {
  if (entry.state !== 'switch') {
    ElMessage.error(T(entry.state === 'disabled' ? 'WebDisabled' : 'WebOriginInvalid'))
    return
  }
  const link = (href, text) => h('a', {
    href, target: '_blank', rel: 'noopener noreferrer',
    style: { display: 'block', marginTop: '12px', color: 'var(--primary)', overflowWrap: 'anywhere' },
  }, text)
  void ElMessageBox.alert(h('div', [
    h('p', T('WebSwitchHint')),
    h('div', { style: { display: 'flex', alignItems: 'center', gap: '12px', marginTop: '8px' } }, [
      h('code', { style: { userSelect: 'all', overflowWrap: 'anywhere' } }, peerId),
      h('button', {
        type: 'button', class: 'el-button el-button--primary is-link',
        onClick: event => handleClipboard(peerId, event),
      }, T('Copy')),
    ]),
    link(entry.workspace, T('WebSwitch') + ' · ' + new URL(entry.workspace).host),
    link(entry.targetOrigin, T('WebStandalone')),
  ]), T('BrowserClient'), { confirmButtonText: T('Close'), closeOnPressEscape: true, closeOnClickModal: true }).catch(() => {})
}

function deliverGrant (popup, targetOrigin, payload) {
  return new Promise((resolve, reject) => {
    let delivered = false
    let settled = false
    let timer, closedTimer
    const cleanup = (closePopup) => {
      window.clearTimeout(timer)
      window.clearInterval(closedTimer)
      window.removeEventListener('message', receiveMessage)
      payload.token = ''
      if (closePopup && !popup.closed) popup.close()
    }
    const fail = (error) => {
      if (settled) return
      settled = true
      cleanup(true)
      reject(error)
    }
    const receiveMessage = (event) => {
      if (event.origin !== targetOrigin || event.source !== popup) return
      if (!delivered && event.data?.type === readyMessageType) {
        try {
          popup.postMessage(payload, targetOrigin)
          delivered = true
        } catch (error) {
          fail(error)
        }
        return
      }
      if (delivered && event.data?.type === acceptedMessageType && !settled) {
        settled = true
        cleanup(false)
        resolve()
      }
    }
    closedTimer = window.setInterval(() => {
      if (popup.closed) fail(new Error('Client window closed'))
    }, 250)
    timer = window.setTimeout(() => fail(new Error('Web client grant handoff timed out')), deliveryDeadlineMs)
    try {
      // Register before navigation so a fast client cannot send ready before
      // the authenticated admin has installed its exact-source listener.
      window.addEventListener('message', receiveMessage)
      popup.location.replace(`${targetOrigin}/`)
    } catch (error) {
      fail(error)
    }
  })
}

export const connectByClient = async (id) => {
  const peerId = String(id ?? '').replace(/[\s\u200B\uFEFF]+/gu, '')
  if (!/^[A-Za-z0-9_-]{1,128}$/.test(peerId)) {
    ElMessage.error(T('BadPeer'))
    return
  }

  const store = useAppStore()
  const entry = webClientEntry(store.setting.appConfig)
  if (entry.state !== 'ready') return explainEntry(entry, peerId)

  // Open synchronously so browser popup blocking cannot tempt callers to put
  // credentials in a URL. The blank page receives no grant.
  const popup = window.open('about:blank', '_blank')
  if (!popup) {
    ElMessage.error(T('AllowPopups'))
    return
  }

  let connectionToken = ''
  let failure = 'WebConfigReadFailed'
  try {
    const current = webClientEntry(await store.getAppConfig({ suppressErrorMessage: true }))
    if (current.state !== 'ready') {
      popup.close()
      return explainEntry(current, peerId)
    }
    if (popup.closed) return
    const { targetOrigin } = current
    failure = 'WebGrantFailed'
    let grant = await createConnectionGrant()
    connectionToken = grant.connection_token
    const payload = {
      type: messageType,
      peerId,
      token: connectionToken,
      expiresAt: grant.expires_at,
    }
    grant = null

    failure = 'WebOpenFailed'
    await deliverGrant(popup, targetOrigin, payload)
    connectionToken = ''
  } catch (error) {
    if (!popup.closed) popup.close()
    if (error?.response?.status === 401) failure = 'WebSignInAgain'
    if (error?.response?.status === 429) failure = 'ControlPace'
    let tokenToRevoke = connectionToken
    connectionToken = ''
    if (tokenToRevoke) {
      try {
        await revokeConnectionGrant(tokenToRevoke)
      } catch {
        // The grant still expires shortly; do not obscure the original launch failure.
      } finally {
        tokenToRevoke = ''
      }
    }
    ElMessage.error(T(failure))
  }
}
