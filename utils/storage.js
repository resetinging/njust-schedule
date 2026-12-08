/**
 * 本地存储封装 — 用户信息、数据缓存
 */

const STORAGE_KEYS = {
  STUDENT_ID: 'student_id',
  STUDENT_NAME: 'student_name',
  SEMESTER: 'semester',
  TOKEN: 'token',           // 后端登录 token（多用户会话标识）
  SESSION_RECOVERY: 'session_recovery_token', // 设备恢复令牌（原始值仅保存在本机）
  CREDENTIAL_DELETE_TOKEN: 'credential_delete_token', // 仅用于删除服务端保存的密码
  RELOGIN_FAIL_TS: 'relogin_fail_ts',
  RELOGIN_ATTEMPT_TS: 'relogin_attempt_ts',
  SAVED_PASSWORD: 'saved_password',   // 本机保存的密码(退出登录后仍保留用于回填)
  COURSES: 'cached_courses',
  EXAMS: 'cached_exams',
  EVALUATIONS: 'cached_evaluations',
  GRADES: 'cached_grades',
  CET_SCORES: 'cached_cet_scores',
  CACHE_TIME: 'cache_timestamps',
  OFFLINE: 'offline_mode',  // 会话失效但保留本地缓存只读展示
  MANUAL_LOGOUT: 'manual_logout', // 手动退出后禁止测试连接自动登录
  ROLE: 'account_role',
  PARTNER_CAPABILITIES: 'partner_capabilities'
}

/** 获取存储值 */
function get(key, defaultValue = null) {
  try {
    const v = wx.getStorageSync(key)
    return v !== '' && v !== undefined ? v : defaultValue
  } catch (e) {
    return defaultValue
  }
}

/** 设置存储值 */
function set(key, value) {
  try {
    wx.setStorageSync(key, value)
  } catch (e) {
    console.error('存储写入失败:', key, e)
  }
}

/** 删除存储值 */
function remove(key) {
  try {
    wx.removeStorageSync(key)
  } catch (e) {
    console.error('存储删除失败:', key, e)
  }
}

// ============================================================
// 用户信息
// ============================================================

function getStudentId() { return get(STORAGE_KEYS.STUDENT_ID, '') }
function setStudentId(id) { set(STORAGE_KEYS.STUDENT_ID, id) }
function getStudentName() { return get(STORAGE_KEYS.STUDENT_NAME, '') }
function setStudentName(n) { set(STORAGE_KEYS.STUDENT_NAME, n) }
function getSemester() { return get(STORAGE_KEYS.SEMESTER, '') }
function setSemester(s) { set(STORAGE_KEYS.SEMESTER, s) }
function isLoggedIn() { return !!getStudentId() }
function getRole() { return get(STORAGE_KEYS.ROLE, 'student') || 'student' }
function setRole(value) {
  const role = String(value || '').toLowerCase() === 'partner' ? 'partner' : 'student'
  set(STORAGE_KEYS.ROLE, role)
}
function isPartner() { return getRole() === 'partner' }
/** 离线模式: 登录失效后仍展示本地缓存(不打网络, 登录接口除外) */
function isOffline() { return !!get(STORAGE_KEYS.OFFLINE, false) }
function setOffline(v) { set(STORAGE_KEYS.OFFLINE, !!v) }
function hasSession() { return !!getStudentId() && !!get(STORAGE_KEYS.TOKEN, '') && !isOffline() }

// ============================================================
// 数据缓存
// ============================================================

function getCached(key) {
  try {
    const raw = get(key, '')
    return raw ? JSON.parse(raw) : null
  } catch (e) {
    return null
  }
}

function setCached(key, data) {
  set(key, JSON.stringify(data))
  // 记录缓存时间
  const timestamps = get(STORAGE_KEYS.CACHE_TIME, {})
  timestamps[key] = Date.now()
  set(STORAGE_KEYS.CACHE_TIME, timestamps)
}

function getCacheAge(key) {
  const timestamps = get(STORAGE_KEYS.CACHE_TIME, {})
  const ts = timestamps[key] || 0
  return Date.now() - ts
}

// ============================================================
// 清除所有数据
// ============================================================

function clearAll() {
  Object.values(STORAGE_KEYS).forEach(k => remove(k))
  // 学期后缀缓存键(换号登录/退出时必须清除, 防止上一用户数据串号):
  // cached_courses_<学期>/cached_exams_<学期>/cached_status_<sid>_<学期>
  // 及 semester_list/cached_gallery_meta
  try {
    const info = wx.getStorageInfoSync()
    info.keys.forEach(k => {
      const key = String(k)
      if (key.indexOf('cached_courses_') === 0 ||
          key.indexOf('cached_exams_') === 0 ||
          key.indexOf('cached_status_') === 0 ||
          key.indexOf('schedule_customizations_') === 0 ||
          key.indexOf('cached_audit_options_') === 0 ||
          key.indexOf('audit_favorites_') === 0 ||
          key.indexOf('audit_recent_') === 0 ||
          key.indexOf('cached_sync_versions_') === 0 ||
          key === 'semester_list' || key === 'cached_gallery_meta' ||
          key === 'cached_course_categories') {
        remove(key)
      }
    })
  } catch (e) {
    // 忽略
  }
}

module.exports = {
  get, set, remove,
  isLoggedIn,
  getRole, setRole, isPartner,
  getStudentId, setStudentId, getStudentName, setStudentName,
  getSemester, setSemester,
  isOffline, setOffline,
  hasSession,
  getCached, setCached, getCacheAge,
  clearAll
}
