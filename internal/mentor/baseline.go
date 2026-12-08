package mentor

import (
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

//go:embed data/teachers.json.gz
var baselineFiles embed.FS

func LoadBaseline() ([]Record, error) {
	file, err := baselineFiles.Open("data/teachers.json.gz")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	var source []baselineRecord
	if err = json.Unmarshal(data, &source); err != nil {
		return nil, fmt.Errorf("解析导师基线失败: %w", err)
	}
	records := make([]Record, 0, len(source))
	for _, item := range source {
		siteID := valueString(item.SiteID)
		columnID := valueString(item.ColumnID)
		homepage := NormalizeHomepage(item.Homepage)
		key := strings.TrimSpace(item.Key)
		if key == "" {
			key = TeacherKey(siteID, columnID, homepage, item.Name)
		}
		records = append(records, Record{
			TeacherKey: key, SiteID: siteID, ColumnID: columnID,
			Name: CleanText(item.Name), Department: NormalizeDepartment(item.Department),
			SourceDepartment: CleanText(item.SourceDepartment),
			Career:           NormalizeCareer(item.Career), Post: CleanText(item.Post),
			MentorTypeRaw: CleanText(item.MentorTypeRaw),
			MentorType:    NormalizeMentorType(item.MentorTypeRaw),
			Phone:         NormalizeContact(item.Phone), Email: NormalizeContact(item.Email),
			PostalCode: NormalizeContact(item.PostalCode), WorkUnit: NormalizeContact(item.WorkUnit),
			Address: NormalizeContact(item.Address), Homepage: homepage,
			SourceURL: strings.TrimSpace(item.SourceURL), DetailError: CleanText(item.DetailError),
			Active: true,
		})
	}
	if len(records) == 0 {
		return nil, fmt.Errorf("导师基线为空")
	}
	return records, nil
}
