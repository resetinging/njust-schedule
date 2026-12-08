const assert = require('assert')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
const store = new Map()
let networkHandler = null

global.wx = {
  getStorageSync: (key) => store.has(key) ? store.get(key) : '',
  setStorageSync: (key, value) => store.set(key, value),
  removeStorageSync: (key) => store.delete(key),
  getStorageInfoSync: () => ({ keys: Array.from(store.keys()) }),
  showToast: () => {},
  showModal: () => {},
  request: (options) => networkHandler(options),
  cloud: {
    callContainer: (options) => networkHandler(options)
  }
}

const storage = require(path.join(ROOT, 'utils', 'storage'))
const config = require(path.join(ROOT, 'utils', 'config'))
config.USE_LOCAL = false
const api = require(path.join(ROOT, 'utils', 'api'))

function reset() {
  store.clear()
  networkHandler = null
}

async function testQrSavesRecoveryToken() {
  reset()
  networkHandler = (options) => {
    assert(options.path.includes('/api/sso-qr/status'))
    options.success({
      statusCode: 200,
      data: {
        success: true,
        status: 'ok',
        token: 'qr-token',
        student_id: '924101960000',
        student_name: '扫码用户',
        semester: '2026-2027-1',
        session_recovery_token: 'qr-recovery-token'
      }
    })
  }
  const result = await api.ssoQrStatus('qr-1')
  assert.strictEqual(result.status, 'ok')
  assert.strictEqual(storage.get('token'), 'qr-token')
  assert.strictEqual(storage.get('session_recovery_token'), 'qr-recovery-token')
}

async function testRecoveryTokenRestoresWithoutPassword() {
  reset()
  storage.setStudentId('924101960000')
  storage.set('session_recovery_token', 'recovery-token')
  storage.setOffline(true)
  let seen = null
  networkHandler = (options) => {
    seen = options
    assert.strictEqual(options.path, '/api/resume-session')
    assert.strictEqual(options.data.student_id, '924101960000')
    assert.strictEqual(options.data.recovery_token, 'recovery-token')
    options.success({
      statusCode: 200,
      data: {
        success: true,
        token: 'resumed-token',
        student_name: '扫码用户',
        semester: '2026-2027-1',
        account_type: 'undergraduate'
      }
    })
  }
  const token = await api.autoRelogin({ force: true })
  assert.strictEqual(token, 'resumed-token')
  assert(seen, 'resume request should be sent')
  assert.strictEqual(storage.get('token'), 'resumed-token')
  assert.strictEqual(storage.isOffline(), false)
  assert.strictEqual(storage.get('session_recovery_token'), 'recovery-token')
}

async function testRecoveryFailureFallsBackToPassword() {
  reset()
  storage.setStudentId('924101960000')
  storage.set('saved_password', 'password')
  storage.set('session_recovery_token', 'expired-recovery-token')
  const calls = []
  networkHandler = (options) => {
    calls.push(options.path)
    if (options.path === '/api/resume-session') {
      options.success({
        statusCode: 401,
        data: {
          success: false,
          code: 'SESSION_RECOVERY_INVALID',
          message: '恢复凭证失效'
        }
      })
      return
    }
    assert.strictEqual(options.path, '/api/login-webvpn')
    options.success({
      statusCode: 200,
      data: {
        success: true,
        token: 'password-token',
        student_name: '密码用户',
        session_recovery_token: 'new-recovery-token'
      }
    })
  }
  const token = await api.autoRelogin({ force: true })
  assert.deepStrictEqual(calls, ['/api/resume-session', '/api/login-webvpn'])
  assert.strictEqual(token, 'password-token')
  assert.strictEqual(storage.get('session_recovery_token'), 'new-recovery-token')
}

async function testLogoutRevokesAndClearsRecoveryToken() {
  reset()
  storage.setStudentId('924101960000')
  storage.set('saved_password', 'password')
  storage.set('token', 'active-token')
  storage.set('session_recovery_token', 'recovery-token')
  networkHandler = (options) => {
    assert.strictEqual(options.path, '/api/logout')
    assert.strictEqual(options.data.student_id, '924101960000')
    assert.strictEqual(options.data.recovery_token, 'recovery-token')
    options.success({
      statusCode: 200,
      data: { success: true, recovery_revoked: true }
    })
  }
  await api.logout()
  assert.strictEqual(storage.get('token', ''), '')
  assert.strictEqual(storage.get('session_recovery_token', ''), '')
  assert.strictEqual(storage.get('saved_password'), 'password')
  assert.strictEqual(storage.get('manual_logout'), true)
}

;(async () => {
  await testQrSavesRecoveryToken()
  await testRecoveryTokenRestoresWithoutPassword()
  await testRecoveryFailureFallsBackToPassword()
  await testLogoutRevokesAndClearsRecoveryToken()
  console.log('Session recovery token test passed [OK]')
})().catch((error) => {
  console.error(error && error.stack || error)
  process.exit(1)
})
