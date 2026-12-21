package metadata

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"time"
)

// SourceFingerprints identifies the exact media and sidecar contents inspected
// by metadata sync so unchanged files can be skipped on rescan.
type SourceFingerprints struct {
	Media          string
	Sidecar        string
	SidecarPresent bool
	SidecarModTime time.Time
}

func ReadSourceFingerprints(mediaPath string, fileInfo os.FileInfo) (SourceFingerprints, error) {
	var fp SourceFingerprints
	if fileInfo == nil {
		info, err := os.Stat(mediaPath)
		if err != nil {
			return fp, fmt.Errorf("stat media %q: %w", mediaPath, err)
		}
		fileInfo = info
	}
	fp.Media = mediaFingerprint(fileInfo)

	sidecarPath := mediaPath + ".xmp"
	data, err := os.ReadFile(sidecarPath)
	if errors.Is(err, os.ErrNotExist) {
		return fp, nil
	}
	if err != nil {
		return fp, fmt.Errorf("read sidecar %q: %w", sidecarPath, err)
	}
	sidecarInfo, err := os.Stat(sidecarPath)
	if err != nil {
		return fp, fmt.Errorf("stat sidecar %q: %w", sidecarPath, err)
	}

	sum := md5.Sum(data)
	fp.Sidecar = hex.EncodeToString(sum[:])
	fp.SidecarPresent = true
	fp.SidecarModTime = sidecarInfo.ModTime()
	return fp, nil
}

func mediaFingerprint(info os.FileInfo) string {
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}
