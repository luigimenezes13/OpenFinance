package events

// Recorder keeps the events an aggregate root recorded until they are pulled.
type Recorder struct {
	recorded []Event
}

func (r *Recorder) Record(event Event) {
	r.recorded = append(r.recorded, event)
}

// Pull returns the recorded events and forgets them, so each one is published once.
func (r *Recorder) Pull() []Event {
	pulled := r.recorded
	r.recorded = nil
	return pulled
}
