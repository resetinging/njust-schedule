/**
 * 课表视图组件 — 由原 pages/schedule 页面改造（方案A 合页 swiper）
 * 生命周期: attached 首次挂载(读缓存); activate 由 main 页面每次激活时调用(onShow 语义)
 * 刷新: 工具栏手动 🔄 按钮
 */

const api = require('../../utils/api')
const auditCourseUtil = require('../../utils/audit-course')
const storage = require('../../utils/storage')
const config = require('../../utils/config')
const { courseColors } = require('../../utils/course-color')
const font = require('../../utils/font')
const analytics = require('../../utils/analytics')
const { periodStart } = require('../../utils/period-time')
const { nowDate, calcCurrentWeek, calcTodayDay, isWeekInRange, getDateLabel, getDefaultFirstWeekDate } = require('../../utils/date')

// ── 自定义课程(本地存储, 与教务课程合并显示) ──
const CUSTOM_KEY = 'custom_courses'
const SCHEDULE_CUSTOMIZATION_VERSION = 1
const DAY_OPTIONS = ['周一', '周二', '周三', '周四', '周五', '周六', '周日']
const PERIOD_OPTIONS = (() => {
  const a = []
  for (let i = 1; i <= 13; i++) a.push('第' + i + '节')
  return a
})()
const WEEK_TYPE_OPTIONS = ['每周（全学期）', '仅单周', '仅双周']
const NOTE_SCOPE_OPTIONS = ['整学期', '当前周']
const WEEK_OPTIONS = (() => {
  const a = []
  for (let i = 1; i <= 20; i++) a.push('第' + i + '周')
  return a
})()

function normalizedCoursePart(value) {
  return String(value || '').trim().toLowerCase().replace(/\s+/g, '')
}

function scheduleCourseKey(course) {
  if (!course) return ''
  return [
    normalizedCoursePart(course.name),
    normalizedCoursePart(course.teacher),
    Number(course.day || course.day_of_week || 0),
    Number(course.start || course.start_period || 0),
    Number(course.end || course.end_period || 0),
    normalizedCoursePart(course.weeks)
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

Component({
  options: {
    styleIsolation: 'apply-shared'
  },

  data: {
    semesters: [],           // 学期列表
    semester: '',            // 当前学期
    currentWeek: 1,          // 当前显示的周
    actualWeek: 1,           // 实际教学周（根据校历）
    todayDay: 0,             // 今天星期几 (1-7)
    courses: [],             // 全部课程
    filteredCourses: [],     // 当前周的课程（含单双周过滤）
    listDayGroups: [],       // 列表视图分组数据

    // 今日课程卡片(仅"本周"显示): { show, count, weekday, courses:[{name,room,period,clock,bar,isNext}] }
    today: { show: false, count: 0, weekday: '', courses: [] },
    viewMode: 'grid',        // 'grid' | 'list'
    loading: false,
    showDetail: false,
    detailCourse: {},
    firstWeekDate: '',       // 学期第一周周一日期
    weekRange: '',           // 当前周日期范围(如 "9/1-9/7")
    todayText: '',           // 顶栏右侧"今天"文案(如 "9月30日 周三")
    weekAnim: '',            // 周次切换动画方向: '' | from-left | from-right

    searchText: '',          // (搜索栏已移除, 字段保留兼容旧缓存路径)
    weekPickerRange: [],     // 周次跳转选择器 (1-20)
    studentName: '',         // 学生姓名(顶部信息卡)
    studentId: '',           // 学号(顶部信息卡)

    // 自定义课程弹窗表单
    showCustomForm: false,
    formTitle: '添加自定义课程',
    formMode: 'custom',
    formCid: '',
    formOverrideKey: '',
    formName: '',
    formTeacher: '',
    formClassroom: '',
    formDayIdx: 0,
    formStartIdx: 0,
    formEndIdx: 0,
    formTypeIdx: 0,
    formWeekStartIdx: 0,    // 周次范围起(第1周)
    formWeekEndIdx: 19,     // 周次范围止(第20周, 默认全学期)
    formNote: '',
    formNoteScopeIdx: 0,
    dayOptions: DAY_OPTIONS,
    periodOptions: PERIOD_OPTIONS,
    weekTypeOptions: WEEK_TYPE_OPTIONS,
    noteScopeOptions: NOTE_SCOPE_OPTIONS,
    weekOptions: WEEK_OPTIONS,

    active: false            // 懒渲染: main 激活时才渲染内容
  },

  lifetimes: {
    attached() {
      // 缓存优先：打开只渲染本地缓存，网络仅在下拉刷新/学期切换时发生
      this._customs = []
      this._overrides = {}
      this._customizationVersion = 0
      this._loadLocalScheduleCustomizations()
      this._auditFavorites = this._readAuditFavorites()
      // 顶栏"今天"文案: 不依赖网络, 直接本地计算
      {
        const now = new Date()
        const wd = ['日', '一', '二', '三', '四', '五', '六'][now.getDay()]
        this.setData({ todayText: `今天 ${now.getMonth() + 1}月${now.getDate()}日 周${wd}` })
      }
      this.loadCachedData()
      this.loadFirstWeekDate()
      this.setData({
        weekPickerRange: Array.from({ length: 20 }, (_, i) => String(i + 1))
      })
      this._syncUser()
      this._ensureSemesterData()
      this._loadAuditFavorites()
      this._loadScheduleCustomizations()
    },
    detached() {
      if (this._weekAnimTimer) clearTimeout(this._weekAnimTimer)
      analytics.disconnectSlots(this)
    }
  },

  observers: {
    'showDetail, showCustomForm'() {
      this._syncPopupState()
    }
  },

  methods: {
    /**
     * 学期数据兜底: 已登录但本地缺学期/学期列表时后台静默补拉,
     * 避免顶栏一直"选择学期"、切换列表为空(清缓存/首次登录等场景)
     */
    async _ensureSemesterData() {
      if (!storage.hasSession()) return
      const app = getApp()
      if (app && typeof app.waitForSessionReady === 'function') {
        await app.waitForSessionReady()
        if (!storage.hasSession()) return
      }
      const hasCourses = (storage.getCached(this._coursesCacheKey()) || []).length > 0
      const hasSemester = !!this.data.semester
      const hasSemesters = this.data.semesters.length > 0
      if (!hasCourses || !hasSemester || !hasSemesters) {
        this.loadFromServer('', true)
      }
    },

    /** 由 main 页面调用: 每次被激活(滑动/点 tab 切换/从子页返回) */
    activate() {
      // 入场动画由 main 的 tabPageIn 统一播放，这里只切换挂载状态
      if (!this.data.active) this.setData({ active: true })
      // 课表不再放广告，仅保留底部历史库存统计标记
      analytics.observeSlots(this, [
        { id: 'slot-schedule-bottom', page: 'schedule', ad_type: 'native' }
      ])
      // 退出登录后清空上一用户数据(隐私)
      if (!storage.isLoggedIn()) {
        this.setData({ courses: [], filteredCourses: [], listDayGroups: [], studentName: '', studentId: '' })
        return
      }
      this.loadCachedData()            // 重新读缓存(登录后/刷新后数据自动生效)
      const app = getApp()
      // 仅当尚未选择学期时用全局值, 避免覆盖手动切换的学期
      if (app.globalData.semester && !this.data.semester) {
        this.setData({ semester: app.globalData.semester })
      }
      this._syncUser()
      this._loadAuditFavorites()
      this._loadLocalScheduleCustomizations()
      this._loadScheduleCustomizations()
      // 学期/学期列表仍缺失时静默补拉(登录后回到课表即补上)
      this._ensureSemesterData()
      // 从「我的」页设置第一周日期后回到课表, 自动刷新定位本周
      this.loadFirstWeekDate()
    },

    onWeekSwipeStart(e) {
      this._weekGesture = null
      if (this.data.loading || this.data.showDetail || this.data.showCustomForm) return
      const touches = e.touches || []
      if (touches.length !== 1) return
      const t = touches[0]
      this._weekGesture = {
        startX: t.clientX,
        startY: t.clientY,
        lastX: t.clientX,
        lastY: t.clientY,
        startTime: Date.now(),
        axis: ''
      }
    },

    onWeekSwipeMove(e) {
      const gesture = this._weekGesture
      if (!gesture) return
      const touches = e.touches || []
      if (touches.length !== 1) {
        gesture.axis = 'multi'
        return
      }
      const t = touches[0]
      gesture.lastX = t.clientX
      gesture.lastY = t.clientY
      if (gesture.axis) return
      const dx = t.clientX - gesture.startX
      const dy = t.clientY - gesture.startY
      const ax = Math.abs(dx)
      const ay = Math.abs(dy)
      if (ax < 10 && ay < 10) return
      if (ay > ax * 1.15) gesture.axis = 'vertical'
      else if (ax > ay * 1.6) gesture.axis = 'horizontal'
    },

    onWeekSwipeEnd(e) {
      const gesture = this._weekGesture
      this._weekGesture = null
      if (!gesture || gesture.axis === 'vertical' || gesture.axis === 'multi') return
      if (this.data.loading || this.data.showDetail || this.data.showCustomForm) return

      const touches = e.changedTouches || []
      if (touches.length !== 1) return
      const t = touches[0]
      const now = Date.now()
      const dx = t.clientX - gesture.startX
      const dy = t.clientY - gesture.startY
      const ax = Math.abs(dx)
      const ay = Math.abs(dy)
      const duration = now - gesture.startTime
      const speed = duration > 0 ? ax / duration : 0

      if (now < (this._weekSwipeLockUntil || 0)) return
      if (ax < 80 || ay > 28) return
      if (ax < ay * 2.2) return
      if (duration < 70 || duration > 700 || speed < 0.18) return

      this._weekSwipeLockUntil = now + 350
      if (dx < 0) this.nextWeek()
      else this.prevWeek()
    },

    onWeekSwipeCancel() {
      this._weekGesture = null
    },

    /** 同步学生姓名/学号到顶部信息卡 */
    _syncUser() {
      this.setData({
        studentName: storage.getStudentName(),
        studentId: storage.getStudentId()
      })
    },

    /** 获取校历设置并定位当前周（本地优先: 有缓存值立即渲染, 过期则后台静默刷新） */
    async loadFirstWeekDate() {
      const sid = storage.getStudentId() || 'guest'
      // 后端按学期存储 first_week_date, 缓存键必须带学期
      const semester = this.data.semester || storage.getSemester() || ''
      const cacheSemester = semester || 'default'
      const statusKey = 'cached_status_' + sid + '_' + cacheSemester
      const cache = storage.getCached(statusKey)
      const cachedVal = (cache && cache.first_week_date) || ''
      const age = cache && cache.t ? Date.now() - cache.t : Infinity

      if (cachedVal) {
        // 本地优先: 有缓存值(无论是否过期)立即渲染, 保证切换零等待
        this._applyFirstWeek(cachedVal, false)
        if (age < config.CACHE_TTL.status) return   // 新鲜: 零网络
        // 过期: 后台静默刷新, 不阻塞显示
        try {
          const res = await api.getStatus()
          if (res && res.first_week_date) {
            storage.setCached(statusKey, { t: Date.now(), first_week_date: res.first_week_date })
            if (res.first_week_date !== cachedVal) {
              this._applyFirstWeek(res.first_week_date, false)
            }
          }
        } catch (e) {
          // 静默: 继续显示本地值
        }
        return
      }

      // 无缓存值: 请求后端(失败用默认值兜底)
      try {
        const res = await api.getStatus()
        const firstWeekDate = (res && res.first_week_date) || getDefaultFirstWeekDate()
        if (res && res.first_week_date) {
          storage.setCached(statusKey, { t: Date.now(), first_week_date: res.first_week_date })
        }
        this._applyFirstWeek(firstWeekDate, !(res && res.first_week_date))
      } catch (e) {
        // 网络失败: 用默认值兜底定位
        this._applyFirstWeek(getDefaultFirstWeekDate(), false)
      }
      // 后端无值/网络失败 → 用教务教学周历校准(教务为准)
      await this._syncFirstWeekFromCalendar(semester, statusKey, '')
    },

    /** 从教务教学周历取第一周周一(后端 /api/calendar; 值由后端按"教务为准"落库) */
    async _syncFirstWeekFromCalendar(semester, statusKey, prevVal) {
      try {
        const cal = await api.getCalendar(semester)
        const fm = cal && cal.first_monday
        if (!fm) return false
        storage.setCached(statusKey, { t: Date.now(), first_week_date: fm })
        if (fm !== prevVal) this._applyFirstWeek(fm, false)
        return true
      } catch (e) {
        return false
      }
    },

    /** 应用第一周日期: 计算当前周并刷新显示(保留用户手动跳转的周次) */
    _applyFirstWeek(firstWeekDate, showHint) {
      const actualWeek = calcCurrentWeek(firstWeekDate)
      const todayDay = calcTodayDay()
      const now = nowDate()
      const weekday = ['日', '一', '二', '三', '四', '五', '六'][now.getDay()]
      const todayText = `今天 ${now.getMonth() + 1}月${now.getDate()}日 周${weekday}`
      // 仅首次设置或日期变化时定位本周; 否则保留用户当前查看的周次
      const firstTime = !this.data.firstWeekDate || this.data.firstWeekDate !== firstWeekDate
      const keepWeek = firstTime ? actualWeek : this.data.currentWeek
      this.setData({
        firstWeekDate,
        actualWeek,
        todayDay,
        todayText,
        currentWeek: keepWeek
      })
      // 如果已加载课程，重新过滤(用保留后的周次, 不覆盖用户跳转)
      if (this.data.courses.length > 0) {
        this.filterByWeek(keepWeek)
      }
      // 首次未设置时提示一次
      if (showHint && !this._weekHintShown) {
        this._weekHintShown = true
        wx.showToast({
          title: '未设置第一周日期,已默认本周为第 1 周;可在「我的」页设置',
          icon: 'none',
          duration: 3500
        })
      }
    },

    /** 课表缓存键按学期隔离(切换学期后不显示上一学期缓存) */
    _coursesCacheKey() {
      return 'cached_courses_' + (storage.getSemester() || 'default')
    },

    /** 从缓存加载 */
    loadCachedData() {
      const courses = storage.getCached(this._coursesCacheKey())
      const semester = storage.getSemester()
      const semesters = storage.getCached('semester_list') || []

      if (courses) {
        this._serverCourses = courses
        this._composeCourses()
        this.setData({ semester: semester || '' })
      } else if (semester && !this.data.semester) {
        // 无课程缓存时也补上学期文本(否则顶栏恒为"选择学期")
        this.setData({ semester })
      }
      if (semesters.length) {
        this.setData({ semesters })
      }
    },

    // ── 自定义课程/覆盖/备注: 账号级设置 + 本地缓存 ──
    _scheduleCustomizationCacheKey() {
      const sid = storage.getStudentId() || 'guest'
      const semester = this.data.semester || storage.getSemester() || 'default'
      return 'schedule_customizations_' + sid + '_' + semester
    },

    _emptyScheduleCustomization() {
      return {
        version: 0,
        custom_courses: [],
        overrides: {},
        updated_at: 0
      }
    },

    _loadLocalScheduleCustomizations() {
      const document = storage.getCached(this._scheduleCustomizationCacheKey())
      if (document) {
        this._customizationDirty = !!document.dirty
        this._applyScheduleCustomization(document)
      }
    },

    _applyScheduleCustomization(document) {
      const doc = document || this._emptyScheduleCustomization()
      this._customizationVersion = Number(doc.version || 0)
      this._overrides = Object.assign({}, doc.overrides || {})
      this._customs = (doc.custom_courses || []).map(course => Object.assign({}, course, {
        _custom: true,
        _cid: String(course.id || course._cid || ('c' + Date.now()))
      }))
      this._composeCourses()
    },

    _persistLocalScheduleCustomizations() {
      const document = {
        version: this._customizationVersion || 0,
        custom_courses: this._serializeCustomCourses(),
        overrides: Object.assign({}, this._overrides || {}),
        updated_at: Date.now(),
        dirty: !!this._customizationDirty
      }
      storage.setCached(this._scheduleCustomizationCacheKey(), document)
    },

    async _loadScheduleCustomizations() {
      if (this._loadingScheduleCustomizations) return this._loadingScheduleCustomizations
      const semester = this.data.semester || storage.getSemester()
      if (!semester) return null
      const app = getApp()
      if (app && typeof app.waitForSessionReady === 'function') {
        await app.waitForSessionReady()
      }
      if (!storage.hasSession()) return null
      this._loadingScheduleCustomizations = (async () => {
        try {
          if (this._customizationDirty) {
            await this._persistAndSaveScheduleCustomizations({ silent: true })
            return
          }
          const res = await api.getScheduleCustomizations(semester)
          if (res && res.success && (!res.semester || res.semester === semester)) {
            const document = {
              version: res.version || 0,
              custom_courses: res.custom_courses || [],
              overrides: res.overrides || {},
              updated_at: res.updated_at || 0
            }
            storage.setCached(this._scheduleCustomizationCacheKey(), document)
            this._customizationDirty = false
            this._applyScheduleCustomization(document)
            this._maybeOfferLegacyCustomMigration(document)
          }
        } catch (_e) {
          // 离线时继续使用账号+学期隔离的本地缓存
        } finally {
          this._loadingScheduleCustomizations = null
        }
      })()
      return this._loadingScheduleCustomizations
    },

    _maybeOfferLegacyCustomMigration(document) {
      if (!document || document.version > 0 || (document.custom_courses || []).length) return
      const sid = storage.getStudentId()
      if (!sid) return
      const promptKey = 'legacy_custom_courses_prompted_' + sid
      if (storage.get(promptKey, false)) return
      const legacy = storage.get(CUSTOM_KEY, [])
      if (!Array.isArray(legacy) || !legacy.length) return
      storage.set(promptKey, true)
      wx.showModal({
        title: '迁移自定义课程',
        content: '检测到旧版本保存在本机的自定义课程。是否迁移到当前学号？',
        confirmText: '迁移',
        success: (result) => {
          if (!result.confirm) return
          this._customs = legacy.map((course, index) => Object.assign({}, course, {
            _custom: true,
            _cid: String(course._cid || course.id || ('legacy' + Date.now() + index))
          }))
          this._composeCourses()
          this._persistAndSaveScheduleCustomizations()
        }
      })
    },

    _serializeCustomCourses() {
      return (this._customs || []).map(course => ({
        id: String(course._cid || course.id || ('c' + Date.now())),
        name: String(course.name || '').trim(),
        teacher: String(course.teacher || '').trim(),
        classroom: String(course.classroom || '').trim(),
        day: Number(course.day || course.day_of_week || 1),
        start: Number(course.start || course.start_period || 1),
        end: Number(course.end || course.end_period || 1),
        weeks: String(course.weeks || '1-20').trim(),
        week_type: Number(course.week_type || 0),
        note: String(course.note || course._note || '').trim(),
        weekly_notes: cleanWeeklyNotes(course.weekly_notes || course._weeklyNotes),
        course_type: String(course.course_type || '自定义'),
        credits: String(course.credits || '')
      }))
    },

    async _persistAndSaveScheduleCustomizations(options) {
      const opts = options || {}
      this._customizationDirty = true
      this._persistLocalScheduleCustomizations()
      if (!storage.hasSession()) return { success: true, local: true }
      const semester = this.data.semester || storage.getSemester()
      if (!semester) return { success: false, message: '请先选择学期' }
      try {
        const res = await api.saveScheduleCustomizations({
          base_version: this._customizationVersion || 0,
          semester,
          custom_courses: this._serializeCustomCourses(),
          overrides: this._overrides || {}
        })
        if (res && res.success) {
          const document = {
            version: res.version || (this._customizationVersion + 1),
            custom_courses: res.custom_courses || [],
            overrides: res.overrides || {},
            updated_at: res.updated_at || Date.now()
          }
          storage.setCached(this._scheduleCustomizationCacheKey(), document)
          this._customizationDirty = false
          this._persistLocalScheduleCustomizations()
          this._applyScheduleCustomization(document)
          return res
        }
        if (res && res.status_code === 409) {
          const document = {
            version: res.version || 0,
            custom_courses: res.custom_courses || [],
            overrides: res.overrides || {},
            updated_at: res.updated_at || 0
          }
          storage.setCached(this._scheduleCustomizationCacheKey(), document)
          this._customizationDirty = false
          this._persistLocalScheduleCustomizations()
          this._applyScheduleCustomization(document)
          if (!opts.silentConflict) {
            wx.showToast({ title: '设置已在其他设备更新，请重新操作', icon: 'none' })
          }
        } else if (!opts.silent && res && res.message) {
          wx.showToast({ title: res.message, icon: 'none' })
        }
        return res
      } catch (e) {
        if (!opts.silent) wx.showToast({ title: '已保存到本机，联网后再同步', icon: 'none' })
        return { success: false, message: e.message }
      }
    },

    _auditFavoritesCacheKey() {
      const sid = storage.getStudentId() || 'guest'
      const semester = storage.getSemester() || 'default'
      return 'audit_favorites_' + sid + '_' + semester
    },

    _readAuditFavorites() {
      const cached = storage.getCached(this._auditFavoritesCacheKey())
      return Array.isArray(cached) ? cached : []
    },

    async _loadAuditFavorites() {
      const cached = this._readAuditFavorites()
      this._auditFavorites = cached
      this._composeCourses()
      const app = getApp()
      if (app && typeof app.waitForSessionReady === 'function') {
        await app.waitForSessionReady()
      }
      if (!storage.hasSession()) return
      try {
        const res = await api.listAuditFavorites({
          semester: storage.getSemester() || ''
        })
        if (res && res.success && Array.isArray(res.favorites)) {
          this._auditFavorites = res.favorites
          storage.setCached(this._auditFavoritesCacheKey(), res.favorites)
          this._composeCourses()
        }
      } catch (_e) {
        // 离线时继续使用本地收藏缓存
      }
    },

    /** 合并并重渲染: 教务课(基础) + 自定义课 + 蹭课收藏 */
    _composeCourses() {
      const auditCourses = []
      const seen = new Set()
      const currentWeek = Number(this.data.currentWeek || 1)
      const remoteCourses = (this._serverCourses || []).map(course => {
        const key = scheduleCourseKey(course)
        const override = (this._overrides || {})[key] || {}
        const merged = Object.assign({}, course, {
          _remote: true,
          _overrideKey: key
        })
        ;['name', 'teacher', 'classroom', 'weeks'].forEach(field => {
          if (String(override[field] || '').trim()) merged[field] = String(override[field]).trim()
        })
        ;[['day', 'day'], ['start', 'start'], ['end', 'end']].forEach(pair => {
          const value = Number(override[pair[0]] || 0)
          if (value > 0) merged[pair[1]] = value
        })
        if (Object.prototype.hasOwnProperty.call(override, 'week_type')) {
          merged.week_type = Number(override.week_type) || 0
        }
        merged._note = String(override.note || '').trim()
        merged._weeklyNotes = cleanWeeklyNotes(override.weekly_notes)
        merged._noteText = merged._weeklyNotes[String(currentWeek)] || merged._note
        return merged
      })
      const customCourses = (this._customs || []).map(course => {
        const weeklyNotes = cleanWeeklyNotes(course.weekly_notes || course._weeklyNotes)
        return Object.assign({}, course, {
          _custom: true,
          _note: String(course.note || course._note || '').trim(),
          _weeklyNotes: weeklyNotes,
          _noteText: weeklyNotes[String(currentWeek)] || String(course.note || course._note || '').trim()
        })
      })
      const ownCourses = remoteCourses.concat(customCourses)
      ;(this._auditFavorites || []).forEach(favorite => {
        const marked = auditCourseUtil.markScheduleConflicts(
          favorite, ownCourses)
        auditCourseUtil.flattenFavorite(marked).forEach(course => {
          const key = [
            course.name, course.day, course.start, course.end,
            course.weeks, course.teacher, course.classroom
          ].join('|')
          if (seen.has(key)) return
          seen.add(key)
          auditCourses.push(course)
        })
      })
      const merged = ownCourses.concat(auditCourses)
      this.setData({ courses: merged })
      this.filterByWeek(this.data.currentWeek)
    },

    /** 打开添加/编辑自定义课程弹窗 */
    onAddCustom() {
      this._openCustomForm(null)
    },

    _openCustomForm(course) {
      const has = !!course
      const isRemote = !!(has && course._remote)
      // 周次范围: 解析存量 weeks(如 "3-16"/"1-20"), 默认全学期
      let ws = 1
      let we = 20
      if (has) {
        const m = /(\d{1,2})\s*[-~至]\s*(\d{1,2})/.exec(String(course.weeks || ''))
        if (m) {
          ws = Math.max(1, Math.min(20, parseInt(m[1], 10) || 1))
          we = Math.max(ws, Math.min(20, parseInt(m[2], 10) || 20))
        }
      }
      this.setData({
        showCustomForm: true,
        formTitle: has ? (isRemote ? '编辑课程显示' : '编辑自定义课程') : '添加自定义课程',
        formMode: isRemote ? 'override' : 'custom',
        formCid: has ? String(course._cid || '') : '',
        formOverrideKey: isRemote ? String(course._overrideKey || scheduleCourseKey(course)) : '',
        formName: has ? (course.name || '') : '',
        formTeacher: has ? (course.teacher || '') : '',
        formClassroom: has ? (course.classroom || '') : '',
        formDayIdx: has ? Math.max(0, ((course.day || course.day_of_week) || 1) - 1)
          : Math.max(0, (this.data.todayDay || 1) - 1),
        formStartIdx: has ? Math.max(0, ((course.start || course.start_period) || 1) - 1) : 0,
        formEndIdx: has ? Math.max(0, ((course.end || course.end_period) || 1) - 1) : 1,
        formTypeIdx: has ? (course.week_type || 0) : 0,
        formWeekStartIdx: ws - 1,
        formWeekEndIdx: we - 1,
        formNote: has ? String(course._note || course.note || '') : '',
        formNoteScopeIdx: 0
      })
    },

    closeCustomForm() {
      this.setData({ showCustomForm: false })
    },

    onCustomFormVisibleChange(e) {
      if (!(e.detail && e.detail.visible)) this.closeCustomForm()
    },

    onFormName(e) { this.setData({ formName: e.detail.value }) },
    onFormTeacher(e) { this.setData({ formTeacher: e.detail.value }) },
    onFormClassroom(e) { this.setData({ formClassroom: e.detail.value }) },
    onFormDay(e) { this.setData({ formDayIdx: Number(e.detail.value) }) },
    onFormStart(e) {
      let s = Number(e.detail.value)
      const end = this.data.formEndIdx
      if (s > end) s = end   // 起 <= 止
      this.setData({ formStartIdx: s })
    },
    onFormEnd(e) {
      let en = Number(e.detail.value)
      const start = this.data.formStartIdx
      if (en < start) en = start
      this.setData({ formEndIdx: en })
    },
    onFormType(e) { this.setData({ formTypeIdx: Number(e.detail.value) }) },
    onFormNote(e) { this.setData({ formNote: e.detail.value }) },
    onFormNoteScope(e) { this.setData({ formNoteScopeIdx: Number(e.detail.value) }) },
    onFormWeekStart(e) {
      let s = Number(e.detail.value)
      const end = this.data.formWeekEndIdx
      if (s > end) s = end   // 起 <= 止
      this.setData({ formWeekStartIdx: s })
    },
    onFormWeekEnd(e) {
      let en = Number(e.detail.value)
      const start = this.data.formWeekStartIdx
      if (en < start) en = start
      this.setData({ formWeekEndIdx: en })
    },

    /** 保存自定义课程(新增/编辑) */
    onSaveCustom() {
      const name = (this.data.formName || '').trim()
      if (!name) {
        wx.showToast({ title: '请填写课程名称', icon: 'none' })
        return
      }
      const typeMap = [0, 1, 2]
      // 周次范围(与单/双周类型组合): 如 "3-16" + 单周 → 第3-16周中的单周
      const ws = this.data.formWeekStartIdx + 1
      const we = this.data.formWeekEndIdx + 1
      const weeks = `${ws}-${we}`
      const weeklyNotes = {}
      const currentWeek = Number(this.data.currentWeek || 1)
      if (this.data.formMode === 'override') {
        const existing = this._overrides[this.data.formOverrideKey] || {}
        Object.assign(weeklyNotes, cleanWeeklyNotes(existing.weekly_notes))
      } else {
        const existing = (this._customs || []).find(c => String(c._cid) === this.data.formCid)
        Object.assign(weeklyNotes, cleanWeeklyNotes(existing && (existing.weekly_notes || existing._weeklyNotes)))
      }
      const noteScope = Number(this.data.formNoteScopeIdx || 0)
      const note = String(this.data.formNote || '').trim()
      let wholeNote = noteScope === 0 ? note : ''
      if (noteScope === 1) {
        if (note) weeklyNotes[String(currentWeek)] = note
        else delete weeklyNotes[String(currentWeek)]
      }
      if (this.data.formMode === 'override') {
        const existing = this._overrides[this.data.formOverrideKey] || {}
        if (noteScope === 1) wholeNote = String(existing.note || '')
        this._overrides[this.data.formOverrideKey] = {
          name,
          teacher: (this.data.formTeacher || '').trim(),
          classroom: (this.data.formClassroom || '').trim(),
          day: this.data.formDayIdx + 1,
          start: this.data.formStartIdx + 1,
          end: this.data.formEndIdx + 1,
          weeks,
          week_type: typeMap[this.data.formTypeIdx] || 0,
          note: wholeNote,
          weekly_notes: weeklyNotes
        }
        this.setData({ showCustomForm: false })
        this._composeCourses()
        this._persistAndSaveScheduleCustomizations()
        wx.showToast({ title: '已保存', icon: 'success' })
        return
      }
      const rec = {
        _custom: true,
        _cid: this.data.formCid || ('c' + Date.now()),
        name,
        teacher: (this.data.formTeacher || '').trim(),
        classroom: (this.data.formClassroom || '').trim(),
        day: this.data.formDayIdx + 1,
        start: this.data.formStartIdx + 1,
        end: this.data.formEndIdx + 1,
        weeks,
        week_type: typeMap[this.data.formTypeIdx] || 0,
        course_type: '自定义',
        credits: '',
        note: wholeNote,
        weekly_notes: weeklyNotes
      }
      const list = (this._customs || []).filter(c => String(c._cid) !== rec._cid)
      list.push(rec)
      this._customs = list
      this.setData({ showCustomForm: false })
      this._composeCourses()
      this._persistAndSaveScheduleCustomizations()
      wx.showToast({ title: '已保存', icon: 'success' })
    },

    /** 删除自定义课程(弹窗内/详情内) */
    onDeleteCustom(e) {
      const cid = String((e && e.currentTarget.dataset.cid) || this.data.formCid || '')
      if (!cid) return
      wx.showModal({
        title: '删除自定义课程',
        content: '确认删除这门自定义课程？',
        confirmColor: '#DC2626',
        success: (r) => {
          if (!r.confirm) return
          this._customs = (this._customs || []).filter(c => String(c._cid) !== cid)
          this.setData({ showCustomForm: false, showDetail: false })
          this._composeCourses()
          this._persistAndSaveScheduleCustomizations()
          wx.showToast({ title: '已删除', icon: 'none' })
        }
      })
    },

    onResetRemoteOverride() {
      const key = String(this.data.formOverrideKey || '')
      if (!key) return
      wx.showModal({
        title: '恢复教务显示',
        content: '确认移除这门课程的本地修改和备注？',
        confirmColor: '#DC2626',
        success: (result) => {
          if (!result.confirm) return
          delete this._overrides[key]
          this.setData({ showCustomForm: false })
          this._composeCourses()
          this._persistAndSaveScheduleCustomizations()
          wx.showToast({ title: '已恢复', icon: 'none' })
        }
      })
    },

    /** 从课程详情进入编辑 */
    onEditCustom() {
      const course = this.data.detailCourse
      this.setData({ showDetail: false })
      if (course && (course._custom || course._remote)) this._openCustomForm(course)
    },

    /** 从服务器加载（semester 参数可显式指定, 不依赖 storage 时序; silent 为后台静默模式） */
    async loadFromServer(semester, silent) {
      if (!silent) this.setData({ loading: true })
      try {
        const [res, semRes] = await Promise.all([
          api.getCourses(semester),   // 切换学期时显式传参, 确保请求目标学期
          api.getSemesters()
        ])
        if (res.success && res.courses) {
          this._serverCourses = res.courses
          this.setData({
            semester: res.semester || this.data.semester,
            loading: false
          })
          // 缓存键带学期: 按实际返回的学期写缓存(只存教务课, 自定义课独立存储)
          const cacheSem = res.semester || storage.getSemester() || 'default'
          storage.setCached('cached_courses_' + cacheSem, res.courses)
          if (res.semester) {
            storage.setSemester(res.semester)
            getApp().globalData.semester = res.semester   // 同步全局
          }
          this._composeCourses()
        } else {
          this.setData({ loading: false })
          if (!silent && !res.success && res.message) {
            wx.showToast({ title: res.message, icon: 'none' })
          }
        }

        if (semRes.success && semRes.semesters) {
          this.setData({ semesters: semRes.semesters })
          storage.setCached('semester_list', semRes.semesters)
        } else if (!this.data.semesters.length) {
          // 学期列表接口不可用时的本地兜底(与后端生成规则一致:
          // 当前学年 ±2 年的秋/春学期), 保证切换界面始终可见学期
          const cur = this.data.semester || storage.getSemester() || ''
          const m = /^(\d{4})/.exec(cur)
          const y = m ? parseInt(m[1], 10) : new Date().getFullYear()
          const fallback = []
          for (let yy = y - 2; yy <= y + 2; yy++) {
            fallback.push(`${yy}-${yy + 1}-1`, `${yy}-${yy + 1}-2`)
          }
          this.setData({ semesters: fallback })
          storage.setCached('semester_list', fallback)
        }
      } catch (e) {
        this.setData({ loading: false })
        if (!silent) wx.showToast({ title: '加载失败', icon: 'none' })
      }
    },

    /** 按周次过滤课程；week 非法时兜底为 1，避免显示 null 周 */
    filterByWeek(week) {
      const w = (typeof week === 'number' && !isNaN(week) && week >= 1 && week <= 20) ? week : 1
      // 当前周日期范围
      let weekRange = ''
      if (this.data.firstWeekDate) {
        const s = getDateLabel(this.data.firstWeekDate, w, 1)
        const e = getDateLabel(this.data.firstWeekDate, w, 7)
        if (s && e) weekRange = `${s} - ${e}`
      }
      let filtered = this.data.courses.filter(c => {
        if (c.week_type === 1 && w % 2 === 0) return false
        if (c.week_type === 2 && w % 2 === 1) return false
        return isWeekInRange(w, c.weeks)
      })

      // 课程配色: 不同课不同色(按课程名稳定分配; 网格/列表共用)
      // 上下课钟点: 与网格时间列同一作息(45 分钟/节)
      // ⚠️ 派生字段一律重算: 本地自定义课程/缓存里可能残留旧钟点(旧格式或旧作息),
      //    若用 if(!c._clock) 跳过, 会永久显示"之前的时间"(改了代码也不更新)
      filtered.forEach(c => {
        const cs = c.start || c.start_period
        const ce = c.end || c.end_period

        const pal = courseColors(c.name)
        c._bg = pal.bg
        c._bar = pal.bar
        c._text = pal.text

        c._clock = cs ? periodStart(cs) : ''   // 仅显示上课时间 xx.xx
        const range = (cs && ce) ? `${cs}-${ce}节` : ''
        c._periodLabel = (range && c._clock) ? `${range} · ${c._clock}` : (range || c._clock)
        c._noteText = (c._weeklyNotes && c._weeklyNotes[String(w)]) || c._note || ''
      })

      // 构建列表视图分组（按天分组 + 去重）
      const listDayGroups = this._buildListGroups(filtered)

      this.setData({ filteredCourses: filtered, currentWeek: w, listDayGroups, weekRange })
      this._buildToday(filtered, w)
      // 像素字体按需子集: 延后 2.5s 再发, 避免和用户刚点的"刷新数据"抢带宽/线程
      // (字符没变时内部直接返回, 不重复请求)
      try {
        const text = (this.data.courses || [])
          .map((c) => `${c.name || ''}${c.teacher || ''}${c.classroom || ''}`)
          .join('')
        if (text) {
          if (this._fontTimer) clearTimeout(this._fontTimer)
          // 启动/切周: 只用本地缓存, 不发请求
          this._fontTimer = setTimeout(() => font.loadForText(text), 2500)
        }
      } catch (e) { /* 字体只是观感, 失败不影响功能 */ }
    },

    /**
     * 今日课程卡片: 只在本周显示, 列出今天课程并标出"下一节"。
     * 数据来自 filterByWeek 的过滤结果(已含周次/单双周过滤与配色)。
     */
    _buildToday(filtered, w) {
      const today = Number(this.data.todayDay) || 0
      const empty = { show: false, count: 0, weekday: '', courses: [] }
      if (!today || w !== this.data.actualWeek) {
        if (this.data.today.show) this.setData({ today: empty })
        return
      }
      const DAY = ['', '周一', '周二', '周三', '周四', '周五', '周六', '周日']
      const list = (filtered || [])
        .filter(c => Number(c.day) === today)
        .sort((a, b) => ((a.start || a.start_period || 0) - (b.start || b.start_period || 0)))
        .map(c => ({
          name: c.name || '',
          room: c.classroom || '',
          period: c._periodLabel || '',
          clock: (c._clock || '').replace('.', ':'),
          bar: c._bar || '#3B82F6',
          text: c._text || '#2563EB'
        }))
      // 下一节: 今天的课里, 上课钟点晚于当前时间的最近一节
      const now = nowDate()
      const hhmm = ('0' + now.getHours()).slice(-2) + ':' + ('0' + now.getMinutes()).slice(-2)
      let nextIdx = -1
      list.forEach((c, i) => { if (nextIdx < 0 && c.clock && c.clock > hhmm) nextIdx = i })
      list.forEach((c, i) => { c.isNext = (i === nextIdx) })
      this.setData({ today: { show: true, count: list.length, weekday: DAY[today] || '', courses: list } })
    },

    /**
     * 构建列表视图数据：按天分组，同一课程多节次去重
     * 参考桌面端 renderListView() 的去重逻辑
     */
    _buildListGroups(courses) {
      const DAY_NAMES = ['', '周一', '周二', '周三', '周四', '周五', '周六', '周日']
      const groups = []

      for (let d = 1; d <= 7; d++) {
        const dayCourses = courses.filter(c => (c.day || c.day_of_week) === d)
        if (dayCourses.length === 0) continue

        // 去重：同一课程名+起始节次保留一条
        const seen = new Set()
        const unique = []
        for (const c of dayCourses) {
          const key = `${c.name}-${c.start || c.start_period}-${c.end || c.end_period}`
          if (!seen.has(key)) {
            seen.add(key)
            unique.push(c)
          }
        }
        unique.sort((a, b) => (a.start || a.start_period) - (b.start || b.start_period))

        groups.push({ day: d, dayName: DAY_NAMES[d], courses: unique })
      }

      return groups
    },

    /** 切换视图模式 */
    switchView(e) {
      const mode = e.currentTarget.dataset.mode
      this.setData({ viewMode: mode })
    },

    /** 周次跳转 */
    onJumpWeek(e) {
      const idx = e.detail.value
      const week = parseInt(this.data.weekPickerRange[idx]) || 1
      const delta = week - (this.data.currentWeek || 1)
      if (delta) this.switchWeek(delta)
    },

    /** 切换学期（显式传学期请求数据 + 自动从教务拉取该学期课表） */
    async onSemesterChange(e) {
      const idx = e.detail.value
      const semester = this.data.semesters[idx]
      if (semester && semester !== this.data.semester) {
        try {
          const res = await api.setSemester(semester)
          if (res && res.success) {
            this.setData({ semester, loading: true })
            getApp().globalData.semester = semester   // 同步全局, 防止 activate 覆盖回旧学期
            this._customs = []
            this._overrides = {}
            this._customizationVersion = 0
            this._loadingScheduleCustomizations = null
            this._loadLocalScheduleCustomizations()
            this._loadScheduleCustomizations()
            // 自动从教务拉取该学期课表(避免无缓存学期显示空白, 需手动下拉)
            const r = await api.refreshSchedule()
            this.setData({ loading: false })
            if (r && r.success && r.refreshed !== false) {
              wx.showToast({ title: `已获取 ${r.count || 0} 门课程`, icon: 'success' })
            } else if (r && r.success && r.refreshed === false) {
              wx.showToast({ title: r.message || '当前显示服务器已同步数据', icon: 'none' })
            } else {
              wx.showToast({ title: (r && r.message) || '获取课表失败', icon: 'none' })
            }
            this.loadFirstWeekDate()        // 刷新该学期第一周日期(周次下方日期随学期切换)
            this.loadFromServer(semester)   // 显式传参加载最新数据
            this._loadAuditFavorites()      // 收藏数据按新学期的缓存/接口重新加载
          } else {
            wx.showToast({ title: (res && res.message) || '切换学期失败', icon: 'none' })
          }
        } catch (e) {
          this.setData({ loading: false })
          wx.showToast({ title: '切换学期失败', icon: 'none' })
        }
      }
    },

    /**
     * 带动画切换周次: delta>0 下一周(内容从右滑入), delta<0 上一周(从左滑入)。
     * 课表页横滑、◀▶ 按钮、周次选择器共用同一实现。
     */
    switchWeek(delta) {
      const cur = this.data.currentWeek || 1
      const w = Math.max(1, Math.min(20, cur + delta))
      if (w === cur) return
      const anim = delta > 0 ? 'from-right' : 'from-left'
      // 先清空动画类, 下一拍再挂上 —— 连续切换时动画能重新播放
      if (this._weekAnimTimer) clearTimeout(this._weekAnimTimer)
      this.setData({ weekAnim: '' })
      this._weekAnimTimer = setTimeout(() => {
        this.setData({ weekAnim: anim })
        this.filterByWeek(w)
        this._weekAnimTimer = setTimeout(() => this.setData({ weekAnim: '' }), 300)
      }, 20)
    },

    /** 上一周(带动画) */
    prevWeek() {
      this.switchWeek(-1)
    },

    /** 下一周(带动画) */
    nextWeek() {
      this.switchWeek(1)
    },

    /** 手动刷新(主动操作, 显示反馈; 防重复点击) */
    async onRefresh() {
      if (this.data.loading) return
      // 用户主动刷新: 顺带向服务器要一次当前字体档位的子集(覆盖本地缓存)
      try {
        const ft = (this.data.courses || [])
          .map((c) => `${c.name || ''}${c.teacher || ''}${c.classroom || ''}`)
          .join('')
        if (ft) font.loadForText(ft, { force: true })
      } catch (e) { /* 字体失败不影响刷新 */ }
      if (!storage.isLoggedIn()) {
        wx.showToast({ title: '请先在"我的"页面登录', icon: 'none' })
        return
      }
      this.setData({ loading: true })
      try {
        const res = await api.refreshSchedule()
        this.setData({ loading: false })
        if (res && res.success && res.refreshed !== false) {
          analytics.refreshResult('schedule', true, 'schedule')
          wx.showToast({ title: `已刷新 ${res.count || 0} 门课程`, icon: 'success' })
          this.loadFromServer()
        } else if (res && res.success && res.refreshed === false) {
          analytics.refreshResult('schedule', false, 'schedule')
          wx.showToast({ title: res.message || '当前显示服务器已同步数据', icon: 'none' })
          this.loadFromServer('', true)
        } else {
          analytics.refreshResult('schedule', false, 'schedule')
          wx.showToast({ title: (res && res.message) || '刷新失败', icon: 'none' })
        }
      } catch (e) {
        this.setData({ loading: false })
        analytics.refreshResult('schedule', false, 'schedule')
        wx.showToast({ title: '刷新失败', icon: 'none' })
      }
    },

    /** 点击课程卡片 — 打开详情弹窗 */
    onCourseTap(e) {
      // 网格视图通过组件 triggerEvent 传 e.detail
      // 列表视图通过 data-course 传 e.currentTarget.dataset.course
      const course = e.detail || e.currentTarget.dataset.course
      if (course) {
        const DAY = ['', '周一', '周二', '周三', '周四', '周五', '周六', '周日']
        const d = course.day || course.day_of_week || 0
        const s = course.start || course.start_period
        const en = course.end || course.end_period
        const weeksRaw = String(course.weeks || '1-18')
        const enriched = {
          ...course,
          _dayName: DAY[d] || '',
          _timeText: s ? `第${s}~${en}节 · ${periodStart(s)}` : '',
          _weeksText: weeksRaw.includes('周') ? weeksRaw : `第${weeksRaw}周`
        }
        this.setData({
          showDetail: true,
          detailCourse: enriched
        })
      }
    },

    /** 打开蹭课收藏视图。 */
    onOpenAuditFavorites() {
      this.triggerEvent('auditfavorites')
    },

    /** 关闭课程详情 */
    closeDetail() {
      this.setData({ showDetail: false })
    },

    /** 弹层/选择器开关唯一真值来源：任一浮层可见即通知主页面隐藏浮动 TabBar */
    _syncPopupState() {
      const open = !!(this.data.showDetail || this.data.showCustomForm || this._pickerOpen)
      if (open === this._popupOpen) return
      this._popupOpen = open
      this.triggerEvent('popupstate', { open })
    },

    /** 选择器（ui-picker）可见性变化：并入浮层状态，避免底栏覆盖选择器 */
    onPickerVisibleChange(e) {
      this._pickerOpen = !!(e && e.detail && e.detail.visible)
      this._syncPopupState()
    },

    onDetailVisibleChange(e) {
      if (!(e.detail && e.detail.visible)) this.closeDetail()
    }
  }
})
