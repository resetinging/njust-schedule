const assert = require('assert')
const ics = require('../utils/ics')

const courses = [
  { name: '高等数学,（Ⅰ）', teacher: '张三', classroom: 'Ⅰ-A101', day: 1, start: 1, end: 2, weeks: '1-3', week_type: 1 },
  { name: '大学英语', teacher: '李四', classroom: 'Ⅱ-201', day: 3, start: 6, end: 7, weeks: '2', week_type: 0 }
]
const events = ics.buildCourseEvents(courses, '2026-09-07', { alarmMinutes: 15 })
assert.strictEqual(events.length, 3)
assert.strictEqual(events[0].title, '高等数学,（Ⅰ）')
assert.strictEqual(events[0].start, '20260907T080000')
assert.strictEqual(events[0].end, '20260907T093500')
assert.strictEqual(events[1].start, '20260921T080000')
assert.strictEqual(events[2].start, '20260916T140000')

const exams = ics.buildExamEvents([
  { course_name: '信号与系统', date: '2027-01-10', time: '09:00-11:00', location: 'Ⅳ-101', seat: '12' },
  { course_name: '待定考试', date: '2027-01-11', time: '待定', location: '线上' }
], { alarmMinutes: 30 })
assert.strictEqual(exams.length, 2)
assert.strictEqual(exams[0].start, '20270110T090000')
assert.strictEqual(exams[1].allDay, true)

const text = ics.buildICS(events.concat(exams))
assert.ok(text.indexOf('BEGIN:VCALENDAR\r\n') === 0)
assert.ok(text.indexOf('TZID:Asia/Shanghai') > 0)
assert.ok(text.indexOf('SUMMARY:高等数学\\,（Ⅰ）') > 0)
assert.ok(text.indexOf('TRIGGER:-PT15M') > 0)
assert.ok(text.indexOf('END:VCALENDAR\r\n') > 0)
assert.throws(() => ics.buildCourseEvents(courses, ''), /第一周日期/)

console.log('ics tests passed')
