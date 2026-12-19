// Package system holds what Adar asks of the system it runs on, besides git: the folders and files it is asked to
// open, administrator rights, the settings and recent repositories, the watcher. It mirrors src/main/system and
// the small modules of src/main.
package system

// OpenRequests queues the folders and files Adar is asked to open (the adar command, the Dock, launch arguments,
// a second instance) until the window takes them; then it hands each new one over at once.
type OpenRequests struct {
	// not ported
}

// Request queues path (made absolute and clean; duplicates collapse while queued, blank ones are dropped).
func (q *OpenRequests) Request(path string) {
	// not ported
}

// Take returns what waited and hands each later request to push.
func (q *OpenRequests) Take(push func(path string)) []string {
	// not ported
	return nil
}

// Pause queues requests again until the next Take (the window went away).
func (q *OpenRequests) Pause() {
	// not ported
}
