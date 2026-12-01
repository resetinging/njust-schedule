/**
 * iCalendar 导出：课程按教学周展开为独立事件，重复导入时稳定 UID 可覆盖。
 */

const { isWeekInRange } = require('./date')
const { periodStart, periodEnd } = require('./period-time')

const TIME_ZONE = 'Asia/Shanghai'
const CRLF = '\r\n'

function escapeText(value) {
  return String(value || '')
    .replace(/\\/g, '\\\\')
    .replace(/\r?\n/g, '\\n')
    .replace(/;/g, '\\;')
    .replace(/,/g, '\\,')
}

function pad(value) {
  return String(value).padStart(2, '0')
}

function dateParts(date) {
  return {
    date: `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}`,
    stamp: `${date.getFullYear()}${pad(date.getMonth() + 1)}${pad(date.getDate())}T${pad(date.getHours())}${pad(date.getMinutes())}00`
  }
}

function utcStamp(date) {
  return date.toISOString().replace(/[-:]/g, '').replace(/\.\d{3}Z$/, 'Z')
}

function parseDateOnly(value) {
  const match = String(value || '').match(/^(\d{4})-(\d{2})-(\d{2})$/)
  if (!match) return null
  const date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]))
  if (date.getFullYear() !== Number(match[1]) ||
      date.getMonth() !== Number(match[2]) - 1 ||
      date.getDate() !== Number(match[3])) return null
  return date
}

function parseClock(value) {
  const match = String(value || '').trim().match(/^(\d{1,2})[.:：](\d{2})$/)
  if (!match) return null
  const hour = Number(match[1])
  const minute = Number(match[2])
  if (hour > 23 || minute > 59) return null
  return { hour, minute }
}

function atTime(date, clock) {
  return new Date(
    date.getFullYear(), date.getMonth(), date.getDate(),
    clock.hour, clock.minute, 0, 0
  )
}

function addDays(date, days) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days)
}

function fnv1a(value) {
  let hash = 0x811c9dc5
  const text = String(value || '')
  for (let i = 0; i < text.length; i++) {
    hash ^= text.charCodeAt(i)
    hash = Math.imul(hash, 0x01000193)
  }
  return (hash >>> 0).toString(16).padStart(8, '0')
}

function foldLine(line) {
  if (line.length <= 74) return line
  const parts = []
  let rest = line
  while (rest.length > 74) {
    parts.push(rest.slice(0, 74))
    rest = ' ' + rest.slice(74)
  }
  parts.push(rest)
  return parts.join(CRLF)
}

function eventLines(event) {
  const lines = [
    'BEGIN:VEVENT',
    `UID:${event.uid}`,
    `DTSTAMP:${event.stamp}`,
    `SUMMARY:${escapeText(event.title)}`
  ]
  if (event.allDay) {
    lines.push(`DTSTART;VALUE=DATE:${event.startDate}`)
    lines.push(`DTEND;VALUE=DATE:${event.endDate}`)
  } else {
    lines.push(`DTSTART;TZID=${TIME_ZONE}:${event.start}`)
    lines.push(`DTEND;TZID=${TIME_ZONE}:${event.end}`)
  }
  if (event.location) lines.push(`LOCATION:${escapeText(event.location)}`)
  if (event.description) lines.push(`DESCRIPTION:${escapeText(event.description)}`)
  if (!event.allDay && event.alarmMinutes > 0) {
    lines.push('BEGIN:VALARM')
    lines.push('ACTION:DISPLAY')
    lines.push(`TRIGGER:-PT${event.alarmMinutes}M`)
    lines.push(`DESCRIPTION:${escapeText(event.title)}`)
    lines.push('END:VALARM')
  }
  lines.push('END:VEVENT')
  return lines
}

function buildCourseEvents(courses, firstWeekDate, options) {
  const opts = options || {}
  const firstMonday = parseDateOnly(firstWeekDate)
  if (!firstMonday) throw new Error('请先校准第一周日期')
  const events = []
  ;(courses || []).forEach(course => {
    const weeksExpression = String(course.weeks || '').trim() || '1-20'
    const day = Number(course.day || course.day_of_week || 0)
    const startPeriod = Number(course.start || course.start_period || 0)
    const endPeriod = Number(course.end || course.end_period || 0)
    if (day < 1 || day > 7 || startPeriod < 1 || endPeriod < startPeriod) return
    for (let week = 1; week <= 20; week++) {
      if (!isWeekInRange(week, weeksExpression)) continue
      if (Number(course.week_type || 0) === 1 && week % 2 === 0) continue
      if (Number(course.week_type || 0) === 2 && week % 2 === 1) continue
      const date = addDays(firstMonday, (week - 1) * 7 + day - 1)
      const startClock = parseClock(periodStart(startPeriod))
      const endClock = parseClock(periodEnd(endPeriod))
      if (!startClock || !endClock) continue
      const start = atTime(date, startClock)
      const end = atTime(date, endClock)
      const startPart = dateParts(start)
      const endPart = dateParts(end)
      const key = [
        course._overrideKey || course._cid || '',
        course.name, course.teacher, course.classroom, day, startPeriod, endPeriod, weeksExpression
      ].join('|')
      events.push({
        uid: `${fnv1a(key + '|' + week)}@njust-schedule`,
        stamp: utcStamp(new Date()),
        title: course.name || '课程',
        location: course.classroom || '',
        description: [course.teacher, course._noteText || course.note, course.course_type]
          .filter(Boolean).join(' · '),
        start: startPart.stamp,
        end: endPart.stamp,
        startDate: startPart.date,
        endDate: endPart.date,
        allDay: false,
        alarmMinutes: Number(opts.alarmMinutes || 0)
      })
    }
  })
  return events
}

function buildExamEvents(exams, options) {
  const opts = options || {}
  return (exams || []).map((exam, index) => {
    const date = parseDateOnly(exam.date)
    if (!date) return null
    const timeText = String(exam.time || '').trim()
    const match = timeText.match(/(\d{1,2})[.:：](\d{2})\s*[-~至]\s*(\d{1,2})[.:：](\d{2})/)
    const title = (exam.course_name || '考试') + ' 考试'
    const location = exam.location || ''
    const description = [exam.seat ? '座位 ' + exam.seat : '', exam.type || ''].filter(Boolean).join(' · ')
    if (!match) {
      const day = dateParts(date).date
      return {
        uid: `${fnv1a(['exam', title, exam.date, exam.time, index].join('|'))}@njust-schedule`,
        stamp: utcStamp(new Date()),
        title,
        location,
        description,
        startDate: day,
        endDate: dateParts(addDays(date, 1)).date,
        allDay: true,
        alarmMinutes: 0
      }
    }
    const start = atTime(date, { hour: Number(match[1]), minute: Number(match[2]) })
    const end = atTime(date, { hour: Number(match[3]), minute: Number(match[4]) })
    return {
      uid: `${fnv1a(['exam', title, exam.date, exam.time, index].join('|'))}@njust-schedule`,
      stamp: utcStamp(new Date()),
      title,
      location,
      description,
      start: dateParts(start).stamp,
      end: dateParts(end).stamp,
      allDay: false,
      alarmMinutes: Number(opts.alarmMinutes || 0)
    }
  }).filter(Boolean)
}

function buildICS(events, options) {
  const opts = options || {}
  const lines = [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//NJUST Schedule//Calendar Export//CN',
    'CALSCALE:GREGORIAN',
    'METHOD:PUBLISH',
    'BEGIN:VTIMEZONE',
    `TZID:${TIME_ZONE}`,
    'BEGIN:STANDARD',
    'DTSTART:19700101T000000',
    'TZOFFSETFROM:+0800',
    'TZOFFSETTO:+0800',
    'TZNAME:CST',
    'END:STANDARD',
    'END:VTIMEZONE'
  ]
  ;(events || []).forEach(event => {
    eventLines(event).forEach(line => lines.push(foldLine(line)))
  })
  lines.push('END:VCALENDAR')
  return lines.join(CRLF) + CRLF
}

module.exports = {
  escapeText,
  parseDateOnly,
  parseClock,
  fnv1a,
  buildCourseEvents,
  buildExamEvents,
  buildICS
}
