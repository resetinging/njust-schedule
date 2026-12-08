package campus

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	CategoryOperator     = "operator"
	CategoryMaterials    = "materials"
	CategoryGraduate     = "graduate"
	CategoryExam         = "exam"
	CategoryConsultation = "consultation"

	CampusAll      = "all"
	CampusNanjing  = "nanjing"
	CampusJiangyin = "jiangyin"

	ContactPhone  = "phone"
	ContactWeChat = "wechat"
	ContactQQ     = "qq"

	ConsentVersion = "campus-service-2026-11-24"

	LeadStatusNew       = "new"
	LeadStatusContacted = "contacted"
	LeadStatusConverted = "converted"
	LeadStatusInvalid   = "invalid"

	MaxServices          = 200
	MaxOfferPlans        = 6
	MaxOfferPlanBenefits = 6
)

var (
	serviceIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	phonePattern     = regexp.MustCompile(`^1[3-9][0-9]{9}$`)
	wechatPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{2,39}$`)
	qqPattern        = regexp.MustCompile(`^[1-9][0-9]{4,11}$`)
)

var forbiddenClaims = []string{
	"保过", "包过", "保上岸", "包上岸", "内部名额", "内部指标",
	"必过", "稳过", "100%通过", "百分百通过", "代考", "替考", "卖答案",
}

// Service is the administrator-facing campus service record.
type Service struct {
	ID                    string      `json:"id"`
	Category              string      `json:"category"`
	ProviderName          string      `json:"provider_name"`
	Title                 string      `json:"title"`
	Summary               string      `json:"summary"`
	Details               string      `json:"details"`
	Audience              string      `json:"audience"`
	PriceLabel            string      `json:"price_label"`
	CampusScope           string      `json:"campus_scope"`
	QualificationNote     string      `json:"qualification_note"`
	ContactType           string      `json:"contact_type"`
	ContactValue          string      `json:"contact_value"`
	ContactNote           string      `json:"contact_note"`
	SecondaryContactType  string      `json:"secondary_contact_type"`
	SecondaryContactValue string      `json:"secondary_contact_value"`
	OfferPlans            []OfferPlan `json:"offer_plans,omitempty"`
	Sponsored             bool        `json:"sponsored"`
	Verified              bool        `json:"verified"`
	Enabled               bool        `json:"enabled"`
	Priority              int         `json:"priority"`
	StartDate             string      `json:"start_date"`
	EndDate               string      `json:"end_date"`
}

type PublicService struct {
	ID                    string      `json:"id"`
	Category              string      `json:"category"`
	ProviderName          string      `json:"provider_name"`
	Title                 string      `json:"title"`
	Summary               string      `json:"summary"`
	Details               string      `json:"details,omitempty"`
	Audience              string      `json:"audience"`
	PriceLabel            string      `json:"price_label"`
	CampusScope           string      `json:"campus_scope"`
	QualificationNote     string      `json:"qualification_note"`
	ContactType           string      `json:"contact_type,omitempty"`
	ContactValue          string      `json:"contact_value,omitempty"`
	ContactNote           string      `json:"contact_note,omitempty"`
	SecondaryContactType  string      `json:"secondary_contact_type,omitempty"`
	SecondaryContactValue string      `json:"secondary_contact_value,omitempty"`
	OfferPlans            []OfferPlan `json:"offer_plans,omitempty"`
	Sponsored             bool        `json:"sponsored"`
	StartDate             string      `json:"start_date"`
	EndDate               string      `json:"end_date"`
}

type OfferPlan struct {
	Title          string   `json:"title"`
	DataLabel      string   `json:"data_label"`
	BroadbandLabel string   `json:"broadband_label"`
	Benefits       []string `json:"benefits"`
}

func (s Service) Public() PublicService {
	return PublicService{
		ID: s.ID, Category: s.Category, ProviderName: s.ProviderName,
		Title: s.Title, Summary: s.Summary, Details: s.Details,
		Audience: s.Audience, PriceLabel: s.PriceLabel,
		CampusScope: s.CampusScope, QualificationNote: s.QualificationNote,
		ContactType: s.ContactType, ContactValue: s.ContactValue, ContactNote: s.ContactNote,
		SecondaryContactType: s.SecondaryContactType, SecondaryContactValue: s.SecondaryContactValue,
		OfferPlans: append([]OfferPlan(nil), s.OfferPlans...),
		Sponsored:  s.Sponsored, StartDate: s.StartDate, EndDate: s.EndDate,
	}
}

func (s Service) PublicSummary() PublicService {
	item := s.Public()
	item.Details = ""
	item.ContactType = ""
	item.ContactValue = ""
	item.ContactNote = ""
	item.SecondaryContactType = ""
	item.SecondaryContactValue = ""
	item.OfferPlans = nil
	return item
}

func NormalizeService(service *Service, today string) {
	service.ID = strings.TrimSpace(service.ID)
	service.Category = strings.ToLower(strings.TrimSpace(service.Category))
	service.ProviderName = strings.TrimSpace(service.ProviderName)
	service.Title = strings.TrimSpace(service.Title)
	service.Summary = strings.TrimSpace(service.Summary)
	service.Details = strings.TrimSpace(service.Details)
	service.Audience = strings.TrimSpace(service.Audience)
	service.PriceLabel = strings.TrimSpace(service.PriceLabel)
	service.CampusScope = strings.ToLower(strings.TrimSpace(service.CampusScope))
	service.QualificationNote = strings.TrimSpace(service.QualificationNote)
	service.ContactType = strings.ToLower(strings.TrimSpace(service.ContactType))
	service.ContactValue = strings.TrimSpace(service.ContactValue)
	service.ContactNote = strings.TrimSpace(service.ContactNote)
	service.SecondaryContactType = strings.ToLower(strings.TrimSpace(service.SecondaryContactType))
	service.SecondaryContactValue = strings.TrimSpace(service.SecondaryContactValue)
	for i := range service.OfferPlans {
		plan := &service.OfferPlans[i]
		plan.Title = strings.TrimSpace(plan.Title)
		plan.DataLabel = strings.TrimSpace(plan.DataLabel)
		plan.BroadbandLabel = strings.TrimSpace(plan.BroadbandLabel)
		plan.Benefits = normalizeOfferPlanBenefits(plan.Benefits)
	}
	service.StartDate = strings.TrimSpace(service.StartDate)
	service.EndDate = strings.TrimSpace(service.EndDate)
	if service.CampusScope == "" {
		service.CampusScope = CampusAll
	}
	if service.StartDate == "" {
		service.StartDate = today
	}
}

func ValidateService(service Service) error {
	if !ValidID(service.ID) {
		return errors.New("校园服务 ID 无效")
	}
	if !ValidCategory(service.Category) {
		return errors.New("校园服务分类无效")
	}
	if service.ProviderName == "" || !validText(service.ProviderName, 100) {
		return errors.New("商家名称不能为空且不能超过 100 字")
	}
	if service.Title == "" || !validText(service.Title, 120) {
		return errors.New("服务标题不能为空且不能超过 120 字")
	}
	if !validMultilineText(service.Summary, 300) {
		return errors.New("服务摘要不能超过 300 字")
	}
	if service.Summary == "" && service.Details == "" {
		return errors.New("服务摘要和详情至少填写一项")
	}
	if !validMultilineText(service.Details, 6000) {
		return errors.New("服务详情不能超过 6000 字")
	}
	if !validText(service.Audience, 120) {
		return errors.New("适用人群不能超过 120 字")
	}
	if service.PriceLabel == "" || !validText(service.PriceLabel, 100) {
		return errors.New("价格说明不能为空且不能超过 100 字")
	}
	if !ValidCampusScope(service.CampusScope) {
		return errors.New("服务校区无效")
	}
	if !validText(service.QualificationNote, 200) {
		return errors.New("资质说明不能超过 200 字")
	}
	if !validText(service.ContactNote, 100) {
		return errors.New("添加提示不能超过 100 字")
	}
	if len(service.OfferPlans) > 0 && service.Category != CategoryOperator {
		return errors.New("只有校园卡分类可以配置套餐")
	}
	if service.Enabled && service.Category == CategoryOperator && len(service.OfferPlans) == 0 {
		return errors.New("电话卡服务上架前至少配置一个套餐")
	}
	if len(service.OfferPlans) > MaxOfferPlans {
		return fmt.Errorf("电话卡套餐最多 %d 个", MaxOfferPlans)
	}
	for _, plan := range service.OfferPlans {
		if plan.Title == "" || !validText(plan.Title, 40) {
			return errors.New("套餐名称不能为空且不能超过 40 字")
		}
		if plan.DataLabel == "" || !validText(plan.DataLabel, 80) {
			return errors.New("套餐流量信息不能为空且不能超过 80 字")
		}
		if !validText(plan.BroadbandLabel, 80) {
			return errors.New("套餐宽带信息不能超过 80 字")
		}
		if len(plan.Benefits) > MaxOfferPlanBenefits {
			return fmt.Errorf("单个套餐最多配置 %d 条权益", MaxOfferPlanBenefits)
		}
		for _, benefit := range plan.Benefits {
			if benefit == "" || !validText(benefit, 80) {
				return errors.New("套餐权益不能为空且不能超过 80 字")
			}
		}
	}
	if service.ContactType == "" {
		if service.ContactValue != "" || service.ContactNote != "" {
			return errors.New("请选择微信号或 QQ 号联系方式")
		}
	} else {
		if service.ContactType != ContactWeChat && service.ContactType != ContactQQ {
			return errors.New("联系方式类型只能是微信号或 QQ 号")
		}
		if service.ContactValue != "" {
			if _, err := NormalizePublicContact(service.ContactType, service.ContactValue); err != nil {
				return err
			}
		}
	}
	if service.Enabled && service.ContactValue == "" {
		return errors.New("服务上架前必须填写微信号或 QQ 号")
	}
	if service.SecondaryContactType == "" && service.SecondaryContactValue != "" {
		return errors.New("请选择第二联系方式类型")
	}
	if service.SecondaryContactType != "" && service.SecondaryContactValue == "" {
		return errors.New("请填写第二联系方式")
	}
	if service.SecondaryContactType != "" {
		if service.SecondaryContactType != ContactWeChat && service.SecondaryContactType != ContactQQ {
			return errors.New("第二联系方式类型只能是微信号或 QQ 号")
		}
		if _, err := NormalizePublicContact(service.SecondaryContactType, service.SecondaryContactValue); err != nil {
			return err
		}
	}
	if !validDate(service.StartDate) {
		return errors.New("开始日期格式无效")
	}
	if service.EndDate != "" {
		if !validDate(service.EndDate) {
			return errors.New("结束日期格式无效")
		}
		if service.EndDate < service.StartDate {
			return errors.New("结束日期不能早于开始日期")
		}
	}
	if service.Priority < -100 || service.Priority > 100 {
		return errors.New("排序值必须在 -100 到 100 之间")
	}
	if service.Enabled && !service.Verified {
		return errors.New("服务上架前必须完成审核")
	}
	combined := strings.Join([]string{
		service.Title, service.Summary, service.Details,
		service.Audience, service.PriceLabel, service.QualificationNote,
	}, " ")
	for _, claim := range forbiddenClaims {
		if strings.Contains(combined, claim) {
			return fmt.Errorf("服务文案包含不允许的承诺：%s", claim)
		}
	}
	return nil
}

func normalizeOfferPlanBenefits(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func NormalizePublicContact(contactType, raw string) (string, error) {
	contactType = strings.ToLower(strings.TrimSpace(contactType))
	raw = strings.TrimSpace(raw)
	switch contactType {
	case ContactWeChat:
		if !wechatPattern.MatchString(raw) {
			return "", errors.New("微信号需为 3-40 位字母、数字、下划线或短横线")
		}
		return raw, nil
	case ContactQQ:
		if !qqPattern.MatchString(raw) {
			return "", errors.New("QQ 号需为 5-12 位数字")
		}
		return raw, nil
	default:
		return "", errors.New("联系方式类型只能是微信号或 QQ 号")
	}
}

func ValidID(value string) bool {
	return serviceIDPattern.MatchString(strings.TrimSpace(value))
}

func ValidCategory(value string) bool {
	switch value {
	case CategoryOperator, CategoryMaterials, CategoryGraduate, CategoryExam:
		return true
	default:
		return false
	}
}

// ValidPublicCategory also accepts the read-only query group used to combine
// graduate and exam services in one list. It is not a stored category.
func ValidPublicCategory(value string) bool {
	return value == CategoryConsultation || ValidCategory(value)
}

func ValidCampusScope(value string) bool {
	switch value {
	case CampusAll, CampusNanjing, CampusJiangyin:
		return true
	default:
		return false
	}
}

func ValidLeadStatus(value string) bool {
	switch value {
	case LeadStatusNew, LeadStatusContacted, LeadStatusConverted, LeadStatusInvalid:
		return true
	default:
		return false
	}
}

func NormalizeContact(contactType, raw string) (normalized, masked string, err error) {
	contactType = strings.ToLower(strings.TrimSpace(contactType))
	raw = strings.TrimSpace(raw)
	switch contactType {
	case ContactPhone:
		raw = strings.NewReplacer(" ", "", "-", "").Replace(raw)
		if !phonePattern.MatchString(raw) {
			return "", "", errors.New("请输入有效的 11 位手机号")
		}
		return raw, raw[:3] + "****" + raw[7:], nil
	case ContactWeChat:
		if !wechatPattern.MatchString(raw) {
			return "", "", errors.New("微信号需为 3-40 位字母、数字、下划线或短横线")
		}
		if len(raw) <= 4 {
			return raw, strings.Repeat("*", len(raw)), nil
		}
		return raw, raw[:2] + strings.Repeat("*", max(1, len(raw)-3)) + raw[len(raw)-1:], nil
	default:
		return "", "", errors.New("联系方式类型无效")
	}
}

func validDate(value string) bool {
	if len(value) != 10 {
		return false
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

func validText(value string, maxRunes int) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes {
		return false
	}
	for _, r := range value {
		if unicode.IsControl(r) || r == '<' || r == '>' {
			return false
		}
	}
	return true
}

func validMultilineText(value string, maxRunes int) bool {
	if !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxRunes {
		return false
	}
	for _, r := range value {
		if r == '<' || r == '>' || (unicode.IsControl(r) && r != '\n' && r != '\r') {
			return false
		}
	}
	return true
}
