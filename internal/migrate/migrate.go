package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"
)

const (
	BaselineVersion                      = "1000_webgo_schema_v1"
	generalEducationVersion              = "1001_general_education_syllabi"
	campusServicesVersion                = "1002_campus_services"
	campusServiceContactVersion          = "1003_campus_service_contact"
	campusMaterialsVersion               = "1004_campus_materials"
	campusServiceOfferPlansVersion       = "1005_campus_service_offer_plans"
	campusServiceSecondaryContactVersion = "1006_campus_service_secondary_contact"
	mentorDirectoryVersion               = "1007_mentor_directory"
	splashAdVersion                      = "1008_splash_ad"
	materialDiscountVersion              = "1009_material_discount_prices"
	Version                              = materialDiscountVersion
	generalEducationTable                = "general_education_syllabi"
	campusServicesTable                  = "campus_services"
	campusServiceLeadsTable              = "campus_service_leads"
	campusMaterialsTable                 = "campus_materials"
	campusMaterialTagsTable              = "campus_material_tags"
	mentorsTable                         = "mentors"
	splashAdTable                        = "app_splash_ad"
)

const lockName = "njust_schedule_schema_migration"
const usageEventDedupeIndex = "ix_usage_events_event_key_dedupe"
const usageEventDuplicateTable = "usage_event_key_duplicates"

const generalEducationCreateTable = `CREATE TABLE IF NOT EXISTS general_education_syllabi (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, semester VARCHAR(50) NOT NULL DEFAULT '', course_code VARCHAR(50) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', department VARCHAR(200) NOT NULL DEFAULT '', credit VARCHAR(20) NOT NULL DEFAULT '', hours VARCHAR(20) NOT NULL DEFAULT '', assessment VARCHAR(50) NOT NULL DEFAULT '', attribute VARCHAR(50) NOT NULL DEFAULT '', syllabus_id VARCHAR(64) NOT NULL DEFAULT '', has_syllabus TINYINT(1) NOT NULL DEFAULT 0, detail_json MEDIUMTEXT NULL, detail_fetched_at DATETIME NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const campusServicesCreateTable = `CREATE TABLE IF NOT EXISTS campus_services (
	id VARCHAR(64) NOT NULL PRIMARY KEY,
	category VARCHAR(24) NOT NULL DEFAULT '',
	provider_name VARCHAR(100) NOT NULL DEFAULT '',
	title VARCHAR(120) NOT NULL DEFAULT '',
	summary VARCHAR(300) NOT NULL DEFAULT '',
	details TEXT NULL,
	audience VARCHAR(120) NOT NULL DEFAULT '',
	price_label VARCHAR(100) NOT NULL DEFAULT '',
	campus_scope VARCHAR(20) NOT NULL DEFAULT 'all',
	qualification_note VARCHAR(200) NOT NULL DEFAULT '',
	contact_type VARCHAR(16) NOT NULL DEFAULT '',
	contact_value VARCHAR(120) NOT NULL DEFAULT '',
	contact_note VARCHAR(100) NOT NULL DEFAULT '',
	secondary_contact_type VARCHAR(16) NOT NULL DEFAULT '',
	secondary_contact_value VARCHAR(120) NOT NULL DEFAULT '',
	offer_plans MEDIUMTEXT NULL,
	sponsored TINYINT(1) NOT NULL DEFAULT 1,
	verified TINYINT(1) NOT NULL DEFAULT 0,
	enabled TINYINT(1) NOT NULL DEFAULT 0,
	priority INT NOT NULL DEFAULT 0,
	start_at DATE NOT NULL,
	end_at DATE NULL,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const campusServiceLeadsCreateTable = `CREATE TABLE IF NOT EXISTS campus_service_leads (
	id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	service_id VARCHAR(64) NOT NULL DEFAULT '',
	student_key VARCHAR(64) NOT NULL DEFAULT '',
	contact_type VARCHAR(16) NOT NULL DEFAULT '',
	contact_ciphertext TEXT NULL,
	contact_mask VARCHAR(64) NOT NULL DEFAULT '',
	dedupe_key VARCHAR(64) NOT NULL DEFAULT '',
	note VARCHAR(300) NOT NULL DEFAULT '',
	consent_version VARCHAR(32) NOT NULL DEFAULT '',
	consented_at DATETIME NOT NULL,
	status VARCHAR(20) NOT NULL DEFAULT 'new',
	admin_note VARCHAR(300) NOT NULL DEFAULT '',
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
	expires_at DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const campusMaterialsCreateTable = `CREATE TABLE IF NOT EXISTS campus_materials (
	id VARCHAR(64) NOT NULL PRIMARY KEY,
	name VARCHAR(120) NOT NULL DEFAULT '',
	description VARCHAR(1000) NOT NULL DEFAULT '',
	price_cents INT NOT NULL DEFAULT 0,
	original_price_cents INT NOT NULL DEFAULT 0,
	discount_price_cents INT NOT NULL DEFAULT 0,
	enabled TINYINT(1) NOT NULL DEFAULT 0,
	sort_order INT NOT NULL DEFAULT 0,
	created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
	KEY ix_campus_materials_enabled_sort (enabled,sort_order)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const campusMaterialTagsCreateTable = `CREATE TABLE IF NOT EXISTS campus_material_tags (
	id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	material_id VARCHAR(64) NOT NULL DEFAULT '',
	tag_type VARCHAR(20) NOT NULL DEFAULT '',
	tag_value VARCHAR(64) NOT NULL DEFAULT '',
	UNIQUE KEY uq_campus_material_tag (material_id,tag_type,tag_value),
	KEY ix_campus_material_tags_lookup (tag_type,tag_value),
	KEY ix_campus_material_tags_material (material_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const mentorsCreateTable = `CREATE TABLE IF NOT EXISTS mentors (
	teacher_key VARCHAR(64) NOT NULL PRIMARY KEY,
	site_id VARCHAR(20) NOT NULL DEFAULT '',
	column_id VARCHAR(32) NOT NULL DEFAULT '',
	name VARCHAR(100) NOT NULL DEFAULT '',
	department VARCHAR(200) NOT NULL DEFAULT '',
	source_department VARCHAR(200) NOT NULL DEFAULT '',
	career VARCHAR(100) NOT NULL DEFAULT '',
	post VARCHAR(100) NOT NULL DEFAULT '',
	mentor_type_raw VARCHAR(300) NOT NULL DEFAULT '',
	mentor_type VARCHAR(100) NOT NULL DEFAULT '',
	phone VARCHAR(100) NOT NULL DEFAULT '',
	email VARCHAR(200) NOT NULL DEFAULT '',
	postal_code VARCHAR(50) NOT NULL DEFAULT '',
	work_unit VARCHAR(200) NOT NULL DEFAULT '',
	address VARCHAR(300) NOT NULL DEFAULT '',
	homepage VARCHAR(500) NOT NULL DEFAULT '',
	source_url VARCHAR(500) NOT NULL DEFAULT '',
	detail_error VARCHAR(300) NOT NULL DEFAULT '',
	detail_fetched_at DATETIME NULL,
	active TINYINT(1) NOT NULL DEFAULT 1,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
	KEY ix_mentors_name (name),
	KEY ix_mentors_department (department),
	KEY ix_mentors_mentor_type (mentor_type),
	KEY ix_mentors_career (career),
	KEY ix_mentors_active (active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

const splashAdCreateTable = `CREATE TABLE IF NOT EXISTS app_splash_ad (
	id TINYINT NOT NULL PRIMARY KEY,
	enabled TINYINT(1) NOT NULL DEFAULT 0,
	image_mime VARCHAR(32) NOT NULL DEFAULT '',
	image_data LONGBLOB NULL,
	button_text VARCHAR(40) NOT NULL DEFAULT '进入首页看看',
	button_target VARCHAR(20) NOT NULL DEFAULT 'schedule',
	duration_seconds INT NOT NULL DEFAULT 5,
	image_updated_at DATETIME NULL,
	updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

var campusMaterialSeed = []struct {
	ID          string
	Name        string
	PriceCents  int
	College     string
	Description string
}{
	{"mat-cs-compiler", "编译原理", 1000, "计算机学院", "计算机学院复习资料"},
	{"mat-cs-computer-org", "计算机组成", 1000, "计算机学院", "计算机学院复习资料"},
	{"mat-cs-maogai-paper", "毛概试卷", 900, "计算机学院", "计算机学院复习资料"},
	{"mat-cs-maogai-book", "毛概宝典+题库", 1600, "计算机学院", "计算机学院复习资料"},
	{"mat-auto-microcomputer", "微机", 1200, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-control", "控工", 1200, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-sensor", "传感器", 400, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-power-electronics", "电力电子", 400, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-xigai-question", "习概题库", 1200, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-dsp", "数字信号处理", 500, "自动化学院", "自动化学院复习资料"},
	{"mat-auto-signals", "信号与系统", 1000, "自动化学院", "自动化学院复习资料"},
	{"mat-me-mcu", "单片机", 800, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-control", "控工", 800, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-maogai-paper", "毛概试卷", 900, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-maogai-book", "毛概宝典+题库", 1600, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-manufacturing", "机械制造基础", 1100, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-testing", "测试技术试卷", 1000, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-fluid", "工程流体力学", 800, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-design", "机械设计下", 800, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-hydraulic", "液压", 800, "机械工程学院", "机械工程学院复习资料"},
	{"mat-me-analog", "模拟与数字电路Ⅱ", 300, "机械工程学院", "机械工程学院复习资料"},
	{"mat-eo-microcomputer", "微机试卷+题库", 1500, "电子工程与光电技术学院", "电光学院复习资料"},
	{"mat-eo-em", "电磁场与电磁波", 800, "电子工程与光电技术学院", "电光学院复习资料"},
	{"mat-eo-communication", "通信原理", 500, "电子工程与光电技术学院", "电光学院复习资料"},
	{"mat-eo-rf", "高频/通信电子线路", 500, "电子工程与光电技术学院", "电光学院复习资料"},
	{"mat-eo-dsp", "数字信号处理", 500, "电子工程与光电技术学院", "电光学院复习资料"},
}

type columnSpec struct {
	table, name, definition string
}

type indexSpec struct {
	table, name, columns string
}

type autoSafeMigration struct {
	from  string
	to    string
	apply func(context.Context, *sql.Conn, *slog.Logger) error
}

// 只登记完全增量、可重复执行且失败后能安全重试的迁移。
// 其余迁移必须由操作员在目标版本容器中运行 /app/migrate。
var autoSafeMigrations = []autoSafeMigration{
	{from: BaselineVersion, to: generalEducationVersion, apply: applyGeneralEducationMigration},
	{from: generalEducationVersion, to: campusServicesVersion, apply: applyCampusServicesMigration},
	{from: campusServicesVersion, to: campusServiceContactVersion, apply: applyCampusServiceContactMigration},
	{from: campusServiceContactVersion, to: campusMaterialsVersion, apply: applyCampusMaterialsMigration},
	{from: campusMaterialsVersion, to: campusServiceOfferPlansVersion, apply: applyCampusServiceOfferPlansMigration},
	{from: campusServiceOfferPlansVersion, to: campusServiceSecondaryContactVersion, apply: applyCampusServiceSecondaryContactMigration},
	{from: campusServiceSecondaryContactVersion, to: mentorDirectoryVersion, apply: applyMentorDirectoryMigration},
	{from: mentorDirectoryVersion, to: splashAdVersion, apply: applySplashAdMigration},
	{from: splashAdVersion, to: materialDiscountVersion, apply: applyMaterialDiscountMigration},
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

var requiredColumns = []columnSpec{
	{"courses", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"courses", "name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"courses", "teacher", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"courses", "classroom", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"courses", "day_of_week", "INT NOT NULL DEFAULT 0"}, {"courses", "start_period", "INT NOT NULL DEFAULT 0"}, {"courses", "end_period", "INT NOT NULL DEFAULT 0"}, {"courses", "weeks", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"courses", "week_type", "INT NOT NULL DEFAULT 0"}, {"courses", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"courses", "credits", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"courses", "course_type", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"courses", "raw_data", "TEXT NULL"}, {"courses", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"exams", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"exams", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"exams", "exam_date", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"exams", "exam_time", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"exams", "location", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"exams", "seat", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"exams", "exam_type", "VARCHAR(50) NOT NULL DEFAULT '期末考试'"}, {"exams", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"exams", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"evaluations", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"evaluations", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"evaluations", "category", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"evaluations", "batch", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"evaluations", "start_date", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"evaluations", "end_date", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"evaluations", "is_done", "INT NOT NULL DEFAULT 0"}, {"evaluations", "items_json", "TEXT NULL"}, {"evaluations", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"grades", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"grades", "academic_year", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"grades", "semester", "VARCHAR(10) NOT NULL DEFAULT ''"}, {"grades", "course_code", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"grades", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"grades", "score", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"grades", "credit", "DOUBLE NOT NULL DEFAULT 0"}, {"grades", "grade_point", "DOUBLE NOT NULL DEFAULT 0"}, {"grades", "course_type", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"grades", "course_nature", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"grades", "exam_type", "VARCHAR(50) NOT NULL DEFAULT '正常考试'"}, {"grades", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"cet_scores", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"cet_scores", "cet_type", "VARCHAR(10) NOT NULL DEFAULT ''"}, {"cet_scores", "total_score", "DOUBLE NOT NULL DEFAULT 0"}, {"cet_scores", "exam_date", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"cet_scores", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"feedback", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"feedback", "student_name", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"feedback", "fb_type", "VARCHAR(20) NOT NULL DEFAULT 'other'"}, {"feedback", "content", "VARCHAR(500) NOT NULL DEFAULT ''"}, {"feedback", "contact", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"feedback", "status", "VARCHAR(20) NOT NULL DEFAULT 'pending'"}, {"feedback", "reply", "VARCHAR(500) NOT NULL DEFAULT ''"}, {"feedback", "replied_at", "TIMESTAMP NULL"}, {"feedback", "reply_read", "TINYINT(1) NOT NULL DEFAULT 0"}, {"feedback", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"audit_courses", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"audit_courses", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_courses", "class_info", "TEXT NULL"}, {"audit_courses", "teacher", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_courses", "classroom", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_courses", "day_of_week", "INT NOT NULL DEFAULT 0"}, {"audit_courses", "start_period", "INT NOT NULL DEFAULT 0"}, {"audit_courses", "end_period", "INT NOT NULL DEFAULT 0"}, {"audit_courses", "weeks", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"audit_courses", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"audit_favorites", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"audit_favorites", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"audit_favorites", "favorite_key", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"audit_favorites", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_favorites", "class_info", "TEXT NULL"}, {"audit_favorites", "teacher", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_favorites", "classroom", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"audit_favorites", "schedules_json", "TEXT NULL"}, {"audit_favorites", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"}, {"audit_favorites", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"general_education_syllabi", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "course_code", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "department", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "credit", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "hours", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "assessment", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "attribute", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "syllabus_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"general_education_syllabi", "has_syllabus", "TINYINT(1) NOT NULL DEFAULT 0"}, {"general_education_syllabi", "detail_json", "MEDIUMTEXT NULL"}, {"general_education_syllabi", "detail_fetched_at", "DATETIME NULL"}, {"general_education_syllabi", "updated_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"campus_services", "id", "VARCHAR(64) NOT NULL PRIMARY KEY"}, {"campus_services", "category", "VARCHAR(24) NOT NULL DEFAULT ''"}, {"campus_services", "provider_name", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"campus_services", "title", "VARCHAR(120) NOT NULL DEFAULT ''"}, {"campus_services", "summary", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"campus_services", "details", "TEXT NULL"}, {"campus_services", "audience", "VARCHAR(120) NOT NULL DEFAULT ''"}, {"campus_services", "price_label", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"campus_services", "campus_scope", "VARCHAR(20) NOT NULL DEFAULT 'all'"}, {"campus_services", "qualification_note", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"campus_services", "contact_type", "VARCHAR(16) NOT NULL DEFAULT ''"}, {"campus_services", "contact_value", "VARCHAR(120) NOT NULL DEFAULT ''"}, {"campus_services", "contact_note", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"campus_services", "secondary_contact_type", "VARCHAR(16) NOT NULL DEFAULT ''"}, {"campus_services", "secondary_contact_value", "VARCHAR(120) NOT NULL DEFAULT ''"}, {"campus_services", "offer_plans", "MEDIUMTEXT NULL"}, {"campus_services", "sponsored", "TINYINT(1) NOT NULL DEFAULT 1"}, {"campus_services", "verified", "TINYINT(1) NOT NULL DEFAULT 0"}, {"campus_services", "enabled", "TINYINT(1) NOT NULL DEFAULT 0"}, {"campus_services", "priority", "INT NOT NULL DEFAULT 0"}, {"campus_services", "start_at", "DATE NOT NULL"}, {"campus_services", "end_at", "DATE NULL"}, {"campus_services", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"}, {"campus_services", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"campus_service_leads", "id", "BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY"}, {"campus_service_leads", "service_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"campus_service_leads", "student_key", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"campus_service_leads", "contact_type", "VARCHAR(16) NOT NULL DEFAULT ''"}, {"campus_service_leads", "contact_ciphertext", "TEXT NULL"}, {"campus_service_leads", "contact_mask", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"campus_service_leads", "dedupe_key", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"campus_service_leads", "note", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"campus_service_leads", "consent_version", "VARCHAR(32) NOT NULL DEFAULT ''"}, {"campus_service_leads", "consented_at", "DATETIME NOT NULL"}, {"campus_service_leads", "status", "VARCHAR(20) NOT NULL DEFAULT 'new'"}, {"campus_service_leads", "admin_note", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"campus_service_leads", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"}, {"campus_service_leads", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"}, {"campus_service_leads", "expires_at", "DATETIME NOT NULL"},
	{"campus_materials", "id", "VARCHAR(64) NOT NULL PRIMARY KEY"}, {"campus_materials", "name", "VARCHAR(120) NOT NULL DEFAULT ''"}, {"campus_materials", "description", "VARCHAR(1000) NOT NULL DEFAULT ''"}, {"campus_materials", "price_cents", "INT NOT NULL DEFAULT 0"}, {"campus_materials", "original_price_cents", "INT NOT NULL DEFAULT 0"}, {"campus_materials", "discount_price_cents", "INT NOT NULL DEFAULT 0"}, {"campus_materials", "enabled", "TINYINT(1) NOT NULL DEFAULT 0"}, {"campus_materials", "sort_order", "INT NOT NULL DEFAULT 0"}, {"campus_materials", "created_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"}, {"campus_materials", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"campus_material_tags", "id", "BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY"}, {"campus_material_tags", "material_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"campus_material_tags", "tag_type", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"campus_material_tags", "tag_value", "VARCHAR(64) NOT NULL DEFAULT ''"},
	{"mentors", "teacher_key", "VARCHAR(64) NOT NULL PRIMARY KEY"}, {"mentors", "site_id", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"mentors", "column_id", "VARCHAR(32) NOT NULL DEFAULT ''"}, {"mentors", "name", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"mentors", "department", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"mentors", "source_department", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"mentors", "career", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"mentors", "post", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"mentors", "mentor_type_raw", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"mentors", "mentor_type", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"mentors", "phone", "VARCHAR(100) NOT NULL DEFAULT ''"}, {"mentors", "email", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"mentors", "postal_code", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"mentors", "work_unit", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"mentors", "address", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"mentors", "homepage", "VARCHAR(500) NOT NULL DEFAULT ''"}, {"mentors", "source_url", "VARCHAR(500) NOT NULL DEFAULT ''"}, {"mentors", "detail_error", "VARCHAR(300) NOT NULL DEFAULT ''"}, {"mentors", "detail_fetched_at", "DATETIME NULL"}, {"mentors", "active", "TINYINT(1) NOT NULL DEFAULT 1"}, {"mentors", "updated_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"app_splash_ad", "id", "TINYINT NOT NULL PRIMARY KEY"}, {"app_splash_ad", "enabled", "TINYINT(1) NOT NULL DEFAULT 0"}, {"app_splash_ad", "image_mime", "VARCHAR(32) NOT NULL DEFAULT ''"}, {"app_splash_ad", "image_data", "LONGBLOB NULL"}, {"app_splash_ad", "button_text", "VARCHAR(40) NOT NULL DEFAULT '进入首页看看'"}, {"app_splash_ad", "button_target", "VARCHAR(20) NOT NULL DEFAULT 'schedule'"}, {"app_splash_ad", "duration_seconds", "INT NOT NULL DEFAULT 5"}, {"app_splash_ad", "image_updated_at", "DATETIME NULL"}, {"app_splash_ad", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"user_settings", "student_id", "VARCHAR(50) NOT NULL"}, {"user_settings", "k", "VARCHAR(100) NOT NULL"}, {"user_settings", "v", "TEXT NULL"}, {"user_settings", "updated_at", "TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"reminder_tasks", "student_id", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"reminder_tasks", "semester", "VARCHAR(50) NOT NULL DEFAULT ''"}, {"reminder_tasks", "kind", "VARCHAR(20) NOT NULL DEFAULT 'grade'"}, {"reminder_tasks", "course_key", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"reminder_tasks", "course_name", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"reminder_tasks", "teacher_key", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"reminder_tasks", "teacher_snapshot", "VARCHAR(200) NOT NULL DEFAULT ''"}, {"reminder_tasks", "assessment_type", "VARCHAR(20) NOT NULL DEFAULT ''"}, {"reminder_tasks", "stage", "VARCHAR(30) NOT NULL DEFAULT 'scheduled'"}, {"reminder_tasks", "course_end_at", "DATETIME NULL"}, {"reminder_tasks", "exam_wait_started_at", "DATETIME NULL"}, {"reminder_tasks", "grade_wait_started_at", "DATETIME NULL"}, {"reminder_tasks", "exam_at", "DATETIME NULL"}, {"reminder_tasks", "exam_finished_at", "DATETIME NULL"}, {"reminder_tasks", "grade_first_seen_at", "DATETIME NULL"}, {"reminder_tasks", "next_check_at", "DATETIME NULL"}, {"reminder_tasks", "last_check_at", "DATETIME NULL"}, {"reminder_tasks", "sent_at", "DATETIME NULL"}, {"reminder_tasks", "expires_at", "DATETIME NULL"}, {"reminder_tasks", "fail_count", "INT NOT NULL DEFAULT 0"}, {"reminder_tasks", "status", "VARCHAR(20) NOT NULL DEFAULT 'active'"}, {"reminder_tasks", "updated_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"usage_events", "event_key", "VARCHAR(96) NOT NULL"}, {"usage_events", "analytics_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"usage_events", "visitor_hash", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"usage_events", "session_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"usage_events", "event_name", "VARCHAR(40) NOT NULL DEFAULT ''"}, {"usage_events", "page", "VARCHAR(40) NOT NULL DEFAULT ''"}, {"usage_events", "feature", "VARCHAR(40) NOT NULL DEFAULT ''"}, {"usage_events", "slot_id", "VARCHAR(64) NOT NULL DEFAULT ''"}, {"usage_events", "ad_type", "VARCHAR(24) NOT NULL DEFAULT ''"}, {"usage_events", "visible_ms", "INT NOT NULL DEFAULT 0"}, {"usage_events", "properties_json", "TEXT NULL"}, {"usage_events", "app_version", "VARCHAR(40) NOT NULL DEFAULT ''"}, {"usage_events", "platform", "VARCHAR(24) NOT NULL DEFAULT ''"}, {"usage_events", "client_ts", "DATETIME NULL"}, {"usage_events", "created_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP"},
	{"usage_user_daily", "date", "DATE NOT NULL"}, {"usage_user_daily", "analytics_id", "VARCHAR(64) NOT NULL"}, {"usage_user_daily", "open_count", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "session_count", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "active_seconds", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "page_views", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "event_count", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "feature_actions", "INT NOT NULL DEFAULT 0"}, {"usage_user_daily", "first_seen_at", "DATETIME NULL"}, {"usage_user_daily", "last_seen_at", "DATETIME NULL"}, {"usage_user_daily", "updated_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
	{"usage_slot_user_daily", "date", "DATE NOT NULL"}, {"usage_slot_user_daily", "analytics_id", "VARCHAR(64) NOT NULL"}, {"usage_slot_user_daily", "slot_id", "VARCHAR(64) NOT NULL"}, {"usage_slot_user_daily", "ad_type", "VARCHAR(24) NOT NULL DEFAULT ''"}, {"usage_slot_user_daily", "page", "VARCHAR(40) NOT NULL DEFAULT ''"}, {"usage_slot_user_daily", "views", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "visible_count", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "visible_ms", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "requests", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "impressions", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "clicks", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "closes", "INT NOT NULL DEFAULT 0"}, {"usage_slot_user_daily", "first_seen_at", "DATETIME NULL"}, {"usage_slot_user_daily", "last_seen_at", "DATETIME NULL"}, {"usage_slot_user_daily", "updated_at", "DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP"},
}

var createTables = []string{
	`CREATE TABLE IF NOT EXISTS schema_migrations (version VARCHAR(64) NOT NULL PRIMARY KEY, applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS settings (k VARCHAR(100) NOT NULL PRIMARY KEY, v TEXT NULL) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS user_settings (student_id VARCHAR(50) NOT NULL, k VARCHAR(100) NOT NULL, v TEXT NULL, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, PRIMARY KEY(student_id,k), KEY ix_user_settings_student(student_id)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS courses (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', name VARCHAR(200) NOT NULL DEFAULT '', teacher VARCHAR(100) NOT NULL DEFAULT '', classroom VARCHAR(100) NOT NULL DEFAULT '', day_of_week INT NOT NULL DEFAULT 0, start_period INT NOT NULL DEFAULT 0, end_period INT NOT NULL DEFAULT 0, weeks VARCHAR(50) NOT NULL DEFAULT '', week_type INT NOT NULL DEFAULT 0, semester VARCHAR(50) NOT NULL DEFAULT '', credits VARCHAR(20) NOT NULL DEFAULT '', course_type VARCHAR(50) NOT NULL DEFAULT '', raw_data TEXT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS exams (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', exam_date VARCHAR(50) NOT NULL DEFAULT '', exam_time VARCHAR(50) NOT NULL DEFAULT '', location VARCHAR(100) NOT NULL DEFAULT '', seat VARCHAR(20) NOT NULL DEFAULT '', exam_type VARCHAR(50) NOT NULL DEFAULT '期末考试', semester VARCHAR(50) NOT NULL DEFAULT '', created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS evaluations (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', semester VARCHAR(50) NOT NULL DEFAULT '', category VARCHAR(100) NOT NULL DEFAULT '', batch VARCHAR(200) NOT NULL DEFAULT '', start_date VARCHAR(50) NOT NULL DEFAULT '', end_date VARCHAR(50) NOT NULL DEFAULT '', is_done INT NOT NULL DEFAULT 0, items_json TEXT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS grades (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', academic_year VARCHAR(20) NOT NULL DEFAULT '', semester VARCHAR(10) NOT NULL DEFAULT '', course_code VARCHAR(50) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', score VARCHAR(20) NOT NULL DEFAULT '', credit DOUBLE NOT NULL DEFAULT 0, grade_point DOUBLE NOT NULL DEFAULT 0, course_type VARCHAR(50) NOT NULL DEFAULT '', course_nature VARCHAR(50) NOT NULL DEFAULT '', exam_type VARCHAR(50) NOT NULL DEFAULT '正常考试', created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS cet_scores (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', cet_type VARCHAR(10) NOT NULL DEFAULT '', total_score DOUBLE NOT NULL DEFAULT 0, exam_date VARCHAR(20) NOT NULL DEFAULT '', created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS feedback (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', student_name VARCHAR(50) NOT NULL DEFAULT '', fb_type VARCHAR(20) NOT NULL DEFAULT 'other', content VARCHAR(500) NOT NULL DEFAULT '', contact VARCHAR(100) NOT NULL DEFAULT '', status VARCHAR(20) NOT NULL DEFAULT 'pending', reply VARCHAR(500) NOT NULL DEFAULT '', replied_at TIMESTAMP NULL, reply_read TINYINT(1) NOT NULL DEFAULT 0, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS audit_courses (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, semester VARCHAR(50) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', class_info TEXT NULL, teacher VARCHAR(200) NOT NULL DEFAULT '', classroom VARCHAR(200) NOT NULL DEFAULT '', day_of_week INT NOT NULL DEFAULT 0, start_period INT NOT NULL DEFAULT 0, end_period INT NOT NULL DEFAULT 0, weeks VARCHAR(100) NOT NULL DEFAULT '', updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS audit_favorites (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', semester VARCHAR(50) NOT NULL DEFAULT '', favorite_key VARCHAR(64) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', class_info TEXT NULL, teacher VARCHAR(200) NOT NULL DEFAULT '', classroom VARCHAR(200) NOT NULL DEFAULT '', schedules_json TEXT NULL, created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	generalEducationCreateTable,
	campusServicesCreateTable,
	campusServiceLeadsCreateTable,
	campusMaterialsCreateTable,
	campusMaterialTagsCreateTable,
	mentorsCreateTable,
	splashAdCreateTable,
	`CREATE TABLE IF NOT EXISTS reminder_tasks (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, student_id VARCHAR(50) NOT NULL DEFAULT '', semester VARCHAR(50) NOT NULL DEFAULT '', kind VARCHAR(20) NOT NULL DEFAULT 'grade', course_key VARCHAR(64) NOT NULL DEFAULT '', course_name VARCHAR(200) NOT NULL DEFAULT '', teacher_key VARCHAR(64) NOT NULL DEFAULT '', teacher_snapshot VARCHAR(200) NOT NULL DEFAULT '', assessment_type VARCHAR(20) NOT NULL DEFAULT '', stage VARCHAR(30) NOT NULL DEFAULT 'scheduled', course_end_at DATETIME NULL, exam_wait_started_at DATETIME NULL, grade_wait_started_at DATETIME NULL, exam_at DATETIME NULL, exam_finished_at DATETIME NULL, grade_first_seen_at DATETIME NULL, next_check_at DATETIME NULL, last_check_at DATETIME NULL, sent_at DATETIME NULL, expires_at DATETIME NULL, fail_count INT NOT NULL DEFAULT 0, status VARCHAR(20) NOT NULL DEFAULT 'active', updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS usage_events (id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, event_key VARCHAR(96) NOT NULL, analytics_id VARCHAR(64) NOT NULL DEFAULT '', visitor_hash VARCHAR(64) NOT NULL DEFAULT '', session_id VARCHAR(64) NOT NULL DEFAULT '', event_name VARCHAR(40) NOT NULL DEFAULT '', page VARCHAR(40) NOT NULL DEFAULT '', feature VARCHAR(40) NOT NULL DEFAULT '', slot_id VARCHAR(64) NOT NULL DEFAULT '', ad_type VARCHAR(24) NOT NULL DEFAULT '', visible_ms INT NOT NULL DEFAULT 0, properties_json TEXT NULL, app_version VARCHAR(40) NOT NULL DEFAULT '', platform VARCHAR(24) NOT NULL DEFAULT '', client_ts DATETIME NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS usage_user_daily (date DATE NOT NULL, analytics_id VARCHAR(64) NOT NULL, open_count INT NOT NULL DEFAULT 0, session_count INT NOT NULL DEFAULT 0, active_seconds INT NOT NULL DEFAULT 0, page_views INT NOT NULL DEFAULT 0, event_count INT NOT NULL DEFAULT 0, feature_actions INT NOT NULL DEFAULT 0, first_seen_at DATETIME NULL, last_seen_at DATETIME NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP, PRIMARY KEY(date,analytics_id)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	`CREATE TABLE IF NOT EXISTS usage_slot_user_daily (date DATE NOT NULL, analytics_id VARCHAR(64) NOT NULL, slot_id VARCHAR(64) NOT NULL, ad_type VARCHAR(24) NOT NULL DEFAULT '', page VARCHAR(40) NOT NULL DEFAULT '', views INT NOT NULL DEFAULT 0, visible_count INT NOT NULL DEFAULT 0, visible_ms INT NOT NULL DEFAULT 0, requests INT NOT NULL DEFAULT 0, impressions INT NOT NULL DEFAULT 0, clicks INT NOT NULL DEFAULT 0, closes INT NOT NULL DEFAULT 0, first_seen_at DATETIME NULL, last_seen_at DATETIME NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP, PRIMARY KEY(date,analytics_id,slot_id,ad_type)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
}

var indexes = []indexSpec{
	{"courses", "ix_courses_student_id", "student_id"}, {"courses", "ix_courses_user_semester_day", "student_id,semester,day_of_week,start_period"},
	{"exams", "ix_exams_student_id", "student_id"}, {"exams", "ix_exams_user_semester_date", "student_id,semester,exam_date"},
	{"evaluations", "ix_evaluations_student_id", "student_id"}, {"evaluations", "ix_evaluations_user_end", "student_id,end_date"},
	{"grades", "ix_grades_student_id", "student_id"}, {"grades", "ix_grades_user_year_semester", "student_id,academic_year,semester"},
	{"cet_scores", "ix_cet_scores_student_id", "student_id"}, {"cet_scores", "ix_cet_user_type_score", "student_id,cet_type,total_score"},
	{"feedback", "ix_feedback_student_id", "student_id"}, {"audit_courses", "ix_audit_courses_semester", "semester"}, {"audit_courses", "ix_audit_courses_semester_name", "semester,course_name"}, {"audit_courses", "ix_audit_courses_semester_teacher", "semester,teacher"},
	{"audit_favorites", "uq_audit_favorite", "student_id,semester,favorite_key"}, {"audit_favorites", "ix_audit_favorites_user_semester", "student_id,semester"},
	{"general_education_syllabi", "uq_general_education_course", "semester,course_code"}, {"general_education_syllabi", "ix_general_education_semester", "semester"}, {"general_education_syllabi", "ix_general_education_name", "semester,course_name"},
	{"campus_services", "ix_campus_services_public", "enabled,verified,category,campus_scope,start_at,end_at,priority"},
	{"campus_service_leads", "uq_campus_service_lead_dedupe", "dedupe_key"},
	{"campus_service_leads", "ix_campus_service_leads_status", "status,id"},
	{"campus_service_leads", "ix_campus_service_leads_service", "service_id,id"},
	{"campus_service_leads", "ix_campus_service_leads_expires", "expires_at"},
	{"campus_materials", "ix_campus_materials_enabled_sort", "enabled,sort_order"},
	{"campus_material_tags", "uq_campus_material_tag", "material_id,tag_type,tag_value"},
	{"campus_material_tags", "ix_campus_material_tags_lookup", "tag_type,tag_value"},
	{"campus_material_tags", "ix_campus_material_tags_material", "material_id"},
	{"mentors", "ix_mentors_name", "name"},
	{"mentors", "ix_mentors_department", "department"},
	{"mentors", "ix_mentors_mentor_type", "mentor_type"},
	{"mentors", "ix_mentors_career", "career"},
	{"mentors", "ix_mentors_active", "active"},
	{"reminder_tasks", "uq_reminder_task", "student_id,semester,kind,course_key,teacher_key"}, {"reminder_tasks", "ix_reminder_due", "kind,status,next_check_at"}, {"reminder_tasks", "ix_reminder_user", "student_id,semester,kind"},
	{"usage_events", "uq_usage_events_event_key", "event_key"}, {"usage_events", "ix_usage_events_name_time", "event_name,created_at"}, {"usage_events", "ix_usage_events_user_time", "analytics_id,created_at"}, {"usage_events", "ix_usage_events_slot_time", "slot_id,created_at"}, {"usage_events", "ix_usage_events_page_time", "page,created_at"},
	{"usage_user_daily", "ix_usage_user_daily_date", "date"}, {"usage_slot_user_daily", "ix_usage_slot_daily_date", "date"}, {"usage_slot_user_daily", "ix_usage_slot_daily_slot", "slot_id,date"},
}

var uniqueKeys = []struct {
	table   string
	columns []string
}{
	{"audit_favorites", []string{"student_id", "semester", "favorite_key"}},
	{"general_education_syllabi", []string{"semester", "course_code"}},
	{"reminder_tasks", []string{"student_id", "semester", "kind", "course_key", "teacher_key"}},
}

func Ensure(
	ctx context.Context,
	db *sql.DB,
	logger *slog.Logger,
	progress func(string),
) ([]string, error) {
	if err := Verify(ctx, db); err == nil {
		return nil, nil
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && logger != nil {
			logger.Warn("关闭数据库迁移连接失败", "error", closeErr)
		}
	}()
	release, err := acquireMigrationLock(ctx, conn, logger, progress)
	if err != nil {
		return nil, err
	}
	defer release()

	applied, err := applyAutoSafeMigrations(ctx, conn, logger, progress)
	if err != nil {
		return nil, err
	}
	if err = verifyVersion(ctx, conn, Version); err != nil {
		return nil, fmt.Errorf("数据库结构仍不完整，请运行 /app/migrate: %w", err)
	}
	if len(applied) > 0 && logger != nil {
		logger.Info("安全数据库迁移完成", "versions", applied)
	}
	return applied, nil
}

func applyAutoSafeMigrations(
	ctx context.Context,
	conn *sql.Conn,
	logger *slog.Logger,
	progress func(string),
) ([]string, error) {
	present, err := loadMigrationVersions(ctx, conn)
	if err != nil {
		return nil, err
	}
	if present[Version] {
		if err = verifyVersion(ctx, conn, Version); err != nil {
			return nil, fmt.Errorf("迁移版本已登记但结构异常，请手动运行 /app/migrate: %w", err)
		}
		return nil, nil
	}

	var applied []string
	for {
		migration, ok := nextAutoSafeMigration(present)
		if !ok {
			break
		}
		if err = verifyVersion(ctx, conn, migration.from); err != nil {
			return nil, fmt.Errorf("自动迁移基线校验失败，请手动运行 /app/migrate: %w", err)
		}
		logStage(logger, progress, "auto_migrate:"+migration.to)
		if err = migration.apply(ctx, conn, logger); err != nil {
			return nil, fmt.Errorf("安全迁移 %s 失败，请手动运行 /app/migrate: %w", migration.to, err)
		}
		if _, err = conn.ExecContext(
			ctx,
			"INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())",
			migration.to,
		); err != nil {
			return nil, fmt.Errorf("登记安全迁移 %s 失败: %w", migration.to, err)
		}
		present[migration.to] = true
		applied = append(applied, migration.to)
	}
	if len(applied) == 0 {
		return nil, fmt.Errorf("数据库存在非安全或未知迁移状态，请在目标版本容器中运行 /app/migrate")
	}
	return applied, nil
}

func loadMigrationVersions(ctx context.Context, conn *sql.Conn) (map[string]bool, error) {
	rows, err := conn.QueryContext(ctx, "SELECT version FROM schema_migrations")
	if err != nil {
		return nil, fmt.Errorf("读取迁移版本失败，请先运行 /app/migrate: %w", err)
	}
	defer rows.Close()
	present := map[string]bool{}
	for rows.Next() {
		var version string
		if err = rows.Scan(&version); err != nil {
			return nil, err
		}
		present[version] = true
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return present, nil
}

func nextAutoSafeMigration(present map[string]bool) (autoSafeMigration, bool) {
	for _, migration := range autoSafeMigrations {
		if present[migration.from] && !present[migration.to] {
			return migration, true
		}
	}
	return autoSafeMigration{}, false
}

func acquireMigrationLock(
	ctx context.Context,
	conn *sql.Conn,
	logger *slog.Logger,
	progress func(string),
) (func(), error) {
	var acquired sql.NullInt64
	logStage(logger, progress, "waiting_lock")
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 60)", lockName).Scan(&acquired); err != nil || !acquired.Valid || acquired.Int64 != 1 {
		if err == nil {
			err = fmt.Errorf("获取数据库迁移锁超时")
		}
		return nil, err
	}
	logStage(logger, progress, "acquired_lock")
	return func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.ExecContext(releaseCtx, "SELECT RELEASE_LOCK(?)", lockName); err != nil && logger != nil {
			logger.Warn("释放数据库迁移锁失败", "error", err)
		}
	}, nil
}

func applyGeneralEducationMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	if _, err := conn.ExecContext(ctx, generalEducationCreateTable); err != nil {
		return fmt.Errorf("创建表 %s 失败: %w", generalEducationTable, err)
	}
	for _, index := range indexes {
		if index.table != generalEducationTable {
			continue
		}
		if err := ensureIndex(ctx, conn, logger, index); err != nil {
			return err
		}
	}
	return nil
}

func applyCampusServicesMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, statement := range []string{campusServicesCreateTable, campusServiceLeadsCreateTable} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("创建校园服务表失败: %w", err)
		}
	}
	for _, index := range indexes {
		if index.table != campusServicesTable && index.table != campusServiceLeadsTable {
			continue
		}
		if err := ensureIndex(ctx, conn, logger, index); err != nil {
			return err
		}
	}
	return nil
}

func applyCampusServiceContactMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, column := range requiredColumns {
		if column.table != campusServicesTable {
			continue
		}
		switch column.name {
		case "contact_type", "contact_value", "contact_note":
			if err := ensureColumn(ctx, conn, column); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyCampusServiceOfferPlansMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, column := range requiredColumns {
		if column.table == campusServicesTable && column.name == "offer_plans" {
			return ensureColumn(ctx, conn, column)
		}
	}
	return errors.New("未找到 campus_services.offer_plans 迁移定义")
}

func applyCampusServiceSecondaryContactMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, column := range requiredColumns {
		if column.table != campusServicesTable {
			continue
		}
		switch column.name {
		case "secondary_contact_type", "secondary_contact_value":
			if err := ensureColumn(ctx, conn, column); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyMentorDirectoryMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	if _, err := conn.ExecContext(ctx, mentorsCreateTable); err != nil {
		return fmt.Errorf("创建导师目录表失败: %w", err)
	}
	for _, index := range indexes {
		if index.table != mentorsTable {
			continue
		}
		if err := ensureIndex(ctx, conn, logger, index); err != nil {
			return err
		}
	}
	return nil
}

func applySplashAdMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	if _, err := conn.ExecContext(ctx, splashAdCreateTable); err != nil {
		return fmt.Errorf("创建开屏广告表失败: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT IGNORE INTO app_splash_ad
		(id,enabled,button_text,button_target,duration_seconds)
		VALUES (1,0,'进入首页看看','schedule',5)`); err != nil {
		return fmt.Errorf("初始化开屏广告配置失败: %w", err)
	}
	return nil
}

func applyMaterialDiscountMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, column := range requiredColumns {
		if column.table != campusMaterialsTable {
			continue
		}
		switch column.name {
		case "original_price_cents", "discount_price_cents":
			if err := ensureColumn(ctx, conn, column); err != nil {
				return err
			}
		}
	}
	if _, err := conn.ExecContext(ctx, `UPDATE campus_materials
		SET original_price_cents=price_cents
		WHERE original_price_cents<=0 AND price_cents>0`); err != nil {
		return fmt.Errorf("回填复习资料原价失败: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE campus_materials
		SET discount_price_cents=price_cents
		WHERE discount_price_cents<=0 AND price_cents>0`); err != nil {
		return fmt.Errorf("回填复习资料折扣价失败: %w", err)
	}
	return nil
}

func applyCampusMaterialsMigration(ctx context.Context, conn *sql.Conn, logger *slog.Logger) error {
	for _, statement := range []string{campusMaterialsCreateTable, campusMaterialTagsCreateTable} {
		if _, err := conn.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("创建复习资料表失败: %w", err)
		}
	}
	for _, index := range indexes {
		if index.table != campusMaterialsTable && index.table != campusMaterialTagsTable {
			continue
		}
		if err := ensureIndex(ctx, conn, logger, index); err != nil {
			return err
		}
	}
	var count int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+campusMaterialsTable).Scan(&count); err != nil {
		return fmt.Errorf("检查复习资料初始数据失败: %w", err)
	}
	if count == 0 {
		for _, item := range campusMaterialSeed {
			if _, err := conn.ExecContext(ctx, `INSERT INTO campus_materials
				(id,name,description,price_cents,enabled,sort_order)
				VALUES (?,?,?,?,1,0)`, item.ID, item.Name, item.Description, item.PriceCents); err != nil {
				return fmt.Errorf("写入复习资料初始数据失败: %w", err)
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO campus_material_tags
				(material_id,tag_type,tag_value) VALUES (?,?,?)`,
				item.ID, "college", item.College); err != nil {
				return fmt.Errorf("写入复习资料学院标签失败: %w", err)
			}
		}
	}
	if _, err := conn.ExecContext(ctx, `INSERT IGNORE INTO settings(k,v) VALUES
		('campus_material_contact_v1','{"wechat":"","qq":"","contact_note":"添加微信或 QQ 联系"}')`); err != nil {
		return fmt.Errorf("写入复习资料联系方式失败: %w", err)
	}
	return nil
}

func ensureColumn(ctx context.Context, conn *sql.Conn, column columnSpec) error {
	var count int
	if err := conn.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM information_schema.COLUMNS
		 WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME=?`,
		column.table, column.name,
	).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	statement := fmt.Sprintf(
		"ALTER TABLE `%s` ADD COLUMN `%s` %s",
		column.table, column.name, column.definition,
	)
	if _, err := conn.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("补列 %s.%s 失败: %w", column.table, column.name, err)
	}
	return nil
}

func ensureIndex(ctx context.Context, conn *sql.Conn, logger *slog.Logger, index indexSpec) error {
	exists, matches, err := indexDefinition(
		ctx, conn, index.table, index.name, index.columns,
		strings.HasPrefix(index.name, "uq_"),
	)
	if err != nil {
		return err
	}
	if exists && !matches {
		if logger != nil {
			logger.Warn("索引定义不匹配，准备重建",
				"table", index.table, "index", index.name)
		}
		if _, err = conn.ExecContext(ctx,
			fmt.Sprintf("DROP INDEX `%s` ON `%s`", index.name, index.table),
		); err != nil {
			return fmt.Errorf("删除错误索引 %s 失败: %w", index.name, err)
		}
		exists = false
	}
	if exists {
		return nil
	}
	kind := "INDEX"
	if strings.HasPrefix(index.name, "uq_") {
		kind = "UNIQUE INDEX"
	}
	statement := fmt.Sprintf("CREATE %s `%s` ON `%s` (%s)", kind, index.name, index.table, quoteColumns(index.columns))
	if _, err = conn.ExecContext(ctx, statement); err != nil {
		return fmt.Errorf("创建索引 %s 失败: %w", index.name, err)
	}
	return nil
}

func Run(ctx context.Context, db *sql.DB, logger *slog.Logger) ([]string, error) {
	return RunWithProgress(ctx, db, logger, nil)
}

func RunWithProgress(
	ctx context.Context,
	db *sql.DB,
	logger *slog.Logger,
	progress func(string),
) ([]string, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := conn.Close(); closeErr != nil && logger != nil {
			logger.Warn("关闭数据库迁移连接失败", "error", closeErr)
		}
	}()
	release, err := acquireMigrationLock(ctx, conn, logger, progress)
	if err != nil {
		return nil, err
	}
	defer release()

	if _, err = conn.ExecContext(ctx, createTables[0]); err != nil {
		return nil, err
	}
	var exists int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version=?", Version).Scan(&exists); err != nil {
		return nil, err
	}
	if exists > 0 {
		return nil, verifyVersion(ctx, conn, Version)
	}
	logStage(logger, progress, "create_tables")
	for _, statement := range createTables {
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return nil, fmt.Errorf("建表失败: %w", err)
		}
	}
	logStage(logger, progress, "align_columns")
	for _, column := range requiredColumns {
		if err = ensureColumn(ctx, conn, column); err != nil {
			return nil, err
		}
	}
	for _, table := range []string{"audit_courses", "audit_favorites"} {
		var dataType string
		if err = conn.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME='class_info'`, table).Scan(&dataType); err != nil {
			return nil, err
		}
		if !strings.Contains(strings.ToLower(dataType), "text") {
			logStage(logger, progress, "extend_class_info:"+table)
			if _, err = conn.ExecContext(ctx, fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN class_info TEXT NULL", table)); err != nil {
				return nil, fmt.Errorf("扩展 %s.class_info 失败: %w", table, err)
			}
		}
	}
	logStage(logger, progress, "prepare_usage_event_key")
	needsUsageEventDedupe, err := prepareUsageEventKey(ctx, conn)
	if err != nil {
		return nil, err
	}
	if needsUsageEventDedupe {
		logStage(logger, progress, "dedupe_usage_events")
		for _, statement := range usageEventDedupeStatements() {
			if _, err = conn.ExecContext(ctx, statement); err != nil {
				return nil, fmt.Errorf("usage_events 历史数据去重失败: %w", err)
			}
		}
	}
	logStage(logger, progress, "cleanup_unique_keys")
	for _, statement := range uniqueKeyCleanupStatements() {
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return nil, fmt.Errorf("唯一键历史数据清理失败: %w", err)
		}
	}
	logStage(logger, progress, "create_indexes")
	for _, index := range indexes {
		if err = ensureIndex(ctx, conn, logger, index); err != nil {
			return nil, err
		}
	}
	if err = dropUsageEventDedupeIndex(ctx, conn); err != nil {
		return nil, err
	}
	logStage(logger, progress, "migrate_data")
	dataStatements := []string{
		`INSERT IGNORE INTO settings(k,v) VALUES ('student_id',''),('student_name',''),('semester',''),('auto_refresh','false'),('refresh_interval','3600')`,
		`INSERT IGNORE INTO user_settings(student_id,k,v,updated_at) SELECT SUBSTRING_INDEX(k,':',1),SUBSTRING(k,LOCATE(':',k)+1),COALESCE(v,''),NOW() FROM settings WHERE k REGEXP '^[0-9]{8,20}:'`,
		`DELETE FROM settings WHERE k REGEXP '^[0-9]{8,20}:'`,
		`INSERT INTO settings(k,v) SELECT CONCAT(student_id,':',k),v FROM user_settings WHERE student_id NOT REGEXP '^[0-9]{8,20}$' ON DUPLICATE KEY UPDATE v=VALUES(v)`,
		`DELETE FROM user_settings WHERE student_id NOT REGEXP '^[0-9]{8,20}$'`,
		`UPDATE audit_courses SET classroom=teacher,teacher='' WHERE classroom='' AND teacher REGEXP '^(设传外教|设传教室|设传实验)[[:space:]]*[0-9]+$'`,
		`UPDATE campus_materials SET original_price_cents=price_cents WHERE original_price_cents<=0 AND price_cents>0`,
		`UPDATE campus_materials SET discount_price_cents=price_cents WHERE discount_price_cents<=0 AND price_cents>0`,
	}
	for _, statement := range dataStatements {
		if _, err = conn.ExecContext(ctx, statement); err != nil {
			return nil, fmt.Errorf("数据迁移失败: %w", err)
		}
	}
	logStage(logger, progress, "verify_schema")
	if err = verifySchema(ctx, conn); err != nil {
		return nil, err
	}
	if _, err = conn.ExecContext(ctx, "INSERT INTO schema_migrations(version,applied_at) VALUES (?,NOW())", Version); err != nil {
		return nil, err
	}
	if err = verifyVersion(ctx, conn, Version); err != nil {
		return nil, err
	}
	if logger != nil {
		logger.Info("数据库迁移完成", "version", Version)
	}
	return []string{Version}, nil
}

func logStage(logger *slog.Logger, progress func(string), stage string) {
	if progress != nil {
		progress(stage)
	}
	if logger != nil {
		logger.Info("数据库迁移阶段", "stage", stage)
	}
}

func Verify(ctx context.Context, db *sql.DB) error {
	return verifyVersion(ctx, db, Version)
}

func prepareUsageEventKey(ctx context.Context, conn *sql.Conn) (bool, error) {
	var uniqueCount int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM (
			SELECT INDEX_NAME
			FROM information_schema.STATISTICS
			WHERE TABLE_SCHEMA=DATABASE()
			  AND TABLE_NAME='usage_events'
			  AND NON_UNIQUE=0
			GROUP BY INDEX_NAME
			HAVING GROUP_CONCAT(COLUMN_NAME ORDER BY SEQ_IN_INDEX)='event_key'
		) exact_unique
	`).Scan(&uniqueCount); err != nil {
		return false, fmt.Errorf("检查 usage_events.event_key 唯一索引失败: %w", err)
	}
	if uniqueCount > 0 {
		return false, nil
	}
	var indexCount int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA=DATABASE()
		  AND TABLE_NAME='usage_events'
		  AND COLUMN_NAME='event_key'
		  AND SEQ_IN_INDEX=1
	`).Scan(&indexCount); err != nil {
		return false, fmt.Errorf("检查 usage_events.event_key 索引失败: %w", err)
	}
	if indexCount == 0 {
		if _, err := conn.ExecContext(ctx,
			"CREATE INDEX `"+usageEventDedupeIndex+"` ON `usage_events` (`event_key`)",
		); err != nil {
			return false, fmt.Errorf("创建 usage_events 去重索引失败: %w", err)
		}
	}
	return true, nil
}

func indexDefinition(
	ctx context.Context,
	db queryer,
	table, name, columns string,
	expectUnique bool,
) (bool, bool, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT COLUMN_NAME,NON_UNIQUE
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA=DATABASE()
		  AND TABLE_NAME=?
		  AND INDEX_NAME=?
		ORDER BY SEQ_IN_INDEX
	`, table, name)
	if err != nil {
		return false, false, fmt.Errorf("读取索引 %s.%s 定义失败: %w", table, name, err)
	}
	defer rows.Close()
	var actual []string
	actualUnique := true
	for rows.Next() {
		var column string
		var nonUnique int
		if err = rows.Scan(&column, &nonUnique); err != nil {
			return false, false, err
		}
		actual = append(actual, column)
		actualUnique = actualUnique && nonUnique == 0
	}
	if err = rows.Err(); err != nil {
		return false, false, err
	}
	if len(actual) == 0 {
		return false, false, nil
	}
	expected := strings.Split(columns, ",")
	for i := range expected {
		expected[i] = strings.TrimSpace(expected[i])
	}
	matches := strings.Join(actual, ",") == strings.Join(expected, ",") &&
		actualUnique == expectUnique
	return true, matches, nil
}

func dropUsageEventDedupeIndex(ctx context.Context, conn *sql.Conn) error {
	var count int
	if err := conn.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA=DATABASE()
		  AND TABLE_NAME='usage_events'
		  AND INDEX_NAME=?
	`, usageEventDedupeIndex).Scan(&count); err != nil {
		return fmt.Errorf("检查临时去重索引失败: %w", err)
	}
	if count == 0 {
		return nil
	}
	if _, err := conn.ExecContext(ctx,
		"DROP INDEX `"+usageEventDedupeIndex+"` ON `usage_events`",
	); err != nil {
		return fmt.Errorf("删除临时去重索引失败: %w", err)
	}
	return nil
}

func verifyVersion(ctx context.Context, db queryer, version string) error {
	if err := verifySchemaVersion(ctx, db, version); err != nil {
		return err
	}
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version=?", version).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("数据库缺少迁移版本 %s，请先运行 migrate", version)
	}
	return nil
}

func verifySchema(ctx context.Context, db queryer) error {
	return verifySchemaVersion(ctx, db, Version)
}

func verifySchemaVersion(ctx context.Context, db queryer, version string) error {
	excludedTables := map[string]bool{}
	excludedColumns := map[string]map[string]bool{}
	switch version {
	case BaselineVersion:
		excludedTables[generalEducationTable] = true
		excludedTables[campusServicesTable] = true
		excludedTables[campusServiceLeadsTable] = true
		excludedTables[campusMaterialsTable] = true
		excludedTables[campusMaterialTagsTable] = true
	case generalEducationVersion:
		excludedTables[campusServicesTable] = true
		excludedTables[campusServiceLeadsTable] = true
		excludedTables[campusMaterialsTable] = true
		excludedTables[campusMaterialTagsTable] = true
	case campusServicesVersion:
		excludedColumns[campusServicesTable] = map[string]bool{
			"contact_type": true, "contact_value": true, "contact_note": true, "offer_plans": true,
		}
		excludedTables[campusMaterialsTable] = true
		excludedTables[campusMaterialTagsTable] = true
	case campusServiceContactVersion:
		excludedColumns[campusServicesTable] = map[string]bool{"offer_plans": true}
		excludedTables[campusMaterialsTable] = true
		excludedTables[campusMaterialTagsTable] = true
	case campusMaterialsVersion:
		excludedColumns[campusServicesTable] = map[string]bool{"offer_plans": true}
	case campusServiceOfferPlansVersion:
	case campusServiceSecondaryContactVersion:
	case mentorDirectoryVersion:
	case splashAdVersion:
	case Version:
	default:
		return fmt.Errorf("未知数据库迁移版本 %s", version)
	}
	if version != mentorDirectoryVersion && version != splashAdVersion && version != materialDiscountVersion {
		excludedTables[mentorsTable] = true
	}
	if version != splashAdVersion && version != materialDiscountVersion {
		excludedTables[splashAdTable] = true
	}
	if version != campusServiceSecondaryContactVersion &&
		version != mentorDirectoryVersion &&
		version != splashAdVersion &&
		version != materialDiscountVersion {
		if excludedColumns[campusServicesTable] == nil {
			excludedColumns[campusServicesTable] = map[string]bool{}
		}
		excludedColumns[campusServicesTable]["secondary_contact_type"] = true
		excludedColumns[campusServicesTable]["secondary_contact_value"] = true
	}
	if version != materialDiscountVersion {
		if excludedColumns[campusMaterialsTable] == nil {
			excludedColumns[campusMaterialsTable] = map[string]bool{}
		}
		excludedColumns[campusMaterialsTable]["original_price_cents"] = true
		excludedColumns[campusMaterialsTable]["discount_price_cents"] = true
	}

	rows, err := db.QueryContext(ctx, `SELECT TABLE_NAME,COLUMN_NAME FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE()`)
	if err != nil {
		return fmt.Errorf("读取数据库结构失败: %w", err)
	}
	defer rows.Close()
	actual := map[string]map[string]bool{}
	for rows.Next() {
		var table, column string
		if err = rows.Scan(&table, &column); err != nil {
			return err
		}
		if actual[table] == nil {
			actual[table] = map[string]bool{}
		}
		actual[table][column] = true
	}
	if err = rows.Err(); err != nil {
		return err
	}
	required := map[string]map[string]bool{"settings": {"k": true, "v": true}, "schema_migrations": {"version": true}}
	for _, column := range requiredColumns {
		if excludedTables[column.table] {
			continue
		}
		if excludedColumns[column.table][column.name] {
			continue
		}
		if required[column.table] == nil {
			required[column.table] = map[string]bool{}
		}
		required[column.table][column.name] = true
	}
	var missing []string
	for table, columns := range required {
		if actual[table] == nil {
			missing = append(missing, "表 "+table)
			continue
		}
		for column := range columns {
			if !actual[table][column] {
				missing = append(missing, table+"."+column)
			}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("数据库结构未迁移，缺少: %s", strings.Join(missing, ", "))
	}
	for _, table := range []string{"audit_courses", "audit_favorites"} {
		var dataType string
		if err = db.QueryRowContext(ctx, `SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND COLUMN_NAME='class_info'`, table).Scan(&dataType); err != nil {
			return fmt.Errorf("检查 %s.class_info 类型失败: %w", table, err)
		}
		if !strings.Contains(strings.ToLower(dataType), "text") {
			return fmt.Errorf("数据库结构未迁移，%s.class_info 必须为 TEXT，当前为 %s", table, dataType)
		}
	}
	rows, err = db.QueryContext(ctx, `SELECT TABLE_NAME,INDEX_NAME,COLUMN_NAME,NON_UNIQUE FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() ORDER BY TABLE_NAME,INDEX_NAME,SEQ_IN_INDEX`)
	if err != nil {
		return fmt.Errorf("读取数据库索引失败: %w", err)
	}
	type actualIndex struct {
		columns   []string
		nonUnique int
	}
	actualIndexes := map[string]*actualIndex{}
	for rows.Next() {
		var table, name, column string
		var nonUnique int
		if err = rows.Scan(&table, &name, &column, &nonUnique); err != nil {
			rows.Close()
			return err
		}
		key := table + "." + name
		if actualIndexes[key] == nil {
			actualIndexes[key] = &actualIndex{nonUnique: nonUnique}
		}
		actualIndexes[key].columns = append(actualIndexes[key].columns, column)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if err = rows.Err(); err != nil {
		return err
	}
	var invalidIndexes []string
	for _, index := range indexes {
		if excludedTables[index.table] {
			continue
		}
		actual := actualIndexes[index.table+"."+index.name]
		expectUnique := strings.HasPrefix(index.name, "uq_")
		if actual == nil || strings.Join(actual.columns, ",") != index.columns || (expectUnique && actual.nonUnique != 0) {
			invalidIndexes = append(invalidIndexes, index.table+"."+index.name)
		}
	}
	if len(invalidIndexes) > 0 {
		sort.Strings(invalidIndexes)
		return fmt.Errorf("数据库索引未迁移或定义不匹配: %s", strings.Join(invalidIndexes, ", "))
	}
	return nil
}

func uniqueKeyCleanupStatements() []string {
	statements := make([]string, 0, len(uniqueKeys)*2)
	for _, key := range uniqueKeys {
		matches := make([]string, 0, len(key.columns))
		assignments := make([]string, 0, len(key.columns))
		nullChecks := make([]string, 0, len(key.columns))
		for _, column := range key.columns {
			quoted := "`" + column + "`"
			matches = append(matches, "COALESCE(stale."+quoted+",'')=COALESCE(fresh."+quoted+",'')")
			assignments = append(assignments, quoted+"=COALESCE("+quoted+",'')")
			nullChecks = append(nullChecks, quoted+" IS NULL")
		}
		statements = append(statements,
			fmt.Sprintf("DELETE stale FROM `%s` stale JOIN `%s` fresh ON stale.id < fresh.id AND %s", key.table, key.table, strings.Join(matches, " AND ")),
			fmt.Sprintf("UPDATE `%s` SET %s WHERE %s", key.table, strings.Join(assignments, ","), strings.Join(nullChecks, " OR ")),
		)
	}
	return statements
}

func usageEventDedupeStatements() []string {
	return []string{
		"DROP TEMPORARY TABLE IF EXISTS `" + usageEventDuplicateTable + "`",
		"UPDATE `usage_events` SET `event_key`=CONCAT('legacy-',`id`) WHERE `event_key` IS NULL OR `event_key`=''",
		"CREATE TEMPORARY TABLE `" + usageEventDuplicateTable + "` ENGINE=InnoDB AS " +
			"SELECT `event_key`,MAX(`id`) AS `keep_id` FROM `usage_events` GROUP BY `event_key` HAVING COUNT(*)>1",
		"ALTER TABLE `" + usageEventDuplicateTable + "` ADD PRIMARY KEY (`event_key`)",
		"DELETE stale FROM `usage_events` stale JOIN `" + usageEventDuplicateTable + "` fresh " +
			"ON stale.`event_key`=fresh.`event_key` AND stale.`id`<fresh.`keep_id`",
		"DROP TEMPORARY TABLE `" + usageEventDuplicateTable + "`",
	}
}

func quoteColumns(columns string) string {
	parts := strings.Split(columns, ",")
	for i := range parts {
		parts[i] = "`" + strings.TrimSpace(parts[i]) + "`"
	}
	return strings.Join(parts, ",")
}
