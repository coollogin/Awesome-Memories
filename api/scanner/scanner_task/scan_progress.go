package scanner_task

import "sync"

const (
	ScanFilePhaseChecking   = "checking"
	ScanFilePhaseProcessing = "processing"
)

type ScanProgressSnapshot struct {
	Phase     string
	Completed int
	Total     int
}

type ScanProgress struct {
	mutex    sync.RWMutex
	snapshot ScanProgressSnapshot
}

func NewScanProgress() *ScanProgress {
	return &ScanProgress{}
}

func (p *ScanProgress) BeginPhase(phase string, total int) {
	if p == nil {
		return
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.snapshot = ScanProgressSnapshot{
		Phase: phase,
		Total: total,
	}
}

func (p *ScanProgress) Advance() {
	if p == nil {
		return
	}

	p.mutex.Lock()
	defer p.mutex.Unlock()

	if p.snapshot.Completed < p.snapshot.Total {
		p.snapshot.Completed++
	}
}

func (p *ScanProgress) Snapshot() ScanProgressSnapshot {
	if p == nil {
		return ScanProgressSnapshot{}
	}

	p.mutex.RLock()
	defer p.mutex.RUnlock()

	return p.snapshot
}
