package pageConfig

import "encoding/json"

type TemplateOverride struct {
	Body      string `json:"body"`
	Revision  uint64 `json:"revision"`
	UpdatedAt int64  `json:"updatedAt"`
	UpdatedBy uint64 `json:"updatedBy"`
}

func ReadTemplate(key string) (TemplateOverride, error) {
	var row Entity
	var result TemplateOverride
	query := builder().Where("page_type = ?", key).Limit(1).Find(&row)
	if query.Error != nil || query.RowsAffected == 0 {
		return result, query.Error
	}
	err := json.Unmarshal([]byte(row.Config), &result)
	return result, err
}
