const assert = require('assert')
const path = require('path')

const ROOT = path.resolve(__dirname, '..')
let componentConfig = null
global.Component = config => { componentConfig = config }

require(path.join(ROOT, 'components', 'ui-calendar', 'index.js'))
assert(componentConfig && componentConfig.methods, '日历组件未加载')

const data = JSON.parse(JSON.stringify(componentConfig.data))
const events = []
const instance = Object.assign({}, componentConfig.methods, {
  properties: { value: '2026-12-08', minDate: '2026-09-01', maxDate: '2027-03-31' },
  data,
  setData(patch, callback) {
    Object.assign(this.data, patch || {})
    if (typeof callback === 'function') callback()
  },
  triggerEvent(name, detail) {
    events.push({ name, detail: detail || {} })
  }
})

instance._open()
assert.strictEqual(instance.data.viewYear, 2026)
assert.strictEqual(instance.data.viewMonth, 12)
assert.strictEqual(instance.data.cells.length, 42)
assert.strictEqual(
  instance.data.cells.filter(cell => cell.selected).map(cell => cell.value).join(','),
  '2026-12-08'
)

instance.onNextMonth()
assert.strictEqual(instance.data.viewYear, 2027)
assert.strictEqual(instance.data.viewMonth, 1)
instance.onPrevMonth()
assert.strictEqual(instance.data.viewMonth, 12)

instance.onDayTap({ currentTarget: { dataset: { value: '2026-12-10', disabled: false } } })
assert.strictEqual(instance.data.draftValue, '2026-12-10')
instance.onConfirm()
assert.deepStrictEqual(events.pop(), { name: 'confirm', detail: { value: '2026-12-10' } })

instance.onDayTap({ currentTarget: { dataset: { value: '2026-08-31', disabled: true } } })
assert.strictEqual(instance.data.draftValue, '2026-12-10')
instance.onCancel()
assert.strictEqual(events.pop().name, 'cancel')

console.log('UI calendar test passed [OK]')
