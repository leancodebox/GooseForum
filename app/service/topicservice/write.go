package topicservice

import (
	"github.com/leancodebox/GooseForum/app/models/forum/topics"
	"github.com/leancodebox/GooseForum/app/models/forum/topicwrite"
)

type FirstPostWrite = topicwrite.FirstPostWrite

var ErrVersionConflict = topicwrite.ErrVersionConflict

func SaveTopicAndFirstPost(input FirstPostWrite) error {
	return topicwrite.SaveTopicAndFirstPost(input)
}

func SaveTopicCategories(topic *topics.Entity, categoryIDs []uint64) error {
	return topicwrite.SaveTopicCategories(topic, categoryIDs)
}

func UpdateTopicStatus(topic *topics.Entity, nextStatus int8) error {
	return topicwrite.UpdateTopicStatus(topic, nextStatus)
}

func UpdateTopicProcessStatus(topic *topics.Entity, nextStatus int8) error {
	return topicwrite.UpdateTopicProcessStatus(topic, nextStatus)
}

func DeleteTopic(topic *topics.Entity) error {
	return topicwrite.DeleteTopic(topic)
}
