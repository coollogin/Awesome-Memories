package scanner_task

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanProgressPhasesAndCounts(t *testing.T) {
	progress := NewScanProgress()
	require.Equal(t, ScanProgressSnapshot{}, progress.Snapshot())

	progress.BeginPhase(ScanFilePhaseChecking, 3)
	require.Equal(t, ScanProgressSnapshot{
		Phase:     ScanFilePhaseChecking,
		Completed: 0,
		Total:     3,
	}, progress.Snapshot())

	progress.Advance()
	progress.Advance()
	require.Equal(t, ScanProgressSnapshot{
		Phase:     ScanFilePhaseChecking,
		Completed: 2,
		Total:     3,
	}, progress.Snapshot())

	progress.Advance()
	progress.Advance()
	require.Equal(t, ScanProgressSnapshot{
		Phase:     ScanFilePhaseChecking,
		Completed: 3,
		Total:     3,
	}, progress.Snapshot())

	progress.BeginPhase(ScanFilePhaseProcessing, 1)
	require.Equal(t, ScanProgressSnapshot{
		Phase:     ScanFilePhaseProcessing,
		Completed: 0,
		Total:     1,
	}, progress.Snapshot())

	progress.Advance()
	require.Equal(t, ScanProgressSnapshot{
		Phase:     ScanFilePhaseProcessing,
		Completed: 1,
		Total:     1,
	}, progress.Snapshot())
}

func TestNilScanProgressIsSafe(t *testing.T) {
	var progress *ScanProgress
	progress.BeginPhase(ScanFilePhaseChecking, 2)
	progress.Advance()

	require.Equal(t, ScanProgressSnapshot{}, progress.Snapshot())
}

func TestTaskContextScanProgressRoundTrip(t *testing.T) {
	ctx := TaskContext{Context: context.Background()}
	require.Nil(t, GetScanProgress(ctx))

	progress := NewScanProgress()
	ctx = WithScanProgress(ctx, progress)
	require.Same(t, progress, GetScanProgress(ctx))

	require.Nil(t, GetScanProgress(TaskContext{}))
}
