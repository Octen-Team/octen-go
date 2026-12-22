package octen

import (
	"encoding/json"
	"strconv"
	"unicode/utf8"
)

const (
	extractMaxURLs      = 20
	extractMaxURLLength = 2048
)

// ExtractLinksOptions asks for the links found on each page. An empty value (&ExtractLinksOptions{})
// is sent as {} and uses the server defaults; nil leaves links out.
type ExtractLinksOptions struct {
	Scope    *string `json:"scope,omitempty" enum:"prefer_internal,prefer_external"`
	MaxLinks *int    `json:"max_links,omitempty"`
}

// ExtractHTMLOptions asks for each page's HTML: Type "raw" (the default) as fetched, "sanitized"
// without scripts and script-related content such as inline event handlers. An empty value
// (&ExtractHTMLOptions{}) is sent as {} and means raw; nil leaves HTML out.
type ExtractHTMLOptions struct {
	Type *string `json:"type,omitempty" enum:"raw,sanitized"`
}

// ExtractBrandOptions asks for the brand information detected on each page. It has no fields:
// &ExtractBrandOptions{} is sent as {}; nil leaves brand information out. Detection can take longer,
// so raise Timeout accordingly.
type ExtractBrandOptions struct{}

// ExtractParams is the request body of Extract. URLs must hold 1 to 20 URLs, each non-blank and at
// most 2048 characters. Timeout is the per-URL limit on the server, not the HTTP timeout of the call.
type ExtractParams struct {
	URLs          []string             `json:"urls"`
	Mode          *string              `json:"mode,omitempty" enum:"standard,advanced,auto"`
	Query         *string              `json:"query,omitempty"`
	MaxAgeSeconds *int                 `json:"max_age_seconds,omitempty"`
	Format        *string              `json:"format,omitempty" enum:"markdown,text"`
	Timeout       *int                 `json:"timeout,omitempty"`
	IncludeImages *bool                `json:"include_images,omitempty"`
	IncludeVideos *bool                `json:"include_videos,omitempty"`
	IncludeAudio  *bool                `json:"include_audio,omitempty"`
	IncludeLinks  *ExtractLinksOptions `json:"include_links,omitempty"`
	IncludeHTML   *ExtractHTMLOptions  `json:"include_html,omitempty"`
	IncludeBrand  *ExtractBrandOptions `json:"include_brand,omitempty"`
}

// validate counts URL length in Unicode code points, like the TypeScript SDK.
func (p ExtractParams) validate() error {
	if len(p.URLs) == 0 || len(p.URLs) > extractMaxURLs {
		return &ValidationError{Field: "urls", Message: "urls is required and must hold 1 to " + strconv.Itoa(extractMaxURLs) + " URLs."}
	}
	for i, u := range p.URLs {
		field := "urls[" + strconv.Itoa(i) + "]"
		if isBlank(&u) {
			return &ValidationError{Field: field, Message: field + " must be a non-empty string."}
		}
		if utf8.RuneCountInString(u) > extractMaxURLLength {
			return &ValidationError{Field: field, Message: field + " is longer than " + strconv.Itoa(extractMaxURLLength) + " characters."}
		}
	}
	return nil
}

// ExtractMediaResource is an image, video or audio resource found on the page.
type ExtractMediaResource struct {
	URL string `json:"url,omitempty"`
}

// ExtractLink is a link found on the page.
type ExtractLink struct {
	URL        string `json:"url,omitempty"`
	AnchorText string `json:"anchor_text,omitempty"`
	IsExternal bool   `json:"is_external,omitempty"`
}

// ExtractHTML is the page's HTML of the requested Type, cut at 10 MiB. A response holds at most
// 50 MiB of HTML.
type ExtractHTML struct {
	Content string `json:"content,omitempty"`
}

// ExtractBrand is the brand information detected on a page; ExtractResult.Brand is nil when it was
// not asked for or none was detected. ColorScheme is "light" or "dark". Name, ColorScheme and Logo
// can be nil on their own, and Fonts is empty when none are detected.
type ExtractBrand struct {
	Name        *string                 `json:"name,omitempty"`
	ColorScheme *string                 `json:"color_scheme,omitempty"`
	Logo        *ExtractBrandLogo       `json:"logo,omitempty"`
	Colors      *ExtractBrandColors     `json:"colors,omitempty"`
	Fonts       []ExtractBrandFont      `json:"fonts,omitempty"`
	Confidence  *ExtractBrandConfidence `json:"confidence,omitempty"`
}

// ExtractBrandLogo is the primary logo. URL is a data URI when the logo is an inline SVG.
type ExtractBrandLogo struct {
	URL string `json:"url,omitempty"`
}

// ExtractBrandColors holds the brand colors as uppercase hex codes (#RRGGBB); each is nil when it
// cannot be determined.
type ExtractBrandColors struct {
	Primary    *string `json:"primary,omitempty"`
	Secondary  *string `json:"secondary,omitempty"`
	Accent     *string `json:"accent,omitempty"`
	Background *string `json:"background,omitempty"`
	Text       *string `json:"text,omitempty"`
	Link       *string `json:"link,omitempty"`
}

// ExtractBrandFont is a font used on the page. Role is "heading", "body" or "code", and nil when it
// cannot be determined.
type ExtractBrandFont struct {
	Family string  `json:"family,omitempty"`
	Role   *string `json:"role,omitempty"`
}

// ExtractBrandConfidence is the detection confidence; Overall is "high", "medium" or "low".
type ExtractBrandConfidence struct {
	Overall string `json:"overall,omitempty"`
}

// ExtractPageStructure is the detected page structure; Secondary is nil when no sub-type applies.
type ExtractPageStructure struct {
	Primary   string  `json:"primary,omitempty"`
	Secondary *string `json:"secondary,omitempty"`
}

// ExtractCategory is the detected content category; Secondary is nil when no sub-category applies.
type ExtractCategory struct {
	Primary   string  `json:"primary,omitempty"`
	Secondary *string `json:"secondary,omitempty"`
}

// ExtractResult is the result for one URL. Status is "success" or "failed"; a failed item carries
// ErrorMessage and is not billed. ResolvedMode is the mode a successful URL is billed at.
// PageStructure and Category are nil when the server cannot determine them. HTML is nil when it was
// not asked for or none is available; Meta.Warning says why.
type ExtractResult struct {
	URL             string                 `json:"url,omitempty"`
	Status          string                 `json:"status,omitempty"`
	ResolvedMode    string                 `json:"resolved_mode,omitempty"`
	Title           *string                `json:"title,omitempty"`
	FullContent     *string                `json:"full_content,omitempty"`
	Highlights      []string               `json:"highlights,omitempty"`
	TimePublished   *string                `json:"time_published,omitempty"`
	TimeLastCrawled string                 `json:"time_last_crawled,omitempty"`
	PageStructure   *ExtractPageStructure  `json:"page_structure,omitempty"`
	Category        *ExtractCategory       `json:"category,omitempty"`
	Favicon         *string                `json:"favicon,omitempty"`
	CoverImage      *ExtractMediaResource  `json:"cover_image,omitempty"`
	Images          []ExtractMediaResource `json:"images,omitempty"`
	Videos          []ExtractMediaResource `json:"videos,omitempty"`
	Audio           []ExtractMediaResource `json:"audio,omitempty"`
	Links           []ExtractLink          `json:"links,omitempty"`
	HTML            *ExtractHTML           `json:"html,omitempty"`
	Brand           *ExtractBrand          `json:"brand,omitempty"`
	ErrorMessage    string                 `json:"error_message,omitempty"`
}

// ExtractData is the data object of an Extract response.
type ExtractData struct {
	Results []ExtractResult `json:"results,omitempty"`
}

// ExtractSuccessfulByMode counts the successful URLs by the mode they are billed at.
type ExtractSuccessfulByMode struct {
	StandardURLs int `json:"standard_urls,omitempty"`
	AdvancedURLs int `json:"advanced_urls,omitempty"`
}

// ExtractUsage reports what an Extract call is billed for; failed URLs are not counted as successful.
type ExtractUsage struct {
	TotalURLs        int                      `json:"total_urls,omitempty"`
	SuccessfulURLs   int                      `json:"successful_urls,omitempty"`
	SuccessfulByMode *ExtractSuccessfulByMode `json:"successful_by_mode,omitempty"`
}

// ExtractMeta is the meta object of an Extract response.
type ExtractMeta struct {
	Usage   *ExtractUsage `json:"usage,omitempty"`
	Latency float64       `json:"latency,omitempty"`
	Warning *string       `json:"warning,omitempty"`
}

// ExtractResponse is the response of Extract.
type ExtractResponse struct {
	Code      json.RawMessage `json:"code,omitempty"`
	Msg       *string         `json:"msg,omitempty"`
	RequestID string          `json:"request_id"`
	Data      *ExtractData    `json:"data,omitempty"`
	Meta      *ExtractMeta    `json:"meta,omitempty"`

	raw []byte
}

// RawJSON returns the response body exactly as received, including fields this SDK does not model.
func (r *ExtractResponse) RawJSON() []byte { return r.raw }
