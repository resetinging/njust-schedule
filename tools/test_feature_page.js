const assert = require('assert')
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
const wxml = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.wxml'), 'utf8')
const wxss = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.wxss'), 'utf8')
const mainJs = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.js'), 'utf8')
const mainJson = JSON.parse(fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.json'), 'utf8'))
const scheduleJs = fs.readFileSync(path.join(ROOT, 'components', 'schedule-view', 'index.js'), 'utf8')

// 生产功能页 = main.wxml：14 个统一入口（研究生隐藏教学评价时显示 13 个）
assert.strictEqual((wxml.match(/class="feature-tile /g) || []).length, 14)

// 顶部不再有描述与下一节课摘要
assert(!wxml.includes('next-class-summary'))
assert(!mainJs.includes('nextClass'))
assert(!scheduleJs.includes('todaychange'))
assert(!wxml.includes('feature-title') && !wxss.includes('.feature-title'),
  '功能页左上角不应保留“功能”标题')
assert(!wxml.includes('feature-header') && !wxss.includes('.feature-header'),
  '课业标题与信息入口应合并，不再保留独立页头空白行')
assert(wxml.includes('feature-toolbar') && wxml.includes('>课业</text>'),
  '课业标题应位于工具栏左侧')

// 功能页只保留一层入场：页头淡入；不再有逐项 tile 延迟与装饰圆
assert(wxss.includes('@keyframes featureToolbarIn'))
assert(!wxss.includes('@keyframes tileIn'), 'tile 逐项入场应已移除')
assert(!wxss.includes('animation-delay'), '功能页不应再有逐项错峰延迟')
assert(!wxss.includes('.feature-tile::after'), '功能入口的装饰圆应已移除')
{
  const featureIcons = [...wxml.matchAll(/class="feature-icon"><t-icon\b[^>]*\bsize="([^"]+)"/g)]
  assert.strictEqual(featureIcons.length, 14, '14 个功能入口都应使用统一图标槽')
  assert(featureIcons.every((match) => match[1] === '48rpx'), '功能图标应统一为 48rpx')
  const iconBlock = (wxss.match(/\.feature-icon\s*\{[^}]*\}/) || [''])[0]
  assert(/width:\s*84rpx/.test(iconBlock) && /height:\s*84rpx/.test(iconBlock),
    '功能图标底座应统一为 84rpx')
  assert(!wxml.includes('feature-tile-desc') && !wxss.includes('.feature-tile-desc'),
    '功能卡片下方不应再显示描述文字')
  assert.strictEqual(mainJson.usingComponents['t-icon'],
    '/miniprogram_npm/tdesign-miniprogram/icon/icon', '主页面应注册 TDesign 图标组件')
  ;['calendar-event-filled', 'chart-bar-filled', 'certificate-1-filled',
    'building-1-filled', 'user-search-filled', 'course-filled',
    'creditcard-filled', 'education-filled', 'book-open-filled'].forEach((name) => {
    assert(wxml.includes(`name="${name}"`), `功能图标应包含语义图标 ${name}`)
  })
}

// 入口统一两列等宽卡片：末行单卡保持单列宽度，右侧自然留空（不再跨满整行）
assert(wxss.includes('grid-template-columns: repeat(2, minmax(0, 1fr))'), '功能卡片应为两列等宽网格')
assert(!wxss.includes(':last-child:nth-child(odd)'), '不应再有奇数跨满整行规则')
assert(!/\.feature-tile[^}]*grid-column/.test(wxss), '功能卡片不应跨列')
{
  const tileBlock = (wxss.match(/\.feature-tile\s*\{[^}]*\}/) || [''])[0]
  assert(!/width:\s*\d+px/.test(tileBlock), '功能卡片不应硬编码固定 px 宽度')
  assert(!/min-width:\s*\d+px/.test(tileBlock), '功能卡片宽度应交给等宽网格')
}
// 入口与研究生隐藏规则保持不变
assert(wxml.includes('data-sub="eval"') && wxml.includes('wx:if="{{!isGraduate}}"'),
  '研究生隐藏教学评价的规则应保留')
const serviceEntries = [
  ['tone-brand', 'services-operator'],
  ['tone-success', 'services-consultation'],
  ['tone-signal', 'services-materials']
]
for (const [tone, page] of serviceEntries) {
  assert(
    wxml.includes(`class="feature-tile ${tone} tap" data-page="${page}" bindtap="onOpenNavPage"`),
    `${page} 应使用统一 feature-tile 入口`
  )
}
assert(!wxml.includes('data-page="services" bindtap="onOpenNavPage"'),
  '一级功能页不应再保留校园服务聚合入口')
assert(wxml.includes('toolPage === \'services\''),
  '旧 services 路由应保留兼容')
assert(mainJs.includes("'services'"),
  '主页面路由应保留旧 services 兼容')
assert(wxml.includes('data-page="classroom-schedule" bindtap="onOpenNavPage"'),
  '教室课表应使用统一 feature-tile 入口')
assert(wxml.includes('data-page="teacher-schedule" bindtap="onOpenNavPage"'),
  '教师课表应使用统一 feature-tile 入口')
assert(wxml.includes('data-page="mentors" bindtap="onOpenNavPage"'),
  '导师查询应使用统一 feature-tile 入口')
{
  const orderedEntries = [
    'data-page="services-operator"',
    'data-page="services-consultation"',
    'data-page="services-materials"',
    'data-sub="exams"',
    'data-sub="eval"',
    'data-sub="grades"',
    'data-sub="credit"'
  ]
  const positions = orderedEntries.map((needle) => wxml.indexOf(needle))
  assert(positions.every((position) => position >= 0), '课业分组入口必须齐全')
  assert(positions.every((position, index) => index === 0 || position > positions[index - 1]),
    '校园卡、考研保研、复习资料应排在课业分组前三位')
  for (const page of ['services-operator', 'services-consultation', 'services-materials']) {
    assert.strictEqual((wxml.match(new RegExp(`data-page="${page}"`, 'g')) || []).length, 1,
      `${page} 只能保留一个入口`)
  }
}
assert(!wxml.includes('service-entry'), '不应保留校园服务专用全宽入口')
assert(!wxss.includes('.service-entry'), '不应保留校园服务专用入口样式')

// 按压反馈仍在：图标底色变化 + 箭头变淡，但不旋转、不过冲
assert(wxss.includes('.feature-tile:active .feature-icon'))
assert(wxss.includes('.feature-tile:active .feature-arrow'))
assert(!/feature-tile:active[^}]*rotate/.test(wxss), '按压不应旋转图标')
assert(!/feature-tile:active[^}]*translateY/.test(wxss), '按压不应位移整卡（缩放由基座提供）')
assert(/\.feature-toolbar\s*\{[^}]*justify-content:\s*space-between/s.test(wxss),
  '课业标题与信息入口应保持两端对齐')
assert(/\.feature-notify\s*\{[^}]*width:\s*72rpx[^}]*height:\s*72rpx/s.test(wxss),
  '信息入口应与紧凑工具栏高度一致')

assert(wxss.includes('prefers-reduced-motion: reduce'))

console.log('Feature page regression test passed [OK]')
