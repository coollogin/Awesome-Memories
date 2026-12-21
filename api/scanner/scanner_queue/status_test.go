package scanner_queue

import (
	"sync"
	"testing"

	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/stretchr/testify/require"
)

func TestScannerQueueStatusEmpty(t *testing.T) {
	queue := ScannerQueue{}

	require.Equal(t, ScannerQueueStatus{}, queue.status())
}

func TestScannerQueueStatusTracksQueuedDuplicateAndCompletedJobs(t *testing.T) {
	queue := ScannerQueue{
		idle_chan: make(chan bool, 1),
	}

	first := makeScannerJob(1)
	second := makeScannerJob(2)
	require.NoError(t, queue.addJob(&first))
	require.NoError(t, queue.addJob(&second))
	require.NoError(t, queue.addJob(&first))

	status := queue.status()
	require.True(t, status.Active)
	require.Equal(t, 0, status.InProgress)
	require.Equal(t, 2, status.Waiting)
	require.Equal(t, 0, status.Completed)
	require.Equal(t, 2, status.Total)

	queue.in_progress = append(queue.in_progress, queue.up_next[0])
	queue.up_next = queue.up_next[1:]
	queue.completeJob(first)

	status = queue.status()
	require.True(t, status.Active)
	require.Equal(t, 0, status.InProgress)
	require.Equal(t, 1, status.Waiting)
	require.Equal(t, 1, status.Completed)
	require.Equal(t, 2, status.Total)

	queue.in_progress = append(queue.in_progress, queue.up_next[0])
	queue.up_next = nil
	queue.completeJob(second)

	status = queue.status()
	require.False(t, status.Active)
	require.Equal(t, 0, status.InProgress)
	require.Equal(t, 0, status.Waiting)
	require.Equal(t, 2, status.Completed)
	require.Equal(t, 2, status.Total)
	require.Empty(t, status.FilePhase)
	require.Equal(t, 0, status.FilesCompleted)
	require.Equal(t, 0, status.FilesTotal)
}

func TestScannerQueueStatusResetsCountersWhenNewRunStarts(t *testing.T) {
	queue := ScannerQueue{
		idle_chan: make(chan bool, 1),
		completed: 3,
	}

	next := makeScannerJob(10)
	require.NoError(t, queue.addJob(&next))

	status := queue.status()
	require.True(t, status.Active)
	require.Equal(t, 1, status.Waiting)
	require.Equal(t, 0, status.Completed)
	require.Equal(t, 1, status.Total)
}

func TestClearScannerQueueUpNextResetsIdleRunCounters(t *testing.T) {
	resetGlobalScannerQueue(t)
	global_scanner_queue = ScannerQueue{
		mutex:     sync.Mutex{},
		idle_chan: make(chan bool, 1),
		up_next:   []ScannerJob{newFaceRecognitionJob(4)},
		completed: 2,
	}

	ClearScannerQueueUpNext()

	require.Equal(t, ScannerQueueStatus{}, GetScannerQueueStatus())
}

func TestGetScannerQueueStatusSnapshotsRunningQueue(t *testing.T) {
	resetGlobalScannerQueue(t)
	global_scanner_queue = ScannerQueue{
		mutex:       sync.Mutex{},
		idle_chan:   make(chan bool, 1),
		in_progress: []ScannerJob{newFaceRecognitionJob(1)},
		up_next:     []ScannerJob{newFaceRecognitionJob(2), newFaceRecognitionJob(3)},
		completed:   4,
	}

	require.Equal(t, ScannerQueueStatus{
		Active:     true,
		InProgress: 1,
		Waiting:    2,
		Completed:  4,
		Total:      7,
	}, GetScannerQueueStatus())
}

func TestScannerQueueStatusReportsFirstActiveAlbumFileProgress(t *testing.T) {
	queue := ScannerQueue{idle_chan: make(chan bool, 1)}

	first := makeScannerJob(2)
	first.progress.BeginPhase(scanner_task.ScanFilePhaseChecking, 10)
	first.progress.Advance()
	first.progress.Advance()

	second := makeScannerJob(3)
	second.progress.BeginPhase(scanner_task.ScanFilePhaseProcessing, 5)
	second.progress.Advance()

	queue.in_progress = []ScannerJob{
		newFaceRecognitionJob(1),
		first,
		second,
	}
	queue.up_next = []ScannerJob{makeScannerJob(4)}
	queue.completed = 2

	status := queue.status()
	require.Equal(t, ScannerQueueStatus{
		Active:         true,
		InProgress:     3,
		Waiting:        1,
		Completed:      2,
		Total:          6,
		FilePhase:      scanner_task.ScanFilePhaseChecking,
		FilesCompleted: 2,
		FilesTotal:     10,
	}, status)

	queue.in_progress = []ScannerJob{
		newFaceRecognitionJob(1),
		second,
	}

	status = queue.status()
	require.Equal(t, scanner_task.ScanFilePhaseProcessing, status.FilePhase)
	require.Equal(t, 1, status.FilesCompleted)
	require.Equal(t, 5, status.FilesTotal)
}

func TestScannerQueueStatusOmitsFileProgressForFaceJobsAndEmptyAlbums(t *testing.T) {
	queue := ScannerQueue{idle_chan: make(chan bool, 1)}

	emptyAlbum := makeScannerJob(2)
	emptyAlbum.progress.BeginPhase(scanner_task.ScanFilePhaseChecking, 0)

	queue.in_progress = []ScannerJob{
		newFaceRecognitionJob(1),
		emptyAlbum,
	}

	status := queue.status()
	require.True(t, status.Active)
	require.Empty(t, status.FilePhase)
	require.Equal(t, 0, status.FilesCompleted)
	require.Equal(t, 0, status.FilesTotal)
}
