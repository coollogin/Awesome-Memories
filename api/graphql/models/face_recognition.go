package models

type FaceRecognitionMode string

const (
	FaceRecognitionModeInherit  FaceRecognitionMode = "inherit"
	FaceRecognitionModeEnabled  FaceRecognitionMode = "enabled"
	FaceRecognitionModeDisabled FaceRecognitionMode = "disabled"
)

var AllFaceRecognitionMode = []FaceRecognitionMode{
	FaceRecognitionModeInherit,
	FaceRecognitionModeEnabled,
	FaceRecognitionModeDisabled,
}

func (m FaceRecognitionMode) IsValid() bool {
	switch m {
	case FaceRecognitionModeInherit, FaceRecognitionModeEnabled, FaceRecognitionModeDisabled:
		return true
	default:
		return false
	}
}

func (m FaceRecognitionMode) Normalized() FaceRecognitionMode {
	if !m.IsValid() {
		return FaceRecognitionModeInherit
	}
	return m
}
