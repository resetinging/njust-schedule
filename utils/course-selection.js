/**
 * 已修课程汇总：从历史成绩合并重修记录，并按课程性质和通识分类聚合。
 * 该模块只做纯计算，不发起网络请求。
 */

const CATEGORY_FALLBACK = '未分类'
const NATURE_UNKNOWN = '未标注性质'
const GENERAL_ELECTIVE = '通识教育选修课'

const NATURE_ORDER = [
  GENERAL_ELECTIVE,
  '通识教育课',
  '学科教育课',
  '专业教育课',
  '专业选修课'
]

const LEVEL_SCORES = {
  '优': 90,
  '优-': 87,
  '良+': 83,
  '良': 80,
  '良-': 76,
  '中+': 73,
  '中': 70,
  '中-': 66,
  '及格': 60,
  '合格': 60,
  '通过': 60
}

function normalizeCourseName(value) {
  return String(value || '')
    .trim()
    .replace(/（/g, '(')
    .replace(/）/g, ')')
    .replace(/【/g, '[')
    .replace(/】/g, ']')
    .replace(/[ⅠⅡⅢⅣⅤⅥⅦⅧⅨⅩ]/g, ch => ({
      'Ⅰ': 'I', 'Ⅱ': 'II', 'Ⅲ': 'III', 'Ⅳ': 'IV', 'Ⅴ': 'V',
      'Ⅵ': 'VI', 'Ⅶ': 'VII', 'Ⅷ': 'VIII', 'Ⅸ': 'IX', 'Ⅹ': 'X'
    }[ch]))
    .replace(/\s+/g, '')
    .toLowerCase()
}

function parseScoreNumber(raw) {
  const value = String(raw || '').trim().replace(/,/g, '.')
  if (!value) return null
  if (Object.prototype.hasOwnProperty.call(LEVEL_SCORES, value)) return LEVEL_SCORES[value]
  const match = value.match(/-?\d+(?:\.\d+)?/)
  if (!match) return null
  const number = Number(match[0])
  return Number.isFinite(number) ? number : null
}

function isPassedScore(raw) {
  const text = String(raw || '').trim()
  if (!text) return false
  if (/不合格|不及格|缺考|作弊|违纪|取消/.test(text)) return false
  if (text === '合格' || text === '通过') return true
  const score = parseScoreNumber(text)
  return score !== null && score >= 60
}

function scoreRank(raw) {
  const parsed = parseScoreNumber(raw)
  if (parsed !== null) return parsed
  if (isPassedScore(raw)) return 60
  return -1
}

function courseKey(entry) {
  const code = String(entry && entry.course_code || '').trim()
  if (code) return 'code:' + code
  return 'name:' + normalizeCourseName(entry && entry.course_name)
}

function attemptTypeRank(entry) {
  const type = String(entry && entry.exam_type || '').trim()
  if (/重修/.test(type)) return 2
  if (/补考/.test(type)) return 1
  return 0
}

function semesterRank(entry) {
  const semester = String(entry && entry.semester || '').trim()
  const academicYear = String(entry && entry.academic_year || '').trim()
  const yearMatch = (academicYear || semester).match(/(20\d{2})/)
  const year = yearMatch ? Number(yearMatch[1]) : 0
  let term = 1
  if (/春|第二|下|(?:^|-)2(?:学期)?$/.test(semester)) term = 2
  return year * 10 + term
}

function compareAttempts(a, b) {
  const semesterDiff = semesterRank(a) - semesterRank(b)
  if (semesterDiff) return semesterDiff
  const typeDiff = attemptTypeRank(a) - attemptTypeRank(b)
  if (typeDiff) return typeDiff
  return (Number(a && a.id) || 0) - (Number(b && b.id) || 0)
}

function collapseScoreEntriesByCourse(entries, strategy) {
  const groups = {}
  ;(entries || []).forEach(entry => {
    if (!entry || !String(entry.course_name || '').trim()) return
    const key = courseKey(entry)
    if (!groups[key]) groups[key] = []
    groups[key].push(entry)
  })
  return Object.keys(groups).map(key => {
    const records = groups[key].slice()
    if (strategy === 'first') {
      records.sort(compareAttempts)
    } else {
      records.sort((a, b) => {
        const diff = scoreRank(b.score) - scoreRank(a.score)
        return diff || compareAttempts(a, b)
      })
    }
    const selected = records[0]
    return Object.assign({}, selected, {
      _key: key,
      _normalizedName: normalizeCourseName(selected.course_name),
      _passed: isPassedScore(selected.score),
      _credit: Number(selected.credit) || 0,
      recordCount: records.length,
      selectionStrategy: strategy === 'first' ? 'first' : 'highest'
    })
  })
}

function categoryForCourse(course, catalog) {
  if (!catalog) return ''
  const byCode = catalog.by_code || {}
  const byName = catalog.by_name || {}
  const code = String(course.course_code || '').trim()
  if (code && byCode[code]) return String(byCode[code])
  return String(byName[course._normalizedName] || '')
}

function natureForCourse(course, category) {
  const nature = String(course.course_nature || '').trim()
  if (nature === GENERAL_ELECTIVE || category) return GENERAL_ELECTIVE
  return nature || NATURE_UNKNOWN
}

function compareNatures(a, b) {
  const ai = NATURE_ORDER.indexOf(a)
  const bi = NATURE_ORDER.indexOf(b)
  if (ai >= 0 || bi >= 0) {
    if (ai < 0) return 1
    if (bi < 0) return -1
    return ai - bi
  }
  if (a === NATURE_UNKNOWN) return 1
  if (b === NATURE_UNKNOWN) return -1
  return a.localeCompare(b, 'zh-CN')
}

function summarizeCourses(courses) {
  let totalCredits = 0
  let earnedCredits = 0
  let passedCount = 0
  courses.forEach(course => {
    totalCredits += course._credit
    if (course._passed) {
      earnedCredits += course._credit
      passedCount++
    }
  })
  return {
    totalCredits: round1(totalCredits),
    earnedCredits: round1(earnedCredits),
    passedCount,
    failedCount: courses.length - passedCount
  }
}

function buildCourseSelectionSummary(grades, catalog) {
  const collapsed = collapseScoreEntriesByCourse(grades)
  const natureMap = {}
  collapsed.forEach(course => {
    const category = categoryForCourse(course, catalog)
    const nature = natureForCourse(course, category)
    if (!natureMap[nature]) natureMap[nature] = []
    natureMap[nature].push(Object.assign({}, course, {
      category_label: category || (nature === GENERAL_ELECTIVE ? CATEGORY_FALLBACK : '')
    }))
  })

  const groups = Object.keys(natureMap).map(name => {
    const courses = natureMap[name].slice().sort((a, b) => {
      const categoryDiff = String(a.category_label || '').localeCompare(String(b.category_label || ''), 'zh-CN')
      if (categoryDiff) return categoryDiff
      return String(a.course_name || '').localeCompare(String(b.course_name || ''), 'zh-CN')
    })
    const stats = summarizeCourses(courses)
    const categories = []
    if (name === GENERAL_ELECTIVE) {
      const categoryMap = {}
      courses.forEach(course => {
        const label = course.category_label || CATEGORY_FALLBACK
        if (!categoryMap[label]) categoryMap[label] = []
        categoryMap[label].push(course)
      })
      Object.keys(categoryMap).forEach(label => {
        categories.push(Object.assign({
          label,
          courses: categoryMap[label]
        }, summarizeCourses(categoryMap[label])))
      })
      categories.sort((a, b) => {
        if (a.label === CATEGORY_FALLBACK) return 1
        if (b.label === CATEGORY_FALLBACK) return -1
        if (b.earnedCredits !== a.earnedCredits) return b.earnedCredits - a.earnedCredits
        if (b.courses.length !== a.courses.length) return b.courses.length - a.courses.length
        return a.label.localeCompare(b.label, 'zh-CN')
      })
    }
    return Object.assign({ name, courses, categories }, stats)
  }).sort((a, b) => compareNatures(a.name, b.name))

  const general = groups.find(group => group.name === GENERAL_ELECTIVE) || {
    courses: [], totalCredits: 0, earnedCredits: 0, passedCount: 0, failedCount: 0
  }
  const total = summarizeCourses(collapsed)
  const classifiedCount = general.courses.filter(course => course.category_label && course.category_label !== CATEGORY_FALLBACK).length
  const categorySet = {}
  general.courses.forEach(course => {
    if (course.category_label && course.category_label !== CATEGORY_FALLBACK) categorySet[course.category_label] = true
  })

  return {
    groups,
    overview: Object.assign({}, total, {
      courseCount: collapsed.length,
      generalCredits: general.earnedCredits,
      generalPassedCount: general.passedCount,
      generalCourseCount: general.courses.length,
      generalTotalCredits: general.totalCredits,
      generalFailedCount: general.failedCount,
      classifiedCount,
      unclassifiedCount: general.courses.length - classifiedCount,
      categoryCount: Object.keys(categorySet).length
    }),
    catalogLoaded: !!(catalog && catalog.version)
  }
}

function round1(value) {
  return Math.round((Number(value) || 0) * 10) / 10
}

module.exports = {
  normalizeCourseName,
  parseScoreNumber,
  isPassedScore,
  compareAttempts,
  courseKey,
  collapseScoreEntriesByCourse,
  buildCourseSelectionSummary
}
