const { request } = require('./core')

function listCampusMaterials(params) {
  return request('GET', '/api/campus-materials', params || {})
}

function getCampusMaterialMeta() {
  return request('GET', '/api/campus-materials/meta')
}

function getCampusMaterial(id) {
  return request('GET', '/api/campus-materials/' + encodeURIComponent(id))
}

module.exports = { listCampusMaterials, getCampusMaterialMeta, getCampusMaterial }
