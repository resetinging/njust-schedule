const assert = require('assert')
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
const values = new Map([
  ['student_id', '924101960123'],
  ['semester', '2026-2027-1']
])

global.wx = {
  getStorageSync: key => values.has(key) ? values.get(key) : '',
  setStorageSync: (key, value) => values.set(key, value),
  removeStorageSync: key => values.delete(key),
  getStorageInfoSync: () => ({ keys: Array.from(values.keys()) }),
  getWindowInfo: () => ({ statusBarHeight: 20, windowWidth: 390 }),
  getMenuButtonBoundingClientRect: () => ({ top: 24, height: 32, left: 300 }),
  showToast: () => {}
}
global.getApp = () => ({ waitForSessionReady: () => Promise.resolve() })
let componentConfig = null
global.Component = config => { componentConfig = config }

const api = require(path.join(ROOT, 'utils', 'api'))
const calls = []
api.listAuditOptions = params => {
  calls.push({ type: 'options', params })
  return Promise.resolve({
    success: true,
    options: params.field === 'teacher' ? ['张三', '张三丰'] : ['Ⅰ-A101', 'Ⅳ-A101']
  })
}
api.getScheduleLookup = params => {
  calls.push({ type: 'lookup', params })
  return Promise.resolve({
    success: true,
    pending: false,
    stale: false,
    updated_at: 1764664800,
    entries: [{
      name: '高等数学',
      class_info: '01班',
      teacher: '张三',
      classroom: 'Ⅰ-A101',
      day: 1,
      start: 1,
      end: 2,
      weeks: '第1-16周'
    }]
  })
}

require(path.join(ROOT, 'components', 'schedule-query-view', 'index.js'))
assert(componentConfig && componentConfig.methods, '未加载共享课表查询组件')

function makeInstance(mode) {
  const data = JSON.parse(JSON.stringify(componentConfig.data))
  return Object.assign({}, componentConfig.methods, {
    data,
    properties: { mode },
    setData(patch, callback) {
      Object.assign(this.data, patch || {})
      if (typeof callback === 'function') callback()
    }
  })
}

;(async () => {
  const teacher = makeInstance('teacher')
  await teacher._loadSuggestions('张')
  assert.deepStrictEqual(teacher.data.suggestions, ['张三', '张三丰'])
  assert.strictEqual(calls[0].params.field, 'teacher')

  teacher.setData({ queryValue: '张三' })
  await teacher.search()
  const lookup = calls.find(item => item.type === 'lookup')
  assert.strictEqual(lookup.params.type, 'teacher')
  assert.strictEqual(lookup.params.value, '张三')
  assert.strictEqual(teacher.data.courses.length, 1)
  assert.strictEqual(teacher.data.courses[0].weeks, '1-16')
  assert.ok(teacher.data.resultSummary.includes('张三'))

  teacher.setData({ firstWeekDate: '2026-09-07', actualWeek: 4 })
  teacher.onWeekChange({ detail: { value: '3' } })
  assert.strictEqual(teacher.data.currentWeek, 4)
  assert.strictEqual(teacher.data.selectedDate, '2026-09-28')
  teacher.onOpenWeekCalendar()
  assert.strictEqual(teacher.data.calendarVisible, true)
  teacher.onCalendarConfirm({ detail: { value: '2026-10-21' } })
  assert.strictEqual(teacher.data.currentWeek, 7)
  assert.strictEqual(teacher.data.selectedDate, '2026-10-21')
  assert.ok(teacher.data.selectedDateLabel.includes('第7周'))
  assert.strictEqual(teacher.data.calendarVisible, false)
  teacher.onQuickWeek({ currentTarget: { dataset: { offset: '1' } } })
  assert.strictEqual(teacher.data.currentWeek, 5)
  assert.strictEqual(teacher.data.quickWeekOffset, 1)
  assert.strictEqual(teacher.data.selectedDate, '2026-10-05')
  assert.strictEqual(calls.filter(item => item.type === 'lookup').length, 1)

  const room = makeInstance('room')
  await room._loadSuggestions('A101')
  assert.strictEqual(calls[calls.length - 1].params.field, 'classroom')
  room.setData({ queryValue: 'Ⅰ-A101' })
  await room.search(true)
  const roomLookup = calls[calls.length - 1]
  assert.strictEqual(roomLookup.params.type, 'room')
  assert.strictEqual(room.data.courses[0].classroom, 'Ⅰ-A101')

  const mainWxml = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.wxml'), 'utf8')
  const mainJson = JSON.parse(fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.json'), 'utf8'))
  const queryWxml = fs.readFileSync(path.join(ROOT, 'components', 'schedule-query-view', 'index.wxml'), 'utf8')
  const queryWxss = fs.readFileSync(path.join(ROOT, 'components', 'schedule-query-view', 'index.wxss'), 'utf8')
  const queryJson = JSON.parse(fs.readFileSync(path.join(ROOT, 'components', 'schedule-query-view', 'index.json'), 'utf8'))
  const freeclassWxml = fs.readFileSync(path.join(ROOT, 'components', 'freeclass-view', 'index.wxml'), 'utf8')
  assert.ok(mainWxml.includes('data-page="classroom-schedule"'))
  assert.ok(mainWxml.includes('data-page="teacher-schedule"'))
  assert.ok(mainJson.usingComponents['schedule-query-view'])
  assert.ok(!queryWxml.includes('mode === \'room\'"'),
    '教室模式不应继续保留周次下拉筛选')
  assert.ok(queryWxml.includes('class="field-grid is-single"'),
    '教室和教师查询都只保留名称输入条件')
  assert(queryWxml.includes('padding-right:{{embedded ? 0 : navRight}}px'),
    '内嵌查询页不应为微信胶囊预留右侧空白，刷新键应贴近右边缘')
  assert(/\.nav-refresh\s*\{[^}]*width:\s*88rpx[^}]*height:\s*88rpx/s.test(queryWxss),
    '刷新键应与返回键使用同一 88rpx 高度')
  {
    const labelIndex = queryWxml.indexOf('class="field-label"')
    const searchIndex = queryWxml.indexOf('class="field-search"')
    assert(labelIndex >= 0 && searchIndex > labelIndex,
      '教师/教室字段名应位于搜索框外，并显示在搜索框上方')
    assert(queryWxml.includes('class="field-block"') && !queryWxml.includes('class="field-card"'),
      '字段容器应使用新结构，避免旧灰色卡片样式缓存命中')
    assert(!queryWxml.includes('field-caption'), '字段名不应继续使用搜索框内标题')
    assert(/\.field-search\s*\{[^}]*background:\s*var\(--bg-page\)/s.test(queryWxss),
      '独立搜索框应保留原有浅色输入背景')
  }
  assert.ok(queryWxml.includes('bindtap="onOpenWeekCalendar"'),
    '教师课表应提供日历入口')
  assert.ok(queryWxml.includes('bind:confirm="onCalendarConfirm"'),
    '教师课表应使用日历确认结果切换周次')
  assert.ok(queryWxml.includes('wx:if="{{courses.length}}"'),
    '教室课表和教师课表都应显示日历周次选择')
  assert.ok(!queryWxml.includes('range="{{weekOptions}}"'),
    '教室课表不应继续使用周次下拉选择')
  assert.ok(queryJson.usingComponents['ui-calendar'])
  assert.ok(!queryJson.usingComponents['ui-picker'])
  assert.ok(freeclassWxml.includes('<ui-calendar'),
    '空教室查询应继续使用日历选择日期')

  console.log('Schedule query test passed [OK]')
})().catch(error => {
  console.error(error && error.stack || error)
  process.exit(1)
})
