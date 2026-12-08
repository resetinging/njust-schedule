/**
 * API ???: freeclass (Phase 3 ? utils/api.js ??)
 */
const { request } = require('./core')

function getFreeClassrooms(opts) {
  const o = opts || {}
  const params = {}
  if (o.campus) params.campus = o.campus
  if (o.weekday) params.weekday = o.weekday
  if (o.jc1) params.jc1 = o.jc1
  if (o.jc2) params.jc2 = o.jc2
  if (o.week) params.week = o.week
  if (o.date) params.date = o.date
  if (o.semester) params.semester = o.semester
  return request('GET', '/api/free-classrooms', params)
}

function getClassroomBuildings(opts) {
  const o = opts || {}
  const params = {}
  if (o.campus) params.campus = o.campus
  if (o.semester) params.semester = o.semester
  return request('GET', '/api/classroom-buildings', params)
}

function getClassroomSchedule(opts) {
  const o = opts || {}
  const params = {}
  ;['campus', 'semester', 'building', 'building_id', 'room', 'week', 'jc1', 'jc2']
    .forEach(key => {
      if (o[key] !== undefined && o[key] !== null && o[key] !== '') params[key] = o[key]
    })
  return request('GET', '/api/classroom-schedule', params)
}

module.exports = { getFreeClassrooms, getClassroomBuildings, getClassroomSchedule }
