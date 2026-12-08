const assert = require('assert')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
const { createRegistry } = require(path.join(ROOT, 'ui', 'registry'))
const { compilePage } = require(path.join(ROOT, 'ui', 'compiler'))
const featurePage = require(path.join(ROOT, 'ui', 'pages', 'feature.ui'))

const output = compilePage(featurePage, createRegistry())
assert(output.wxml.includes('ui-action-card'))
assert(!output.wxml.includes('ui-hero-summary'))
assert.strictEqual((output.wxml.match(/class="ui-action-card /g) || []).length, 14)
assert(output.wxml.includes('data-page="library"'), '图书馆库存入口应由 DSL 生成')
assert(output.wxml.includes('data-page="services-operator"'), '校园卡入口应由 DSL 生成')
assert(output.wxml.includes('data-page="services-consultation"'), '考研保研入口应由 DSL 生成')
assert(output.wxml.includes('data-page="services-materials"'), '复习资料入口应由 DSL 生成')
{
  const ordered = [
    'data-page="services-operator"',
    'data-page="services-consultation"',
    'data-page="services-materials"',
    'data-sub="exams"'
  ].map((needle) => output.wxml.indexOf(needle))
  assert(ordered.every((position) => position >= 0) &&
    ordered.every((position, index) => index === 0 || position > ordered[index - 1]),
  'DSL 应把三个校园服务入口排在课业分组前三位')
}
assert(!output.wxml.includes('data-page="services"'), 'DSL 不应再生成校园服务聚合入口')
assert(output.wxml.includes('data-page="classroom-schedule"'), '教室课表入口应由 DSL 生成')
assert(output.wxml.includes('data-page="teacher-schedule"'), '教师课表入口应由 DSL 生成')
assert(output.wxml.includes('data-page="mentors"'), '导师查询入口应由 DSL 生成')
assert(output.wxml.includes('ui-tabbar'))
assert(output.wxml.includes('data-action="openFeature"'))
assert(output.wxml.includes('data-sub="exams"'))
assert(!output.wxml.includes('data-suppressed'))
assert(output.json.includes('"icon"'))
assert(output.wxss.includes('--primary: #3157D5'))

const again = compilePage(featurePage, createRegistry())
assert.deepStrictEqual(again, output, 'compiler output must be deterministic')

console.log('UI DSL compiler test passed [OK]')
