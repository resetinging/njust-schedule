const api = require('../../utils/api')
const storage = require('../../utils/storage')
const font = require('../../utils/font')
const {
  calcCurrentWeek,
  calcTodayDay,
  getDefaultFirstWeekDate,
  formatDate,
  parseDateStr
} = require('../../utils/date')

const WEEK_OPTIONS = Array.from({ length: 30 }, (_, index) => '第' + (index + 1) + '周')
const WEEKDAY_LABELS = ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六']

function normalizeWeeks(value) {
  const normalized = String(value || '')
    .replace(/[（）()]/g, '')
    .replace(/周/g, '')
    .replace(/第/g, '')
    .replace(/[，、；;]/g, ',')
    .replace(/[～~—–至]/g, '-')
    .replace(/\s/g, '')
  return normalized || '1-20'
}

function formatUpdated(value) {
  const ts = Number(value || 0) * 1000
  if (!ts) return '尚未同步'
  const date = new Date(ts)
  const pad = n => (n < 10 ? '0' : '') + n
  return date.getFullYear() + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate()) +
    ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes())
}

function teacherDateLabel(value, week) {
  const date = parseDateStr(value)
  if (!date) return ''
  return (date.getMonth() + 1) + '月' + date.getDate() + '日 ' +
    WEEKDAY_LABELS[date.getDay()] + ' · 第' + week + '周'
}

Component({
  options: { styleIsolation: 'apply-shared' },

  properties: {
    mode: { type: String, value: 'room' },
    embedded: { type: Boolean, value: false }
  },

  data: {
    statusBarHeight: 20,
    navBarHeight: 44,
    navRight: 96,
    loggedIn: true,
    title: '教室课表',
    fieldLabel: '教室',
    placeholder: '输入教室，如 Ⅳ-A101',
    queryIcon: 'building',
    queryValue: '',
    suggestions: [],
    suggestionsLoading: false,
    loading: false,
    searched: false,
    pending: false,
    stale: false,
    errorMsg: '',
    courses: [],
    resultSummary: '',
    updatedText: '',
    weekOptions: WEEK_OPTIONS,
    weekIndex: 0,
    selectedDate: '',
    selectedDateLabel: '',
    calendarVisible: false,
    calendarMinDate: '',
    calendarMaxDate: '',
    quickWeekOffset: 0,
    currentWeek: 1,
    actualWeek: 1,
    todayDay: calcTodayDay(),
    firstWeekDate: ''
  },

  lifetimes: {
    attached() {
      let statusBarHeight = 20
      let navBarHeight = 44
      let navRight = 96
      try {
        const win = wx.getWindowInfo()
        const menu = wx.getMenuButtonBoundingClientRect()
        statusBarHeight = win.statusBarHeight || statusBarHeight
        if (menu && menu.height && menu.top) {
          navBarHeight = (menu.top - statusBarHeight) * 2 + menu.height
          navRight = Math.max(88, win.windowWidth - menu.left + 8)
        }
      } catch (e) { /* 使用默认安全区 */ }
      const teacherMode = this.properties.mode === 'teacher'
      this.setData({
        fontClass: font.getClass(),
        statusBarHeight,
        navBarHeight,
        navRight,
        loggedIn: storage.isLoggedIn(),
        title: teacherMode ? '教师课表' : '教室课表',
        fieldLabel: teacherMode ? '教师' : '教室',
        placeholder: teacherMode ? '输入教师姓名，如 张三' : '输入教室，如 Ⅳ-A101',
        queryIcon: teacherMode ? 'user' : 'building'
      })
      if (storage.isLoggedIn()) this._loadCalendar()
    },
    detached() {
      if (this._suggestTimer) clearTimeout(this._suggestTimer)
      this._suggestSeq = (this._suggestSeq || 0) + 1
      this._querySeq = (this._querySeq || 0) + 1
    }
  },

  methods: {
    goBack() {
      this.triggerEvent('close')
    },

    goLogin() {
      this.triggerEvent('login')
    },

    async _loadCalendar() {
      let firstWeekDate = ''
      try {
        const app = getApp()
        if (app && typeof app.waitForSessionReady === 'function') await app.waitForSessionReady()
        const status = await api.getStatus()
        if (status && status.first_week_date) firstWeekDate = status.first_week_date
      } catch (e) { /* 使用默认周次 */ }
      if (!firstWeekDate) firstWeekDate = getDefaultFirstWeekDate()
      const actualWeek = Math.max(1, Math.min(30, calcCurrentWeek(firstWeekDate)))
      const firstMonday = parseDateStr(firstWeekDate)
      const weekMonday = firstMonday
        ? new Date(firstMonday.getFullYear(), firstMonday.getMonth(), firstMonday.getDate() + (actualWeek - 1) * 7)
        : null
      const lastDate = firstMonday
        ? new Date(firstMonday.getFullYear(), firstMonday.getMonth(), firstMonday.getDate() + 30 * 7 - 1)
        : null
      const selectedDate = weekMonday ? formatDate(weekMonday) : ''
      this.setData({
        firstWeekDate,
        actualWeek,
        currentWeek: actualWeek,
        weekIndex: actualWeek - 1,
        selectedDate,
        selectedDateLabel: selectedDate ? teacherDateLabel(selectedDate, actualWeek) : '',
        calendarMinDate: firstMonday ? firstWeekDate : '',
        calendarMaxDate: lastDate ? formatDate(lastDate) : '',
        quickWeekOffset: 0
      })
    },

    onInput(e) {
      const value = String((e.detail && e.detail.value) || '')
      if (this.data.loading) this._querySeq = (this._querySeq || 0) + 1
      this.setData({
        queryValue: value,
        suggestions: [],
        loading: false,
        errorMsg: ''
      })
      if (this._suggestTimer) clearTimeout(this._suggestTimer)
      if (!value.trim()) {
        this.setData({ suggestionsLoading: false })
        return
      }
      this._suggestTimer = setTimeout(() => this._loadSuggestions(value), 260)
    },

    onConfirmInput() {
      this.search()
    },

    onClearInput() {
      if (this._suggestTimer) clearTimeout(this._suggestTimer)
      this._suggestSeq = (this._suggestSeq || 0) + 1
      if (this.data.loading) this._querySeq = (this._querySeq || 0) + 1
      this.setData({
        queryValue: '',
        suggestions: [],
        suggestionsLoading: false,
        loading: false,
        errorMsg: ''
      })
    },

    async _loadSuggestions(value) {
      const keyword = String(value || '').trim()
      if (!keyword) return
      const seq = (this._suggestSeq = (this._suggestSeq || 0) + 1)
      this.setData({ suggestionsLoading: true })
      try {
        const res = await api.listAuditOptions({
          semester: storage.getSemester() || '',
          field: this.properties.mode === 'teacher' ? 'teacher' : 'classroom',
          q: keyword,
          limit: 20
        })
        if (seq !== this._suggestSeq) return
        this.setData({
          suggestionsLoading: false,
          suggestions: res && res.success ? (res.options || []) : []
        })
      } catch (e) {
        if (seq !== this._suggestSeq) return
        this.setData({ suggestionsLoading: false, suggestions: [] })
      }
    },

    onPickSuggestion(e) {
      const value = String(e.currentTarget.dataset.value || '')
      if (!value) return
      if (this._suggestTimer) clearTimeout(this._suggestTimer)
      this._suggestSeq = (this._suggestSeq || 0) + 1
      this.setData({ queryValue: value, suggestions: [] })
      this.search()
    },

    onWeekChange(e) {
      const index = Math.max(0, Math.min(29, Number(e.detail.value)))
      this._selectWeek(index)
    },

    _selectWeek(index) {
      const firstMonday = parseDateStr(this.data.firstWeekDate)
      const target = firstMonday
        ? new Date(firstMonday.getFullYear(), firstMonday.getMonth(), firstMonday.getDate() + index * 7)
        : null
      const selectedDate = target ? formatDate(target) : this.data.selectedDate
      this.setData({
        weekIndex: index,
        currentWeek: index + 1,
        selectedDate,
        selectedDateLabel: selectedDate ? teacherDateLabel(selectedDate, index + 1) : '',
        quickWeekOffset: index - (this.data.actualWeek - 1)
      })
    },

    onQuickWeek(e) {
      const offset = Number(e.currentTarget.dataset.offset) || 0
      const index = Math.max(0, Math.min(29, this.data.actualWeek - 1 + offset))
      this._selectWeek(index)
    },

    onOpenWeekCalendar() {
      this.setData({ calendarVisible: true })
    },

    onCalendarCancel() {
      this.setData({ calendarVisible: false })
    },

    onCalendarConfirm(e) {
      const value = String(e.detail && e.detail.value || '')
      this.setData({ calendarVisible: false })
      const firstMonday = parseDateStr(this.data.firstWeekDate)
      const selected = parseDateStr(value)
      if (!firstMonday || !selected) return
      const diffDays = Math.floor((selected.getTime() - firstMonday.getTime()) / (24 * 60 * 60 * 1000))
      const week = Math.max(1, Math.min(30, Math.floor(diffDays / 7) + 1))
      this.setData({
        selectedDate: formatDate(selected),
        selectedDateLabel: teacherDateLabel(value, week),
        weekIndex: week - 1,
        currentWeek: week,
        quickWeekOffset: week - this.data.actualWeek
      })
    },

    onQueryTap() {
      this.search()
    },

    onRefresh() {
      this.search(true)
    },

    async search(force) {
      const value = String(this.data.queryValue || '').trim()
      if (!value) {
        wx.showToast({ title: '请输入' + this.data.fieldLabel, icon: 'none' })
        return
      }
      if (this.data.loading) return
      const seq = (this._querySeq = (this._querySeq || 0) + 1)
      this.setData({
        loading: true,
        searched: true,
        errorMsg: '',
        suggestions: [],
        pending: false
      })
      try {
        const res = await api.getScheduleLookup({
          type: this.properties.mode === 'teacher' ? 'teacher' : 'room',
          value,
          semester: storage.getSemester() || ''
        })
        if (seq !== this._querySeq) return
        if (!res || !res.success) {
          this.setData({
            loading: false,
            courses: [],
            errorMsg: (res && res.message) || '共享课表加载失败'
          })
          return
        }
        if (res.pending) {
          this.setData({
            loading: false,
            pending: true,
            stale: false,
            courses: [],
            resultSummary: '',
            updatedText: formatUpdated(res.updated_at)
          })
          return
        }
        const entries = res.entries || []
        const courses = entries.map(item => ({
          name: item.name || '课程',
          teacher: item.teacher || '',
          classroom: item.classroom || value,
          day: Number(item.day || 0),
          start: Number(item.start || 1),
          end: Number(item.end || 1),
          weeks: normalizeWeeks(item.weeks),
          week_type: 0,
          course_type: item.class_info || ''
        }))
        this.setData({
          loading: false,
          pending: false,
          stale: !!res.stale,
          courses,
          resultSummary: value + ' · ' + courses.length + ' 个课程时段',
          updatedText: formatUpdated(res.updated_at)
        })
        if (force) wx.showToast({ title: '课表已刷新', icon: 'none' })
      } catch (e) {
        if (seq !== this._querySeq) return
        this.setData({
          loading: false,
          courses: [],
          errorMsg: '共享课表加载失败，请稍后重试'
        })
      }
    }
  }
})
