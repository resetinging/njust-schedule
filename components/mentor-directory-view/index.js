const api = require('../../utils/api')
const analytics = require('../../utils/analytics')

const MENTOR_TABS = [
  { key: 'mentor', label: '全部导师' },
  { key: 'doctoral', label: '博士生导师' },
  { key: 'master', label: '硕士生导师' },
  { key: 'teacher', label: '全部教师' }
]

const CAREER_GROUPS = [
  { label: '全部职称', value: '' },
  { label: '正高级', value: '正高级' },
  { label: '副高级', value: '副高级' },
  { label: '中级', value: '中级' },
  { label: '初级及其他', value: '初级及其他' }
]

function pad2(value) {
  return value < 10 ? '0' + value : '' + value
}

function formatUpdated(value) {
  const ts = Number(value || 0) * 1000
  if (!ts) return '尚未同步'
  const date = new Date(ts)
  return date.getFullYear() + '-' + pad2(date.getMonth() + 1) + '-' + pad2(date.getDate()) +
    ' ' + pad2(date.getHours()) + ':' + pad2(date.getMinutes())
}

function safeMessage(res, fallback) {
  if (res && typeof res.message === 'string' && res.message) return res.message
  return fallback
}

Component({
  options: { styleIsolation: 'apply-shared' },

  properties: {
    embedded: { type: Boolean, value: true }
  },

  data: {
    statusBarHeight: 20,
    navBarHeight: 44,
    navRight: 96,
    tabs: MENTOR_TABS,
    activeTab: 0,
    keyword: '',
    committedKeyword: '',
    departmentOptions: [{ label: '全部学院', value: '' }],
    departmentIndex: 0,
    careerGroupOptions: CAREER_GROUPS,
    careerGroupIndex: 0,
    metaLoading: false,
    loading: false,
    searched: false,
    errorMsg: '',
    records: [],
    total: 0,
    page: 1,
    pageSize: 20,
    hasMore: false,
    stale: false,
    updatedText: '',
    copiedKey: '',
    expandedKey: '',
    metaTotal: 0,
    mentorCount: 0
  },

  lifetimes: {
    attached() {
      this._metaLoaded = false
      this._querySeq = 0
      this._committedQuery = null
      this._failedQuery = null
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
      } catch (e) { /* 使用安全默认值 */ }
      this.setData({ statusBarHeight, navBarHeight, navRight })
    },
    detached() {
      this._querySeq = (this._querySeq || 0) + 1
      if (this._copyTimer) clearTimeout(this._copyTimer)
    }
  },

  methods: {
    activate() {
      if (!this._metaLoaded) this._loadMeta()
      if (!this._committedQuery && !this.data.loading) {
        this._commitAndSearch()
      }
    },

    onBack() {
      this.triggerEvent('close')
    },

    async _loadMeta() {
      if (this.data.metaLoading) return
      this.setData({ metaLoading: true })
      try {
        const res = await api.getMentorMeta()
        if (!res || !res.success) {
          this.setData({ metaLoading: false })
          return
        }
        const departments = [{ label: '全部学院', value: '' }].concat(
          (res.departments || []).map(item => ({ label: item.value, value: item.value }))
        )
        const careers = CAREER_GROUPS.map(item => {
          if (!item.value) return item
          const matched = (res.career_groups || []).find(group => group.value === item.value)
          return Object.assign({}, item, { count: matched ? Number(matched.count) || 0 : 0 })
        })
        this._metaLoaded = true
        this.setData({
          metaLoading: false,
          departmentOptions: departments,
          careerGroupOptions: careers,
          departmentIndex: Math.min(this.data.departmentIndex, departments.length - 1),
          careerGroupIndex: Math.min(this.data.careerGroupIndex, careers.length - 1),
          metaTotal: Number(res.total) || 0,
          mentorCount: Number(res.mentor_count) || 0,
          updatedText: formatUpdated(res.updated_at),
          stale: !!res.stale
        })
      } catch (e) {
        this.setData({ metaLoading: false })
      }
    },

    onKeywordInput(e) {
      this.setData({ keyword: String((e.detail && e.detail.value) || '') })
    },

    onKeywordConfirm() {
      this._commitAndSearch()
    },

    onClearKeyword() {
      this.setData({ keyword: '', committedKeyword: '' })
      this._commitAndSearch()
    },

    onTabTap(e) {
      const index = Number(e.currentTarget.dataset.index)
      if (!(index >= 0) || index >= MENTOR_TABS.length || index === this.data.activeTab) return
      this.setData({ activeTab: index })
      this._commitAndSearch()
    },

    onDepartmentChange(e) {
      const index = Number(e.detail.value) || 0
      if (index === this.data.departmentIndex) return
      this.setData({ departmentIndex: index }, () => {
        this._commitAndSearch()
      })
    },

    onCareerGroupChange(e) {
      const index = Number(e.detail.value) || 0
      if (index === this.data.careerGroupIndex) return
      this.setData({ careerGroupIndex: index }, () => {
        this._commitAndSearch()
      })
    },

    onSearch() {
      this._commitAndSearch()
    },

    onRefresh() {
      if (this.data.loading) return
      if (this._committedQuery) {
        this._fetchPage(1, this._committedQuery, true)
      } else {
        this._commitAndSearch()
      }
    },

    onRetry() {
      if (this.data.loading) return
      if (this._failedQuery) {
        this._fetchPage(this._failedQuery.page, this._failedQuery, this._failedQuery.page === 1)
        return
      }
      this.onRefresh()
    },

    onLoadMore() {
      if (this.data.loading || !this.data.hasMore || !this._committedQuery) return
      this._fetchPage(this.data.page + 1, this._committedQuery, false)
    },

    onScrollToLower() {
      this.onLoadMore()
    },

    _currentQuery(keyword) {
      const department = this.data.departmentOptions[this.data.departmentIndex] || {}
      const careerGroup = this.data.careerGroupOptions[this.data.careerGroupIndex] || {}
      const tab = this.data.activeTab
      return {
        keyword: String(keyword || '').trim(),
        department: department.value || '',
        career_group: careerGroup.value || '',
        mentor_only: tab === 3 ? 0 : 1,
        mentor_type: tab === 1 ? '博士生导师' : (tab === 2 ? '硕士生导师' : '')
      }
    },

    _commitAndSearch() {
      const keyword = String(this.data.keyword || '').trim()
      const query = this._currentQuery(keyword)
      this._committedQuery = query
      this._failedQuery = null
      this.setData({ committedKeyword: keyword })
      return this._fetchPage(1, query, true)
    },

    _fetchPage(page, query, reset) {
      const seq = (this._querySeq || 0) + 1
      this._querySeq = seq
      const patch = { loading: true, errorMsg: '' }
      if (reset) {
        patch.searched = true
        patch.page = 1
        patch.total = 0
        patch.hasMore = false
        patch.records = []
        patch.expandedKey = ''
      }
      this.setData(patch)
      return api.searchMentors({
        keyword: query.keyword,
        department: query.department,
        career_group: query.career_group,
        mentor_only: query.mentor_only,
        mentor_type: query.mentor_type,
        page: page,
        page_size: this.data.pageSize
      }).then((res) => {
        if (seq !== this._querySeq) return
        if (!res || !res.success) {
          this._failedQuery = Object.assign({ page }, query)
          this.setData({ loading: false, errorMsg: safeMessage(res, '导师目录加载失败，请稍后再试') })
          return
        }
        const incoming = (res.teachers || []).map((item, index) => this._decorateRecord(item, index))
        const records = reset ? incoming : this.data.records.concat(incoming)
        this._failedQuery = null
        this.setData({
          loading: false,
          searched: true,
          page: page,
          total: Number(res.total) || 0,
          hasMore: !!res.has_more,
          records: records,
          stale: !!res.stale,
          updatedText: formatUpdated(res.updated_at)
        })
        analytics.featureAction('mentors', 'feature', {
          action: reset ? 'search' : 'load_more',
          mentor_only: !!query.mentor_only,
          mentor_type: query.mentor_type || ''
        })
      }).catch(() => {
        if (seq !== this._querySeq) return
        this._failedQuery = Object.assign({ page }, query)
        this.setData({ loading: false, errorMsg: '网络异常，请稍后再试' })
      })
    },

    _decorateRecord(item, index) {
      const record = item || {}
      const mentorType = record.mentor_type || ''
      const role = [record.career, record.post].filter(Boolean).join(' · ')
      const key = (record.teacher_key || record.name || String(index)) + ':' + index
      return {
        key: key,
        teacherKey: record.teacher_key || '',
        name: record.name || '未命名教师',
        department: record.department || '未标注单位',
        career: record.career || '',
        post: record.post || '',
        role: role || '职称未公开',
        mentorType: mentorType,
        isMentor: mentorType.indexOf('导师') >= 0,
        phone: record.phone || '',
        email: record.email || '',
        homepage: record.homepage || '',
        hasPhone: !!record.phone,
        hasEmail: !!record.email,
        hasHomepage: !!record.homepage,
        hasAnyContact: !!(record.phone || record.email || record.homepage),
        detailError: record.detail_error || ''
      }
    },

    onToggleTeacher(e) {
      const key = String(e.currentTarget.dataset.key || '')
      if (!key) return
      const nextKey = this.data.expandedKey === key ? '' : key
      this.setData({ expandedKey: nextKey })
      analytics.featureAction('mentors', 'feature', {
        action: nextKey ? 'expand' : 'collapse'
      })
    },

    onCopyContact(e) {
      const value = String(e.currentTarget.dataset.value || '').trim()
      const type = String(e.currentTarget.dataset.type || '')
      const key = String(e.currentTarget.dataset.key || '')
      if (!value) return
      wx.setClipboardData({
        data: value,
        success: () => {
          if (this._copyTimer) clearTimeout(this._copyTimer)
          this.setData({ copiedKey: key + ':' + type })
          this._copyTimer = setTimeout(() => {
            this._copyTimer = null
            this.setData({ copiedKey: '' })
          }, 1600)
          analytics.featureAction('mentors', 'feature', { action: 'copy', contact_type: type })
        }
      })
    }
  }
})
