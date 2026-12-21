package utils

import (
	"strings"
	"testing"
	"time"
)

func TestEnvironmentVariableNamesUseAwesomeMemoriesPrefix(t *testing.T) {
	vars := []EnvironmentVariable{
		EnvDevelopmentMode,
		EnvServeUI,
		EnvUIPath,
		EnvMediaCachePath,
		EnvMetadataBackupPath,
		EnvDatabaseBackupPath,
		EnvFaceRecognitionModelsPath,
		EnvMediaProbeTimeout,
		EnvListenIP,
		EnvListenPort,
		EnvAPIEndpoint,
		EnvUIEndpoints,
		EnvDatabaseDriver,
		EnvMysqlURL,
		EnvPostgresURL,
		EnvSqlitePath,
		EnvDisableFaceRecognition,
		EnvDisableVideoEncoding,
		EnvDisableRawProcessing,
		EnvVideoHardwareAcceleration,
	}

	for _, env := range vars {
		name := env.GetName()
		if !strings.HasPrefix(name, "AWESOME_MEMORIES_") {
			t.Errorf("environment variable %q does not use AWESOME_MEMORIES_ prefix", name)
		}
	}
}

func TestMediaProbeTimeoutReadsAwesomeMemoriesEnv(t *testing.T) {
	t.Setenv("PHOTOVIEW_MEDIA_PROBE_TIMEOUT", "7")
	t.Setenv("AWESOME_MEMORIES_MEDIA_PROBE_TIMEOUT", "9")

	if got := MediaProbeTimeout(); got != 9*time.Second {
		t.Fatalf("MediaProbeTimeout() = %s, want 9s", got)
	}
}

func TestMediaProbeTimeoutIgnoresLegacyPrefix(t *testing.T) {
	t.Setenv("PHOTOVIEW_MEDIA_PROBE_TIMEOUT", "9")
	t.Setenv("AWESOME_MEMORIES_MEDIA_PROBE_TIMEOUT", "")

	if got := MediaProbeTimeout(); got != 5*time.Second {
		t.Fatalf("MediaProbeTimeout() = %s, want default 5s", got)
	}
}
