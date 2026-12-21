package metadata

import (
	"testing"
	"time"
)

func TestLockMediaSerializesSameIDAndAllowsDifferentIDs(t *testing.T) {
	const mediaID = 424242

	unlockFirst := lockMedia(mediaID)

	acquired := make(chan struct{})
	go func() {
		unlockSecond := lockMedia(mediaID)
		unlockSecond()
		close(acquired)
	}()

	select {
	case <-acquired:
		unlockFirst()
		t.Fatal("second lock for the same media ID acquired before the first was released")
	case <-time.After(50 * time.Millisecond):
	}

	unlockFirst()
	select {
	case <-acquired:
	case <-time.After(2 * time.Second):
		t.Fatal("second lock for the same media ID was not acquired after release")
	}

	unlockA := lockMedia(mediaID + 1)
	defer unlockA()
	unlockB := lockMedia(mediaID + 2)
	unlockB()
}
