package scanner_queue

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func resetGlobalScannerQueue(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		global_scanner_queue.mutex.Lock()
		defer global_scanner_queue.mutex.Unlock()
		global_scanner_queue.idle_chan = nil
		global_scanner_queue.in_progress = nil
		global_scanner_queue.up_next = nil
		global_scanner_queue.db = nil
		global_scanner_queue.settings = ScannerQueueSettings{}
		global_scanner_queue.close_chan = nil
		global_scanner_queue.running = false
		global_scanner_queue.paused = false
		global_scanner_queue.completed = 0
	})
}

func TestPauseScannerQueueRejectsNewJobsKeepsQueuedAndClearsOnSuccess(t *testing.T) {
	resetGlobalScannerQueue(t)
	global_scanner_queue = ScannerQueue{
		mutex:     sync.Mutex{},
		idle_chan: make(chan bool, 1),
		settings:  ScannerQueueSettings{max_concurrent_tasks: 1},
		db:        &gorm.DB{},
	}
	require.True(t, PauseScannerQueue())
	require.ErrorIs(t, AddFaceRecognitionJob(7), ErrScannerPaused)

	global_scanner_queue.up_next = []ScannerJob{newFaceRecognitionJob(3)}
	global_scanner_queue.processQueue()
	require.Len(t, global_scanner_queue.up_next, 1)
	require.Empty(t, global_scanner_queue.in_progress)

	ClearScannerQueueUpNext()
	require.Empty(t, global_scanner_queue.up_next)
	ResumeScannerQueue()
}

func TestPauseScannerQueueRefusesWhenJobInProgress(t *testing.T) {
	resetGlobalScannerQueue(t)
	global_scanner_queue = ScannerQueue{
		mutex:       sync.Mutex{},
		idle_chan:   make(chan bool, 1),
		settings:    ScannerQueueSettings{max_concurrent_tasks: 1},
		db:          &gorm.DB{},
		in_progress: []ScannerJob{newFaceRecognitionJob(9)},
	}
	require.False(t, PauseScannerQueue())

	global_scanner_queue.mutex.Lock()
	err := global_scanner_queue.addJob(&ScannerJob{faceRecognitionAlbumID: 10})
	global_scanner_queue.mutex.Unlock()
	require.NoError(t, err)
}

func TestCloseBackgroundWorkerStopsPausedQueueWithQueuedJobs(t *testing.T) {
	resetGlobalScannerQueue(t)
	global_scanner_queue = ScannerQueue{
		mutex:     sync.Mutex{},
		idle_chan: make(chan bool, 1),
		up_next:   []ScannerJob{newFaceRecognitionJob(3)},
		settings:  ScannerQueueSettings{max_concurrent_tasks: 1},
		db:        &gorm.DB{},
		paused:    true,
		running:   true,
	}
	go global_scanner_queue.startBackgroundWorker()

	closed := make(chan struct{})
	go func() {
		CloseScannerQueue()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("CloseScannerQueue hung with a paused queue and queued jobs")
	}
	require.Len(t, global_scanner_queue.up_next, 1)
}
