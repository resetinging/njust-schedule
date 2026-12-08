const api = require('../../utils/api')
const analytics = require('../../utils/analytics')

const CATEGORIES = [
  { key: 'operator', label: '校园卡', icon: 'grid', tone: 'brand' },
  { key: 'consultation', label: '考研保研', icon: 'clipboard', tone: 'success' },
  { key: 'materials', label: '复习资料', icon: 'book', tone: 'signal' }
]

const CATEGORY_MAP = {
  operator: { label: '校园卡', icon: 'grid', tone: 'brand' },
  consultation: { label: '考研保研', icon: 'clipboard', tone: 'success' },
  exam: { label: '考研保研', icon: 'clipboard', tone: 'success' },
  graduate: { label: '考研保研', icon: 'clipboard', tone: 'success' },
  materials: { label: '复习资料', icon: 'book', tone: 'signal' }
}

const CAMPUS_MAP = {
  all: '全部校区',
  nanjing: '南京校区',
  jiangyin: '江阴校区'
}

const listCache = Object.create(null)
const LIST_CACHE_TTL = 60 * 1000

Component({
  options: { styleIsolation: 'apply-shared' },

  properties: {
    embedded: { type: Boolean, value: true },
    presetCategory: { type: String, value: '' },
    showCategoryNav: { type: Boolean, value: true }
  },

  data: {
    title: '校园服务',
    categories: CATEGORIES,
    skeletonRows: [1, 2, 3],
    activeCategory: CATEGORIES[0].key,
    services: [],
    loading: true,
    loaded: false,
    errorMsg: '',
    total: 0,
    page: 1,
    pageSize: 30,
    hasMore: false,

    showSheet: false,
    sheetMode: 'detail',
    selectedService: null,
    detailLoading: false,
    detailError: '',
    serviceDetailExpanded: false,

    materialQuery: '',
    materialColleges: [],
    materialMajors: [],
    materialCollegeOptions: [],
    materialMajorOptions: [],
    materialMajorTotal: 0,
    materialSelectedChips: [],
    showMaterialFilterSheet: false,
    materialDraftColleges: [],
    materialDraftMajors: [],
    materialDraftCollegeQuery: '',
    materialDraftMajorQuery: '',
    materialDraftCollegeOptions: [],
    materialDraftMajorOptions: [],
    materials: [],
    materialTotal: 0,
    materialPage: 1,
    materialHasMore: false,
    materialLoading: false,
    materialLoaded: false,
    materialError: '',
    materialContact: null,
    copiedMaterialContact: '',
    showMaterialSheet: false,
    selectedMaterial: null,
    materialDetailLoading: false,
    materialDetailError: '',
    copiedServiceContact: ''
  },

  lifetimes: {
    attached() {
      this._listSeq = 0
      this._detailSeq = 0
      const preset = String(this.properties && this.properties.presetCategory || '')
      const category = CATEGORIES.find(item => item.key === preset)
      if (category) {
        this.setData({ activeCategory: category.key, title: category.label })
      }
    },
    detached() {
      this._listSeq = (this._listSeq || 0) + 1
      this._detailSeq = (this._detailSeq || 0) + 1
      this._materialSeq = (this._materialSeq || 0) + 1
      this._materialDetailSeq = (this._materialDetailSeq || 0) + 1
      if (this._materialTimer) clearTimeout(this._materialTimer)
      if (this._materialCopyTimer) clearTimeout(this._materialCopyTimer)
      if (this._serviceCopyTimer) clearTimeout(this._serviceCopyTimer)
    }
  },

  methods: {
    activate() {
      if (this.data.activeCategory === 'materials') {
        if (!this.data.materialLoaded || this.data.materialError) {
          this.loadMaterialMeta()
          this.loadCampusMaterials(true)
        }
        return
      }
      if (!this.data.loaded || this.data.errorMsg) this.loadServices(true)
    },

    onBack() {
      this._closeSheet()
      this.onCloseMaterialSheet()
      this.onCloseMaterialFilter()
      this.triggerEvent('close')
    },

    onCategoryTap(e) {
      const category = e.currentTarget.dataset.category || CATEGORIES[0].key
      if (category === this.data.activeCategory) return
      this.setData({ activeCategory: category })
      this._closeSheet()
      this.onCloseMaterialSheet()
      this.onCloseMaterialFilter()
      analytics.featureAction('services', 'services', {
        action: 'category',
        kind: category
      })
      if (category === 'materials') {
        this.loadMaterialMeta()
        this.loadCampusMaterials(true)
      } else {
        this.loadServices(true)
      }
    },

    loadServices(reset) {
      if (this.data.activeCategory === 'materials') return Promise.resolve()
      const category = this.data.activeCategory || CATEGORIES[0].key
      const page = reset ? 1 : this.data.page + 1
      const cacheKey = category
      let showedCache = false
      if (reset) {
        const cached = listCache[cacheKey]
        if (cached && Date.now() - cached.at < LIST_CACHE_TTL) {
          this._applyServices(cached.items, cached.total, 1, !!cached.hasMore)
          showedCache = true
        }
      }
      const seq = (this._listSeq || 0) + 1
      this._listSeq = seq
      const patch = {
        loading: true,
        errorMsg: ''
      }
      if (reset && !showedCache) {
        patch.services = []
        patch.total = 0
        patch.page = 1
        patch.hasMore = false
        patch.loaded = false
      }
      this.setData(patch)
      api.listCampusServices({
        category,
        page,
        pageSize: this.data.pageSize
      }).then((res) => {
        if (seq !== this._listSeq) return
        if (!res || res.success === false) {
          this.setData({
            loading: false,
            loaded: !!this.data.loaded,
            errorMsg: (res && res.message) || '校园服务加载失败，请稍后重试'
          })
          return
        }
        const incoming = (res.services || []).map((item) => this._decorateService(item))
        const items = reset ? incoming : this.data.services.concat(incoming)
        listCache[cacheKey] = {
          at: Date.now(),
          items,
          total: Number(res.total) || 0,
          hasMore: !!res.has_more
        }
        this._applyServices(items, res.total, page, res.has_more)
      }).catch(() => {
        if (seq !== this._listSeq) return
        this.setData({
          loading: false,
          loaded: !!this.data.loaded,
          errorMsg: '网络异常，请稍后再试'
        })
      })
    },

    _applyServices(items, total, page, hasMore) {
      this.setData({
        services: items || [],
        total: Number(total) || 0,
        page: Number(page) || 1,
        hasMore: !!hasMore,
        loading: false,
        loaded: true,
        errorMsg: ''
      })
    },

    _decorateService(item) {
      const value = item || {}
      const category = CATEGORY_MAP[value.category] || {
        label: '校园服务', icon: 'grid', tone: 'brand'
      }
      const contacts = []
      const addContact = (type, contactValue) => {
        const normalizedType = String(type || '')
        const normalizedValue = String(contactValue || '').trim()
        if (!normalizedValue) return
        contacts.push({
          key: contacts.length + ':' + normalizedType + ':' + normalizedValue,
          type: normalizedType,
          label: normalizedType === 'qq' ? 'QQ 号' : '微信号',
          value: normalizedValue,
          actionLabel: normalizedType === 'qq' ? '复制 QQ 号' : '复制微信号'
        })
      }
      addContact(value.contact_type, value.contact_value)
      addContact(value.secondary_contact_type, value.secondary_contact_value)
      const isConsultation = value.category === 'graduate' || value.category === 'exam'
      const detailLines = String(value.details || value.summary || '')
        .split(/\r?\n/)
        .map(line => line.trim())
        .filter(Boolean)
      return Object.assign({}, value, {
        categoryLabel: category.label,
        categoryIcon: category.icon,
        categoryTone: category.tone,
        campusText: CAMPUS_MAP[value.campus_scope] || '全部校区',
        validityText: value.end_date ? '有效至 ' + value.end_date : '长期有效',
        contactTypeLabel: value.contact_type === 'qq' ? 'QQ 号' : '微信号',
        contactActionLabel: value.contact_type === 'qq' ? '复制 QQ 号' : '复制微信号',
        contacts,
        isOperator: value.category === 'operator',
        isConsultation,
        detailLines,
        previewDetailLines: detailLines.slice(0, 4),
        hasMoreDetailLines: detailLines.length > 4,
        offer_plans: (value.offer_plans || []).map(plan => Object.assign({}, plan, {
          benefits: Array.isArray(plan && plan.benefits) ? plan.benefits.slice() : []
        }))
      })
    },

    onRefresh() {
      if (this.data.activeCategory === 'materials') {
        if (this.data.materialLoading) return
        this.loadMaterialMeta()
        this.loadCampusMaterials(true)
        return
      }
      if (this.data.loading) return
      delete listCache[this.data.activeCategory || CATEGORIES[0].key]
      this.loadServices(true)
    },

    onRetry() {
      if (!this.data.loading) this.loadServices(true)
    },

    onScrollToLower() {
      if (this.data.activeCategory === 'materials') {
        if (!this.data.materialLoading && this.data.materialHasMore) this.loadCampusMaterials(false)
        return
      }
      if (!this.data.loading && this.data.hasMore) this.loadServices(false)
    },

    onMaterialInput(e) {
      this.setData({ materialQuery: String(e.detail.value || '') })
      if (this._materialTimer) clearTimeout(this._materialTimer)
      this._materialTimer = setTimeout(() => this.loadCampusMaterials(true), 220)
    },

    onClearMaterialSearch() {
      if (this._materialTimer) clearTimeout(this._materialTimer)
      this.setData({ materialQuery: '' })
      this.loadCampusMaterials(true)
    },

    onOpenMaterialFilter() {
      if (!this._materialCollegeAll) this.loadMaterialMeta()
      const colleges = this.data.materialColleges.slice()
      const majors = this.data.materialMajors.slice()
      this.setData({
        showMaterialFilterSheet: true,
        materialDraftColleges: colleges,
        materialDraftMajors: majors,
        materialDraftCollegeQuery: '',
        materialDraftMajorQuery: '',
        materialDraftCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialCollegeOptions,
          '',
          colleges
        ),
        materialDraftMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialMajorOptions,
          '',
          majors
        )
      })
      this._syncPopupState(true)
    },

    onCloseMaterialFilter() {
      if (!this.data.showMaterialFilterSheet) return
      this.setData({ showMaterialFilterSheet: false })
      this._syncPopupState(false)
    },

    onMaterialFilterVisibleChange(e) {
      if (!(e && e.detail && e.detail.visible)) this.onCloseMaterialFilter()
    },

    onResetMaterialDraftFilters() {
      this.setData({
        materialDraftCollegeQuery: '',
        materialDraftMajorQuery: '',
        materialDraftColleges: [],
        materialDraftMajors: [],
        materialDraftCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialDraftCollegeOptions,
          '',
          []
        ),
        materialDraftMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialDraftMajorOptions,
          '',
          []
        )
      })
    },

    onMaterialDraftCollegeFilterInput(e) {
      const query = String(e.detail.value || '')
      this.setData({
        materialDraftCollegeQuery: query,
        materialDraftCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialDraftCollegeOptions,
          query,
          this.data.materialDraftColleges
        )
      })
    },

    onClearMaterialDraftCollegeFilter() {
      this.setData({
        materialDraftCollegeQuery: '',
        materialDraftCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialDraftCollegeOptions,
          '',
          this.data.materialDraftColleges
        )
      })
    },

    onMaterialDraftMajorFilterInput(e) {
      const query = String(e.detail.value || '')
      this.setData({
        materialDraftMajorQuery: query,
        materialDraftMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialDraftMajorOptions,
          query,
          this.data.materialDraftMajors
        )
      })
    },

    onClearMaterialDraftMajorFilter() {
      this.setData({
        materialDraftMajorQuery: '',
        materialDraftMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialDraftMajorOptions,
          '',
          this.data.materialDraftMajors
        )
      })
    },

    _visibleMaterialOptions(allOptions, query, selected) {
      const needle = String(query || '').trim().toLowerCase()
      const activeValues = Array.isArray(selected) ? selected : []
      return (allOptions || [])
        .filter(item => {
          const active = activeValues.includes(item.value)
          return active || !needle || String(item.value || '').toLowerCase().indexOf(needle) >= 0
        })
        .map(item => Object.assign({}, item, { active: activeValues.includes(item.value) }))
        .sort((left, right) => Number(right.active) - Number(left.active))
    },

    onMaterialDraftCollegeTap(e) {
      const value = String(e.currentTarget.dataset.value || '')
      const selected = value
        ? (this.data.materialDraftColleges.includes(value)
          ? this.data.materialDraftColleges.filter(item => item !== value)
          : this.data.materialDraftColleges.concat(value))
        : []
      this.setData({
        materialDraftColleges: selected,
        materialDraftCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialDraftCollegeOptions,
          this.data.materialDraftCollegeQuery,
          selected
        )
      })
    },

    onMaterialDraftMajorTap(e) {
      const value = String(e.currentTarget.dataset.value || '')
      const selected = value
        ? (this.data.materialDraftMajors.includes(value)
          ? this.data.materialDraftMajors.filter(item => item !== value)
          : this.data.materialDraftMajors.concat(value))
        : []
      this.setData({
        materialDraftMajors: selected,
        materialDraftMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialDraftMajorOptions,
          this.data.materialDraftMajorQuery,
          selected
        )
      })
    },

    onApplyMaterialFilters() {
      const colleges = this.data.materialDraftColleges.slice()
      const majors = this.data.materialDraftMajors.slice()
      this.setData({
        materialColleges: colleges,
        materialMajors: majors,
        materialSelectedChips: this._materialSelectedChips(colleges, majors),
        materialCollegeOptions: this._visibleMaterialOptions(
          this._materialCollegeAll || this.data.materialCollegeOptions,
          '',
          colleges
        ),
        materialMajorOptions: this._visibleMaterialOptions(
          this._materialMajorAll || this.data.materialMajorOptions,
          '',
          majors
        ),
        showMaterialFilterSheet: false
      })
      this._syncPopupState(false)
      this.loadCampusMaterials(true)
    },

    onRemoveMaterialFilter(e) {
      const type = String(e.currentTarget.dataset.type || '')
      const value = String(e.currentTarget.dataset.value || '')
      const colleges = type === 'college'
        ? this.data.materialColleges.filter(item => item !== value)
        : this.data.materialColleges.slice()
      const majors = type === 'major'
        ? this.data.materialMajors.filter(item => item !== value)
        : this.data.materialMajors.slice()
      this.setData({
        materialColleges: colleges,
        materialMajors: majors,
        materialSelectedChips: this._materialSelectedChips(colleges, majors)
      })
      this.loadCampusMaterials(true)
    },

    onClearMaterialFilters() {
      this.setData({
        materialColleges: [],
        materialMajors: [],
        materialSelectedChips: []
      })
      this.loadCampusMaterials(true)
    },

    _materialSelectedChips(colleges, majors) {
      return [
        ...(colleges || []).map(value => ({
          key: 'college:' + value, type: 'college', value, label: '学院 · ' + value
        })),
        ...(majors || []).map(value => ({
          key: 'major:' + value, type: 'major', value, label: '专业 · ' + value
        }))
      ]
    },

    loadMaterialMeta() {
      return api.getCampusMaterialMeta().then(res => {
        if (!res || !res.success) return
        const collegeOptions = (res.colleges || []).map(item => Object.assign({}, item, {
          active: this.data.materialColleges.includes(item.value)
        }))
        const majorOptions = (res.majors || []).map(item => Object.assign({}, item, {
          active: this.data.materialMajors.includes(item.value)
        }))
        this._materialCollegeAll = collegeOptions
        this._materialMajorAll = majorOptions
        this.setData({
          materialSelectedChips: this._materialSelectedChips(
            this.data.materialColleges,
            this.data.materialMajors
          ),
          materialCollegeOptions: this._visibleMaterialOptions(
            collegeOptions,
            '',
            this.data.materialColleges
          ),
          materialMajorOptions: this._visibleMaterialOptions(
            majorOptions,
            '',
            this.data.materialMajors
          ),
          materialDraftCollegeOptions: this._visibleMaterialOptions(
            collegeOptions,
            this.data.materialDraftCollegeQuery,
            this.data.materialDraftColleges
          ),
          materialDraftMajorOptions: this._visibleMaterialOptions(
            majorOptions,
            this.data.materialDraftMajorQuery,
            this.data.materialDraftMajors
          ),
          materialMajorTotal: majorOptions.length,
          materialContact: res.contact || null
        })
      }).catch(() => {})
    },

    loadCampusMaterials(reset) {
      const page = reset ? 1 : this.data.materialPage + 1
      const seq = (this._materialSeq = (this._materialSeq || 0) + 1)
      this.setData({
        materialLoading: true,
        materialError: '',
        materialLoaded: reset ? false : this.data.materialLoaded,
        materials: reset ? [] : this.data.materials
      })
      const params = {
        page,
        page_size: 30
      }
      if (this.data.materialQuery.trim()) params.q = this.data.materialQuery.trim()
      if (this.data.materialColleges.length) params.colleges = JSON.stringify(this.data.materialColleges)
      if (this.data.materialMajors.length) params.majors = JSON.stringify(this.data.materialMajors)
      return api.listCampusMaterials(params).then(res => {
        if (seq !== this._materialSeq) return
        if (!res || !res.success) {
          this.setData({
            materialLoading: false,
            materialError: (res && res.message) || '复习资料加载失败'
          })
          return
        }
        const incoming = (res.materials || []).map(this._decorateMaterial)
        this.setData({
          materials: reset ? incoming : this.data.materials.concat(incoming),
          materialTotal: Number(res.total) || 0,
          materialPage: page,
          materialHasMore: !!res.has_more,
          materialLoading: false,
          materialLoaded: true,
          materialError: ''
        })
      }).catch(() => {
        if (seq !== this._materialSeq) return
        this.setData({ materialLoading: false, materialError: '网络异常，请稍后再试' })
      })
    },

    _decorateMaterial(item) {
      const legacyPrice = Number(item && item.price_cents || 0)
      const originalCents = Number(
        item && item.original_price_cents !== undefined ? item.original_price_cents : legacyPrice
      ) || 0
      const discountCents = Number(
        item && item.discount_price_cents !== undefined ? item.discount_price_cents : legacyPrice
      ) || 0
      const hasDiscount = originalCents > 0 && discountCents > 0 && discountCents < originalCents
      const effectiveCents = hasDiscount ? discountCents : (originalCents || legacyPrice)
      const formatPrice = cents => '¥' + (Number(cents || 0) / 100).toFixed(2)
      const discountRate = hasDiscount
        ? Number((discountCents / originalCents * 10).toFixed(1))
        : 0
      return Object.assign({}, item, {
        priceText: formatPrice(effectiveCents),
        originalPriceText: formatPrice(originalCents || legacyPrice),
        hasDiscount,
        discountLabel: hasDiscount ? discountRate + '折' : '',
        collegeText: (item.college_tags || []).join(' / '),
        majorText: (item.major_tags || []).join(' / ')
      })
    },

    onOpenMaterial(e) {
      const id = String(e.currentTarget.dataset.id || '')
      const summary = this.data.materials.find(item => item.id === id)
      if (!id || !summary) return
      const seq = (this._materialDetailSeq = (this._materialDetailSeq || 0) + 1)
      this.setData({
        showMaterialSheet: true,
        selectedMaterial: summary,
        materialDetailLoading: true,
        materialDetailError: ''
      })
      this._syncPopupState(true)
      analytics.featureAction('services', 'services', { action: 'material_open', kind: 'materials' })
      api.getCampusMaterial(id).then(res => {
        if (seq !== this._materialDetailSeq) return
        if (!res || !res.success) {
          this.setData({
            materialDetailLoading: false,
            materialDetailError: (res && res.message) || '资料详情加载失败'
          })
          return
        }
        this.setData({
          selectedMaterial: this._decorateMaterial(res.material || summary),
          materialContact: res.contact || this.data.materialContact,
          materialDetailLoading: false,
          materialDetailError: ''
        })
      }).catch(() => {
        if (seq !== this._materialDetailSeq) return
        this.setData({ materialDetailLoading: false, materialDetailError: '网络异常，请稍后再试' })
      })
    },

    onCloseMaterialSheet() {
      if (!this.data.showMaterialSheet) return
      this._materialDetailSeq = (this._materialDetailSeq || 0) + 1
      this.setData({ showMaterialSheet: false, materialDetailLoading: false, materialDetailError: '' })
      this._clearContactCopied('copiedMaterialContact', '_materialCopyTimer')
      this._syncPopupState(false)
    },

    onMaterialSheetVisibleChange(e) {
      if (!(e && e.detail && e.detail.visible)) this.onCloseMaterialSheet()
    },

    onCopyMaterialContact(e) {
      const contact = this.data.materialContact
      const type = String(e.currentTarget.dataset.type || '')
      const value = contact && (type === 'qq' ? contact.qq : contact.wechat)
      if (!value) return
      wx.setClipboardData({
        data: value,
        success: () => this._markContactCopied('copiedMaterialContact', '_materialCopyTimer', type || 'wechat'),
        fail: () => wx.showToast({ title: '复制失败', icon: 'none' })
      })
      analytics.featureAction('services', 'services', {
        action: 'material_contact_copy',
        kind: type || 'wechat'
      })
    },

    onOpenService(e) {
      const index = Number(e.currentTarget.dataset.index)
      const summary = this.data.services[index]
      if (!summary || !summary.id) return
      const seq = (this._detailSeq || 0) + 1
      this._detailSeq = seq
      this.setData({
        showSheet: true,
        sheetMode: 'detail',
        selectedService: summary,
        detailLoading: true,
        detailError: '',
        serviceDetailExpanded: false
      })
      this._syncPopupState(true)
      analytics.featureAction('services', 'services', {
        action: 'service_open',
        kind: summary.category || 'unknown'
      })
      api.getCampusService(summary.id).then((res) => {
        if (seq !== this._detailSeq) return
        if (!res || res.success === false) {
          this.setData({
            detailLoading: false,
            detailError: (res && res.message) || '服务详情加载失败'
          })
          return
        }
        const detail = this._decorateService(res.service || summary)
        this.setData({
          selectedService: detail,
          detailLoading: false,
          detailError: ''
        })
      }).catch(() => {
        if (seq !== this._detailSeq) return
        this.setData({ detailLoading: false, detailError: '网络异常，请稍后再试' })
      })
    },

    onDetailRetry() {
      const service = this.data.selectedService
      if (!service || !service.id || this.data.detailLoading) return
      this.onOpenService({ currentTarget: { dataset: {
        index: this.data.services.findIndex((item) => item.id === service.id)
      } } })
    },

    onCloseSheet() {
      this._closeSheet()
    },

    onSheetVisibleChange(e) {
      if (!(e && e.detail && e.detail.visible)) this._closeSheet()
    },

    _closeSheet() {
      if (!this.data.showSheet) return
      this._detailSeq = (this._detailSeq || 0) + 1
      this.setData({
        showSheet: false,
        detailLoading: false,
        detailError: '',
        serviceDetailExpanded: false
      })
      this._clearContactCopied('copiedServiceContact', '_serviceCopyTimer')
      this._syncPopupState(false)
    },

    _syncPopupState(open) {
      this.triggerEvent('popupstate', { open: !!open })
    },

    onCopyContact(e) {
      const service = this.data.selectedService
      const type = String((e && e.currentTarget && e.currentTarget.dataset.type) || '')
      const contacts = (service && service.contacts) || []
      const contact = type
        ? contacts.find(item => item.type === type)
        : contacts[0]
      const value = String((contact && contact.value) || '').trim()
      if (!value) {
        wx.showToast({ title: '联系方式暂未配置', icon: 'none' })
        return
      }
      wx.setClipboardData({
        data: value,
        success: () => this._markContactCopied('copiedServiceContact', '_serviceCopyTimer', contact.type || 'unknown'),
        fail: () => {
          wx.showToast({ title: '复制失败，请长按号码复制', icon: 'none' })
        }
      })
      analytics.featureAction('services', 'services', {
        action: 'contact_copy',
        kind: contact.type || 'unknown'
      })
    },

    _markContactCopied(field, timerKey, type) {
      const patch = {}
      patch[field] = type
      this.setData(patch)
      if (this[timerKey]) clearTimeout(this[timerKey])
      this[timerKey] = setTimeout(() => {
        const reset = {}
        reset[field] = ''
        this.setData(reset)
        this[timerKey] = null
      }, 1200)
    },

    _clearContactCopied(field, timerKey) {
      if (this[timerKey]) {
        clearTimeout(this[timerKey])
        this[timerKey] = null
      }
      if (this.data[field]) {
        const patch = {}
        patch[field] = ''
        this.setData(patch)
      }
    },

    onToggleServiceDetail() {
      if (!this.data.selectedService || !this.data.selectedService.hasMoreDetailLines) return
      this.setData({ serviceDetailExpanded: !this.data.serviceDetailExpanded })
    }
  }
})
