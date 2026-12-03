package repository

import (
	"context"

	"github.com/tongyichu/track_server/internal/models"
)

type ScenicSpotListFilter struct {
	CityCodes          []string
	RelatedCitySpotIDs []string
	Query              string
	Status             string
	Cursor             string
	Limit              int
	Missing            string
	VisibleOnly        bool
}

type ScenicSpotRepository interface {
	CreateScenicSpot(context.Context, *models.ScenicSpot) error
	GetScenicSpot(context.Context, string) (*models.ScenicSpot, error)
	GetScenicSpots(context.Context, []string) (map[string]*models.ScenicSpot, error)
	FindScenicSpotBySource(context.Context, string, string) (*models.ScenicSpot, error)
	ListScenicSpots(context.Context, ScenicSpotListFilter) ([]*models.ScenicSpot, int64, error)
	ListScenicMapSpots(context.Context, models.TrackMapBBox) ([]*models.ScenicSpot, error)
	UpdateScenicSpot(context.Context, *models.ScenicSpot, int64) error
	GetScenicSpotBoundary(context.Context, string) (*models.ScenicSpotBoundary, error)
	ScenicSpotBoundaryIDs(context.Context, []string) (map[string]bool, error)
	PutScenicSpotBoundary(context.Context, *models.ScenicSpotBoundary, int64) error
	GetTrackScenicSpotLink(context.Context, string) (*models.TrackScenicSpotLink, error)
	GetTrackScenicSpotLinks(context.Context, []string) (map[string]*models.TrackScenicSpotLink, error)
	SetTrackScenicSpotLink(ctx context.Context, link *models.TrackScenicSpotLink, expectedSpotID string, absent bool, expectedOrigin ...string) error
	DeleteTrackScenicSpotLink(ctx context.Context, trackID, expectedSpotID string, expectedOrigin ...string) error
	ListTrackScenicSpotLinks(context.Context, string, string, int) ([]*models.TrackScenicSpotLink, error)
	VisitScenicMapLinks(ctx context.Context, spotIDs []string, visit func(trackID, spotID string)) error
	AppendScenicSpotAudit(context.Context, *models.ScenicSpotAudit) error
	ListScenicSpotAudit(context.Context, string, string, int) ([]*models.ScenicSpotAudit, error)
	IncrementScenicSpotProviderUsage(context.Context, string, string, string, string, bool) error
	ListScenicSpotProviderUsage(context.Context, string, string) ([]*models.ScenicSpotProviderUsage, error)
	CountScenicSpotLinksBySpotIDs(context.Context, []string) (map[string]int64, error)
}
