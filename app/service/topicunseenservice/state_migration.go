package topicunseenservice

import "errors"

// MergeTrackingState retains the latest activity and seen timestamps.
func MergeTrackingState(previous, incoming []byte) ([]byte, error) {
	next, ok := decodeTracking(incoming)
	if !ok {
		return nil, errors.New("invalid topic tracking state")
	}
	if previous == nil {
		return incoming, nil
	}
	current, ok := decodeTracking(previous)
	if !ok {
		return nil, errors.New("invalid topic tracking state")
	}
	if current.LastActiveAt.After(next.LastActiveAt) {
		next.LastActiveAt = current.LastActiveAt
	}
	if current.LastSeenAt.After(next.LastSeenAt) {
		next.LastSeenAt = current.LastSeenAt
	}
	return encodeTracking(next), nil
}

// MergeVisitState retains the largest post ID seen for a topic.
func MergeVisitState(previous, incoming []byte) ([]byte, error) {
	next, ok := decodeVisit(incoming)
	if !ok {
		return nil, errors.New("invalid topic visit state")
	}
	if previous == nil {
		return incoming, nil
	}
	current, ok := decodeVisit(previous)
	if !ok {
		return nil, errors.New("invalid topic visit state")
	}
	return encodeVisit(max(current, next)), nil
}
