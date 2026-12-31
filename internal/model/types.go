// Package model defines Contentful-inspired content types, entries, and assets.
//
// Field values on the management API are locale maps: {"en-US": "Hello"}.
// The delivery API flattens those maps to a single locale.
package model

import "time"

const (
	TypeContentType = "ContentType"
	TypeEntry       = "Entry"
	TypeAsset       = "Asset"
	TypeArray       = "Array"
	TypeLink        = "Link"
	TypeSpace       = "Space"
	TypeEnvironment = "Environment"

	LinkEntry       = "Entry"
	LinkAsset       = "Asset"
	LinkContentType = "ContentType"

	FieldSymbol   = "Symbol"
	FieldText     = "Text"
	FieldInteger  = "Integer"
	FieldNumber   = "Number"
	FieldBoolean  = "Boolean"
	FieldDate     = "Date"
	FieldLocation = "Location"
	FieldObject   = "Object"
	FieldLink     = "Link"
	FieldArray    = "Array"

	DefaultSpaceID = "default"
	DefaultEnvID   = "master"
)

// ValidFieldTypes is the set of content field types supported in this release.
var ValidFieldTypes = map[string]bool{
	FieldSymbol:   true,
	FieldText:     true,
	FieldInteger:  true,
	FieldNumber:   true,
	FieldBoolean:  true,
	FieldDate:     true,
	FieldLocation: true,
	FieldObject:   true,
	FieldLink:     true,
	FieldArray:    true,
}

// Sys is the Contentful-style system metadata attached to every resource.
type Sys struct {
	Type             string     `json:"type"`
	ID               string     `json:"id"`
	Version          int        `json:"version"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	PublishedVersion *int       `json:"publishedVersion,omitempty"`
	PublishedAt      *time.Time `json:"publishedAt,omitempty"`
	FirstPublishedAt *time.Time `json:"firstPublishedAt,omitempty"`
	ContentType      *Link      `json:"contentType,omitempty"`
	Space            *Link      `json:"space,omitempty"`
	Environment      *Link      `json:"environment,omitempty"`
	Locale           string     `json:"locale,omitempty"`
	Revision         int        `json:"revision,omitempty"`
}

// Link is a Contentful-style resource pointer.
type Link struct {
	Sys LinkSys `json:"sys"`
}

// LinkSys identifies a linked resource.
type LinkSys struct {
	Type     string `json:"type"`
	LinkType string `json:"linkType"`
	ID       string `json:"id"`
}

// NewLink builds a Link of the given link type and id.
func NewLink(linkType, id string) *Link {
	return &Link{Sys: LinkSys{Type: TypeLink, LinkType: linkType, ID: id}}
}

// SpaceLink returns the default space link used in sys metadata.
func SpaceLink() *Link { return NewLink(TypeSpace, DefaultSpaceID) }

// EnvironmentLink returns the default environment link used in sys metadata.
func EnvironmentLink() *Link { return NewLink(TypeEnvironment, DefaultEnvID) }

// ContentType describes a content model.
type ContentType struct {
	Sys          Sys     `json:"sys"`
	Name         string  `json:"name"`
	Description  string  `json:"description,omitempty"`
	DisplayField string  `json:"displayField,omitempty"`
	Fields       []Field `json:"fields"`
}

// Field is a single field on a content type.
type Field struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Type        string       `json:"type"`
	LinkType    string       `json:"linkType,omitempty"`
	Items       *FieldItems  `json:"items,omitempty"`
	Required    bool         `json:"required"`
	Localized   bool         `json:"localized"`
	Validations []Validation `json:"validations,omitempty"`
	Disabled    bool         `json:"disabled,omitempty"`
	Omitted     bool         `json:"omitted,omitempty"`
}

// FieldItems describes the element type of an Array field.
type FieldItems struct {
	Type        string       `json:"type"`
	LinkType    string       `json:"linkType,omitempty"`
	Validations []Validation `json:"validations,omitempty"`
}

// Validation is a Contentful-style field constraint.
type Validation struct {
	Size            *SizeConstraint   `json:"size,omitempty"`
	Range           *RangeConstraint  `json:"range,omitempty"`
	In              []any             `json:"in,omitempty"`
	Regexp          *RegexpConstraint `json:"regexp,omitempty"`
	LinkContentType []string          `json:"linkContentType,omitempty"`
	Unique          bool              `json:"unique,omitempty"`
	Message         string            `json:"message,omitempty"`
}

// SizeConstraint limits string length or array/object size.
type SizeConstraint struct {
	Min *int `json:"min,omitempty"`
	Max *int `json:"max,omitempty"`
}

// RangeConstraint limits numeric values.
type RangeConstraint struct {
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
}

// RegexpConstraint matches a string against a pattern.
type RegexpConstraint struct {
	Pattern string `json:"pattern"`
	Flags   string `json:"flags,omitempty"`
}

// Location is a geographic point.
type Location struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// Fields is a map of field id to locale map (or, after flattening, raw values).
type Fields map[string]any

// Entry is a content entry. Draft holds the working copy; Published is the
// last published snapshot, or nil when the entry is unpublished.
type Entry struct {
	Sys       Sys            `json:"sys"`
	Fields    Fields         `json:"fields"`
	Published *EntrySnapshot `json:"-"`
}

// EntrySnapshot is the published copy of an entry.
type EntrySnapshot struct {
	Sys    Sys    `json:"sys"`
	Fields Fields `json:"fields"`
}

// AssetFile describes a stored binary.
type AssetFile struct {
	URL         string       `json:"url"`
	FileName    string       `json:"fileName"`
	ContentType string       `json:"contentType"`
	Details     AssetDetails `json:"details"`
}

// AssetDetails holds size and optional image dimensions.
type AssetDetails struct {
	Size  int64         `json:"size"`
	Image *ImageDetails `json:"image,omitempty"`
}

// ImageDetails holds pixel dimensions.
type ImageDetails struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Asset is a media or file resource.
type Asset struct {
	Sys       Sys            `json:"sys"`
	Fields    AssetFields    `json:"fields"`
	Published *AssetSnapshot `json:"-"`
}

// AssetFields holds localized asset metadata.
type AssetFields struct {
	Title       map[string]string    `json:"title,omitempty"`
	Description map[string]string    `json:"description,omitempty"`
	File        map[string]AssetFile `json:"file,omitempty"`
}

// AssetSnapshot is the published copy of an asset.
type AssetSnapshot struct {
	Sys    Sys         `json:"sys"`
	Fields AssetFields `json:"fields"`
}

// Collection is a Contentful-style array wrapper.
type Collection struct {
	Sys      Sys `json:"sys"`
	Total    int `json:"total"`
	Skip     int `json:"skip"`
	Limit    int `json:"limit"`
	Items    any `json:"items"`
	Includes any `json:"includes,omitempty"`
}

// Includes holds resolved linked entries and assets.
type Includes struct {
	Entry []map[string]any `json:"Entry,omitempty"`
	Asset []map[string]any `json:"Asset,omitempty"`
}

// ErrorBody is a Contentful-style error payload.
type ErrorBody struct {
	Sys     Sys            `json:"sys"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// CloneFields returns a deep copy of locale-mapped fields via JSON round-trip
// semantics implemented by the caller when needed. This helper copies the top map.
func CloneFields(in Fields) Fields {
	if in == nil {
		return Fields{}
	}
	out := make(Fields, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
