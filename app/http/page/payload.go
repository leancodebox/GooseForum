package page

type Payload struct {
	Component Component     `json:"component"`
	Props     any           `json:"props"`
	Meta      Meta          `json:"meta"`
	Layout    LayoutPayload `json:"layout"`
	URL       string        `json:"url"`
	Version   string        `json:"version"`
}

type Meta struct {
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Canonical   string         `json:"canonical,omitempty"`
	PrevURL     string         `json:"prevUrl,omitempty"`
	NextURL     string         `json:"nextUrl,omitempty"`
	Robots      string         `json:"robots,omitempty"`
	OpenGraph   *OpenGraphMeta `json:"openGraph,omitempty"`
	Twitter     *TwitterMeta   `json:"twitter,omitempty"`
	JSONLD      any            `json:"jsonLd,omitempty"`
}

type OpenGraphMeta struct {
	Title         string   `json:"title,omitempty"`
	Description   string   `json:"description,omitempty"`
	Type          string   `json:"type,omitempty"`
	URL           string   `json:"url,omitempty"`
	SiteName      string   `json:"siteName,omitempty"`
	Image         string   `json:"image,omitempty"`
	PublishedTime string   `json:"publishedTime,omitempty"`
	ModifiedTime  string   `json:"modifiedTime,omitempty"`
	Author        string   `json:"author,omitempty"`
	Section       string   `json:"section,omitempty"`
	Tags          []string `json:"tags,omitempty"`
}

type TwitterMeta struct {
	Card        string `json:"card,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
}
