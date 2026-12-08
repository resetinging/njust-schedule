const assert = require('assert')
const gpa = require('../utils/gpa')
const selection = require('../utils/course-selection')

const grades = [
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
  }
]

const highest = selection.collapseScoreEntriesByCourse(grades, 'highest')
assert.strictEqual(highest.length, 2, 'same course must collapse to one record')
const archiveGpa = gpa.calcGpa(highest, false)
assert.strictEqual(archiveGpa, 3.26, 'archive GPA must use the highest attempt and count credits once')
assert.strictEqual(gpa.calcArchiveGpa(grades), 3.26)

const firstGpa = gpa.calcScholarshipGpa(grades, [])
assert.strictEqual(firstGpa, 1.71, 'scholarship GPA must use the first attempt and count credits once')

const first = selection.collapseScoreEntriesByCourse(grades, 'first')
assert.strictEqual(first.find(item => item.course_code === 'A1').score, '55')

console.log('GPA tests passed')
