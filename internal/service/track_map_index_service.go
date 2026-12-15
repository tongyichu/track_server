package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/repository"
)

const (
	defaultTrackMapIndexBatchSize    = 10
	maxRawTrackIndexFileBytes        = 50 << 20 // 50 MiB
	maxSimplifiedTrackMapPoints      = 500
	trackMapIndexMissingScanInterval = 10 * time.Minute
)

// TrackMapIndexService builds map indexes for completed public tracks.
type TrackMapIndexService struct {
	repo          repository.TrackMapRepository
	tracks        repository.TrackRepository
	rawTrackCache *AssetCacheService
	workerID      string
	kick          chan struct{}
	// runMu 串行化 kick 与定时任务触发的 RunOnce，避免并发轮重复下载解析同一批轨迹、瞬时内存翻倍。
	runMu sync.Mutex
	// lastMissingScan 限制补偿扫描频率：认领待处理任务每分钟可做，全量缺索引扫描只按间隔执行。
	lastMissingScan time.Time
}

type TrackMapIndexRunResult struct {
	EnqueuedMissing int `json:"enqueued_missing"`
	Claimed         int `json:"claimed"`
	Succeeded       int `json:"succeeded"`
	Failed          int `json:"failed"`
}

func NewTrackMapIndexService(repo repository.TrackMapRepository, tracks repository.TrackRepository, rawTrackCache *AssetCacheService) *TrackMapIndexService {
	s := &TrackMapIndexService{
		repo:          repo,
		tracks:        tracks,
		rawTrackCache: rawTrackCache,
		workerID:      fmt.Sprintf("track-map-index-%d", time.Now().UnixNano()),
		kick:          make(chan struct{}, 1),
	}
	go s.kickLoop()
	return s
}

// kickLoop 响应上传完成后的即时触发，尽快处理新入队的索引任务；
// 连续触发会合并为一轮，周期性 Scheduler 仍作为失败重试的兜底。
func (s *TrackMapIndexService) kickLoop() {
	for range s.kick {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		if _, err := s.RunOnce(ctx); err != nil {
			log.Printf("track map index kick run failed: %v", err)
		}
		cancel()
	}
}

// EnqueueTrackIndexIfEligible records async index work for a completed public track.
// It performs no OSS download or geometry computation, so it is safe to call from
// request paths. Errors should be logged by callers and must not fail track save.
func (s *TrackMapIndexService) EnqueueTrackIndexIfEligible(ctx context.Context, track *models.Track) error {
	if s == nil || s.repo == nil || track == nil {
		return nil
	}
	if !isTrackMapIndexEligible(track) {
		return nil
	}
	if err := s.repo.EnqueueIndexJob(ctx, track.ID, time.Now()); err != nil {
		return err
	}
	// 非阻塞触发后台立即处理，请求链路不等待下载与解析。
	select {
	case s.kick <- struct{}{}:
	default:
	}
	return nil
}

// RemoveTrackFromPublicMap removes cached geometry and route-group membership
// after an owner hides a track.
func (s *TrackMapIndexService) RemoveTrackFromPublicMap(ctx context.Context, trackID string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.CleanupDeletedTrack(ctx, trackID)
}

func (s *TrackMapIndexService) RunOnce(ctx context.Context) (*TrackMapIndexRunResult, error) {
	result := &TrackMapIndexRunResult{}
	if s == nil || s.repo == nil {
		return result, errors.New("track map index service is not configured")
	}
	if s.tracks == nil {
		return result, errors.New("track repository is not configured")
	}
	// 已有 kick 或定时轮正在处理时直接跳过本轮，待处理任务由下一轮认领。
	if !s.runMu.TryLock() {
		return result, nil
	}
	defer s.runMu.Unlock()
	now := time.Now()
	if now.Sub(s.lastMissingScan) >= trackMapIndexMissingScanInterval {
		s.lastMissingScan = now
		missing, err := s.repo.ListCompletedTracksMissingGeoIndex(ctx, 100)
		if err != nil {
			return result, err
		}
		for _, track := range missing {
			if err := s.EnqueueTrackIndexIfEligible(ctx, track); err != nil {
				return result, err
			}
			result.EnqueuedMissing++
		}
	}

	jobs, err := s.repo.ClaimPendingIndexJobs(ctx, s.workerID, now, defaultTrackMapIndexBatchSize)
	if err != nil {
		return result, err
	}
	result.Claimed = len(jobs)
	for _, job := range jobs {
		if job == nil {
			continue
		}
		if err := s.processJob(ctx, job.TrackID); err != nil {
			result.Failed++
			nextRunAt := time.Now().Add(retryDelay(job.Attempts + 1))
			if markErr := s.repo.MarkIndexJobFailed(ctx, job.TrackID, err.Error(), nextRunAt, time.Now()); markErr != nil {
				return result, markErr
			}
			continue
		}
		if err := s.repo.MarkIndexJobSucceeded(ctx, job.TrackID, time.Now()); err != nil {
			return result, err
		}
		result.Succeeded++
	}
	return result, nil
}

func (s *TrackMapIndexService) processJob(ctx context.Context, trackID string) error {
	track, err := s.tracks.FindByID(ctx, trackID)
	if err != nil {
		return err
	}
	if !isTrackMapIndexEligible(track) {
		return fmt.Errorf("track is not eligible for map index")
	}
	if s.rawTrackCache == nil {
		return fmt.Errorf("raw track cache is not configured")
	}
	cacheCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	localPath, err := s.rawTrackCache.EnsureCachedFile(cacheCtx, track.UserID, track.ID, track.RawTrackURL)
	if err != nil {
		return fmt.Errorf("cache raw track through internal OSS endpoint: %w", err)
	}
	points, rawCoordinate, err := parseTrackPointsFileWithCoordinate(localPath, true)
	if err != nil {
		return err
	}
	if rawCoordinate != "" && rawCoordinate != track.CoordinateSystem {
		writer, ok := s.tracks.(repository.TrackRawCoordinateWriter)
		if !ok {
			return errors.New("raw coordinate repair repository unavailable")
		}
		updated, err := writer.RepairRawCoordinateSystem(ctx, track.ID, track.RawTrackURL, track.CoordinateSystem, track.SourceTag, rawCoordinate)
		if err != nil {
			return err
		}
		if !updated {
			return errors.New("track changed during raw coordinate repair")
		}
		// 坐标修复更新了版本，位置回填必须基于同一原始文件的最新快照。
		current, err := s.tracks.FindByID(ctx, trackID)
		if err != nil {
			return err
		}
		if !isTrackMapIndexEligible(current) || current.RawTrackURL != track.RawTrackURL || current.CoordinateSystem != rawCoordinate {
			return errors.New("track changed after raw coordinate repair")
		}
		track = current
	}
	index, err := buildTrackGeoIndex(track, points)
	if err != nil {
		return err
	}
	if err := fillIndexedTrackLocation(ctx, s.tracks, track, index); err != nil {
		return err
	}
	return s.repo.UpsertTrackGeoIndex(ctx, index)
}

func isTrackMapIndexEligible(track *models.Track) bool {
	return track != nil &&
		track.ID != "" &&
		track.RawTrackURL != "" &&
		!track.IsRunning &&
		track.Status == models.TrackStatusNormal
}

func retryDelay(attempts int) time.Duration {
	if attempts <= 1 {
		return time.Minute
	}
	if attempts >= 6 {
		return time.Hour
	}
	return time.Duration(1<<uint(attempts-1)) * time.Minute
}

func parseTrackPointsFile(path string) ([]models.TrackPoint, error) {
	points, _, err := parseTrackPointsFileWithCoordinate(path, false)
	return points, err
}

func parseTrackPointsFileWithCoordinate(path string, readCoordinateSystem bool) ([]models.TrackPoint, string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if fi.Size() <= 0 {
		return nil, "", errors.New("raw track file is empty")
	}
	if fi.Size() > maxRawTrackIndexFileBytes {
		return nil, "", fmt.Errorf("raw track file too large: %d bytes", fi.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRawTrackIndexFileBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxRawTrackIndexFileBytes {
		return nil, "", fmt.Errorf("raw track file exceeds %d bytes", maxRawTrackIndexFileBytes)
	}
	if strings.EqualFold(filepath.Ext(path), ".kmz") || isZipData(data) {
		return parseKMZPointsWithCoordinate(data, readCoordinateSystem)
	}
	points, err := parseRawTrackPoints(data, path)
	if err != nil || !readCoordinateSystem {
		return points, "", err
	}
	return points, exportedKMLCoordinateSystem(data), nil
}

func parseRawTrackPoints(data []byte, path string) ([]models.TrackPoint, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".kmz" || isZipData(data) {
		return parseKMZPoints(data)
	}
	if ext == ".kml" {
		return parseKMLPoints(data)
	}
	if points, err := parseTrackPointsJSON(data); err == nil {
		return points, nil
	}
	if points, err := parseKMLPoints(data); err == nil {
		return points, nil
	}
	return nil, errors.New("unsupported raw track format for map index")
}

func parseTrackPointsJSON(data []byte) ([]models.TrackPoint, error) {
	var direct []models.TrackPoint
	if err := json.Unmarshal(data, &direct); err == nil && len(direct) > 0 {
		return normalizeTrackPoints(direct), nil
	}

	var wrapper struct {
		Points []models.TrackPoint `json:"points"`
		Track  []models.TrackPoint `json:"track"`
	}
	if err := json.Unmarshal(data, &wrapper); err == nil {
		if len(wrapper.Points) > 0 {
			return normalizeTrackPoints(wrapper.Points), nil
		}
		if len(wrapper.Track) > 0 {
			return normalizeTrackPoints(wrapper.Track), nil
		}
	}

	points, err := parseGeoJSONPoints(data)
	if err == nil && len(points) > 0 {
		return normalizeTrackPoints(points), nil
	}
	return nil, errors.New("unsupported json raw track format for map index")
}

func isZipData(data []byte) bool {
	return len(data) >= 4 && data[0] == 'P' && data[1] == 'K' && data[2] == 0x03 && data[3] == 0x04
}

func parseKMZPoints(data []byte) ([]models.TrackPoint, error) {
	points, _, err := parseKMZPointsWithCoordinate(data, false)
	return points, err
}

func parseKMZPointsWithCoordinate(data []byte, readCoordinateSystem bool) ([]models.TrackPoint, string, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", err
	}
	var lastErr error
	for _, file := range reader.File {
		if file == nil || file.FileInfo().IsDir() || !strings.EqualFold(filepath.Ext(file.Name), ".kml") {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			lastErr = err
			continue
		}
		kmlData, readErr := io.ReadAll(io.LimitReader(rc, maxRawTrackIndexFileBytes+1))
		closeErr := rc.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if closeErr != nil {
			lastErr = closeErr
			continue
		}
		if len(kmlData) > maxRawTrackIndexFileBytes {
			return nil, "", fmt.Errorf("kml file in kmz exceeds %d bytes", maxRawTrackIndexFileBytes)
		}
		points, err := parseKMLPoints(kmlData)
		if err == nil && len(points) > 0 {
			if readCoordinateSystem {
				return points, exportedKMLCoordinateSystem(kmlData), nil
			}
			return points, "", nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("kmz contains no parseable kml track")
}

func parseKMLPoints(data []byte) ([]models.TrackPoint, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	stack := make([]string, 0, 16)
	var points []models.TrackPoint
	var whens []time.Time
	segmentID := -1

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "Track" || t.Name.Local == "LineString" {
				segmentID++
			}
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			current := stack[len(stack)-1]
			text := strings.TrimSpace(string(t))
			if text == "" {
				continue
			}
			switch {
			case current == "coordinates" && hasXMLAncestor(stack, "LineString"):
				segment := parseKMLCoordinates(text, len(points))
				for i := range segment {
					segment[i].SegmentID = max(segmentID, 0)
				}
				points = append(points, segment...)
			case current == "when" && hasXMLAncestor(stack, "Track"):
				if ts, ok := parseKMLWhen(text); ok {
					whens = append(whens, ts)
				}
			case current == "coord" && hasXMLAncestor(stack, "Track"):
				if p, ok := parseKMLCoord(text, len(points)); ok {
					p.SegmentID = max(segmentID, 0)
					points = append(points, p)
				}
			}
		}
	}
	// gx:Track 的 <when> 与 <gx:coord> 一一对应；数量一致时按序回填时间戳。
	if len(whens) > 0 && len(whens) == len(points) {
		for i := range points {
			points[i].Timestamp = whens[i]
		}
	}
	points = normalizeTrackPoints(points)
	if len(points) == 0 {
		return nil, errors.New("kml contains no valid track points")
	}
	return points, nil
}

func hasXMLAncestor(stack []string, name string) bool {
	for i := len(stack) - 2; i >= 0; i-- {
		if stack[i] == name {
			return true
		}
	}
	return false
}

// parseKMLWhen 解析 gx:Track 的 <when> 时间（RFC3339/RFC3339Nano）。
func parseKMLWhen(text string) (time.Time, bool) {
	if ts, err := time.Parse(time.RFC3339Nano, text); err == nil {
		return ts, true
	}
	if ts, err := time.Parse(time.RFC3339, text); err == nil {
		return ts, true
	}
	return time.Time{}, false
}

func parseKMLCoordinates(text string, startIndex int) []models.TrackPoint {
	fields := strings.Fields(text)
	points := make([]models.TrackPoint, 0, len(fields))
	for _, field := range fields {
		if p, ok := parseKMLCoord(strings.ReplaceAll(field, ",", " "), startIndex+len(points)); ok {
			points = append(points, p)
		}
	}
	return points
}

func parseKMLCoord(text string, index int) (models.TrackPoint, bool) {
	parts := strings.Fields(text)
	if len(parts) < 2 {
		return models.TrackPoint{}, false
	}
	lng, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return models.TrackPoint{}, false
	}
	lat, err := strconv.ParseFloat(parts[1], 64)
	if err != nil {
		return models.TrackPoint{}, false
	}
	point := models.TrackPoint{Index: index, Latitude: lat, Longitude: lng}
	if len(parts) >= 3 {
		if elevation, err := strconv.ParseFloat(parts[2], 64); err == nil {
			point.Elevation = elevation
		}
	}
	return point, true
}

func parseGeoJSONPoints(data []byte) ([]models.TrackPoint, error) {
	var doc struct {
		Type     string `json:"type"`
		Geometry *struct {
			Type        string            `json:"type"`
			Coordinates []json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
		Coordinates []json.RawMessage `json:"coordinates"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	geometryType := doc.Type
	coords := doc.Coordinates
	if strings.EqualFold(doc.Type, "Feature") && doc.Geometry != nil {
		geometryType = doc.Geometry.Type
		coords = doc.Geometry.Coordinates
	}
	if !strings.EqualFold(geometryType, "LineString") {
		return nil, errors.New("geojson is not a linestring")
	}
	points := make([]models.TrackPoint, 0, len(coords))
	for i, raw := range coords {
		var pair []float64
		if err := json.Unmarshal(raw, &pair); err != nil || len(pair) < 2 {
			continue
		}
		points = append(points, models.TrackPoint{Index: i, Longitude: pair[0], Latitude: pair[1]})
	}
	return points, nil
}

func normalizeTrackPoints(points []models.TrackPoint) []models.TrackPoint {
	out := make([]models.TrackPoint, 0, len(points))
	for i, p := range points {
		if !validLatLng(p.Latitude, p.Longitude) {
			continue
		}
		if p.Index == 0 {
			p.Index = i
		}
		out = append(out, p)
	}
	return out
}

func buildTrackGeoIndex(track *models.Track, points []models.TrackPoint) (*models.TrackGeoIndex, error) {
	if len(points) < 2 {
		return nil, errors.New("not enough valid track points")
	}
	canonical := make([]models.TrackPoint, len(points))
	for i, p := range points {
		v, err := mapPointToGCJ02(p, track.CoordinateSystem)
		if err != nil {
			return nil, err
		}
		canonical[i] = v
	}
	points = canonical
	minLat, maxLat := points[0].Latitude, points[0].Latitude
	minLng, maxLng := points[0].Longitude, points[0].Longitude
	var sumLat, sumLng float64
	for _, p := range points {
		if p.Latitude < minLat {
			minLat = p.Latitude
		}
		if p.Latitude > maxLat {
			maxLat = p.Latitude
		}
		if p.Longitude < minLng {
			minLng = p.Longitude
		}
		if p.Longitude > maxLng {
			maxLng = p.Longitude
		}
		sumLat += p.Latitude
		sumLng += p.Longitude
	}
	simplified := simplifyTrackPoints(points, maxSimplifiedTrackMapPoints)
	polylineJSON, err := json.Marshal(simplified)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	first := points[0]
	last := points[len(points)-1]
	return &models.TrackGeoIndex{
		TrackID:                track.ID,
		UserID:                 track.UserID,
		CityCode:               track.CityCode,
		TrackType:              defaultTrackMapType(track.TrackType),
		CoordinateSystem:       "GCJ02",
		StartLat:               first.Latitude,
		StartLng:               first.Longitude,
		EndLat:                 last.Latitude,
		EndLng:                 last.Longitude,
		CenterLat:              sumLat / float64(len(points)),
		CenterLng:              sumLng / float64(len(points)),
		MinLat:                 minLat,
		MinLng:                 minLng,
		MaxLat:                 maxLat,
		MaxLng:                 maxLng,
		Distance:               track.Distance,
		PointCount:             len(points),
		SimplifiedPolyline:     simplified,
		SimplifiedPolylineJSON: string(polylineJSON),
		CreatedAt:              now,
		UpdatedAt:              now,
	}, nil
}

func defaultTrackMapType(trackType string) string {
	code := normalizeTrackTypeCode(trackType)
	switch code {
	case "hiking", "running", "climbing", "riding", "driving":
		return code
	default:
		return "hiking"
	}
}

func simplifyTrackPoints(points []models.TrackPoint, maxPoints int) []models.TrackPoint {
	if maxPoints <= 1 || len(points) <= maxPoints {
		return append([]models.TrackPoint(nil), points...)
	}
	keep := map[int]bool{0: true, len(points) - 1: true}
	for i := 1; i < len(points); i++ {
		if points[i].SegmentID != points[i-1].SegmentID {
			keep[i-1] = true
			keep[i] = true
		}
	}
	step := float64(len(points)-1) / float64(maxPoints-1)
	for i := 0; i < maxPoints; i++ {
		keep[int(math.Round(float64(i)*step))] = true
	}
	out := make([]models.TrackPoint, 0, len(keep))
	for i, point := range points {
		if keep[i] {
			out = append(out, point)
		}
	}
	return out
}

func validLatLng(lat, lng float64) bool {
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180 && !math.IsNaN(lat) && !math.IsNaN(lng)
}
