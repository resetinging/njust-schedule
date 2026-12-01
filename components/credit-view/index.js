/**
 * 学分进度视图组件 —— 培养方案(应修) × 成绩(已修, 按课程代码匹配)
 *
 * 数据来源:
 * - /api/programme  专业培养方案(登录后后端自动预抓; 也可手动刷新)
 * - 本地成绩缓存(cached_grades, 与成绩页同一份)
 *
 * 计算在前端完成(与项目"后端只存原始数据"的分工一致)。
 */
const api = require('../../utils/api')
const storage = require('../../utils/storage')
const creditUtil = require('../../utils/credit')
const courseSelection = require('../../utils/course-selection')
const analytics = require('../../utils/analytics')

const PROGRAMME_CACHE = 'cached_programme'
const GRADES_CACHE = 'cached_grades'
const COURSE_CATEGORY_CACHE = 'cached_course_categories'

Component({
  options: { styleIsolation: 'apply-shared' },

  data: {
    active: false,
    loading: true,
    refreshing: false,
    empty: false,
    hasPlan: false,
    hasCompleted: false,
    errorMsg: '',
    updated: '',
    viewMode: 'plan',
    expanded: false,
    expandedCurrent: false,
    expandedUpcoming: false,
    view: {
      rows: [], totalRequired: 0, totalEarned: 0, totalPercent: 0,
      planCount: 0,
      failed: { groups: [], count: 0, credits: 0 },
      current: { groups: [], count: 0, credits: 0 },
      upcoming: { groups: [], count: 0, credits: 0 },
      remainingCount: 0,
      alternativesCount: 0, alternativesCredits: 0,
      unplannedCount: 0, unplannedCredits: 0
    },
    completed: {
      groups: [],
      overview: {
        earnedCredits: 0, courseCount: 0, passedCount: 0, totalCredits: 0,
        failedCount: 0, generalCredits: 0, generalPassedCount: 0,
        generalCourseCount: 0, generalTotalCredits: 0, generalFailedCount: 0,
        classifiedCount: 0, unclassifiedCount: 0, categoryCount: 0
      },
      catalogLoaded: false
    }
  },

  lifetimes: {
    attached() {
      this.loadCached()
      if (storage.isLoggedIn() && this.data.empty) this.loadFromServer(true)
      if (storage.isLoggedIn()) {
        Promise.all([this._ensureGrades(), this._ensureCourseCategories()])
          .then(() => this.loadCached())
      }
    },
    detached() {
      analytics.disconnectSlots(this)
    }
  },

  methods: {
    /** 由 main 页面在激活时调用 */
    async activate() {
      this.setData({ active: true })
      analytics.observeSlots(this, [
        { id: 'slot-credit-bottom', page: 'credit', ad_type: 'native' }
      ])
      this.loadCached()
      if (!storage.isLoggedIn()) return
      const tasks = [this._ensureGrades(), this._ensureCourseCategories()]
      if (!this.data.hasPlan || this.data.errorMsg) tasks.push(this.loadFromServer(true))
      await Promise.all(tasks)
      this.loadCached()
    },

    /** 成绩缓存缺失/强制时补拉一次(与成绩页共用 cached_grades, 数据结构一致) */
    async _ensureGrades(force) {
      if (!force) {
        const cached = storage.getCached(GRADES_CACHE)
        if (cached && cached.grades && cached.grades.length) return false
      }
      try {
        const r = await api.getGrades('__all__')
        if (r && r.success) {
          storage.setCached(GRADES_CACHE, r)
          return true
        }
      } catch (e) { /* 静默: 没有成绩时进度显示已修 0 */ }
      return false
    },

    async _ensureCourseCategories(force) {
      if (!force) {
        const cached = storage.getCached(COURSE_CATEGORY_CACHE)
        if (cached && cached.version && cached.by_code) return false
      }
      try {
        const r = await api.getCourseCategories()
        if (r && r.success) {
          storage.setCached(COURSE_CATEGORY_CACHE, r)
          return true
        }
      } catch (_e) { /* 分类失败时回退到课程性质分组 */ }
      return false
    },

    /** 本地缓存渲染(打开即显示) */
    loadCached() {
      const cached = storage.getCached(PROGRAMME_CACHE) || {}
      const grades = (storage.getCached(GRADES_CACHE) || {}).grades || []
      const courses = cached.courses || []
      const catalog = storage.getCached(COURSE_CATEGORY_CACHE) || null
      const completed = courseSelection.buildCourseSelectionSummary(grades, catalog)
      if (!courses.length && !grades.length) {
        this.setData({
          loading: false, empty: true, hasPlan: false, hasCompleted: false,
          errorMsg: '', completed
        })
        return
      }
      const view = creditUtil.computeCredit(courses, grades, storage.getSemester())
      const viewMode = this.data.viewMode === 'completed' || !courses.length
        ? 'completed' : 'plan'
      this.setData({
        loading: false, empty: false, hasPlan: courses.length > 0,
        hasCompleted: grades.length > 0, viewMode, view, completed,
        updated: cached.fetched_at ? this._fmtTime(cached.fetched_at) : ''
      })
    },

    /** 后端拉取(静默或用户触发) */
    async loadFromServer(silent) {
      if (!silent) this.setData({ refreshing: true })
      try {
        const r = await api.getProgramme()
        if (r && r.success && r.courses && r.courses.length) {
          storage.setCached(PROGRAMME_CACHE, {
            t: Date.now(), courses: r.courses, fetched_at: r.fetched_at || 0, count: r.count || r.courses.length
          })
          this.loadCached()
        } else if (!silent) {
          this.setData({ loading: false, empty: true, errorMsg: (r && r.message) || '培养方案获取失败' })
        }
      } catch (e) {
        if (!silent) this.setData({ loading: false, errorMsg: '网络异常，稍后再试' })
      }
      if (!silent) this.setData({ refreshing: false })
    },

    /** 手动刷新: 培养方案 + 成绩都拉一次(成绩页同源) */
    async onRefresh() {
      if (this.data.refreshing) return
      this.setData({ refreshing: true })
      const notices = []
      try {
        const programmeRes = await api.refreshProgramme()
        if (programmeRes && programmeRes.partner_mode && !programmeRes.demo_mode) {
          notices.push('合作商验收账号无学生培养方案数据')
        } else if (programmeRes && programmeRes.success === false) {
          notices.push(programmeRes.message || '培养方案刷新失败')
        } else if (programmeRes && programmeRes.success && programmeRes.refreshed === false) {
          notices.push(programmeRes.message || '当前显示服务器已同步数据')
        }
      } catch (e) {
        notices.push('培养方案刷新失败')
      }
      try {
        const gradesRes = await api.refreshGrades()
        if (gradesRes && gradesRes.success === false) {
          notices.push(gradesRes.message || '成绩刷新失败')
        } else if (gradesRes && gradesRes.success && gradesRes.refreshed === false) {
          notices.push(gradesRes.message || '当前显示服务器已同步数据')
        }
      } catch (e) { /* 成绩刷新失败不阻断已有进度展示 */ }
      await this.loadFromServer(true)
      await Promise.all([this._ensureGrades(true), this._ensureCourseCategories(true)])
      this.loadCached()
      this.setData({ refreshing: false })
      const notice = notices.find(Boolean)
      wx.showToast({ title: notice || '已更新', icon: notice ? 'none' : 'success' })
    },

    onToggleExpand() {
      this.setData({ expanded: !this.data.expanded })
    },

    onToggleCurrent() {
      this.setData({ expandedCurrent: !this.data.expandedCurrent })
    },

    onToggleUpcoming() {
      this.setData({ expandedUpcoming: !this.data.expandedUpcoming })
    },

    onSwitchView(e) {
      const mode = String((e.currentTarget || {}).dataset && e.currentTarget.dataset.mode || 'plan')
      if (mode === 'completed' && !this.data.hasCompleted) return
      if (mode === 'plan' && !this.data.hasPlan) return
      this.setData({ viewMode: mode })
    },

    _fmtTime(ts) {
      const d = new Date(ts * 1000)
      const p = n => (n < 10 ? '0' + n : '' + n)
      return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
    }
  }
})
