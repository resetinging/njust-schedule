package mentor

import "time"

// Record is the normalized public teacher record shared by the store and API.
type Record struct {
	TeacherKey       string    `json:"teacher_key"`
	SiteID           string    `json:"site_id"`
	ColumnID         string    `json:"column_id"`
	Name             string    `json:"name"`
	Department       string    `json:"department"`
	SourceDepartment string    `json:"source_department"`
	Career           string    `json:"career"`
	Post             string    `json:"post"`
	MentorTypeRaw    string    `json:"mentor_type_raw"`
	MentorType       string    `json:"mentor_type"`
	Phone            string    `json:"phone"`
	Email            string    `json:"email"`
	PostalCode       string    `json:"postal_code"`
	WorkUnit         string    `json:"work_unit"`
	Address          string    `json:"address"`
	Homepage         string    `json:"homepage"`
	SourceURL        string    `json:"source_url"`
	DetailError      string    `json:"detail_error,omitempty"`
	DetailFetchedAt  time.Time `json:"detail_fetched_at,omitempty"`
	Active           bool      `json:"active"`
}

type Department struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type CatalogEntry struct {
	Key              string
	SiteID           string
	ColumnID         string
	Name             string
	Department       string
	SourceDepartment string
	Career           string
	Post             string
	Homepage         string
	SourceURL        string
}

type Catalog struct {
	Departments []Department
	Teachers    []CatalogEntry
}

type Detail struct {
	DetailName        string `json:"detail_name"`
	DetailCareer      string `json:"detail_career"`
	CurrentDepartment string `json:"current_department"`
	MentorTypeRaw     string `json:"mentor_type_raw"`
	MentorType        string `json:"mentor_type"`
	Phone             string `json:"phone"`
	Email             string `json:"email"`
	PostalCode        string `json:"postal_code"`
	WorkUnit          string `json:"work_unit"`
	Address           string `json:"address"`
}

type baselineRecord struct {
	Key              string `json:"key"`
	SiteID           any    `json:"siteId"`
	ColumnID         any    `json:"columnId"`
	Name             string `json:"name"`
	Department       string `json:"department"`
	SourceDepartment string `json:"sourceDepartment"`
	Career           string `json:"career"`
	Post             string `json:"post"`
	MentorTypeRaw    string `json:"mentorTypeRaw"`
	MentorType       string `json:"mentorType"`
	Phone            string `json:"phone"`
	Email            string `json:"email"`
	PostalCode       string `json:"postalCode"`
	WorkUnit         string `json:"workUnit"`
	Address          string `json:"address"`
	Homepage         string `json:"homepage"`
	SourceURL        string `json:"sourceUrl"`
	DetailError      string `json:"detailError"`
}
