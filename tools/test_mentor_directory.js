const assert = require('assert')
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
let copiedValue = ''
global.wx = {
  getWindowInfo: () => ({ statusBarHeight: 20, windowWidth: 390 }),
  getMenuButtonBoundingClientRect: () => ({ top: 24, height: 32, left: 300 }),
  getStorageSync: () => '',
  setStorageSync: () => {},
  removeStorageSync: () => {},
  getStorageInfoSync: () => ({ keys: [] }),
  setClipboardData: options => {
    copiedValue = options.data
    if (options.success) options.success()
  }
}

let componentConfig = null
global.Component = config => { componentConfig = config }

const api = require(path.join(ROOT, 'utils', 'api'))
const calls = []
api.getMentorMeta = () => Promise.resolve({
  success: true,
  total: 3981,
  mentor_count: 1361,
  updated_at: 1765202400,
  stale: false,
  departments: [
    { value: '计算机科学与工程学院（人工智能学院、软件学院）', count: 200 },
    { value: '机械工程学院', count: 180 }
  ],
  careers: [
    { value: '教授', count: 500 },
    { value: '副教授', count: 600 }
  ],
  career_groups: [
    { value: '正高级', count: 500 },
    { value: '副高级', count: 700 },
    { value: '中级', count: 100 },
    { value: '初级及其他', count: 20 }
  ]
})
api.searchMentors = params => {
  calls.push(params)
  const secondPage = Number(params.page) === 2
  return Promise.resolve({
    success: true,
    total: 4,
    has_more: !secondPage,
    stale: false,
    updated_at: 1765202400,
    teachers: [{
      teacher_key: secondPage ? '2:2' : '1:1',
      name: secondPage ? '李四' : '张三',
      department: params.department || '计算机科学与工程学院（人工智能学院、软件学院）',
      career: params.career_group === '正高级' ? '教授' : (params.career_group === '副高级' ? '副教授' : '教授'),
      post: '院长',
      mentor_type: params.mentor_type || '博士生导师',
      phone: '025-12345678',
      email: 'teacher@njust.edu.cn',
      homepage: 'https://teacher.njust.edu.cn/example/list.htm'
    }]
  })
}

require(path.join(ROOT, 'components', 'mentor-directory-view', 'index.js'))
assert(componentConfig && componentConfig.methods, '未加载导师查询组件')

function makeInstance() {
  const data = JSON.parse(JSON.stringify(componentConfig.data))
  return Object.assign({}, componentConfig.methods, {
    data,
    setData(patch, callback) {
      Object.assign(this.data, patch || {})
      if (typeof callback === 'function') callback()
    }
  })
}

;(async () => {
  const view = makeInstance()
  await view._loadMeta()
  assert.strictEqual(view.data.metaTotal, 3981)
  assert.strictEqual(view.data.departmentOptions.length, 3)

  await view._commitAndSearch()
  assert.strictEqual(calls[0].mentor_only, 1)
  assert.strictEqual(calls[0].mentor_type, '')
  assert.strictEqual(view.data.records.length, 1)
  assert.strictEqual(view.data.records[0].name, '张三')
  const firstKey = view.data.records[0].key
  view.onToggleTeacher({ currentTarget: { dataset: { key: firstKey } } })
  assert.strictEqual(view.data.expandedKey, firstKey)
  view.onToggleTeacher({ currentTarget: { dataset: { key: firstKey } } })
  assert.strictEqual(view.data.expandedKey, '')

  view.setData({ activeTab: 1 })
  view.onDepartmentChange({ detail: { value: '1' } })
  await new Promise(resolve => setImmediate(resolve))
  view.onCareerGroupChange({ detail: { value: '2' } })
  await new Promise(resolve => setImmediate(resolve))
  assert.strictEqual(calls[calls.length - 1].mentor_type, '博士生导师')
  assert.strictEqual(calls[calls.length - 1].department, '计算机科学与工程学院（人工智能学院、软件学院）')
  assert.strictEqual(calls[calls.length - 1].career_group, '副高级')

  view.setData({ activeTab: 3 })
  await view._commitAndSearch()
  assert.strictEqual(calls[calls.length - 1].mentor_only, 0)

  view.setData({ page: 1, hasMore: true })
  view._committedQuery = { keyword: '', department: '', career_group: '', mentor_only: 1, mentor_type: '' }
  await view._fetchPage(2, view._committedQuery, false)
  assert.strictEqual(view.data.records.length, 2)

  view.onCopyContact({
    currentTarget: { dataset: { value: 'teacher@njust.edu.cn', type: 'email', key: '1:1:0' } }
  })
  assert.strictEqual(copiedValue, 'teacher@njust.edu.cn')
  assert.strictEqual(view.data.copiedKey, '1:1:0:email')

  const mainWxml = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.wxml'), 'utf8')
  const mainJson = JSON.parse(fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.json'), 'utf8'))
  assert.ok(mainWxml.includes('data-page="mentors"'))
  assert.ok(mainWxml.includes('toolPage === \'mentors\''))
  assert.ok(mainJson.usingComponents['mentor-directory-view'])
  const mentorWxml = fs.readFileSync(path.join(ROOT, 'components', 'mentor-directory-view', 'index.wxml'), 'utf8')
  const mentorWxss = fs.readFileSync(path.join(ROOT, 'components', 'mentor-directory-view', 'index.wxss'), 'utf8')
  assert.ok(mentorWxml.includes('bindtap="onToggleTeacher"'))
  assert.ok(mentorWxml.includes('expandedKey === item.key'))
  assert.ok(mentorWxml.includes('catchtap="onCopyContact"'))
  assert.ok(mentorWxml.includes('padding-right:{{embedded ? 0 : navRight}}px'),
    '内嵌导师目录不预留微信胶囊宽度，刷新键应贴近右侧')
  assert.ok(/\.nav-refresh\s*\{[^}]*width:\s*88rpx[^}]*height:\s*88rpx/s.test(mentorWxss),
    '导师目录刷新键应与返回键同为 88rpx 高度')

  console.log('Mentor directory test passed [OK]')
})().catch(error => {
  console.error(error && error.stack || error)
  process.exit(1)
})
