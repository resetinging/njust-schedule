const WEEKDAY_NAMES = ['星期一', '星期二', '星期三', '星期四', '星期五', '星期六', '星期日']
const WEEKDAY_SHORT = ['一', '二', '三', '四', '五', '六', '日']

function pad(value) {
  return (value < 10 ? '0' : '') + value
}

function dateString(year, month, day) {
  return year + '-' + pad(month) + '-' + pad(day)
}

function parseDate(value) {
  const match = /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(String(value || ''))
  if (!match) return null
  return new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]))
}

function labelOf(value) {
  const date = parseDate(value)
  if (!date) return '请选择日期'
  return (date.getMonth() + 1) + '月' + date.getDate() + '日 ' + WEEKDAY_NAMES[(date.getDay() + 6) % 7]
}

Component({
  options: { styleIsolation: 'apply-shared' },

  properties: {
    visible: {
      type: Boolean,
      value: false,
      observer(value) {
        if (value) this._open()
      }
    },
    value: { type: String, value: '' },
    minDate: { type: String, value: '' },
    maxDate: { type: String, value: '' }
  },

  data: {
    weekdays: WEEKDAY_SHORT,
    title: '',
    selectedLabel: '请选择日期',
    cells: [],
    viewYear: 0,
    viewMonth: 0,
    draftValue: '',
    today: ''
  },

  lifetimes: {
    attached() {
      this.setData({ today: this._today() })
    }
  },

  methods: {
    _today() {
      const now = new Date()
      return dateString(now.getFullYear(), now.getMonth() + 1, now.getDate())
    },

    _open() {
      const selected = parseDate(this.properties.value) || parseDate(this._today()) || new Date()
      const draftValue = dateString(selected.getFullYear(), selected.getMonth() + 1, selected.getDate())
      this.setData({
        today: this._today(),
        draftValue,
        selectedLabel: labelOf(draftValue),
        viewYear: selected.getFullYear(),
        viewMonth: selected.getMonth() + 1
      })
      this._buildMonth(selected.getFullYear(), selected.getMonth() + 1)
    },

    _buildMonth(year, month) {
      const first = new Date(year, month - 1, 1)
      const offset = (first.getDay() + 6) % 7
      const start = new Date(year, month - 1, 1 - offset)
      const cells = []
      for (let index = 0; index < 42; index++) {
        const current = new Date(start.getFullYear(), start.getMonth(), start.getDate() + index)
        const value = dateString(current.getFullYear(), current.getMonth() + 1, current.getDate())
        const inMonth = current.getMonth() === month - 1
        const disabled = !inMonth ||
          (!!this.properties.minDate && value < this.properties.minDate) ||
          (!!this.properties.maxDate && value > this.properties.maxDate)
        cells.push({
          key: value + '-' + index,
          day: inMonth ? current.getDate() : '',
          value,
          inMonth,
          selected: inMonth && value === this.data.draftValue,
          today: inMonth && value === this.data.today,
          disabled
        })
      }
      this.setData({
        viewYear: year,
        viewMonth: month,
        title: year + '年' + month + '月',
        cells
      })
    },

    onPrevMonth() {
      let year = this.data.viewYear
      let month = this.data.viewMonth - 1
      if (month < 1) {
        year -= 1
        month = 12
      }
      this._buildMonth(year, month)
    },

    onNextMonth() {
      let year = this.data.viewYear
      let month = this.data.viewMonth + 1
      if (month > 12) {
        year += 1
        month = 1
      }
      this._buildMonth(year, month)
    },

    onDayTap(e) {
      const value = String(e.currentTarget.dataset.value || '')
      const disabled = e.currentTarget.dataset.disabled === true ||
        e.currentTarget.dataset.disabled === 'true'
      if (!value || disabled) return
      this.setData({ draftValue: value, selectedLabel: labelOf(value) })
      this._buildMonth(this.data.viewYear, this.data.viewMonth)
    },

    onCancel() {
      this.triggerEvent('cancel')
    },

    onConfirm() {
      if (!this.data.draftValue) return
      this.triggerEvent('confirm', { value: this.data.draftValue })
    },

    onVisibleChange(e) {
      if (!(e.detail && e.detail.visible)) this.triggerEvent('cancel')
    }
  }
})
