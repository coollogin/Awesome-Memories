package exiftool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func writeUpdateScript(t *testing.T, output string) (scriptPath string, logPath string) {
	t.Helper()

	dir := t.TempDir()
	logPath = filepath.Join(dir, "args.log")
	scriptPath = filepath.Join(dir, "fake-exiftool.sh")
	content := "#!/bin/sh\n" +
		"printf '%s\\0' \"$@\" > " + logPath + "\n" +
		"printf '%s\\n' '" + output + "'\n"
	require.NoError(t, os.WriteFile(scriptPath, []byte(content), 0o755))

	return scriptPath, logPath
}

func TestUpdateFilePassesOneShotArguments(t *testing.T) {
	scriptPath, logPath := writeUpdateScript(t, "1 image files updated")
	target := filepath.Join(t.TempDir(), "photo with space.jpg")

	tool := &Exiftool{path: scriptPath}
	err := tool.UpdateFile(target, "-XMP-dc:Subject=-dash", "-XMP-dc:Description=value")
	require.NoError(t, err)

	raw, err := os.ReadFile(logPath)
	require.NoError(t, err)
	parts := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	require.Equal(t, []string{
		"-overwrite_original",
		"-XMP-dc:Subject=-dash",
		"-XMP-dc:Description=value",
		target,
	}, parts)
}

func TestUpdateFileRequiresUpdatedOutputAndHidesArgumentValues(t *testing.T) {
	scriptPath, _ := writeUpdateScript(t, "0 image files updated")
	target := filepath.Join(t.TempDir(), "photo.jpg")

	tool := &Exiftool{path: scriptPath}
	err := tool.UpdateFile(target, "-XMP-dc:Subject=-dash", "-XMP-dc:Description=secret-value")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "-dash")
	require.NotContains(t, err.Error(), "secret-value")
}
