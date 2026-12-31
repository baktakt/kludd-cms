package model

import "testing"

func sampleType() *ContentType {
	max := 40
	return &ContentType{
		Sys:          Sys{ID: "blogPost"},
		Name:         "Blog Post",
		DisplayField: "title",
		Fields: []Field{
			{ID: "title", Name: "Title", Type: FieldSymbol, Required: true, Validations: []Validation{{Size: &SizeConstraint{Max: &max}}}},
			{ID: "body", Name: "Body", Type: FieldText, Localized: true},
			{ID: "views", Name: "Views", Type: FieldInteger},
			{ID: "hero", Name: "Hero", Type: FieldLink, LinkType: LinkAsset},
		},
	}
}

func TestValidateContentType(t *testing.T) {
	if err := ValidateContentType(sampleType()); err != nil {
		t.Fatal(err)
	}
	bad := sampleType()
	bad.DisplayField = "missing"
	if err := ValidateContentType(bad); err == nil {
		t.Fatal("expected displayField error")
	}
}

func TestValidateEntry(t *testing.T) {
	ct := sampleType()
	fields := Fields{
		"title": map[string]any{"en-US": "Hello"},
		"views": map[string]any{"en-US": float64(3)},
		"hero": map[string]any{"en-US": map[string]any{
			"sys": map[string]any{"type": "Link", "linkType": "Asset", "id": "img1"},
		}},
	}
	if err := ValidateEntry(ct, fields, "en-US", true); err != nil {
		t.Fatal(err)
	}
	if err := ValidateEntry(ct, Fields{}, "en-US", true); err == nil {
		t.Fatal("expected required title")
	}
	fields["title"] = map[string]any{"en-US": "this title is definitely longer than forty characters!!"}
	if err := ValidateEntry(ct, fields, "en-US", true); err == nil {
		t.Fatal("expected size validation")
	}
}

func TestNormalizeAndFlatten(t *testing.T) {
	ct := sampleType()
	norm := NormalizeFields(ct, Fields{"title": "Hello"}, "en-US")
	m, ok := norm["title"].(map[string]any)
	if !ok || m["en-US"] != "Hello" {
		t.Fatalf("normalize: %#v", norm["title"])
	}
	flat := FlattenFields(norm, "en-US", "en-US")
	if flat["title"] != "Hello" {
		t.Fatalf("flatten: %#v", flat["title"])
	}
}
