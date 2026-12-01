/**
 * 课表覆盖、自定义课程和备注的账号级设置。
 */
const { request } = require('./core')

function getScheduleCustomizations(semester) {
  const params = {}
  if (semester) params.semester = semester
  return request('GET', '/api/schedule-customizations', params)
}

function saveScheduleCustomizations(payload) {
  return request('PUT', '/api/schedule-customizations', payload, { force: true })
}

module.exports = { getScheduleCustomizations, saveScheduleCustomizations }
