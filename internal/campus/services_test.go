package campus

import (
	"strings"
	"testing"
)

func validService() Service {
	return Service{
		ID:           "campus-test",
		Category:     CategoryGraduate,
		ProviderName: "示例升学服务中心",
		Title:        "保研材料咨询",
		Summary:      "提供材料梳理和面试经验咨询",
		Audience:     "大三、大四学生",
		PriceLabel:   "按次咨询",
		CampusScope:  CampusAll,
		ContactType:  ContactWeChat,
		ContactValue: "njust_service",
		ContactNote:  "添加请注明校园服务",
		Verified:     true,
		Enabled:      true,
		StartDate:    "2026-11-24",
	}
}

func TestValidPublicCategory(t *testing.T) {
	if !ValidPublicCategory(CategoryConsultation) {
		t.Fatal("consultation query group should be valid")
	}
	if !ValidPublicCategory(CategoryExam) || !ValidPublicCategory(CategoryGraduate) {
		t.Fatal("stored consultation categories should remain valid")
	}
	if ValidCategory(CategoryConsultation) {
		t.Fatal("consultation query group must not become a stored category")
	}
}

func TestValidateService(t *testing.T) {
	item := validService()
	item.Details = "第一段\n第二段"
	NormalizeService(&item, "2026-11-24")
	if err := ValidateService(item); err != nil {
		t.Fatal(err)
	}

	item.Enabled = true
	item.Verified = false
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "完成审核") {
		t.Fatalf("unexpected verification error: %v", err)
	}

	item = validService()
	item.Details = "承诺保过并保证内部名额"
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "不允许的承诺") {
		t.Fatalf("unexpected claim error: %v", err)
	}

	item = validService()
	item.Title = "<script>alert(1)</script>"
	if err := ValidateService(item); err == nil {
		t.Fatal("HTML title should be rejected")
	}

	item = validService()
	item.PriceLabel = ""
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "价格说明") {
		t.Fatalf("unexpected price error: %v", err)
	}

	item = validService()
	item.Enabled = false
	item.ContactValue = ""
	if err := ValidateService(item); err != nil {
		t.Fatalf("draft service without contact should be allowed: %v", err)
	}
}

func TestNormalizeContact(t *testing.T) {
	normalized, masked, err := NormalizeContact(ContactPhone, "138 0013 8000")
	if err != nil || normalized != "13800138000" || masked != "138****8000" {
		t.Fatalf("phone normalized=%q masked=%q err=%v", normalized, masked, err)
	}

	normalized, masked, err = NormalizeContact(ContactWeChat, "njust_2026")
	if err != nil || normalized != "njust_2026" || !strings.Contains(masked, "*") {
		t.Fatalf("wechat normalized=%q masked=%q err=%v", normalized, masked, err)
	}

	if _, _, err = NormalizeContact(ContactPhone, "12345"); err == nil {
		t.Fatal("invalid phone accepted")
	}
	if _, _, err = NormalizeContact("email", "a@example.com"); err == nil {
		t.Fatal("invalid contact type accepted")
	}

	qq, err := NormalizePublicContact(ContactQQ, "12345678")
	if err != nil || qq != "12345678" {
		t.Fatalf("qq normalized=%q err=%v", qq, err)
	}
	if _, err = NormalizePublicContact(ContactQQ, "abc"); err == nil {
		t.Fatal("invalid QQ accepted")
	}
}

func TestServiceDateValidation(t *testing.T) {
	item := validService()
	item.EndDate = "2026-11-23"
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "结束日期") {
		t.Fatalf("unexpected date error: %v", err)
	}
}

func TestValidateSecondaryContact(t *testing.T) {
	item := validService()
	item.SecondaryContactType = ContactQQ
	item.SecondaryContactValue = "12345678"
	NormalizeService(&item, "2026-12-01")
	if err := ValidateService(item); err != nil {
		t.Fatal(err)
	}

	item.SecondaryContactValue = ""
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "第二联系方式") {
		t.Fatalf("unexpected missing secondary value error: %v", err)
	}

	item = validService()
	item.SecondaryContactType = ContactQQ
	item.SecondaryContactValue = "invalid"
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "QQ 号") {
		t.Fatalf("unexpected invalid secondary contact error: %v", err)
	}
}

func TestValidateOperatorOfferPlans(t *testing.T) {
	item := validService()
	item.Category = CategoryOperator
	item.OfferPlans = []OfferPlan{
		{
			Title: " 40套餐 ", DataLabel: " 80G 全国流量 ",
			BroadbandLabel: " 宿舍宽带 ",
		},
		{
			Title: "60套餐", DataLabel: "150G 全国流量",
			BroadbandLabel: "宿舍宽带",
			Benefits:       []string{" 20微信立减金或视频会员二选一 ", "送100话费", "送100话费"},
		},
	}
	NormalizeService(&item, "2026-12-01")
	if err := ValidateService(item); err != nil {
		t.Fatal(err)
	}
	if item.OfferPlans[0].Title != "40套餐" || item.OfferPlans[1].Benefits[0] != "20微信立减金或视频会员二选一" ||
		len(item.OfferPlans[1].Benefits) != 2 {
		t.Fatalf("unexpected offer plans: %#v", item.OfferPlans)
	}

	item = validService()
	item.Category = CategoryOperator
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "至少配置一个套餐") {
		t.Fatalf("unexpected empty operator plan error: %v", err)
	}

	item = validService()
	item.OfferPlans = []OfferPlan{{Title: "40套餐", DataLabel: "80G 全国流量"}}
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "只有校园卡分类") {
		t.Fatalf("unexpected non-operator plan error: %v", err)
	}

	item = validService()
	item.Category = CategoryOperator
	item.OfferPlans = []OfferPlan{{Title: "", DataLabel: "80G 全国流量"}}
	if err := ValidateService(item); err == nil || !strings.Contains(err.Error(), "套餐名称") {
		t.Fatalf("unexpected plan title error: %v", err)
	}
}
