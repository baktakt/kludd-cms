package model

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// ValidationError describes one or more field problems.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Problems, "; ")
}

func (e *ValidationError) add(format string, args ...any) {
	e.Problems = append(e.Problems, fmt.Sprintf(format, args...))
}

func (e *ValidationError) empty() bool { return len(e.Problems) == 0 }

var idPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// ValidateContentType checks a content type definition.
func ValidateContentType(ct *ContentType) error {
	ve := &ValidationError{}
	if ct == nil {
		return &ValidationError{Problems: []string{"content type is required"}}
	}
	if strings.TrimSpace(ct.Name) == "" {
		ve.add("name is required")
	}
	if ct.Sys.ID != "" && !idPattern.MatchString(ct.Sys.ID) {
		ve.add("id must start with a letter and contain only letters, digits, and underscores")
	}
	seen := map[string]bool{}
	for i, f := range ct.Fields {
		if err := validateFieldDef(f, i); err != nil {
			if v, ok := err.(*ValidationError); ok {
				ve.Problems = append(ve.Problems, v.Problems...)
			} else {
				ve.add("%s", err.Error())
			}
		}
		if seen[f.ID] {
			ve.add("duplicate field id %q", f.ID)
		}
		seen[f.ID] = true
	}
	if ct.DisplayField != "" && !seen[ct.DisplayField] {
		ve.add("displayField %q is not a defined field", ct.DisplayField)
	}
	if ve.empty() {
		return nil
	}
	return ve
}

func validateFieldDef(f Field, index int) error {
	ve := &ValidationError{}
	prefix := fmt.Sprintf("fields[%d]", index)
	if f.ID == "" {
		ve.add("%s.id is required", prefix)
	} else if !idPattern.MatchString(f.ID) {
		ve.add("%s.id %q is invalid", prefix, f.ID)
	}
	if strings.TrimSpace(f.Name) == "" {
		ve.add("%s.name is required", prefix)
	}
	if !ValidFieldTypes[f.Type] {
		ve.add("%s.type %q is not supported", prefix, f.Type)
	}
	if f.Type == FieldLink {
		if f.LinkType != LinkEntry && f.LinkType != LinkAsset {
			ve.add("%s.linkType must be Entry or Asset", prefix)
		}
	}
	if f.Type == FieldArray {
		if f.Items == nil {
			ve.add("%s.items is required for Array fields", prefix)
		} else {
			if f.Items.Type != FieldSymbol && f.Items.Type != FieldLink {
				ve.add("%s.items.type must be Symbol or Link", prefix)
			}
			if f.Items.Type == FieldLink && f.Items.LinkType != LinkEntry && f.Items.LinkType != LinkAsset {
				ve.add("%s.items.linkType must be Entry or Asset", prefix)
			}
		}
	}
	if ve.empty() {
		return nil
	}
	return ve
}

// ValidateEntry checks field values against a content type.
// fields must use management-style locale maps.
func ValidateEntry(ct *ContentType, fields Fields, locale string, requireRequired bool) error {
	ve := &ValidationError{}
	if ct == nil {
		return &ValidationError{Problems: []string{"content type is required"}}
	}
	if fields == nil {
		fields = Fields{}
	}
	known := map[string]Field{}
	for _, f := range ct.Fields {
		known[f.ID] = f
	}
	for id := range fields {
		if _, ok := known[id]; !ok {
			ve.add("unknown field %q", id)
		}
	}
	for _, f := range ct.Fields {
		if f.Disabled || f.Omitted {
			continue
		}
		raw, present := fields[f.ID]
		if !present || raw == nil {
			if requireRequired && f.Required {
				ve.add("field %q is required", f.ID)
			}
			continue
		}
		locales, err := asLocaleMap(raw)
		if err != nil {
			ve.add("field %q: %s", f.ID, err.Error())
			continue
		}
		if !f.Localized {
			for loc := range locales {
				if loc != locale {
					ve.add("field %q is not localized and only accepts locale %q", f.ID, locale)
				}
			}
		}
		if requireRequired && f.Required {
			if _, ok := locales[locale]; !ok {
				ve.add("field %q is required for locale %q", f.ID, locale)
			}
		}
		for loc, val := range locales {
			if err := validateValue(f, val); err != nil {
				ve.add("field %q locale %q: %s", f.ID, loc, err.Error())
			}
		}
	}
	if ve.empty() {
		return nil
	}
	return ve
}

func asLocaleMap(raw any) (map[string]any, error) {
	switch v := raw.(type) {
	case map[string]any:
		return v, nil
	default:
		return nil, fmt.Errorf("expected a locale map such as {\"en-US\": ...}")
	}
}

func validateValue(f Field, val any) error {
	if val == nil {
		return nil
	}
	switch f.Type {
	case FieldSymbol, FieldText:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("expected string")
		}
		return applyStringValidations(s, f.Validations)
	case FieldInteger:
		n, ok := asFloat(val)
		if !ok || n != float64(int64(n)) {
			return fmt.Errorf("expected integer")
		}
		return applyNumberValidations(n, f.Validations)
	case FieldNumber:
		n, ok := asFloat(val)
		if !ok {
			return fmt.Errorf("expected number")
		}
		return applyNumberValidations(n, f.Validations)
	case FieldBoolean:
		if _, ok := val.(bool); !ok {
			return fmt.Errorf("expected boolean")
		}
	case FieldDate:
		s, ok := val.(string)
		if !ok {
			return fmt.Errorf("expected date string")
		}
		if !validDate(s) {
			return fmt.Errorf("invalid date %q", s)
		}
	case FieldLocation:
		if err := validLocation(val); err != nil {
			return err
		}
	case FieldObject:
		if _, ok := val.(map[string]any); !ok {
			return fmt.Errorf("expected object")
		}
	case FieldLink:
		if err := validLink(val, f.LinkType); err != nil {
			return err
		}
	case FieldArray:
		arr, ok := val.([]any)
		if !ok {
			return fmt.Errorf("expected array")
		}
		if err := applyArrayValidations(arr, f.Validations); err != nil {
			return err
		}
		if f.Items != nil {
			itemField := Field{Type: f.Items.Type, LinkType: f.Items.LinkType, Validations: f.Items.Validations}
			for i, item := range arr {
				if err := validateValue(itemField, item); err != nil {
					return fmt.Errorf("item %d: %s", i, err.Error())
				}
			}
		}
	}
	return nil
}

func applyStringValidations(s string, vs []Validation) error {
	n := utf8.RuneCountInString(s)
	for _, v := range vs {
		if v.Size != nil {
			if v.Size.Min != nil && n < *v.Size.Min {
				return msgOr(v, fmt.Sprintf("length %d is below minimum %d", n, *v.Size.Min))
			}
			if v.Size.Max != nil && n > *v.Size.Max {
				return msgOr(v, fmt.Sprintf("length %d exceeds maximum %d", n, *v.Size.Max))
			}
		}
		if len(v.In) > 0 && !inList(s, v.In) {
			return msgOr(v, fmt.Sprintf("value %q is not in the allowed set", s))
		}
		if v.Regexp != nil && v.Regexp.Pattern != "" {
			re, err := compileRegexp(v.Regexp)
			if err != nil {
				return fmt.Errorf("invalid validation regexp: %w", err)
			}
			if !re.MatchString(s) {
				return msgOr(v, fmt.Sprintf("value does not match pattern %q", v.Regexp.Pattern))
			}
		}
	}
	return nil
}

func applyNumberValidations(n float64, vs []Validation) error {
	for _, v := range vs {
		if v.Range != nil {
			if v.Range.Min != nil && n < *v.Range.Min {
				return msgOr(v, fmt.Sprintf("value %v is below minimum %v", n, *v.Range.Min))
			}
			if v.Range.Max != nil && n > *v.Range.Max {
				return msgOr(v, fmt.Sprintf("value %v exceeds maximum %v", n, *v.Range.Max))
			}
		}
		if len(v.In) > 0 && !inList(n, v.In) {
			return msgOr(v, fmt.Sprintf("value %v is not in the allowed set", n))
		}
	}
	return nil
}

func applyArrayValidations(arr []any, vs []Validation) error {
	n := len(arr)
	for _, v := range vs {
		if v.Size != nil {
			if v.Size.Min != nil && n < *v.Size.Min {
				return msgOr(v, fmt.Sprintf("array length %d is below minimum %d", n, *v.Size.Min))
			}
			if v.Size.Max != nil && n > *v.Size.Max {
				return msgOr(v, fmt.Sprintf("array length %d exceeds maximum %d", n, *v.Size.Max))
			}
		}
	}
	return nil
}

func msgOr(v Validation, fallback string) error {
	if v.Message != "" {
		return fmt.Errorf("%s", v.Message)
	}
	return fmt.Errorf("%s", fallback)
}

func inList(val any, list []any) bool {
	want, _ := json.Marshal(val)
	for _, item := range list {
		got, _ := json.Marshal(item)
		if string(got) == string(want) {
			return true
		}
		// JSON numbers decode as float64; compare numerically when both are numbers.
		if a, ok := asFloat(val); ok {
			if b, ok := asFloat(item); ok && a == b {
				return true
			}
		}
	}
	return false
}

func compileRegexp(r *RegexpConstraint) (*regexp.Regexp, error) {
	pat := r.Pattern
	if strings.Contains(r.Flags, "i") {
		pat = "(?i)" + pat
	}
	return regexp.Compile(pat)
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func validDate(s string) bool {
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

func validLocation(val any) error {
	m, ok := val.(map[string]any)
	if !ok {
		return fmt.Errorf("expected location object with lat and lon")
	}
	lat, ok1 := asFloat(m["lat"])
	lon, ok2 := asFloat(m["lon"])
	if !ok1 || !ok2 {
		return fmt.Errorf("location requires numeric lat and lon")
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return fmt.Errorf("location is out of range")
	}
	return nil
}

func validLink(val any, wantType string) error {
	m, ok := val.(map[string]any)
	if !ok {
		return fmt.Errorf("expected link object")
	}
	sys, ok := m["sys"].(map[string]any)
	if !ok {
		return fmt.Errorf("link is missing sys")
	}
	if t, _ := sys["type"].(string); t != TypeLink {
		return fmt.Errorf("link sys.type must be Link")
	}
	lt, _ := sys["linkType"].(string)
	if wantType != "" && lt != wantType {
		return fmt.Errorf("linkType must be %s", wantType)
	}
	id, _ := sys["id"].(string)
	if id == "" {
		return fmt.Errorf("link sys.id is required")
	}
	return nil
}

// NormalizeFields converts flat field values into locale maps using locale.
// Values that are already locale maps are left unchanged.
func NormalizeFields(ct *ContentType, fields Fields, locale string) Fields {
	if fields == nil {
		return Fields{}
	}
	localized := map[string]bool{}
	if ct != nil {
		for _, f := range ct.Fields {
			localized[f.ID] = true
		}
	}
	out := make(Fields, len(fields))
	for k, v := range fields {
		if m, ok := v.(map[string]any); ok && looksLikeLocaleMap(m) {
			out[k] = m
			continue
		}
		if localized[k] || ct == nil {
			out[k] = map[string]any{locale: v}
			continue
		}
		out[k] = map[string]any{locale: v}
	}
	return out
}

func looksLikeLocaleMap(m map[string]any) bool {
	if len(m) == 0 {
		return true
	}
	// A locale map uses keys like en-US. A Location or Link object does not.
	if _, hasSys := m["sys"]; hasSys {
		return false
	}
	if _, hasLat := m["lat"]; hasLat {
		if _, hasLon := m["lon"]; hasLon {
			return false
		}
	}
	for k := range m {
		if strings.Contains(k, "-") || len(k) == 2 {
			return true
		}
	}
	return false
}

// FlattenFields converts locale maps to a single locale for delivery.
func FlattenFields(fields Fields, locale, fallback string) Fields {
	out := make(Fields, len(fields))
	for k, v := range fields {
		m, ok := v.(map[string]any)
		if !ok {
			out[k] = v
			continue
		}
		if val, ok := m[locale]; ok {
			out[k] = val
			continue
		}
		if fallback != "" {
			if val, ok := m[fallback]; ok {
				out[k] = val
				continue
			}
		}
		for _, val := range m {
			out[k] = val
			break
		}
	}
	return out
}

// IntPtr returns a pointer to n.
func IntPtr(n int) *int { return &n }

// FloatPtr returns a pointer to n.
func FloatPtr(n float64) *float64 { return &n }
