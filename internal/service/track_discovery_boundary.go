package service

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/repository"
)

//go:embed scenic_boundaries/summer_palace.json
var summerPalaceBoundary json.RawMessage

type DiscoverScenicBoundary struct {
	SpotID   string                     `json:"spot_id"`
	Boundary *models.ScenicBoundaryData `json:"boundary"`
}

// DiscoverySpotBoundary reads curated planning data only, without making provider requests.
func (s *TrackService) DiscoverySpotBoundary(ctx context.Context, spotID string) (*DiscoverScenicBoundary, error) {
	if s.scenicCatalog == nil || !s.scenicCatalog.Enabled() {
		return nil, repository.ErrNotFound
	}
	spot, err := s.scenicCatalog.spots.GetScenicSpot(ctx, strings.TrimSpace(spotID))
	if err != nil {
		return nil, err
	}
	if !scenicSpotClientVisible(spot) {
		return nil, repository.ErrNotFound
	}
	state, err := s.scenicCatalog.scenicBoundaryState(ctx, spot)
	if err != nil {
		return nil, err
	}
	return &DiscoverScenicBoundary{SpotID: spot.ID, Boundary: state.Boundary}, nil
}

func pilotScenicBoundary(spot *models.ScenicSpot) *models.ScenicBoundaryData {
	if strings.TrimSpace(spot.Name) == "颐和园" {
		// Bind the pilot to the park, not other similarly named POIs or an unlocated catalog entry.
		point := scenicMapPoint(spot.Latitude, spot.Longitude, spot.CoordinateSystem)
		if point != nil && point.Latitude >= 39.976 && point.Latitude <= 40.008 &&
			point.Longitude >= 116.249 && point.Longitude <= 116.290 {
			var data models.ScenicBoundaryData
			if json.Unmarshal(summerPalaceBoundary, &data) == nil {
				return &data
			}
		}
	}
	return nil
}

func (s *ScenicSpotCatalogService) filterSpotsWithBoundary(ctx context.Context, candidates []*models.ScenicSpot) ([]*models.ScenicSpot, error) {
	ids := make([]string, 0, len(candidates))
	for _, spot := range candidates {
		ids = append(ids, spot.ID)
	}
	saved, err := s.spots.ScenicSpotBoundaryIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := candidates[:0]
	for _, spot := range candidates {
		if saved[spot.ID] || pilotScenicBoundary(spot) != nil {
			out = append(out, spot)
		}
	}
	return out, nil
}
