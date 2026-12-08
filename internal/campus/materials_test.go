package campus

import "testing"

func TestValidateMaterial(t *testing.T) {
	item := Material{
		ID: "mat-dsp", Name: "数字信号处理", PriceCents: 500, Enabled: true,
		CollegeTags: []string{" 自动化学院 ", "自动化学院"},
		MajorTags:   []string{"电子信息类"},
	}
	NormalizeMaterial(&item)
	if err := ValidateMaterial(item); err != nil {
		t.Fatal(err)
	}
	if len(item.CollegeTags) != 1 || item.CollegeTags[0] != "自动化学院" {
		t.Fatalf("college tags=%#v", item.CollegeTags)
	}
	if item.OriginalPriceCents != 500 || item.DiscountPriceCents != 500 {
		t.Fatalf("legacy price should backfill both prices: %+v", item)
	}
}

func TestValidateMaterialDiscountPrice(t *testing.T) {
	item := Material{
		ID: "mat-dsp", Name: "数字信号处理",
		PriceCents: 500, OriginalPriceCents: 600, DiscountPriceCents: 500,
	}
	NormalizeMaterial(&item)
	if err := ValidateMaterial(item); err != nil {
		t.Fatal(err)
	}
	item.DiscountPriceCents = 700
	item.PriceCents = 700
	if err := ValidateMaterial(item); err == nil {
		t.Fatal("discount price above original price must be rejected")
	}
}

func TestValidateMaterialContactSupportsWeChatAndQQTogether(t *testing.T) {
	contact := MaterialContact{WeChat: "njust_material", QQ: "12345678", ContactNote: "添加请注明来意"}
	NormalizeMaterialContact(&contact)
	if err := ValidateMaterialContact(contact); err != nil {
		t.Fatal(err)
	}
	if err := ValidateMaterialContact(MaterialContact{}); err == nil {
		t.Fatal("empty contact must be rejected")
	}
}
