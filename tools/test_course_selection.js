const assert = require('assert')
const selection = require('../utils/course-selection')

const grades = [
  { id: 1, course_code: 'A1', course_name: '高等数学（Ⅰ）', score: '55', credit: 4, academic_year: '2025-2026', semester: '1', exam_type: '正常考试', course_nature: '学科教育课' },
  { id: 2, course_code: 'A1', course_name: '高等数学（Ⅰ）', score: '72', credit: 4, academic_year: '2025-2026', semester: '2', exam_type: '补考', course_nature: '学科教育课' },
  { course_code: 'G1', course_name: '艺术鉴赏', score: '优', credit: 2, semester: '2025-2026-1', course_nature: '通识教育选修课' },
  { course_code: 'G2', course_name: '四史专题', score: '合格', credit: 1, semester: '2025-2026-1', course_nature: '' }
]
const catalog = {
  version: 'v1',
  by_code: { G2: '经济社会类（四史）' },
  by_name: {}
}

const collapsed = selection.collapseScoreEntriesByCourse(grades)
assert.strictEqual(collapsed.length, 3)
const math = collapsed.find(item => item.course_code === 'A1')
assert.strictEqual(math.score, '72')
assert.strictEqual(math.recordCount, 2)
assert.strictEqual(math._passed, true)
const firstAttempt = selection.collapseScoreEntriesByCourse(grades, 'first')
  .find(item => item.course_code === 'A1')
assert.strictEqual(firstAttempt.score, '55')
assert.strictEqual(firstAttempt.exam_type, '正常考试')

const summary = selection.buildCourseSelectionSummary(grades, catalog)
assert.strictEqual(summary.overview.courseCount, 3)
assert.strictEqual(summary.overview.passedCount, 3)
assert.strictEqual(summary.overview.earnedCredits, 7)
assert.strictEqual(summary.overview.generalCredits, 3)
assert.strictEqual(summary.overview.classifiedCount, 1)
assert.strictEqual(summary.overview.categoryCount, 1)
assert.deepStrictEqual(summary.groups.map(item => item.name), [
  '通识教育选修课', '学科教育课'
])

assert.strictEqual(selection.isPassedScore('59'), false)
assert.strictEqual(selection.isPassedScore('60'), true)
assert.strictEqual(selection.isPassedScore('合格'), true)
assert.strictEqual(selection.isPassedScore('缺考'), false)
assert.strictEqual(selection.normalizeCourseName(' 高等数学（Ⅰ） '), '高等数学(i)')

console.log('course selection tests passed')
