/**
 * 课表覆盖、自定义课程和备注的共享计算。
 */

function normalizePart(value) {
  return String(value || '').trim().toLowerCase().replace(/\s+/g, '')
}

function courseKey(course) {
  if (!course) return ''
  return [
    normalizePart(course.name),
    normalizePart(course.teacher),
    Number(course.day || course.day_of_week || 0),
    Number(course.start || course.start_period || 0),
    Number(course.end || course.end_period || 0),
    normalizePart(course.weeks)
  ].join('|')
}

function cleanWeeklyNotes(value) {
  const out = {}
  if (!value || typeof value !== 'object') return out
  Object.keys(value).forEach(key => {
    const week = String(parseInt(key, 10) || '')
    const note = String(value[key] || '').trim()
    if (week && note) out[week] = note
  })
  return out
}

function applyOverride(course, override, currentWeek) {
  const merged = Object.assign({}, course, {
    _overrideKey: courseKey(course)
  })
  const value = override || {}
  ;['name', 'teacher', 'classroom', 'weeks'].forEach(field => {
    if (String(value[field] || '').trim()) merged[field] = String(value[field]).trim()
  })
  ;['day', 'start', 'end'].forEach(field => {
    const number = Number(value[field] || 0)
    if (number > 0) merged[field] = number
  })
  if (Object.prototype.hasOwnProperty.call(value, 'week_type')) {
    merged.week_type = Number(value.week_type) || 0
  }
  const weeklyNotes = cleanWeeklyNotes(value.weekly_notes)
  merged._note = String(value.note || '').trim()
  merged._weeklyNotes = weeklyNotes
  merged._noteText = weeklyNotes[String(currentWeek || 1)] || merged._note
  return merged
}

function mergeScheduleCourses(serverCourses, customCourses, overrides, currentWeek) {
  const own = (serverCourses || []).map(course =>
    applyOverride(course, (overrides || {})[courseKey(course)], currentWeek)
  )
  ;(customCourses || []).forEach(course => {
    const weeklyNotes = cleanWeeklyNotes(course.weekly_notes || course._weeklyNotes)
    const note = String(course.note || course._note || '').trim()
    own.push(Object.assign({}, course, {
      _custom: true,
      _note: note,
      _weeklyNotes: weeklyNotes,
      _noteText: weeklyNotes[String(currentWeek || 1)] || note
    }))
  })
  return own
}

function parseWeeksRange(value) {
  const match = String(value || '').match(/(\d{1,2})\s*[-~至]\s*(\d{1,2})/)
  if (!match) return { start: 1, end: 20 }
  const start = Math.max(1, Math.min(20, parseInt(match[1], 10) || 1))
  const end = Math.max(start, Math.min(20, parseInt(match[2], 10) || 20))
  return { start, end }
}

module.exports = {
  normalizePart,
  courseKey,
  cleanWeeklyNotes,
  applyOverride,
  mergeScheduleCourses,
  parseWeeksRange
}
