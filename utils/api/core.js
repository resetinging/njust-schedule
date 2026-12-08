/**
 * API ???: ?????? + 401 ????
 */
/**
 * API 封装 — 所有后端接口调用
 * 统一错误处理
 */

const config = require('../config')
const storage = require('../storage')

// 登录 token 存储键（多用户：请求携带 X-Auth-Token 标识会话）
const TOKEN_KEY = 'token'

// ============================================================
// 底层请求封装
// ============================================================

// 相同 GET 在途请求复用: 页面启动、预取与状态轮询经常同时命中同一接口。
const _inflightGets = Object.create(null)

function defaultErrorCode(statusCode) {
  if (statusCode === 400) return 'INVALID_REQUEST'
  if (statusCode === 401) return 'UNAUTHORIZED'
  if (statusCode === 403) return 'FORBIDDEN'
  if (statusCode === 404) return 'NOT_FOUND'
  if (statusCode === 409) return 'CONFLICT'
  if (statusCode === 413) return 'PAYLOAD_TOO_LARGE'
  if (statusCode === 429) return 'RATE_LIMITED'
  if (statusCode === 502) return 'UPSTREAM_ERROR'
  if (statusCode === 503) return 'SERVICE_UNAVAILABLE'
  if (statusCode === 504) return 'UPSTREAM_TIMEOUT'
  if (statusCode >= 500) return 'INTERNAL_ERROR'
  return statusCode ? 'REQUEST_FAILED' : 'NETWORK_ERROR'
}

function logApiError(method, path, error) {
  const entry = {
    method,
    path,
    status: error.status_code || 0,
    code: error.code || '',
    rid: error.rid || '',
    retryable: !!error.retryable,
    message: error.message || ''
  }
  if (error.status_code >= 500 || error.code === 'NETWORK_ERROR' ||
      error.code === 'REQUEST_TIMEOUT') {
    console.error('[api-error]', entry)
  } else if (error.code !== 'OFFLINE_CACHE') {
    console.warn('[api-error]', entry)
  }
}

function normalizeError(method, path, statusCode, payload, fallbackCode) {
  const data = payload && typeof payload === 'object' ? payload : {}
  const code = data.code || fallbackCode || defaultErrorCode(statusCode)
  const retryable = typeof data.retryable === 'boolean'
    ? data.retryable
    : (statusCode >= 500 || statusCode === 429 || code === 'NETWORK_ERROR' || code === 'REQUEST_TIMEOUT')
  let message = data.message || (statusCode ? ('服务器错误 ' + statusCode) : '网络请求失败，请稍后重试')
  if (data.rid && statusCode >= 500 && message.indexOf(data.rid) < 0) {
    message += '（请求编号 ' + data.rid + '）'
  }
  const error = Object.assign({}, data, {
    success: false,
    status_code: statusCode || 0,
    code,
    message,
    retryable,
    rid: data.rid || ''
  })
  logApiError(method, path, error)
  return error
}

function normalizeSuccess(method, path, payload) {
  if (payload && payload.success === false) {
    return normalizeError(method, path, 200, payload, payload.code)
  }
  return payload
}

function _getRequestKey(path, data, token) {
  let body = ''
  try { body = JSON.stringify(data || {}) } catch (e) { body = String(data || '') }
  return [token || '', path || '', body].join('|')
}

/**
 * 发起 HTTP 请求（通过云托管内网，免域名白名单）
 * 401 自动重登: 非登录接口收到 401 时, 若本地记住了学号密码,
 * 自动重登一次并重试原请求; 重登失败才清理登录态并提示。
 * @param {string} method - GET | POST
 * @param {string} path - API 路径 (如 '/api/get-captcha')
 * @param {object} data - 请求参数
 * @param {object} opts - 可选 { timeout: 毫秒 }
 * @returns {Promise<object>} { success, data, message }
 */
function request(method, path, data = {}, opts) {
  if (method !== 'GET') return _request(method, path, data, opts)
  const key = _getRequestKey(path, data, storage.get(TOKEN_KEY, ''))
  if (_inflightGets[key]) return _inflightGets[key]
  const promise = _request(method, path, data, opts)
  _inflightGets[key] = promise
  const clear = () => {
    if (_inflightGets[key] === promise) delete _inflightGets[key]
  }
  promise.then(clear, clear)
  return promise
}

function _request(method, path, data = {}, opts) {
  const timeout = (opts && opts.timeout) || config.REQUEST_TIMEOUT
  // 登录/验证码/登出接口不触发 401 自动重登(登出 401 时重登会白跑一轮 OCR)
  const isLoginPath = /\/api\/(login|resume-session|logout|sso-qr|get-webvpn-captcha|get-captcha)/.test(path)
  let attempt = 0   // 401 自动重登只尝试一次, 避免循环

  // 离线模式: 会话失效后保留本地缓存只读展示, 不再打网络(登录类接口除外);
  // 用户手动刷新(opts.force)时跳过节流, 直接重试网络 → 触发 401 自动重登
  if (!isLoginPath && storage.isOffline() && !(opts && opts.force)) {
    return Promise.resolve({
      success: false, offline: true, code: 'OFFLINE_CACHE', retryable: true,
      status_code: 0, rid: '', message: '离线模式：显示本地缓存'
    })
  }

  const handleFail = (statusCode, payload) => {
    // 会话失效且非登录接口: 尝试自动重登(记住密码), 成功则重试
    if (statusCode === 401 && !isLoginPath && attempt === 0) {
      attempt = 1
      return autoRelogin().then((newToken) => {
        if (newToken) return send(newToken)
        clearSessionAndToast()
        return normalizeError(method, path, 401, payload, 'UNAUTHORIZED')
      })
    }
    if (statusCode === 401 && !isLoginPath) clearSessionAndToast()
    return normalizeError(method, path, statusCode, payload)
  }

  const send = (token) => {
    const header = Object.assign(
      { 'Content-Type': 'application/json' },
      (opts && opts.headers) || {}
    )
    if (token) header['X-Auth-Token'] = token

    // 本地联调: 直连本机 Flask(需开发者工具勾选「不校验合法域名」)
    if (config.USE_LOCAL) {
      return new Promise((resolve) => {
        wx.request({
          url: config.LOCAL_BASE + path,
          method,
          header,
          data,
          timeout,
          success(res) {
            if (res.statusCode === 200) resolve(normalizeSuccess(method, path, res.data))
            else resolve(handleFail(res.statusCode, res.data))
          },
          fail(err) {
            const timeout = /timeout/i.test(String(err && err.errMsg || ''))
            resolve(normalizeError(method, path, 0, {
              code: timeout ? 'REQUEST_TIMEOUT' : 'NETWORK_ERROR',
              message: timeout ? '请求超时，请稍后重试' : '网络请求失败，请稍后重试'
            }))
          }
        })
      })
    }

    return new Promise((resolve) => {
      // 服务名通过 X-WX-SERVICE header 传递（官方兼容写法）；
      // config 仅放 env，避免部分基础库版本不支持 config.service 导致
      // 请求丢失服务名 → 网关 INVALID_PATH。
      wx.cloud.callContainer({
        config: { env: config.CLOUD_ENV },
        path,
        method,
        header: Object.assign({ 'X-WX-SERVICE': config.CLOUD_SERVICE }, header),
        data,
        timeout,
        success(res) {
          if (res.statusCode === 200) resolve(normalizeSuccess(method, path, res.data))
          else resolve(handleFail(res.statusCode, res.data))
        },
        fail(err) {
          const timeout = /timeout/i.test(String(err && err.errMsg || ''))
          resolve(normalizeError(method, path, 0, {
            code: timeout ? 'REQUEST_TIMEOUT' : 'NETWORK_ERROR',
            message: timeout ? '请求超时，请稍后重试' : '网络请求失败，请稍后重试'
          }))
        }
      })
    })
  }

  return send(storage.get(TOKEN_KEY, ''))
}

// 会话失效时自动重登（记住密码的防并发重入）
let _autoReloginPromise = null
// 自动重登冷却: 智慧理工侧短时间内频繁登录会触发风控冻结, 失败后先冷静一段时间
const RELOGIN_COOLDOWN_MS = 5 * 60 * 1000
const RELOGIN_ATTEMPT_WINDOW_MS = 30 * 1000
const SESSION_RECOVERY_KEY = 'session_recovery_token'
const RECOVERY_INVALID_CODES = {
  SESSION_RECOVERY_INVALID: true,
  SESSION_RECOVERY_UNAVAILABLE: true,
  JWC_SESSION_EXPIRED: true,
  JWC_LOGIN_FAILED: true
}

function persistAuthPayload(res) {
  if (!res || !res.success || !res.token) return null
  storage.remove('relogin_fail_ts')
  storage.setOffline(false)
  storage.set(TOKEN_KEY, res.token)
  storage.setRole(res.role || 'student')
  if (res.capabilities) storage.set('partner_capabilities', JSON.stringify(res.capabilities))
  if (res.credential_delete_token) {
    storage.set('credential_delete_token', res.credential_delete_token)
  }
  if (res.student_name) storage.setStudentName(res.student_name)
  if (res.semester) storage.setSemester(res.semester)
  if (res.account_type) storage.set('account_type', res.account_type)
  if (res.session_recovery_token) {
    storage.set(SESSION_RECOVERY_KEY, res.session_recovery_token)
  }
  return res.token
}

function resumeWithToken(sid, token) {
  return request('POST', '/api/resume-session', {
    student_id: sid,
    recovery_token: token
  }).then((res) => {
    if (res && res.success && res.token) return persistAuthPayload(res)
    if (res && RECOVERY_INVALID_CODES[res.code]) {
      storage.remove(SESSION_RECOVERY_KEY)
    }
    return null
  }).catch(() => null)
}

function loginWithSavedPassword(sid, password) {
  if (!password) return Promise.resolve(null)
  return request('POST', '/api/login-webvpn', {
    student_id: sid,
    password,
    remember: true
  }).then(persistAuthPayload).catch(() => null)
}

/**
 * 自动恢复服务端会话: 设备恢复令牌优先, 本机保存密码兜底。
 * @returns {Promise<string|null>} 新 token 或 null(无可用凭证/恢复失败)
 */

function autoRelogin(options) {
  const sid = storage.getStudentId()
  const pwd = storage.get('saved_password', '')
  const recoveryToken = storage.get(SESSION_RECOVERY_KEY, '')
  if (!sid || (!pwd && !recoveryToken)) return Promise.resolve(null)
  if (_autoReloginPromise) return _autoReloginPromise
  const force = !!(options && options.force)
  const lastFail = parseInt(storage.get('relogin_fail_ts', '0'), 10) || 0
  if (!force && lastFail && Date.now() - lastFail < RELOGIN_COOLDOWN_MS) {
    return Promise.resolve(null)
  }
  const lastAttempt = parseInt(storage.get('relogin_attempt_ts', '0'), 10) || 0
  if (!force && lastAttempt && Date.now() - lastAttempt < RELOGIN_ATTEMPT_WINDOW_MS) {
    return Promise.resolve(null)
  }
  storage.set('relogin_attempt_ts', String(Date.now()))
  const recoveryAttempt = recoveryToken
    ? resumeWithToken(sid, recoveryToken).then((token) => {
      if (token || !pwd) return token
      return loginWithSavedPassword(sid, pwd)
    })
    : loginWithSavedPassword(sid, pwd)
  _autoReloginPromise = recoveryAttempt.then((token) => {
    _autoReloginPromise = null
    if (token) return token
    storage.set('relogin_fail_ts', String(Date.now()))
    return null
  }).catch(() => {
    _autoReloginPromise = null
    storage.set('relogin_fail_ts', String(Date.now()))
    return null
  })
  return _autoReloginPromise
}

/** 清理本地登录态并提示（自动重登失败后的兜底） */

function clearSessionAndToast() {
  if (storage.get(TOKEN_KEY, '')) {
    // 只失效登录凭证, 保留本地缓存数据 → 切离线模式继续展示已保存数据
    storage.remove(TOKEN_KEY)
    // 保留密码和设备恢复令牌: 服务端会话失效后仍可在后续请求或启动时自动恢复。
    storage.setOffline(true)
    wx.showToast({
      title: '登录已过期，已切换离线模式(显示本地缓存)',
      icon: 'none', duration: 2500
    })
  }
}

// ============================================================
// 认证接口
// ============================================================

/** 获取验证码图片 (base64) */

module.exports = { TOKEN_KEY, request, autoRelogin, clearSessionAndToast }
