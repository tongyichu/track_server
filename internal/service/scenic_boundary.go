package service

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/peterstace/simplefeatures/geom"
	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/repository"
)

const MaxScenicBoundaryBytes = 384 * 1024
const maxScenicBoundaryVertices = 8000

type ScenicBoundaryState struct {
	SpotID    string                     `json:"spot_id"`
	Version   int64                      `json:"version"`
	Boundary  *models.ScenicBoundaryData `json:"boundary"`
	UpdatedAt *time.Time                 `json:"updated_at,omitempty"`
}

type SaveScenicBoundaryInput struct {
	ExpectedVersion *int64 `json:"expected_version"`
	models.ScenicBoundaryData
}

type boundaryGeometry struct {
	Type        string          `json:"type"`
	Coordinates json.RawMessage `json:"coordinates"`
}

type boundaryPosition = [2]float64
type boundaryRing = []boundaryPosition
type boundaryPolygon = []boundaryRing

var scenicOSMSourceID = regexp.MustCompile(`^(way|relation)/[1-9][0-9]{0,17}$`)

func (s *ScenicSpotCatalogService) ScenicBoundary(ctx context.Context, id string) (*ScenicBoundaryState, error) {
	spot, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.scenicBoundaryState(ctx, spot)
}

func (s *ScenicSpotCatalogService) scenicBoundaryState(ctx context.Context, spot *models.ScenicSpot) (*ScenicBoundaryState, error) {
	record, err := s.spots.GetScenicSpotBoundary(ctx, spot.ID)
	if errors.Is(err, repository.ErrNotFound) {
		return &ScenicBoundaryState{SpotID: spot.ID, Boundary: pilotScenicBoundary(spot)}, nil
	}
	if err != nil {
		return nil, err
	}
	return &ScenicBoundaryState{SpotID: spot.ID, Version: record.Version, Boundary: &record.Data, UpdatedAt: &record.UpdatedAt}, nil
}

func (s *ScenicSpotCatalogService) SaveScenicBoundary(ctx context.Context, operator, id string, input SaveScenicBoundaryInput) (*ScenicBoundaryState, error) {
	if input.ExpectedVersion == nil || *input.ExpectedVersion < 0 || *input.ExpectedVersion == math.MaxInt64 {
		return nil, invalidScenicSpot("缺少有效的边界版本，请重新加载")
	}
	spot, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !scenicSpotClientVisible(spot) {
		return nil, invalidScenicSpot("仅可修改有效景点的园区范围")
	}
	data := input.ScenicBoundaryData
	now := time.Now().UTC()
	switch data.Source {
	case "manual", "geojson":
		data.SourceID, data.SourceURL, data.Revision = "", "", now.Format(time.RFC3339Nano)
	case "openstreetmap":
		if !scenicOSMSourceID.MatchString(data.SourceID) {
			return nil, invalidScenicSpot("OpenStreetMap 来源编号无效，请重新查找")
		}
		if _, err := time.Parse(time.RFC3339, data.Revision); err != nil {
			return nil, invalidScenicSpot("OpenStreetMap 版本无效，请重新查找")
		}
		data.SourceURL = "https://www.openstreetmap.org/" + data.SourceID
	default:
		return nil, invalidScenicSpot("边界来源无效")
	}
	data.Geometry, err = normalizeScenicBoundary(data.Geometry, data.CoordinateSystem)
	if err != nil {
		return nil, err
	}
	data.CoordinateSystem = "wgs84"
	next := &models.ScenicSpotBoundary{SpotID: spot.ID, Version: *input.ExpectedVersion + 1, UpdatedAt: now, UpdatedBy: operator, Data: data}
	if err := s.spots.PutScenicSpotBoundary(ctx, next, *input.ExpectedVersion); err != nil {
		return nil, err
	}
	s.audit(ctx, spot.ID, "planning_boundary_saved", operator, data.Source, nil, map[string]any{"version": next.Version, "source_id": data.SourceID})
	return &ScenicBoundaryState{SpotID: spot.ID, Version: next.Version, Boundary: &next.Data, UpdatedAt: &next.UpdatedAt}, nil
}

func normalizeScenicBoundary(raw json.RawMessage, system string) (json.RawMessage, error) {
	if len(raw) == 0 || len(raw) > MaxScenicBoundaryBytes {
		return nil, invalidScenicSpot("边界数据为空或过大")
	}
	system = strings.ToLower(strings.TrimSpace(system))
	if system != "gcj02" && system != "wgs84" {
		return nil, invalidScenicSpot("仅支持 WGS84 GeoJSON 和高德地图手绘坐标")
	}
	var input boundaryGeometry
	if json.Unmarshal(raw, &input) != nil {
		return nil, invalidScenicSpot("无法读取边界 GeoJSON")
	}
	var polygons [][][][]float64
	switch input.Type {
	case "Polygon":
		var polygon [][][]float64
		if json.Unmarshal(input.Coordinates, &polygon) != nil {
			return nil, invalidScenicSpot("多边形坐标格式无效")
		}
		polygons = append(polygons, polygon)
	case "MultiPolygon":
		if json.Unmarshal(input.Coordinates, &polygons) != nil {
			return nil, invalidScenicSpot("多区域坐标格式无效")
		}
	default:
		return nil, invalidScenicSpot("边界必须是 Polygon 或 MultiPolygon")
	}
	vertices := 0
	for _, polygon := range polygons {
		for _, ring := range polygon {
			vertices += len(ring)
			if vertices > maxScenicBoundaryVertices {
				return nil, invalidScenicSpot("边界节点过多，请先简化轮廓")
			}
			for _, point := range ring {
				if len(point) < 2 || len(point) > 3 || math.Abs(point[0]) > 180 || math.Abs(point[1]) > 90 {
					return nil, invalidScenicSpot("边界坐标无效，经度应在纬度前")
				}
				if system == "gcj02" {
					global := mapGCJ02ToWGS84(models.TrackPoint{Longitude: point[0], Latitude: point[1]})
					point[0], point[1] = global.Longitude, global.Latitude
				}
			}
		}
	}
	if len(polygons) == 0 || vertices < 4 {
		return nil, invalidScenicSpot("边界需要至少三个不同的点")
	}
	var coords any = polygons
	if input.Type == "Polygon" {
		coords = polygons[0]
	}
	data, err := json.Marshal(struct {
		Type        string `json:"type"`
		Coordinates any    `json:"coordinates"`
	}{input.Type, coords})
	if err != nil {
		return nil, err
	}
	shape, err := geom.UnmarshalGeoJSON(data)
	if err != nil || shape.IsEmpty() || shape.Area() == 0 {
		return nil, invalidScenicSpot("边界不是有效闭合面，请检查交叉边、内洞或重叠区域")
	}
	return data, nil
}
