package metadata

import (
	"errors"
	"path/filepath"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/utils"
)

var (
	ErrWriteBackPlanStale        = errors.New("metadata write-back plan is stale")
	ErrWriteBackBlocked          = errors.New("metadata write-back blocked")
	ErrExternalOverwriteRequired = errors.New("external overwrite confirmation required")
)

type WriteBackTarget struct {
	Kind   string
	Path   string
	Action string
	Reason string
}

type WriteBackIssue struct {
	Code    string
	Field   string
	Lang    string
	Message string
}

type WriteBackDiff struct {
	Target   string
	Field    string
	Lang     string
	Current  string
	Proposed string
}

type WriteBackPlan struct {
	MediaID                   int
	Revision                  int
	Fingerprint               string
	CanExecute                bool
	RequiresExternalOverwrite bool
	Targets                   []WriteBackTarget
	Blockers                  []WriteBackIssue
	Warnings                  []WriteBackIssue
	Diff                      []WriteBackDiff
}

type WriteBackResult struct {
	LedgerID     uint
	Status       string
	ManifestPath string
	Metadata     *models.MetadataView
}

type writeBackPlanState struct {
	Plan         *WriteBackPlan
	Canonical    CanonicalMetadata
	MediaHash    string
	SidecarHash  string
	Capabilities EmbeddedCapabilities
}

func MetadataBackupRoot() (string, error) {
	if root := utils.EnvMetadataBackupPath.GetValue(); root != "" {
		return root, nil
	}
	cachePath := utils.MediaCachePath()
	if cachePath == "" {
		return "", errors.New("metadata backup root: media cache path is empty")
	}
	return filepath.Join(cachePath, "metadata-backups"), nil
}
