const assert = require('assert')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
let componentConfig = null
global.Component = (config) => { componentConfig = config }

const apiPath = require.resolve(path.join(ROOT, 'utils', 'api'))
require.cache[apiPath] = { id: apiPath, filename: apiPath, loaded: true, exports: {} }

const storagePath = require.resolve(path.join(ROOT, 'utils', 'storage'))
require.cache[storagePath] = {
  id: storagePath,
  filename: storagePath,
  loaded: true,
  exports: { getSemester: () => '2026-2027-1' }
}

const subscribePath = require.resolve(path.join(ROOT, 'utils', 'subscribe'))
require.cache[subscribePath] = { id: subscribePath, filename: subscribePath, loaded: true, exports: {} }

const analyticsPath = require.resolve(path.join(ROOT, 'utils', 'analytics'))
require.cache[analyticsPath] = {
  id: analyticsPath,
  filename: analyticsPath,
  loaded: true,
  exports: { observeSlots() {}, disconnectSlots() {}, refreshResult() {}, track() {} }
}

require(path.join(ROOT, 'components', 'grades-view', 'index.js'))
assert(componentConfig && componentConfig.methods, 'grades component not loaded')

const baseData = typeof componentConfig.data === 'function'
  ? componentConfig.data()
  : componentConfig.data
const instance = Object.assign({}, componentConfig.methods, {
  data: JSON.parse(JSON.stringify(baseData || {})),
  setData(patch) { Object.assign(this.data, patch || {}) }
})

instance._allGrades = [
  {
    id: 1, course_code: 'A1', course_name: '高等数学',
    score: '55', credit: 4, academic_year: '2025-2026', semester: '1',
    exam_type: '正常考试', course_nature: '学科教育课'
  },
  {
    id: 2, course_code: 'A1', course_name: '高等数学',
    score: '75', credit: 4, academic_year: '2025-2026', semester: '2',
    exam_type: '补考', course_nature: '学科教育课'
  },
  {
    id: 3, course_code: 'B1', course_name: '大学物理',
    score: '90', credit: 3, academic_year: '2025-2026', semester: '1',
    exam_type: '正常考试', course_nature: '学科教育课'
  },
  {
    id: 4, course_code: 'E1', course_name: '通用英语',
    score: '80', credit: 2, academic_year: '2025-2026', semester: '1',
    exam_type: '正常考试', course_nature: '学科教育课'
  },
  {
    id: 5, course_code: 'E2', course_name: '专业英语（Ⅰ）',
    score: '92', credit: 3, academic_year: '2025-2026', semester: '1',
    exam_type: '正常考试', course_nature: '学科教育课'
  },
  {
    id: 6, course_code: 'E3', course_name: '专用英语-科技',
    score: '95', credit: 3, academic_year: '2025-2026', semester: '1',
    exam_type: '正常考试', course_nature: '学科教育课'
  }
]
instance._cetRaw = [{ type: 'CET4', score: '500', exam_date: '2026-06-01' }]
instance._mode = ''
instance._checked = {}
instance._render()

assert.strictEqual(instance.data.stats.count, 2)
assert.strictEqual(instance.data.stats.credits, '7.0')
assert.strictEqual(instance.data.stats.gpa, '3.26')
const archiveCourses = instance.data.semGroups.flatMap(group => group.courses)
assert.strictEqual(archiveCourses.filter(course => course.name === '高等数学').length, 1)
assert.ok(archiveCourses.find(course => course.name === '高等数学').meta.includes('最高成绩'))
assert.strictEqual(archiveCourses.find(course => course.name === '通用英语').checked, false)
assert.strictEqual(archiveCourses.find(course => course.name === '专业英语（Ⅰ）').checked, false)
assert.strictEqual(archiveCourses.find(course => course.name === '专用英语-科技').checked, false)

instance._mode = 'baoyan'
instance._checked = {}
instance._render()
assert.strictEqual(instance.data.stats.gpa, '1.87')
const firstCourses = instance.data.semGroups.flatMap(group => group.courses)
const firstMath = firstCourses.find(course => course.name === '高等数学')
assert.strictEqual(firstMath.score, '55')
assert.ok(firstMath.meta.includes('首次成绩'))
assert.strictEqual(firstCourses.find(course => course.name === '通用英语').checked, false)

console.log('Grades GPA tests passed')
