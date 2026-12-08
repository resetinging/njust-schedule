const { request } = require('./core')
const config = require('../config')

function getSplash() {
  return request('GET', '/api/splash')
}

function getSplashImageUrl(path) {
  const value = String(path || '').trim()
  if (!value) return ''
  if (/^https?:\/\//i.test(value)) return value
  const base = config.USE_LOCAL ? config.LOCAL_BASE : config.API_BASE
  return base + (value.charAt(0) === '/' ? value : '/' + value)
}

module.exports = { getSplash, getSplashImageUrl }
