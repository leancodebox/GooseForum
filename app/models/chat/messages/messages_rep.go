package messages

func GetLatestByConvId(convId uint64, limit int) []Entity {
	var entities []Entity
	builder().Where("conv_id = ?", convId).Order("id DESC").Limit(limit).Find(&entities)
	return entities
}

func GetBeforeId(convId uint64, beforeId uint64, limit int) []Entity {
	var entities []Entity
	builder().Where("conv_id = ? AND id < ?", convId, beforeId).Order("id DESC").Limit(limit).Find(&entities)
	return entities
}

func GetAfterId(convId uint64, afterId uint64, limit int) []Entity {
	var entities []Entity
	builder().Where("conv_id = ? AND id > ?", convId, afterId).Order("id ASC").Limit(limit).Find(&entities)
	return entities
}
