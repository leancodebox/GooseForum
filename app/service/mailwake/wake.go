package mailwake

// Queue coalescing happens in the mail worker; publishing must not block posting.
var Events = make(chan uint64, 4096)

func ScheduleInteraction(id uint64) {
	select {
	case Events <- id:
	default:
	}
}
