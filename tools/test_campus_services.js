const assert = require('assert')
const fs = require('fs')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
const storageValues = new Map()
const clipboardCalls = []
const toastCalls = []

global.wx = {
  getStorageSync: (key) => storageValues.has(key) ? storageValues.get(key) : '',
  setStorageSync: (key, value) => storageValues.set(key, value),
  removeStorageSync: (key) => storageValues.delete(key),
  getStorageInfoSync: () => ({ keys: Array.from(storageValues.keys()) }),
  setClipboardData(options) {
    clipboardCalls.push(options && options.data)
    if (options && options.success) options.success()
  },
  showToast(options) {
    toastCalls.push(options)
  }
}

let componentConfig = null
global.Component = (config) => { componentConfig = config }

const calls = []
const listResponses = []
const detailResponses = []
const materialListResponses = []
const materialMetaResponses = []
const materialDetailResponses = []

function deferred() {
  let resolve
  let reject
  const promise = new Promise((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}

const apiPath = require.resolve(path.join(ROOT, 'utils', 'api'))
require.cache[apiPath] = {
  id: apiPath,
  filename: apiPath,
  loaded: true,
  exports: {
    listCampusServices(options) {
      calls.push({ name: 'list', options })
      return listResponses.shift().promise
    },
    getCampusService(id) {
      calls.push({ name: 'detail', id })
      return detailResponses.shift().promise
    },
    listCampusMaterials(options) {
      calls.push({ name: 'material-list', options })
      return materialListResponses.shift().promise
    },
    getCampusMaterialMeta() {
      calls.push({ name: 'material-meta' })
      return materialMetaResponses.shift().promise
    },
    getCampusMaterial(id) {
      calls.push({ name: 'material-detail', id })
      return materialDetailResponses.shift().promise
    }
  }
}

const analyticsPath = require.resolve(path.join(ROOT, 'utils', 'analytics'))
require.cache[analyticsPath] = {
  id: analyticsPath,
  filename: analyticsPath,
  loaded: true,
  exports: {
    featureAction() {},
    featureOpen() {},
    pageView() {},
    refreshResult() {},
    track() {}
  }
}

require(path.join(ROOT, 'components', 'campus-services-view', 'index.js'))
assert(componentConfig && componentConfig.methods, 'campus-services-view 未加载')

const baseData = typeof componentConfig.data === 'function'
  ? componentConfig.data()
  : componentConfig.data

function makeInstance() {
  const events = []
  return Object.assign({}, componentConfig.methods, {
    events,
    data: JSON.parse(JSON.stringify(baseData || {})),
    setData(patch) {
      Object.assign(this.data, patch || {})
    },
    triggerEvent(name, detail) {
      events.push({ name, detail })
    }
  })
}

function service(overrides) {
  return Object.assign({
    id: 'campus-1',
    category: 'exam',
    provider_name: '示例机构',
    title: '考研数学咨询',
    summary: '基础咨询',
    details: '包含学习规划与答疑',
    audience: '准备考研的学生',
    price_label: '按次咨询',
    campus_scope: 'all',
    qualification_note: '已核验营业执照',
    contact_type: 'wechat',
    contact_value: 'njust_service',
    contact_note: '添加请注明校园服务',
    secondary_contact_type: 'qq',
    secondary_contact_value: '87654321',
    sponsored: true,
    start_date: '2026-11-24',
    end_date: '2026-12-31'
  }, overrides || {})
}

;(async () => {
  const mainWxml = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.wxml'), 'utf8')
  const mainJs = fs.readFileSync(path.join(ROOT, 'pages', 'main', 'main.js'), 'utf8')
  const wxml = fs.readFileSync(path.join(ROOT, 'components', 'campus-services-view', 'index.wxml'), 'utf8')
  const wxss = fs.readFileSync(path.join(ROOT, 'components', 'campus-services-view', 'index.wxss'), 'utf8')

  assert(mainWxml.includes('data-page="services"'), '功能页缺少校园服务入口')
  assert(mainWxml.includes('toolPage === \'services\''), '主页面缺少校园服务容器')
  assert(mainJs.includes("'services'"), '主页面路由缺少 services')
  assert.strictEqual((wxml.match(/<t-popup/g) || []).length, 2, '服务与资料各一个弹层实例')
  assert(!wxml.includes('page-container'), '不得新增 page-container')
  assert(wxml.includes('selectedService.contacts') && wxml.includes('contact-action-value'), '详情应支持复制多个管理员联系方式')
  assert(wxml.includes('materialContact.wechat') && wxml.includes('materialContact.qq'), '复习资料应同时展示微信和 QQ')
  assert(wxml.includes('material-contact-bar') && wxml.includes('material-contact-account'), '资料列表页应提供简洁的共享联系方式')
  assert(!wxml.includes('无需打开资料即可复制') && !wxss.includes('.material-contact-panel'), '资料列表联系方式不应保留提示文案和卡片背景')
  assert(wxml.includes('material-contact-action') && wxml.includes('已复制'), '联系方式复制入口应有明确按钮和成功反馈')
  assert(wxss.includes('.material-contact-action.is-copied') && wxss.includes('.contact-action-copy.is-copied'), '复制成功后应使用统一状态样式')
  assert(!wxml.includes('selectedMaterial.collegeText') && !wxml.includes('selectedMaterial.majorText'), '资料详情顶部不应重复展示学院和专业摘要')
  assert(wxml.includes('selectedMaterial.college_tags') && wxml.includes('selectedMaterial.major_tags'), '资料详情正文应保留完整学院和专业标签')
  assert(wxml.includes('搜索学院') && wxml.includes('搜索专业'), '学院和专业标签应支持输入搜索')
  assert(wxml.includes('onMaterialFacetTabTap') && wxml.includes('onMaterialFacetInput'), '学院和专业应使用统一筛选区和本地搜索')
  assert(wxml.includes('onResetMaterialFilters') && wxml.includes('material-filter-count'), '筛选区应显示已选数量并支持重置')
  assert(wxss.includes('.material-filter-panel') && wxss.includes('.material-filter-tab'), '统一筛选区应有独立标签样式')
  assert(wxss.includes('.material-facet-search') && wxss.includes('.material-facet-empty'), '标签搜索和空态应有独立样式')
  assert(wxml.includes('selectedService.isOperator') && wxml.includes('selectedService.offer_plans'), '电话卡应使用结构化套餐详情')
  assert(wxml.includes('phone-plan-list') && wxss.includes('.phone-plan-card'), '电话卡详情应有独立套餐卡片样式')
  assert(wxml.includes('selectedService.isConsultation') && wxml.includes('consult-list'), '保研考研应使用精简咨询详情')
  assert(wxss.includes('.contact-wechat') && wxss.includes('.contact-qq'), '微信和 QQ 应使用浅色区分样式')
  assert(!wxml.includes('同意将联系方式'), '不应再收集用户联系方式')
  assert(!wxml.includes('提交咨询'), '不应再提交咨询线索')
  assert(!wxml.includes('合作服务'), '页面不应出现合作服务字样')
  assert(!wxml.includes('coop-tag'), '不应保留合作标签')
  assert(!wxml.includes('项服务'), '标题行不应显示服务数量')
  assert(!wxml.includes('均为已审核条目'), '标题行不应显示审核提示')
  assert(wxml.includes('aria-label="刷新校园服务"'), '刷新入口应保留')
  assert(!wxml.includes('result-head'), '不应保留独立刷新标题行')
  assert(wxml.includes('custom-nav-refresh'), '刷新入口应位于顶部导航栏')
  assert(!wxml.includes('service-ledger-refresh'), '服务列表内不应保留刷新入口')
  assert(!wxml.includes('is-first'), '第一条服务不应再为刷新按钮避让')
  assert(
    /\.custom-nav-refresh\s*\{[^}]*position:\s*absolute[^}]*top:\s*0[^}]*right:\s*0/s.test(wxss),
    '刷新按钮应与返回按钮同高并靠右'
  )

  const instance = makeInstance()
  assert.deepStrictEqual(
    instance.data.categories.map((item) => item.label),
    ['校园卡', '考研', '保研', '期末复习'],
    '分类顺序应为校园卡、考研、保研、期末复习'
  )
  assert(!instance.data.categories.some((item) => item.label === '全部'), '不应保留全部栏')
  assert.strictEqual(instance.data.activeCategory, 'operator', '默认应进入校园卡分类')
  const normalService = instance._decorateService(service())
  assert.strictEqual(normalService.isOperator, false, '非电话卡服务继续使用通用详情')
  assert.strictEqual(normalService.contacts.length, 2, '其他校园服务也支持微信和 QQ 双联系方式')
  assert.strictEqual(normalService.isConsultation, true, '保研考研应进入精简咨询布局')

  const consultation = instance._decorateService(service({
    details: '第一项咨询\n第二项咨询\n第三项咨询\n第四项咨询\n第五项咨询'
  }))
  assert.strictEqual(consultation.detailLines.length, 5)
  assert.strictEqual(consultation.previewDetailLines.length, 4)
  assert.strictEqual(consultation.hasMoreDetailLines, true)
  instance.setData({ selectedService: consultation, serviceDetailExpanded: false })
  instance.onToggleServiceDetail()
  assert.strictEqual(instance.data.serviceDetailExpanded, true)
  instance.onToggleServiceDetail()
  assert.strictEqual(instance.data.serviceDetailExpanded, false)
  const listDeferred = deferred()
  listResponses.push(listDeferred)
  instance.activate()
  assert.strictEqual(instance.data.loading, true)
  assert.strictEqual(calls[calls.length - 1].options.category, 'operator')
  listDeferred.resolve({
    success: true,
    services: [service()],
    total: 1,
    page: 1,
    has_more: false
  })
  await new Promise((resolve) => setTimeout(resolve, 0))
  assert.strictEqual(instance.data.services.length, 1)
  assert.strictEqual(instance.data.services[0].categoryLabel, '考研')
  assert.strictEqual(instance.data.services[0].validityText, '有效至 2026-12-31')

  const categoryDeferred = deferred()
  const metaDeferred = deferred()
  materialMetaResponses.push(metaDeferred)
  materialListResponses.push(categoryDeferred)
  instance.onCategoryTap({ currentTarget: { dataset: { category: 'materials' } } })
  assert.strictEqual(instance.data.activeCategory, 'materials')
  assert.strictEqual(calls[calls.length - 1].name, 'material-list')
  metaDeferred.resolve({
    success: true,
    colleges: [
      { value: '计算机科学与工程学院', count: 2 },
      { value: '自动化学院', count: 1 }
    ],
    majors: [
      { value: '计算机科学与技术', count: 2 },
      { value: '软件工程', count: 1 },
      { value: '自动化', count: 1 }
    ],
    contact: { wechat: 'material_wx', qq: '12345678', contact_note: '添加请注明来意' }
  })
  categoryDeferred.resolve({
    success: true,
    materials: [{
      id: 'mat-cs-compiler', name: '编译原理', price_cents: 1000,
      college_tags: ['计算机学院'], major_tags: ['计算机类'], enabled: true
    }],
    total: 1,
    has_more: false
  })
  await new Promise((resolve) => setTimeout(resolve, 0))
  assert.strictEqual(instance.data.materials.length, 1)
  assert.strictEqual(instance.data.materials[0].priceText, '10 元')
  assert.strictEqual(instance.data.materialContact.wechat, 'material_wx')
  assert.strictEqual(instance.data.materialCollegeOptions.length, 2, '学院默认应展示全部选项')
  assert.strictEqual(instance.data.materialMajorOptions.length, 3, '专业默认应展示全部选项')
  assert.strictEqual(instance.data.materialFacetTab, 'college', '筛选区默认应显示学院')

  const materialListCallsBeforeFilter = calls.filter(call => call.name === 'material-list').length
  instance.onMaterialFacetInput({ detail: { value: '自动' } })
  assert.deepStrictEqual(instance.data.materialCollegeOptions.map(item => item.value), ['自动化学院'])
  assert.strictEqual(calls.filter(call => call.name === 'material-list').length, materialListCallsBeforeFilter, '输入学院关键词不应立即请求资料')

  instance.setData({ materialColleges: ['计算机科学与工程学院'] })
  instance.onMaterialCollegeFilterInput({ detail: { value: '不存在的学院' } })
  assert.deepStrictEqual(instance.data.materialCollegeOptions.map(item => item.value), ['计算机科学与工程学院'], '已选学院应在搜索时保持可见')
  assert.strictEqual(instance.data.materialCollegeOptions[0].active, true)
  instance.onClearMaterialCollegeFilter()
  assert.strictEqual(instance.data.materialCollegeQuery, '')
  assert.strictEqual(instance.data.materialCollegeOptions.length, 2)

  instance.onMaterialFacetTabTap({ currentTarget: { dataset: { tab: 'major' } } })
  assert.strictEqual(instance.data.materialFacetTab, 'major')
  instance.onMaterialFacetInput({ detail: { value: '软件' } })
  assert.deepStrictEqual(instance.data.materialMajorOptions.map(item => item.value), ['软件工程'])
  instance.onClearMaterialMajorFilter()
  assert.strictEqual(instance.data.materialMajorQuery, '')
  assert.strictEqual(instance.data.materialMajorOptions.length, 3)

  instance.setData({
    materialColleges: ['计算机科学与工程学院'],
    materialMajors: ['软件工程'],
    materialCollegeQuery: '计算机',
    materialMajorQuery: '软件'
  })
  const resetDeferred = deferred()
  materialListResponses.push(resetDeferred)
  instance.onResetMaterialFilters()
  assert.deepStrictEqual(instance.data.materialColleges, [])
  assert.deepStrictEqual(instance.data.materialMajors, [])
  assert.strictEqual(instance.data.materialCollegeQuery, '')
  assert.strictEqual(instance.data.materialMajorQuery, '')
  resetDeferred.resolve({
    success: true,
    materials: [{
      id: 'mat-cs-compiler', name: '编译原理', price_cents: 1000,
      college_tags: ['计算机科学与工程学院'], major_tags: ['软件工程'], enabled: true
    }],
    total: 1,
    has_more: false
  })
  await new Promise((resolve) => setTimeout(resolve, 0))
  instance.onCopyMaterialContact({ currentTarget: { dataset: { type: 'wechat' } } })
  assert.deepStrictEqual(clipboardCalls, ['material_wx'])
  assert.strictEqual(instance.data.copiedMaterialContact, 'wechat')

  const materialDetail = deferred()
  materialDetailResponses.push(materialDetail)
  instance.onOpenMaterial({ currentTarget: { dataset: { id: 'mat-cs-compiler' } } })
  materialDetail.resolve({
    success: true,
    material: instance.data.materials[0],
    contact: instance.data.materialContact
  })
  await new Promise((resolve) => setTimeout(resolve, 0))
  assert.strictEqual(instance.data.showMaterialSheet, true)
  assert.strictEqual(instance.data.selectedMaterial.name, '编译原理')
  instance.onCopyMaterialContact({ currentTarget: { dataset: { type: 'qq' } } })
  assert.deepStrictEqual(clipboardCalls, ['material_wx', '12345678'])
  assert.strictEqual(instance.data.copiedMaterialContact, 'qq')
  instance.onCloseMaterialSheet()
  assert.strictEqual(instance.data.copiedMaterialContact, '')

  const phoneService = service({
    category: 'operator',
    title: '校园电话卡',
    details: '这段服务内容不应在电话卡详情中展示',
    qualification_note: '这段资质说明不应在电话卡详情中展示',
    offer_plans: [
      { title: '40套餐', data_label: '80G 全国流量', broadband_label: '宿舍宽带', benefits: [] },
      {
        title: '60套餐', data_label: '150G 全国流量', broadband_label: '宿舍宽带',
        benefits: ['20微信立减金或视频会员二选一', '送100话费']
      }
    ]
  })
  instance.setData({ activeCategory: 'operator', services: [instance._decorateService(phoneService)] })
  const detailDeferred = deferred()
  detailResponses.push(detailDeferred)
  instance.onOpenService({ currentTarget: { dataset: { index: 0 } } })
  assert.strictEqual(instance.data.showSheet, true)
  assert(instance.events.some((event) => event.name === 'popupstate' && event.detail.open === true))
  detailDeferred.resolve({ success: true, service: phoneService })
  await new Promise((resolve) => setTimeout(resolve, 0))
  assert.strictEqual(instance.data.detailLoading, false)
  assert.strictEqual(instance.data.selectedService.isOperator, true)
  assert.strictEqual(instance.data.selectedService.offer_plans.length, 2)
  assert.strictEqual(instance.data.selectedService.offer_plans[1].benefits[1], '送100话费')
  assert.strictEqual(instance.data.selectedService.contacts.length, 2)
  assert.deepStrictEqual(instance.data.selectedService.contacts.map(item => item.label), ['微信号', 'QQ 号'])
  instance.onCopyContact({ currentTarget: { dataset: { type: 'qq' } } })
  assert.deepStrictEqual(clipboardCalls, ['material_wx', '12345678', '87654321'])
  assert.strictEqual(instance.data.copiedServiceContact, 'qq')
  instance.onCopyContact({ currentTarget: { dataset: { type: 'wechat' } } })
  assert.deepStrictEqual(clipboardCalls, ['material_wx', '12345678', '87654321', 'njust_service'])
  assert.strictEqual(instance.data.copiedServiceContact, 'wechat')

  instance.onCloseSheet()
  assert.strictEqual(instance.data.showSheet, false)
  assert.strictEqual(instance.data.copiedServiceContact, '')
  assert(instance.events.some((event) => event.name === 'popupstate' && event.detail.open === false))

  console.log('Campus services frontend test passed [OK]')
})().catch((error) => {
  console.error(error && error.stack || error)
  process.exit(1)
})
