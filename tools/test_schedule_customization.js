const assert = require('assert')
const custom = require('../utils/schedule-customization')

const course = { name: '高等数学', teacher: '张三', classroom: 'Ⅰ-101', day: 1, start: 1, end: 2, weeks: '1-16', week_type: 0 }
const key = custom.courseKey(course)
assert.ok(key)

const merged = custom.mergeScheduleCourses(
  [course],
  [{ _cid: 'c1', name: '自习', day: 2, start: 3, end: 4, weeks: '1-8', note: '图书馆' }],
  {
    [key]: {
      name: '高等数学（本地）',
      classroom: 'Ⅱ-202',
      week_type: 2,
      note: '整学期',
      weekly_notes: { '3': '第三章' }
    }
  },
  3
)
assert.strictEqual(merged.length, 2)
assert.strictEqual(merged[0].name, '高等数学（本地）')
assert.strictEqual(merged[0].classroom, 'Ⅱ-202')
assert.strictEqual(merged[0].week_type, 2)
assert.strictEqual(merged[0]._noteText, '第三章')
assert.strictEqual(merged[1]._noteText, '图书馆')
assert.deepStrictEqual(custom.parseWeeksRange('3-16'), { start: 3, end: 16 })

console.log('schedule customization tests passed')
