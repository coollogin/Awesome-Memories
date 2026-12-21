package models

import "time"

type MetadataView struct {
	MediaID      int                   `json:"mediaId"`
	Revision     int                   `json:"revision"`
	SyncStatus   string                `json:"syncStatus"`
	Tags         []MetadataTag         `json:"tags"`
	Descriptions []MetadataDescription `json:"descriptions"`
	Conflicts    []MetadataConflict    `json:"conflicts"`
}

type MetadataTag struct {
	Value      string    `json:"value"`
	Origin     string    `json:"origin"`
	ObservedAt time.Time `json:"observedAt"`
}

type MetadataDescription struct {
	Lang       string    `json:"lang"`
	Text       string    `json:"text"`
	Origin     string    `json:"origin"`
	IsDefault  bool      `json:"isDefault"`
	ObservedAt time.Time `json:"observedAt"`
}

type MetadataConflict struct {
	Field  string `json:"field"`
	Lang   string `json:"lang"`
	Reason string `json:"reason"`
}
