package models

import (
	"encoding/json"
	"time"
)

type ScenicBoundaryData struct {
	CoordinateSystem string          `json:"coordinate_system" bson:"coordinate_system"`
	Source           string          `json:"source" bson:"source"`
	SourceID         string          `json:"source_id" bson:"source_id,omitempty"`
	SourceURL        string          `json:"source_url,omitempty" bson:"source_url,omitempty"`
	Revision         string          `json:"revision,omitempty" bson:"revision,omitempty"`
	Geometry         json.RawMessage `json:"geometry" bson:"geometry"`
}

type ScenicSpotBoundary struct {
	SpotID    string             `json:"spot_id" bson:"_id"`
	Version   int64              `json:"version" bson:"version"`
	UpdatedAt time.Time          `json:"updated_at" bson:"updated_at"`
	UpdatedBy string             `json:"updated_by" bson:"updated_by"`
	Data      ScenicBoundaryData `json:"boundary" bson:"boundary"`
}
