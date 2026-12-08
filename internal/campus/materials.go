package campus

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaterialTagCollege = "college"
	MaterialTagMajor   = "major"

	MaxMaterials           = 1000
	MaxMaterialTagsPerType = 20
	MaxMaterialPriceCents  = 10_000_000
)

var materialTagPattern = regexp.MustCompile(`^[^<>]{1,40}$`)

type Material struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Description        string   `json:"description"`
	PriceCents         int      `json:"price_cents"`
	OriginalPriceCents int      `json:"original_price_cents"`
	DiscountPriceCents int      `json:"discount_price_cents"`
	Enabled            bool     `json:"enabled"`
	SortOrder          int      `json:"sort_order"`
	CollegeTags        []string `json:"college_tags"`
	MajorTags          []string `json:"major_tags"`
}

type MaterialTagCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type MaterialContact struct {
	WeChat      string `json:"wechat"`
	QQ          string `json:"qq"`
	ContactNote string `json:"contact_note"`
}

func NormalizeMaterial(material *Material) {
	material.ID = strings.TrimSpace(material.ID)
	material.Name = strings.TrimSpace(material.Name)
	material.Description = strings.TrimSpace(material.Description)
	material.CollegeTags = normalizeMaterialTags(material.CollegeTags)
	material.MajorTags = normalizeMaterialTags(material.MajorTags)
	if material.OriginalPriceCents == 0 && material.DiscountPriceCents == 0 {
		material.OriginalPriceCents = material.PriceCents
		material.DiscountPriceCents = material.PriceCents
	}
	if material.DiscountPriceCents == 0 && material.OriginalPriceCents > 0 {
		material.DiscountPriceCents = material.OriginalPriceCents
	}
	if material.DiscountPriceCents > 0 {
		material.PriceCents = material.DiscountPriceCents
	} else {
		material.PriceCents = material.OriginalPriceCents
	}
}

func ValidateMaterial(material Material) error {
	if !ValidID(material.ID) {
		return errors.New("资料 ID 无效")
	}
	if material.Name == "" || !validText(material.Name, 120) {
		return errors.New("资料名称不能为空且不能超过 120 字")
	}
	if !validMultilineText(material.Description, 1000) {
		return errors.New("资料说明不能超过 1000 字")
	}
	if material.PriceCents < 0 || material.PriceCents > MaxMaterialPriceCents {
		return errors.New("资料价格无效")
	}
	if material.OriginalPriceCents < 0 || material.OriginalPriceCents > MaxMaterialPriceCents ||
		material.DiscountPriceCents < 0 || material.DiscountPriceCents > MaxMaterialPriceCents {
		return errors.New("资料原价或折扣价无效")
	}
	if material.OriginalPriceCents == 0 && material.DiscountPriceCents > 0 {
		return errors.New("设置折扣价时必须填写原价")
	}
	if material.OriginalPriceCents > 0 && material.DiscountPriceCents > material.OriginalPriceCents {
		return errors.New("折扣价不能高于原价")
	}
	if material.SortOrder < -10000 || material.SortOrder > 10000 {
		return errors.New("资料排序值无效")
	}
	if len(material.CollegeTags) > MaxMaterialTagsPerType || len(material.MajorTags) > MaxMaterialTagsPerType {
		return errors.New("学院或专业标签数量过多")
	}
	for _, value := range append(append([]string{}, material.CollegeTags...), material.MajorTags...) {
		if !materialTagPattern.MatchString(value) || utf8.RuneCountInString(value) > 40 {
			return errors.New("资料标签格式无效")
		}
	}
	return nil
}

func NormalizeMaterialContact(contact *MaterialContact) {
	contact.WeChat = strings.TrimSpace(contact.WeChat)
	contact.QQ = strings.TrimSpace(contact.QQ)
	contact.ContactNote = strings.TrimSpace(contact.ContactNote)
}

func ValidateMaterialContact(contact MaterialContact) error {
	if contact.WeChat == "" && contact.QQ == "" {
		return errors.New("微信号和 QQ 号至少填写一个")
	}
	if contact.WeChat != "" {
		if _, err := NormalizePublicContact(ContactWeChat, contact.WeChat); err != nil {
			return err
		}
	}
	if contact.QQ != "" {
		if _, err := NormalizePublicContact(ContactQQ, contact.QQ); err != nil {
			return err
		}
	}
	if !validText(contact.ContactNote, 100) {
		return errors.New("联系提示不能超过 100 字")
	}
	return nil
}

func normalizeMaterialTags(values []string) []string {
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
