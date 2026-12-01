package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/naughtygopher/webgo/v7"
	"github.com/resetinging/njust-schedule/internal/campus"
	"github.com/resetinging/njust-schedule/internal/store"
)

const campusMaterialContactKey = "campus_material_contact_v1"

func (s *Server) campusMaterials(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	keyword := strings.TrimSpace(q.Get("q"))
	if !validText(keyword, 100) {
		writeError(w, http.StatusBadRequest, "资料名称关键词无效")
		return
	}
	colleges, err := parseStringList(q.Get("colleges"), 20, 40)
	if err != nil {
		writeError(w, http.StatusBadRequest, "学院标签无效")
		return
	}
	majors, err := parseStringList(q.Get("majors"), 20, 40)
	if err != nil {
		writeError(w, http.StatusBadRequest, "专业标签无效")
		return
	}
	page := parseInt(q.Get("page"), 1, 1, 10000)
	pageSize := parseInt(q.Get("page_size"), 30, 1, 100)
	items, total, err := s.store.SearchCampusMaterials(r.Context(), store.CampusMaterialQuery{
		Keyword: keyword, Colleges: colleges, Majors: majors,
		Offset: (page - 1) * pageSize, Limit: pageSize, EnabledOnly: true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "materials": items, "page": page, "page_size": pageSize,
		"total": total, "has_more": page*pageSize < total,
	})
}

func (s *Server) campusMaterialMeta(w http.ResponseWriter, r *http.Request) {
	colleges, majors, err := s.store.CampusMaterialTagCounts(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料标签读取失败")
		return
	}
	contact, err := s.campusMaterialContact(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料联系方式读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "colleges": colleges, "majors": majors, "contact": contact,
	})
}

func (s *Server) campusMaterialDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(webgo.Context(r).Params()["materialID"])
	if !campus.ValidID(id) {
		writeError(w, http.StatusBadRequest, "资料编号无效")
		return
	}
	item, err := s.store.CampusMaterial(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "资料不存在或已下架")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料读取失败")
		return
	}
	contact, err := s.campusMaterialContact(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料联系方式读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "material": item, "contact": contact})
}

func (s *Server) adminCampusMaterials(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	items, err := s.store.AdminCampusMaterials(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料读取失败")
		return
	}
	contact, err := s.campusMaterialContact(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料联系方式读取失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "materials": items, "contact": contact})
}

func (s *Server) adminSaveCampusMaterials(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var body struct {
		Materials []campus.Material `json:"materials"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(body.Materials) > campus.MaxMaterials {
		writeError(w, http.StatusBadRequest, "复习资料最多 1000 条")
		return
	}
	seen := map[string]bool{}
	for i := range body.Materials {
		item := &body.Materials[i]
		if strings.TrimSpace(item.ID) == "" {
			item.ID = "mat-" + randomToken(10)
		}
		campus.NormalizeMaterial(item)
		if seen[item.ID] {
			writeError(w, http.StatusBadRequest, "资料 ID 重复")
			return
		}
		seen[item.ID] = true
		if err := campus.ValidateMaterial(*item); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if item.Enabled && len(item.CollegeTags) == 0 {
			writeError(w, http.StatusBadRequest, "资料上架前至少添加一个学院标签")
			return
		}
	}
	if err := s.store.ReplaceCampusMaterials(r.Context(), body.Materials); err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "materials": body.Materials})
}

func (s *Server) adminSaveCampusMaterialContact(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var contact campus.MaterialContact
	if err := decodeJSON(r, &contact); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	campus.NormalizeMaterialContact(&contact)
	if err := campus.ValidateMaterialContact(contact); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := json.Marshal(contact)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料联系方式保存失败")
		return
	}
	if err = s.store.SetSetting(r.Context(), campusMaterialContactKey, string(raw)); err != nil {
		writeError(w, http.StatusInternalServerError, "复习资料联系方式保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "contact": contact})
}

func (s *Server) campusMaterialContact(r *http.Request) (campus.MaterialContact, error) {
	contact := campus.MaterialContact{
		ContactNote: "添加微信或 QQ 联系",
	}
	raw, err := s.store.Setting(r.Context(), campusMaterialContactKey)
	if err != nil {
		return contact, err
	}
	if strings.TrimSpace(raw) != "" {
		if err = json.Unmarshal([]byte(raw), &contact); err != nil {
			return campus.MaterialContact{}, err
		}
	}
	campus.NormalizeMaterialContact(&contact)
	return contact, nil
}
