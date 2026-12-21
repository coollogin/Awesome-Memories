package scanner_queue

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFaceRecognitionJobIsNotDeduplicatedAgainstScanJob(t *testing.T) {
	queue := ScannerQueue{
		idle_chan:   make(chan bool, 1),
		in_progress: []ScannerJob{},
		up_next:     []ScannerJob{makeScannerJob(42)},
	}

	onQueue, err := queue.jobOnQueue(&ScannerJob{faceRecognitionAlbumID: 42})
	require.NoError(t, err)
	require.False(t, onQueue)

	faceJob := newFaceRecognitionJob(42)
	require.NoError(t, queue.addJob(&faceJob))
	require.Len(t, queue.up_next, 2)
	require.True(t, queue.up_next[1].isFaceRecognitionJob())
	require.Equal(t, 42, queue.up_next[1].albumID())
}

func TestFaceRecognitionJobDeduplicatesSameAlbumOnly(t *testing.T) {
	inProgress := ScannerJob{faceRecognitionAlbumID: 7}
	queue := ScannerQueue{
		idle_chan:   make(chan bool, 1),
		in_progress: []ScannerJob{inProgress},
		up_next:     []ScannerJob{newFaceRecognitionJob(8)},
	}

	for _, albumID := range []int{7, 8} {
		job := newFaceRecognitionJob(albumID)
		onQueue, err := queue.jobOnQueue(&job)
		require.NoError(t, err)
		require.True(t, onQueue)
	}

	other := newFaceRecognitionJob(9)
	onQueue, err := queue.jobOnQueue(&other)
	require.NoError(t, err)
	require.False(t, onQueue)

	require.NoError(t, queue.addJob(&other))
	require.Len(t, queue.up_next, 2)
	require.Equal(t, 9, queue.up_next[1].albumID())

	duplicate := newFaceRecognitionJob(9)
	require.NoError(t, queue.addJob(&duplicate))
	require.Len(t, queue.up_next, 2)
}

func TestFaceRecognitionJobAlbumIDPrefersMaintenanceAlbum(t *testing.T) {
	faceJob := ScannerJob{faceRecognitionAlbumID: 15}
	require.True(t, faceJob.isFaceRecognitionJob())
	require.Equal(t, 15, faceJob.albumID())

	scanJob := makeScannerJob(15)
	require.False(t, scanJob.isFaceRecognitionJob())
	require.Equal(t, 15, scanJob.albumID())
}

func TestAddFaceRecognitionJobValidatesAlbumAndIgnoresUninitializedQueue(t *testing.T) {
	require.Error(t, AddFaceRecognitionJob(0))
	require.Error(t, AddFaceRecognitionJob(-1))
	require.NoError(t, AddFaceRecognitionJob(42))
}
