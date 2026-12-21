package scanner_tasks

import (
	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/log"
	"github.com/photoview/photoview/api/metadata"
	"github.com/photoview/photoview/api/scanner/scanner_task"
)

type MetadataTask struct {
	scanner_task.ScannerTaskBase
}

func (t MetadataTask) AfterMediaFound(ctx scanner_task.TaskContext, media *models.Media, newMedia bool) error {
	service := metadata.NewService(ctx.GetDB(), metadata.ExifToolCodec{})
	if err := service.SyncMediaIfChanged(ctx, media); err != nil {
		log.Warn(ctx, "metadata import/sync failed", "title", media.Title, "error", err, "path", media.Path)
	}
	return nil
}
