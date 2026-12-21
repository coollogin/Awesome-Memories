package server

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/photoview/photoview/api/database/backup"
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/maintenance"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/scanner/periodic_scanner"
	"github.com/photoview/photoview/api/scanner/scanner_queue"
	"gorm.io/gorm"
)

type RestoreCoordinator struct {
	gate              *maintenance.Gate
	pauseScanner      func() bool
	resumeScanner     func()
	discardQueuedJobs func()
	changeWorkers     func(int)
	changeInterval    func(time.Duration)
	reloadFaces       func(*gorm.DB) error
}

var _ backup.RestoreCoordinator = (*RestoreCoordinator)(nil)

func NewRestoreCoordinator(gate *maintenance.Gate) *RestoreCoordinator {
	return &RestoreCoordinator{
		gate:              gate,
		pauseScanner:      scanner_queue.PauseScannerQueue,
		resumeScanner:     scanner_queue.ResumeScannerQueue,
		discardQueuedJobs: scanner_queue.ClearScannerQueueUpNext,
		changeWorkers:     scanner_queue.ChangeScannerConcurrentWorkers,
		changeInterval:    periodic_scanner.ChangePeriodicScanInterval,
		reloadFaces: func(db *gorm.DB) error {
			if face_detection.GlobalFaceDetector == nil {
				return nil
			}
			return face_detection.GlobalFaceDetector.ReloadFacesFromDatabase(db)
		},
	}
}

func (c *RestoreCoordinator) EnterMaintenance(ctx context.Context) error {
	if c.gate == nil {
		return errors.New("maintenance gate is not configured")
	}
	err := c.gate.Begin(ctx)
	if errors.Is(err, maintenance.ErrDrainTimeout) {
		return fmt.Errorf("%w: %w", backup.ErrBusy, err)
	}
	return err
}

func (c *RestoreCoordinator) LeaveMaintenance() {
	if c.gate != nil {
		c.gate.End()
	}
}

func (c *RestoreCoordinator) PauseScanner() bool {
	if c.pauseScanner == nil {
		return false
	}
	return c.pauseScanner()
}

func (c *RestoreCoordinator) DiscardQueuedJobs() {
	if c.discardQueuedJobs != nil {
		c.discardQueuedJobs()
	}
}

func (c *RestoreCoordinator) ResumeScanner() {
	if c.resumeScanner != nil {
		c.resumeScanner()
	}
}

func (c *RestoreCoordinator) RefreshRuntime(db *gorm.DB) error {
	siteInfo, err := models.GetSiteInfo(db)
	if err != nil {
		return err
	}
	if c.changeWorkers != nil {
		c.changeWorkers(siteInfo.ConcurrentWorkers)
	}
	if c.changeInterval != nil {
		c.changeInterval(time.Duration(siteInfo.PeriodicScanInterval) * time.Second)
	}
	if c.reloadFaces != nil {
		return c.reloadFaces(db)
	}
	return nil
}
