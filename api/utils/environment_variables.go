package utils

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/photoview/photoview/api/log"
)

// EnvironmentVariable represents the name of an environment variable used to configure Awesome Memories
type EnvironmentVariable string

// General options
const (
	EnvDevelopmentMode           EnvironmentVariable = "AWESOME_MEMORIES_DEVELOPMENT_MODE"
	EnvServeUI                   EnvironmentVariable = "AWESOME_MEMORIES_SERVE_UI"
	EnvUIPath                    EnvironmentVariable = "AWESOME_MEMORIES_UI_PATH"
	EnvMediaCachePath            EnvironmentVariable = "AWESOME_MEMORIES_MEDIA_CACHE"
	EnvMetadataBackupPath        EnvironmentVariable = "AWESOME_MEMORIES_METADATA_BACKUP_PATH"
	EnvDatabaseBackupPath        EnvironmentVariable = "AWESOME_MEMORIES_DATABASE_BACKUP_PATH"
	EnvFaceRecognitionModelsPath EnvironmentVariable = "AWESOME_MEMORIES_FACE_RECOGNITION_MODELS_PATH"
	EnvMediaProbeTimeout         EnvironmentVariable = "AWESOME_MEMORIES_MEDIA_PROBE_TIMEOUT"
)

// Network related
const (
	EnvListenIP    EnvironmentVariable = "AWESOME_MEMORIES_LISTEN_IP"
	EnvListenPort  EnvironmentVariable = "AWESOME_MEMORIES_LISTEN_PORT"
	EnvAPIEndpoint EnvironmentVariable = "AWESOME_MEMORIES_API_ENDPOINT"
	EnvUIEndpoints EnvironmentVariable = "AWESOME_MEMORIES_UI_ENDPOINTS"
)

// Database related
const (
	EnvDatabaseDriver EnvironmentVariable = "AWESOME_MEMORIES_DATABASE_DRIVER"
	EnvMysqlURL       EnvironmentVariable = "AWESOME_MEMORIES_MYSQL_URL"
	EnvPostgresURL    EnvironmentVariable = "AWESOME_MEMORIES_POSTGRES_URL"
	EnvSqlitePath     EnvironmentVariable = "AWESOME_MEMORIES_SQLITE_PATH"
)

// Feature related
const (
	EnvDisableFaceRecognition    EnvironmentVariable = "AWESOME_MEMORIES_DISABLE_FACE_RECOGNITION"
	EnvDisableVideoEncoding      EnvironmentVariable = "AWESOME_MEMORIES_DISABLE_VIDEO_ENCODING"
	EnvDisableRawProcessing      EnvironmentVariable = "AWESOME_MEMORIES_DISABLE_RAW_PROCESSING"
	EnvVideoHardwareAcceleration EnvironmentVariable = "AWESOME_MEMORIES_VIDEO_HARDWARE_ACCELERATION"
)

// GetName returns the name of the environment variable itself
func (v EnvironmentVariable) GetName() string {
	return string(v)
}

// GetValue returns the value of the environment
func (v EnvironmentVariable) GetValue() string {
	return os.Getenv(string(v))
}

// GetBool returns the environment variable as a boolean (defaults to false if not defined)
func (v EnvironmentVariable) GetBool() bool {
	value := strings.ToLower(os.Getenv(string(v)))
	trueValues := []string{"1", "true"}

	for _, x := range trueValues {
		if value == x {
			return true
		}
	}

	return false
}

// ShouldServeUI whether or not the "serve ui" option is enabled
func ShouldServeUI() bool {
	return EnvServeUI.GetBool()
}

// DevelopmentMode describes whether or not the server is running in development mode,
// and should thus print debug informations and enable other features related to developing.
func DevelopmentMode() bool {
	return EnvDevelopmentMode.GetBool()
}

// MediaProbeTimeout returns the media probing timeout duration.
// Defaults to 5 seconds if AWESOME_MEMORIES_MEDIA_PROBE_TIMEOUT is not set or invalid.
// The value is interpreted as seconds.
func MediaProbeTimeout() time.Duration {
	if val := EnvMediaProbeTimeout.GetValue(); val != "" {
		if seconds, err := strconv.Atoi(val); err == nil && seconds > 0 {
			return time.Duration(seconds) * time.Second
		}
		log.Warn(nil, "Invalid AWESOME_MEMORIES_MEDIA_PROBE_TIMEOUT value, using default 5s", "value", val)
	}
	return 5 * time.Second
}

// UIPath returns the value from where the static UI files are located if SERVE_UI=1
func UIPath() string {
	if path := EnvUIPath.GetValue(); path != "" {
		return path
	}

	return "./ui"
}
