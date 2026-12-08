const assert = require('assert')
const fs = require('fs')
const path = require('path')
const { loadIconContract } = require('./lib/icon-contract')

const ROOT = path.resolve(__dirname, '..')

function read(relativePath) {
  return fs.readFileSync(path.join(ROOT, relativePath), 'utf8')
}

const emptyState = read('components/empty-state/index.wxml')
const emptyStateConfig = JSON.parse(read('components/empty-state/index.json'))
assert(!emptyState.includes('<t-empty'), '空状态不得再经过 TDesign 图片组件链路')
assert(!(emptyStateConfig.usingComponents || {})['t-empty'], '空状态不应注册 t-empty')
assert(emptyState.includes('<icon name="{{iconName}}"'), '空状态应使用项目自有 PNG 图标')

const icon = loadIconContract()
for (const name of [
  'doc', 'hourglass', 'image', 'search', 'chart', 'building', 'lock',
  'award', 'edit', 'user', 'clock', 'calendar', 'clipboard', 'megaphone', 'more'
]) {
  const resource = icon.file(name, '#9AA4B0')
  assert(icon.exists(resource), `空状态图标 ${name} 解析到了缺失资源 ${resource}`)
}

const gallery = read('components/gallery-view/index.wxml')
assert(
  /<image\s+wx:if="\{\{item\.src\}\}"[\s\S]*?src="\{\{item\.src\}\}"/.test(gallery),
  '图鉴图片必须在 src 非空时才渲染'
)

const settings = read('components/settings-view/index.wxml')
assert(
  /<image\s+wx:if="\{\{qrMode && qrSrc\}\}"[\s\S]*?src="\{\{qrSrc\}\}"/.test(settings),
  '二维码图片必须在二维码地址存在时才渲染'
)

const tabBar = read('custom-tab-bar/index.wxml')
assert(
  /<image\s+wx:if="\{\{item\.icon && item\.iconOn\}\}"/.test(tabBar),
  '底栏图片必须在两个图标地址都存在时才渲染'
)

console.log('Image source guard test passed [OK]')
