package metadata

import "sync"

var mediaLocks sync.Map

func lockMedia(mediaID int) func() {
	value, _ := mediaLocks.LoadOrStore(mediaID, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}
