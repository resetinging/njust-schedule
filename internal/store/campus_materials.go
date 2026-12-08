package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/resetinging/njust-schedule/internal/campus"
)

type CampusMaterialQuery struct {
	Keyword     string
	Colleges    []string
	Majors      []string
	Offset      int
	Limit       int
	EnabledOnly bool
}

func (s *Store) SearchCampusMaterials(ctx context.Context, query CampusMaterialQuery) ([]campus.Material, int, error) {
	if query.Limit < 1 || query.Limit > 200 {
		query.Limit = 30
	}
	if query.Offset < 0 {
		query.Offset = 0
	}
	where := []string{}
	args := []any{}
	if query.EnabledOnly {
		where = append(where, "enabled=1")
	}
	if keyword := strings.TrimSpace(query.Keyword); keyword != "" {
		where = append(where, "name LIKE ?")
		args = append(args, "%"+keyword+"%")
	}
	if len(query.Colleges) > 0 {
		where = append(where, tagExistsSQL(campus.MaterialTagCollege, len(query.Colleges)))
		for _, value := range query.Colleges {
			args = append(args, value)
		}
	}
	if len(query.Majors) > 0 {
		where = append(where, tagExistsSQL(campus.MaterialTagMajor, len(query.Majors)))
		for _, value := range query.Majors {
			args = append(args, value)
		}
	}
	condition := "1=1"
	if len(where) > 0 {
		condition = strings.Join(where, " AND ")
	}
	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM campus_materials WHERE "+condition, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any(nil), args...), query.Limit, query.Offset)
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,COALESCE(description,''),price_cents,
		original_price_cents,discount_price_cents,enabled,sort_order
		FROM campus_materials WHERE `+condition+`
		ORDER BY sort_order DESC,updated_at DESC,id LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	materials := make([]campus.Material, 0, min(query.Limit, total))
	for rows.Next() {
		var item campus.Material
		if err = rows.Scan(&item.ID, &item.Name, &item.Description, &item.PriceCents,
			&item.OriginalPriceCents, &item.DiscountPriceCents, &item.Enabled, &item.SortOrder); err != nil {
			return nil, 0, err
		}
		materials = append(materials, item)
	}
	if err = rows.Err(); err != nil {
		return nil, 0, err
	}
	if err = s.loadCampusMaterialTags(ctx, materials); err != nil {
		return nil, 0, err
	}
	return materials, total, nil
}

func tagExistsSQL(tagType string, count int) string {
	marks := strings.TrimRight(strings.Repeat("?,", count), ",")
	return fmt.Sprintf(`EXISTS (SELECT 1 FROM campus_material_tags t
		WHERE t.material_id=campus_materials.id AND t.tag_type='%s' AND t.tag_value IN (%s))`,
		tagType, marks)
}

func (s *Store) AdminCampusMaterials(ctx context.Context) ([]campus.Material, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,name,COALESCE(description,''),price_cents,
		original_price_cents,discount_price_cents,enabled,sort_order
		FROM campus_materials ORDER BY sort_order DESC,updated_at DESC,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	materials := []campus.Material{}
	for rows.Next() {
		var item campus.Material
		if err = rows.Scan(&item.ID, &item.Name, &item.Description, &item.PriceCents,
			&item.OriginalPriceCents, &item.DiscountPriceCents, &item.Enabled, &item.SortOrder); err != nil {
			return nil, err
		}
		materials = append(materials, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = s.loadCampusMaterialTags(ctx, materials); err != nil {
		return nil, err
	}
	return materials, nil
}

func (s *Store) CampusMaterial(ctx context.Context, id string) (campus.Material, error) {
	var item campus.Material
	err := s.db.QueryRowContext(ctx, `SELECT id,name,COALESCE(description,''),price_cents,
		original_price_cents,discount_price_cents,enabled,sort_order
		FROM campus_materials WHERE id=? AND enabled=1`, strings.TrimSpace(id)).
		Scan(&item.ID, &item.Name, &item.Description, &item.PriceCents,
			&item.OriginalPriceCents, &item.DiscountPriceCents, &item.Enabled, &item.SortOrder)
	if err != nil {
		return campus.Material{}, err
	}
	values := []campus.Material{item}
	if err = s.loadCampusMaterialTags(ctx, values); err != nil {
		return campus.Material{}, err
	}
	return values[0], nil
}

func (s *Store) loadCampusMaterialTags(ctx context.Context, materials []campus.Material) error {
	if len(materials) == 0 {
		return nil
	}
	ids := make([]any, 0, len(materials))
	index := make(map[string]int, len(materials))
	for i := range materials {
		materials[i].CollegeTags = []string{}
		materials[i].MajorTags = []string{}
		ids = append(ids, materials[i].ID)
		index[materials[i].ID] = i
	}
	marks := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	rows, err := s.db.QueryContext(ctx, `SELECT material_id,tag_type,tag_value
		FROM campus_material_tags WHERE material_id IN (`+marks+`)
		ORDER BY tag_type,tag_value`, ids...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var materialID, tagType, tagValue string
		if err = rows.Scan(&materialID, &tagType, &tagValue); err != nil {
			return err
		}
		i, ok := index[materialID]
		if !ok {
			continue
		}
		switch tagType {
		case campus.MaterialTagCollege:
			materials[i].CollegeTags = append(materials[i].CollegeTags, tagValue)
		case campus.MaterialTagMajor:
			materials[i].MajorTags = append(materials[i].MajorTags, tagValue)
		}
	}
	return rows.Err()
}

func (s *Store) CampusMaterialTagCounts(ctx context.Context) ([]campus.MaterialTagCount, []campus.MaterialTagCount, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.tag_type,t.tag_value,COUNT(*)
		FROM campus_material_tags t JOIN campus_materials m ON m.id=t.material_id
		WHERE m.enabled=1 GROUP BY t.tag_type,t.tag_value`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	colleges := []campus.MaterialTagCount{}
	majors := []campus.MaterialTagCount{}
	for rows.Next() {
		var kind string
		var value campus.MaterialTagCount
		if err = rows.Scan(&kind, &value.Value, &value.Count); err != nil {
			return nil, nil, err
		}
		switch kind {
		case campus.MaterialTagCollege:
			colleges = append(colleges, value)
		case campus.MaterialTagMajor:
			majors = append(majors, value)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	sort.Slice(colleges, func(i, j int) bool {
		if colleges[i].Count != colleges[j].Count {
			return colleges[i].Count > colleges[j].Count
		}
		return colleges[i].Value < colleges[j].Value
	})
	sort.Slice(majors, func(i, j int) bool {
		if majors[i].Count != majors[j].Count {
			return majors[i].Count > majors[j].Count
		}
		return majors[i].Value < majors[j].Value
	})
	return colleges, majors, nil
}

func (s *Store) ReplaceCampusMaterials(ctx context.Context, materials []campus.Material) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `INSERT INTO campus_materials
			(id,name,description,price_cents,original_price_cents,discount_price_cents,enabled,sort_order)
			VALUES (?,?,?,?,?,?,?,?)
			ON DUPLICATE KEY UPDATE name=VALUES(name),description=VALUES(description),
			 price_cents=VALUES(price_cents),original_price_cents=VALUES(original_price_cents),
			 discount_price_cents=VALUES(discount_price_cents),enabled=VALUES(enabled),
			 sort_order=VALUES(sort_order),updated_at=NOW()`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		ids := make([]any, 0, len(materials))
		for _, item := range materials {
			if _, err = stmt.ExecContext(ctx, item.ID, item.Name, item.Description, item.PriceCents,
				item.OriginalPriceCents, item.DiscountPriceCents, item.Enabled, item.SortOrder); err != nil {
				return err
			}
			ids = append(ids, item.ID)
			if _, err = tx.ExecContext(ctx, "DELETE FROM campus_material_tags WHERE material_id=?", item.ID); err != nil {
				return err
			}
			for _, tag := range item.CollegeTags {
				if _, err = tx.ExecContext(ctx, "INSERT INTO campus_material_tags (material_id,tag_type,tag_value) VALUES (?,?,?)", item.ID, campus.MaterialTagCollege, tag); err != nil {
					return err
				}
			}
			for _, tag := range item.MajorTags {
				if _, err = tx.ExecContext(ctx, "INSERT INTO campus_material_tags (material_id,tag_type,tag_value) VALUES (?,?,?)", item.ID, campus.MaterialTagMajor, tag); err != nil {
					return err
				}
			}
		}
		if len(ids) == 0 {
			_, err = tx.ExecContext(ctx, "DELETE FROM campus_material_tags")
			if err != nil {
				return err
			}
			_, err = tx.ExecContext(ctx, "DELETE FROM campus_materials")
			return err
		}
		marks := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
		if _, err = tx.ExecContext(ctx, "DELETE FROM campus_material_tags WHERE material_id NOT IN ("+marks+")", ids...); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM campus_materials WHERE id NOT IN ("+marks+")", ids...)
		return err
	})
}
