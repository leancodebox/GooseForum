package pageConfig

const IPLocationSettings = "ipLocation"

type IPLocationConfig struct {
	Provider  string                `json:"provider"`
	XDBFormat string                `json:"xdbFormat,omitempty"`
	XDBFields []string              `json:"xdbFields,omitempty"`
	Files     map[string]IPDatabase `json:"files"`
	Revision  string                `json:"revision"`
	UpdatedAt int64                 `json:"updatedAt"`
}

type IPDatabase struct {
	ID     string `json:"id,omitempty"`
	Digest string `json:"digest"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
}
