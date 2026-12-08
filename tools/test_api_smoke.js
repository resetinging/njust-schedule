/**
 * API 模块冒烟 — 用 wx 桩件跑通登录/退出等关键路径,
 * 防止 utils/api.js 拆分后再次出现"遗漏依赖(ReferenceError)"类问题。
 *
 * 用法: node tools/test_api_smoke.js [仓库根目录]
 */
const assert = require('assert')
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(process.argv[2] || path.join(__dirname, '..'))
const store = new Map()
let lastHeaders = {}
let lastRequest = null

global.wx = {
  getStorageSync: (k) => (store.has(k) ? store.get(k) : ''),
  setStorageSync: (k, v) => { store.set(k, v) },
  removeStorageSync: (k) => { store.delete(k) },
  getStorageInfoSync: () => ({ keys: Array.from(store.keys()) }),
  showToast: () => {},
  hideLoading: () => {},
  showLoading: () => {},
  showModal: (o) => { if (o && o.success) o.success({ confirm: false }) },
  getWindowInfo: () => ({ windowWidth: 375, windowHeight: 667, safeArea: { bottom: 667 } }),
  // USE_LOCAL=true(本地/素材服务器联调)时请求走 wx.request, 这里同样给桩,
  // 让冒烟测试不依赖当前的路由开关
  request: (o) => { lastRequest = o; lastHeaders = o.header || {}; o.success({
    statusCode: 200,
    data: { success: true, token: 'tok-1', student_id: '10001', student_name: '测试',
            semester: '2026-2027-1', credential_delete_token: 'del-1' }
  }) },
  cloud: {
    callContainer: (o) => { lastRequest = o; lastHeaders = o.header || {}; o.success({
      statusCode: 200,
      data: { success: true, token: 'tok-1', student_id: '10001', student_name: '测试',
              semester: '2026-2027-1', credential_delete_token: 'del-1' }
    }) }
  }
}

let pass = 0
const failures = []
async function check(name, fn) {
  try {
    await fn()
    pass++
    console.log('  ✓ ' + name)
  } catch (e) {
    failures.push(name)
    console.log('  ✗ ' + name + '  → ' + e.message)
  }
}

;(async () => {
  const api = require(path.join(ROOT, 'utils', 'api'))

  await check('导出 78 个接口(含导师目录、共享课表、复习资料、课表自定义、开屏广告与使用统计)', () => {
    assert.strictEqual(Object.keys(api).length, 78, Object.keys(api).join(','))
    assert.strictEqual(typeof api.testConnection, 'function')
    assert.strictEqual(typeof api.searchAuditCourses, 'function')
    assert.strictEqual(typeof api.listAuditOptions, 'function')
    assert.strictEqual(typeof api.getScheduleLookup, 'function')
    assert.strictEqual(typeof api.getMentorMeta, 'function')
    assert.strictEqual(typeof api.searchMentors, 'function')
    assert.strictEqual(typeof api.getSplash, 'function')
    assert.strictEqual(typeof api.getSplashImageUrl, 'function')
    assert.strictEqual(typeof api.listAuditFavorites, 'function')
    assert.strictEqual(typeof api.saveAuditFavorite, 'function')
    assert.strictEqual(typeof api.deleteAuditFavorite, 'function')
    assert.strictEqual(typeof api.getSyncVersions, 'function')
    assert.strictEqual(typeof api.getContentBoard, 'function')
    assert.strictEqual(typeof api.getGeneralEducationCourses, 'function')
    assert.strictEqual(typeof api.getGeneralEducationSyllabus, 'function')
    assert.strictEqual(typeof api.getCourseCategories, 'function')
    assert.strictEqual(typeof api.getClassroomBuildings, 'function')
    assert.strictEqual(typeof api.getClassroomSchedule, 'function')
    assert.strictEqual(typeof api.getScheduleCustomizations, 'function')
    assert.strictEqual(typeof api.saveScheduleCustomizations, 'function')
    assert.strictEqual(typeof api.listCampusMaterials, 'function')
    assert.strictEqual(typeof api.getCampusMaterialMeta, 'function')
    assert.strictEqual(typeof api.getCampusMaterial, 'function')
    assert.strictEqual(typeof api.searchLibraryBooks, 'function')
    assert.strictEqual(typeof api.getLibraryBookItems, 'function')
  })
  await check('loginWebvpn 成功路径(存 token/学号/授权密码)', async () => {
    const res = await api.loginWebvpn('10001', 'pwd', true)
    assert.ok(res && res.success, '应返回 success')
    assert.strictEqual(store.get('token'), 'tok-1')
    assert.strictEqual(store.get('student_id'), '10001')
    assert.strictEqual(store.get('credential_delete_token'), 'del-1')
    assert.strictEqual(store.get('saved_password'), 'pwd')
  })
  await check('loginWebvpn 默认保存本地密码(旧参数被忽略)', async () => {
    await api.loginWebvpn('10001', 'pwd', false)
    assert.strictEqual(store.get('saved_password'), 'pwd', 'saved_password 应默认保存')
  })
  await check('logout 清理登录态但保留本地密码', async () => {
    await api.logout()
    assert.ok(!store.get('token'), 'token 应被清除')
    assert.ok(!store.get('credential_delete_token'), '删除 token 应被清除')
    assert.strictEqual(store.get('saved_password'), 'pwd', '退出登录应保留本地密码')
  })
  await check('deleteCredential 携带独立删除 token', async () => {
    store.set('credential_delete_token', 'del-2')
    await api.deleteCredential()
    assert.strictEqual(lastHeaders['X-Credential-Delete-Token'], 'del-2')
  })
  await check('教务直连/第二步登录接口已移除, 智慧理工一步登录可用', async () => {
    assert.strictEqual(typeof api.login, 'undefined', 'login 应已移除')
    assert.strictEqual(typeof api.loginAuto, 'undefined', 'loginAuto 应已移除')
    assert.strictEqual(typeof api.getCaptcha, 'undefined', 'getCaptcha 应已移除')
    assert.strictEqual(typeof api.getWebvpnCaptcha, 'undefined', 'getWebvpnCaptcha 应已移除')
    assert.strictEqual(typeof api.loginWebvpnManual, 'undefined', 'loginWebvpnManual 应已移除')
    await api.loginWebvpn('10001', 'pwd')
  })

  // ── 离线模式: 登录失效后保留本地缓存继续展示 ──
  const storage = require(path.join(ROOT, 'utils', 'storage'))
  // 请求走 wx.request(USE_LOCAL) 还是 callContainer(云端) 取决于路由开关,
  // 因此每次都要同时替换两个桩, 让离线模式相关断言与开关无关
  const stubBoth = (fn) => { global.wx.request = fn; global.wx.cloud.callContainer = fn }

  await check('401 过期: 保留本地缓存并切离线模式', async () => {
    storage.setStudentId('10001')
    storage.set('token', 'tok-old')
    storage.setCached('cached_courses_demo', [{ name: '缓存课程' }])
    stubBoth((o) => o.success({
      statusCode: 401, data: { success: false, message: '尚未登录' }
    }))
    const r = await api.getCourses('demo')
    assert.ok(r && r.success === false, '应返回失败')
    assert.ok(storage.isOffline(), '应切到离线模式')
    assert.ok((storage.getCached('cached_courses_demo') || []).length === 1, '缓存数据必须保留')
    assert.ok(storage.isLoggedIn(), '学号保留(用于离线展示)')
  })
  await check('离线模式: 非登录接口短路(不打网络)', async () => {
    let called = 0
    stubBoth(() => { called++; return null })
    const r = await api.getExams('demo')
    assert.ok(r && r.offline === true, '应返回 offline 标记')
    assert.strictEqual(called, 0, '离线模式不应发起请求')
  })
  await check('离线模式: 启动状态校验 force 可触发恢复', async () => {
    storage.setOffline(true)
    let called = 0
    stubBoth((o) => {
      called++
      o.success({ statusCode: 200, data: { success: true, logged_in: true } })
    })
    const r = await api.getStatus({ force: true })
    assert.ok(r && r.success && r.logged_in === true)
    assert.strictEqual(called, 1, '状态校验必须绕过离线短路')
    storage.setOffline(false)
  })
  await check('离线模式: 登录接口仍可请求(可重新登录)', async () => {
    let called = 0
    stubBoth((o) => {
      called++
      return o.success({ statusCode: 200, data: { success: true, token: 'tok-new' } })
    })
    await api.loginWebvpn('10001', 'pwd')
    assert.strictEqual(called, 1, '登录类接口应正常请求')
  })
  await check('离线模式: 主动刷新可请求并触发重登', async () => {
    let called = 0
    stubBoth((o) => {
      called++
      return o.success({ statusCode: 200, data: { success: true } })
    })
    await api.refreshGrades()
    await api.refreshExams()
    assert.strictEqual(called, 2, '成绩和考试主动刷新都应绕过离线短路')
  })
  await check('相同 GET 在途请求复用一次网络调用', async () => {
    storage.setOffline(false)
    storage.set('token', 'tok-dedupe')
    let called = 0
    stubBoth((o) => {
      called++
      setTimeout(() => o.success({
        statusCode: 200,
        data: { success: true, logged_in: true, first_week_date: '2026-08-24' }
      }), 10)
    })
    const [a, b] = await Promise.all([api.getStatus(), api.getStatus()])
    assert.ok(a && b && a.success && b.success)
    assert.strictEqual(called, 1, '并发相同 GET 应共用同一个 Promise')
  })
  await check('轻量同步状态接口可调用', async () => {
    stubBoth((o) => o.success({
      statusCode: 200,
      data: { success: true, data_refresh: { state: 'running' } }
    }))
    const r = await api.getDataRefreshStatus()
    assert.strictEqual(r.data_refresh.state, 'running')
  })
  await check('校历请求过滤缓存占位学期', async () => {
    storage.setOffline(false)
    storage.set('token', 'tok-semester')
    const requests = []
    stubBoth((o) => {
      requests.push(o)
      o.success({ statusCode: 200, data: { success: true } })
    })
    await api.getCalendar('default')
    await api.refreshCalendar('undefined')
    assert.strictEqual(requests.length, 2)
    assert.ok(!Object.prototype.hasOwnProperty.call(requests[0].data || {}, 'semester'))
    assert.ok(!Object.prototype.hasOwnProperty.call(requests[1].data || {}, 'semester'))
  })
  await check('课表页区分缓存学期与真实请求学期', () => {
    const source = fs.readFileSync(
      path.join(ROOT, 'components', 'schedule-view', 'index.js'),
      'utf8'
    )
    assert.ok(source.includes("const semester = this.data.semester || storage.getSemester() || ''"))
    assert.ok(source.includes("const cacheSemester = semester || 'default'"))
    assert.ok(source.includes('this._syncFirstWeekFromCalendar(semester'))
    assert.ok(!source.includes('this._syncFirstWeekFromCalendar(sem,'))
  })
  await check('自动重登成功后退出离线模式', async () => {
    storage.setStudentId('10001')
    storage.set('saved_password', 'pwd')
    storage.setOffline(true)
    storage.remove('token')
    storage.remove('relogin_fail_ts')
    storage.remove('relogin_attempt_ts')
    stubBoth((o) => o.success({
      statusCode: 200,
      data: { success: true, token: 'tok-relogin', semester: '2026-2027-1' }
    }))
    const token = await api.autoRelogin()
    assert.strictEqual(token, 'tok-relogin')
    assert.strictEqual(storage.get('token'), 'tok-relogin')
    assert.strictEqual(storage.isOffline(), false)
  })
  await check('自动重登短时间重复尝试被冷却', async () => {
    storage.setOffline(true)
    storage.remove('token')
    storage.remove('relogin_fail_ts')
    storage.remove('relogin_attempt_ts')
    let called = 0
    stubBoth((o) => {
      called++
      setTimeout(() => o.success({
        statusCode: 200,
        data: { success: true, token: 'tok-once' }
      }), 10)
    })
    const [a, b] = await Promise.all([api.autoRelogin(), api.autoRelogin()])
    assert.strictEqual(a, 'tok-once')
    assert.strictEqual(b, 'tok-once')
    assert.strictEqual(called, 1)
    storage.setOffline(false)
  })
  await check('测试连接绕过离线短路并返回 ok 状态', async () => {
    storage.setOffline(true)
    let called = 0
    stubBoth((o) => {
      called++
      o.success({ statusCode: 200, data: { ok: true, message: '' } })
    })
    const r = await api.testConnection()
    assert.ok(r && r.ok === true)
    assert.strictEqual(called, 1)
    storage.setOffline(false)
  })
  await check('课表自定义冲突保留 409 版本数据供前端刷新', async () => {
    storage.setOffline(false)
    storage.set('token', 'tok-conflict')
    stubBoth((o) => o.success({
      statusCode: 409,
      data: {
        success: false, message: '已被其他设备修改', version: 7,
        custom_courses: [], overrides: {}
      }
    }))
    const r = await api.saveScheduleCustomizations({ base_version: 6, semester: '2026-2027-1' })
    assert.strictEqual(r.success, false)
    assert.strictEqual(r.status_code, 409)
    assert.strictEqual(r.code, 'CONFLICT')
    assert.strictEqual(r.retryable, false)
    assert.strictEqual(r.version, 7)
  })
  await check('5xx 错误保留错误码和请求编号', async () => {
    storage.setOffline(false)
    storage.set('token', 'tok-error')
    stubBoth((o) => o.success({
      statusCode: 502,
      data: {
        success: false, code: 'JWC_BAD_RESPONSE',
        message: '教务返回内容异常', retryable: true, rid: 'rid-502'
      }
    }))
    const r = await api.getCourses()
    assert.strictEqual(r.success, false)
    assert.strictEqual(r.code, 'JWC_BAD_RESPONSE')
    assert.strictEqual(r.retryable, true)
    assert.strictEqual(r.rid, 'rid-502')
    assert.ok(r.message.includes('rid-502'))
  })

  console.log('\n' + '='.repeat(52))
  console.log('通过 ' + pass + ' / ' + (pass + failures.length))
  if (failures.length) console.log('失败: ' + failures.join(' | '))
  console.log('='.repeat(52))
  process.exit(failures.length ? 1 : 0)
})()
