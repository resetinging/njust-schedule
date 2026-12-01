/**
 * 空教室查询页 — 查教务"教室借用查询"(教室状态=空闲)
 * 筛选: 校区/星期/周次/起止时段(可跨官方大节, 时间段内全空闲才算); 需登录
 * - 本地缓存优先: 命中缓存立即渲染(秒开), 60s 内不重复请求, 过期后后台静默刷新
 * - 星期选"今天"、周次选"本周"时省略参数, 由后端按当天/第一周设置推算
 * - 结果按教学楼分组纯展示(不调用剪贴板)
 * - 选择器确认后自动查询(不做下拉刷新)
 */

const api = require('../../utils/api')
const storage = require('../../utils/storage')
const font = require('../../utils/font')
const analytics = require('../../utils/analytics')
const { groupRooms, isMainTeaching } = require('../../utils/room-group')
const { bigSectionIndex } = require('../../utils/period-time')
const {
  LEGACY_CACHE_KEY,
  NO_REQUEST_AGE,
  cacheKeyOf,
  resolvedKeyOf,
  readCache,
  writeCache
} = require('../../utils/freeclass-cache')

const WEEKDAY_LIST = ['今天', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六', '星期日']
// 官方大节(key/展示名/起止节号); 起止时段各选一个, 发送节号范围
const SLOT_LIST = [
  { key: '1-3', label: '第1-3节', j1: 1, j2: 3 },
  { key: '4-5', label: '第4-5节', j1: 4, j2: 5 },
  { key: '6-7', label: '第6-7节', j1: 6, j2: 7 },
  { key: '8-10', label: '第8-10节', j1: 8, j2: 10 },
  { key: '11-13', label: '第11-13节', j1: 11, j2: 13 }
]
const CAMPUS_LIST = ['孝陵卫', '江阴']
const COLLAPSED_HEIGHT_RPX = 144
const COLLAPSE_FALLBACK_MIN = 30
const FLOOR_NAV_MIN_ROOMS = 13
const WEEK_LIST = (() => {
  const arr = ['本周']
  for (let i = 1; i <= 30; i++) arr.push('第' + i + '周')   // 教务借用页周次 1-30
  return arr
})()

function fmtTime(ts) {
  const d = new Date(ts || Date.now())
  const p = n => (n < 10 ? '0' : '') + n
  return p(d.getHours()) + ':' + p(d.getMinutes())
}

function floorMeta(chip) {
  const m = String(chip || '').match(/\d+/)
  if (!m || m[0].length < 3) return { key: 'other', label: '其他', rank: 99 }
  const floor = parseInt(m[0][0], 10)
  return { key: 'floor-' + floor, label: floor + '层', rank: floor }
}

function decorateGroup(group) {
  const byKey = {}
  const floors = []
  const pairs = (group.chips || []).map((chip, index) => ({
    chip,
    room: (group.rooms || [])[index] || chip
  }))
  pairs.forEach(pair => {
    const chip = pair.chip
    const meta = floorMeta(chip)
    if (!byKey[meta.key]) {
      const floor = {
        key: meta.key,
        label: meta.label,
        rank: meta.rank,
        count: 0,
        chips: [],
        items: []
      }
      byKey[meta.key] = floor
      floors.push(floor)
    }
    byKey[meta.key].count++
    byKey[meta.key].chips.push(chip)
    byKey[meta.key].items.push(pair)
  })
  floors.sort((a, b) => a.rank - b.rank)
  const showFloorNav = floors.length > 1 && group.rooms.length > FLOOR_NAV_MIN_ROOMS
  return Object.assign({}, group, {
    floors,
    showFloorNav,
    activeFloorIndex: 0,
    visibleChips: showFloorNav ? floors[0].chips : group.chips,
    visibleItems: showFloorNav ? floors[0].items : pairs,
    expanded: showFloorNav,
    overflow: !showFloorNav && group.rooms.length >= COLLAPSE_FALLBACK_MIN
  })
}

Component({
  options: { styleIsolation: 'apply-shared' },

  properties: {
    embedded: { type: Boolean, value: false }
  },

  data: {
    statusBarHeight: 20,
    navBarHeight: 44,
    navRight: 96,
    loggedIn: true,
    loading: false,
    errorMsg: '',
    searched: false,       // 是否完成过查询(区分首屏空状态)
    pending: false,        // 服务端尚未准备好该时段快照
    cacheNote: '',         // 数据来源提示(缓存/更新中/离线)

    // 筛选状态(picker 索引)
    campusIndex: 0,
    weekdayIndex: 0,       // 0 = 今天
    weekIndex: 0,          // 0 = 本周
    startIndex: 2,         // 开始时段(onLoad 时按当前时间对应的大节覆盖)
    endIndex: 2,           // 结束时段

    campusList: CAMPUS_LIST,
    weekdayList: WEEKDAY_LIST,
    weekList: WEEK_LIST,
    slotList: SLOT_LIST,

    // 结果: 按教学楼分组
    result: null,          // {summary, count}
    groups: []
    ,
    roomPanelVisible: false,
    roomPanelLoading: false,
    roomPanelPending: false,
    roomPanelError: '',
    roomPanelRoom: '',
    roomPanelBuilding: '',
    roomPanelWeek: 1,
    roomPanelWeekIndex: 0,
    roomWeekOptions: Array.from({ length: 30 }, (_, i) => '第' + (i + 1) + '周'),
    roomPanelCourses: []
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
    } catch (e) { /* 使用安全默认值 */ }
    this.setData({
      fontClass: font.getClass(),
      statusBarHeight,
      navBarHeight,
      navRight
    })
    if (!storage.isLoggedIn()) {
      this.setData({ loggedIn: false })
      return
    }
    analytics.observeSlots(this, [
      { id: 'slot-freeclass-mid', page: 'freeclass', ad_type: 'native' },
      { id: 'slot-freeclass-bottom', page: 'freeclass', ad_type: 'native' }
    ])
    storage.remove(LEGACY_CACHE_KEY)    // 清理旧版数据源缓存
    // 默认时段 = 当前时间对应的大节(08:00 前取第1-3节, 19:00 后取第11-13节)
    const slotIdx = bigSectionIndex()
    this.setData({ startIndex: slotIdx, endIndex: slotIdx })
    // 默认条件首查(有缓存则秒开)
      this.search()
    },
    detached() {
      analytics.disconnectSlots(this)
    }
  },

  methods: {
  goBack() {
    this.triggerEvent('close')
  },

  onCampusChange(e) {
    this.setData({
      campusIndex: Number(e.detail.value),
      result: null, groups: []
    })
    this.search()
  },

  onWeekdayChange(e) {
    this.setData({ weekdayIndex: Number(e.detail.value) })
    this.search()
  },

  onWeekChange(e) {
    this.setData({ weekIndex: Number(e.detail.value) })
    this.search()
  },

  onStartChange(e) {
    this._updateRange(Number(e.detail.value), this.data.endIndex)
  },

  onEndChange(e) {
    this._updateRange(this.data.startIndex, Number(e.detail.value))
  },

  /** 起止时段: 若起 > 止则自动交换, 保证时间段有效 */
  _updateRange(start, end) {
    const patch = start > end ? { startIndex: end, endIndex: start } : { startIndex: start, endIndex: end }
    this.setData(patch)
    this.search()
  },

  /** 渲染结果(缓存或网络数据共用) */
  _applyResult(res) {
    const grouped = groupRooms(res.rooms || [], res.buildings)
    // 孝陵卫保持四大教学楼视图；江阴教学楼名称不固定，不能按同一白名单过滤。
    const visible = res.campus === '江阴' ? grouped : grouped.filter(isMainTeaching)
    // 多楼层大分组默认只显示第一层; 小分组沿用两行折叠与高度测量。
    const groups = visible.map(decorateGroup)
    const count = groups.reduce((n, g) => n + g.rooms.length, 0)
    this.setData({
      searched: true,
      pending: false,
      errorMsg: '',
      groups,
      result: {
        summary: [res.campus, res.weekday_name, '第' + res.week + '周', res.time_text]
          .join(' · '),
        count,
        campus: res.campus,
        week: res.week
      }
    }, () => this._markOverflow())
  },

  /** 按两行折叠高度测量是否真的溢出; 使用组件作用域查询避免串错分组 */
  _markOverflow() {
    const q = this.createSelectorQuery ? this.createSelectorQuery() : null
    if (!q || typeof q.selectAll !== 'function') return
    q.selectAll('.chips-inner').boundingClientRect()
    q.exec(res => {
      const inner = (res && res[0]) || []
      let windowWidth = 375
      try {
        const win = wx.getWindowInfo()
        windowWidth = win.windowWidth || windowWidth
      } catch (e) { /* 使用默认宽度 */ }
      const collapsedHeight = COLLAPSED_HEIGHT_RPX * windowWidth / 750 + 1
      let changed = false
      const groups = this.data.groups.map((g, i) => {
        if (g.showFloorNav) return g
        const rect = inner[i]
        // 测量失败时保留数量兜底结果, 不把大分组按钮误删。
        if (!rect || !(rect.height > 0)) return g
        const overflow = rect.height > collapsedHeight
        if (g.overflow === overflow) return g
        changed = true
        return Object.assign({}, g, { overflow })
      })
      if (changed) this.setData({ groups })
    })
  },

  /** 折叠分组 展开/收起 */
  onToggleGroup(e) {
    const i = Number(e.currentTarget.dataset.index)
    const g = this.data.groups[i]
    if (!g || g.showFloorNav || !g.overflow) return
    const groups = this.data.groups.slice()
    groups[i] = Object.assign({}, g, { expanded: !g.expanded })
    this.setData({ groups })
  },

  /** 切换教学楼内楼层; 默认展示排序后的第一层 */
  onFloorTap(e) {
    const gi = Number(e.currentTarget.dataset.groupIndex)
    const fi = Number(e.currentTarget.dataset.floorIndex)
    const groups = this.data.groups.slice()
    const g = groups[gi]
    const floor = g && g.floors && g.floors[fi]
    if (!g || !floor) return
    groups[gi] = Object.assign({}, g, {
      activeFloorIndex: fi,
      visibleChips: floor.chips,
      visibleItems: floor.items
    })
    this.setData({ groups })
  },

  onRoomTap(e) {
    const room = String(e.currentTarget.dataset.room || '')
    const building = String(e.currentTarget.dataset.building || '')
    if (!room) return
    const week = Number(this.data.result && this.data.result.week || 1)
    this.setData({
      roomPanelVisible: true,
      roomPanelRoom: room,
      roomPanelBuilding: building,
      roomPanelWeek: week,
      roomPanelWeekIndex: Math.max(0, Math.min(29, week - 1)),
      roomPanelCourses: [],
      roomPanelError: '',
      roomPanelPending: false
    })
    this.loadRoomSchedule()
  },

  onRoomPanelVisibleChange(e) {
    if (!(e.detail && e.detail.visible)) {
      this.setData({ roomPanelVisible: false, roomPanelCourses: [], roomPanelError: '' })
    }
  },

  onCloseRoomPanel() {
    this.setData({ roomPanelVisible: false, roomPanelCourses: [], roomPanelError: '' })
  },

  onRoomWeekChange(e) {
    const index = Number(e.detail.value)
    this.setData({ roomPanelWeekIndex: index, roomPanelWeek: index + 1 })
    this.loadRoomSchedule()
  },

  onRefreshRoomSchedule() {
    this.loadRoomSchedule(true)
  },

  loadRoomSchedule(force) {
    const d = this.data
    if (!d.roomPanelRoom) return Promise.resolve()
    const seq = (this._roomSeq = (this._roomSeq || 0) + 1)
    this.setData({ roomPanelLoading: !force, roomPanelError: '', roomPanelPending: false })
    return api.getClassroomSchedule({
      campus: d.result && d.result.campus || d.campusList[d.campusIndex],
      semester: storage.getSemester() || '',
      building: d.roomPanelBuilding,
      room: d.roomPanelRoom,
      week: d.roomPanelWeek,
      jc1: 1,
      jc2: 13
    }).then(res => {
      if (seq !== this._roomSeq) return
      if (!res || !res.success) {
        this.setData({
          roomPanelLoading: false,
          roomPanelError: (res && res.message) || '教室课表加载失败'
        })
        return
      }
      if (res.pending) {
        this.setData({
          roomPanelLoading: false,
          roomPanelPending: true,
          roomPanelCourses: []
        })
        return
      }
      const courses = (res.entries || []).map(item => ({
        name: item.name || '课程',
        teacher: item.teacher || '',
        classroom: item.room || d.roomPanelRoom,
        day: Number(item.day || 0),
        start: Number(item.start || 1),
        end: Number(item.end || 1),
        weeks: item.weeks || '1-20',
        week_type: 0,
        course_type: (item.classes || []).join('、')
      }))
      this.setData({
        roomPanelLoading: false,
        roomPanelPending: false,
        roomPanelCourses: courses
      })
    }).catch(() => {
      if (seq !== this._roomSeq) return
      this.setData({ roomPanelLoading: false, roomPanelError: '教室课表加载失败' })
    })
  },

  /** 按当前筛选查询空闲教室(优先本地缓存, 后台静默刷新) */
  search() {
    if (!storage.isLoggedIn()) return Promise.resolve()
    const d = this.data
    const s = d.slotList[d.startIndex]
    const e = d.slotList[d.endIndex]
    const params = {
      campus: d.campusList[d.campusIndex],
      jc1: s.j1,
      jc2: e.j2,
      semester: storage.getSemester() || ''
    }
    if (d.weekdayIndex > 0) params.weekday = d.weekdayIndex
    if (d.weekIndex > 0) params.week = d.weekIndex
    const key = cacheKeyOf(params)
    // 竞态保护: 快速切换筛选时会并发多个请求, 只认最后一次的结果
    const seq = (this._seq = (this._seq || 0) + 1)

    // ── 1) 命中本地缓存: 立即渲染, 秒开 ──
    const hit = readCache(key)
    let fromCache = false
    if (hit) {
      fromCache = true
      this._applyResult(hit.data)
      const age = Date.now() - hit.t
      if (age < NO_REQUEST_AGE) {
        // 缓存足够新: 不再请求
        this.setData({ loading: false, errorMsg: '', cacheNote: '' })
        return Promise.resolve()
      }
      // 显示服务端刷新时间(后端定时在上下课时刻预热) — 前后端协作
      const srvTime = (hit.data && hit.data.updated_at)
        ? fmtTime(hit.data.updated_at * 1000) : fmtTime(hit.t)
      this.setData({
        loading: false,
        errorMsg: '',
        cacheNote: '服务端 ' + srvTime + ' 更新 · 刷新中…'
      })
    } else {
      this.setData({ loading: true, errorMsg: '', cacheNote: '', pending: false })
    }

    // ── 2) 请求最新数据(成功后覆盖缓存与界面) ──
    return api.getFreeClassrooms(params)
      .then(res => {
        if (seq !== this._seq) return          // 已有更新的查询: 丢弃过期响应
        if (!res || !res.success) {
          analytics.refreshResult('freeclass', false, 'freeclass')
          if (fromCache) {
            // 网络失败: 保留缓存展示, 标注离线(附服务端更新时间)
            const srvTime = (hit.data && hit.data.updated_at)
              ? fmtTime(hit.data.updated_at * 1000) : ''
            this.setData({
              loading: false,
              cacheNote: '网络不可用 · 缓存数据' + (srvTime ? '(服务端 ' + srvTime + ' 更新)' : '')
            })
            return
          }
          this.setData({
            loading: false,
            searched: true,
            groups: [],
            errorMsg: (res && res.message) || '查询失败，请稍后再试'
          })
          return
        }
        if (res.pending) {
          if (fromCache) {
            const srvTime = (hit.data && hit.data.updated_at)
              ? fmtTime(hit.data.updated_at * 1000) : fmtTime(hit.t)
            this.setData({
              loading: false,
              searched: true,
              pending: false,
              errorMsg: '',
              cacheNote: '继续显示缓存数据 · 服务端准备最新快照中（' + srvTime + '）'
            })
            return
          }
          this.setData({
            loading: false,
            searched: true,
            pending: true,
            groups: [],
            result: null,
            errorMsg: '',
            cacheNote: res.message || '服务端正在准备该时段数据，请稍后刷新'
          })
          return
        }
        writeCache(key, res)
        // 同时按"后端解析后的实际条件"存一份(今天/本周 → 具体星期/周次), 便于复用
        const rk = resolvedKeyOf(res)
        if (rk && rk !== key) writeCache(rk, res)
        this._applyResult(res)
        analytics.refreshResult('freeclass', true, 'freeclass')
        this.setData({ loading: false, cacheNote: '' })
      })
      .catch(() => {
        analytics.refreshResult('freeclass', false, 'freeclass')
        if (seq !== this._seq) return          // 过期请求的失败同样忽略
        if (fromCache) {
          const srvTime = (hit.data && hit.data.updated_at)
            ? fmtTime(hit.data.updated_at * 1000) : ''
          this.setData({
            loading: false,
            cacheNote: '网络不可用 · 缓存数据' + (srvTime ? '(服务端 ' + srvTime + ' 更新)' : '')
          })
          return
        }
        this.setData({ loading: false, searched: true, errorMsg: '网络异常，请稍后再试' })
      })
  },

  /** 未登录: 返回"我的"页登录 */
  goLogin() {
    this.triggerEvent('login')
  }
  }
})
