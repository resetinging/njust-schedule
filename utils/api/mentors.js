/**
 * 导师目录 API
 */
const { request } = require('./core')

function getMentorMeta() {
  return request('GET', '/api/mentors/meta')
}

function searchMentors(params) {
  return request('GET', '/api/mentors/search', params || {})
}

module.exports = {
  getMentorMeta,
  searchMentors
}
