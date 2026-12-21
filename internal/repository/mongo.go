package repository

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tongyichu/track_server/internal/config"
	"github.com/tongyichu/track_server/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// MongoTrackRepository is a stub of TrackRepository backed by MongoDB.
type MongoTrackRepository struct {
	collection   *mongo.Collection
	mu           sync.Mutex
	nextTrackSeq uint64
}

// MongoTrackWaypointRepository implements TrackWaypointRepository backed by MongoDB.
type MongoTrackWaypointRepository struct {
	mu         sync.Mutex
	nextID     uint64
	collection *mongo.Collection
}

// NewMongoTrackRepository constructs a Mongo-backed TrackRepository.
func NewMongoTrackRepository(collection *mongo.Collection) *MongoTrackRepository {
	if collection != nil {
		_, _ = collection.Indexes().CreateOne(context.Background(), mongo.IndexModel{
			Keys: bson.D{
				{Key: "city_code", Value: 1},
				{Key: "status", Value: 1},
				{Key: "is_running", Value: 1},
				{Key: "start_time", Value: -1},
				{Key: "_id", Value: -1},
			},
			Options: options.Index().SetName("idx_track_recommend_city"),
		})
		_, _ = collection.Indexes().CreateOne(context.Background(), mongo.IndexModel{
			Keys: bson.D{
				{Key: "city_code", Value: 1},
				{Key: "status", Value: 1},
				{Key: "start_time", Value: -1},
				{Key: "_id", Value: -1},
			},
			Options: options.Index().SetName("idx_track_search_city"),
		})
		_, _ = collection.Indexes().CreateOne(context.Background(), mongo.IndexModel{
			Keys: bson.D{
				{Key: "track_type", Value: 1},
				{Key: "status", Value: 1},
				{Key: "start_time", Value: -1},
				{Key: "_id", Value: -1},
			},
			Options: options.Index().SetName("idx_track_search_type"),
		})
	}
	return &MongoTrackRepository{
		collection:   collection,
		nextTrackSeq: uint64(time.Now().UnixNano()%int64(trackIDSequenceLimit-1)) + 1,
	}
}

func (r *MongoTrackRepository) NextTrackID(_ context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	id, err := encodeTrackID(r.nextTrackSeq)
	if err != nil {
		return "", err
	}
	r.nextTrackSeq++
	return id, nil
}

// NewMongoTrackWaypointRepository constructs a Mongo-backed TrackWaypointRepository.
func NewMongoTrackWaypointRepository(collection *mongo.Collection) *MongoTrackWaypointRepository {
	return &MongoTrackWaypointRepository{collection: collection, nextID: uint64(time.Now().UnixNano())}
}

// Create stores a new track in MongoDB.
func (r *MongoTrackRepository) Create(ctx context.Context, t *models.Track) error {
	if t.ID == "" {
		return errors.New("track id is required")
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now()
	}
	if t.StartTime.IsZero() {
		t.StartTime = t.CreatedAt
	}
	if t.EndTime.IsZero() {
		t.EndTime = t.StartTime
	}
	t.UpdatedAt = t.CreatedAt

	_, err := r.collection.InsertOne(ctx, t)
	if mongo.IsDuplicateKeyError(err) {
		return ErrAlreadyExists
	}
	return err
}

// Update updates an existing track in MongoDB.
func (r *MongoTrackRepository) Update(ctx context.Context, t *models.Track) error {
	return r.updateTrack(ctx, t, true)
}

func (r *MongoTrackRepository) UpdateKeepingPreviewImages(ctx context.Context, t *models.Track) error {
	return r.updateTrack(ctx, t, false)
}

func (r *MongoTrackRepository) updateTrack(ctx context.Context, t *models.Track, writePreviews bool) error {
	t.UpdatedAt = time.Now()
	if t.EndTime.IsZero() {
		t.EndTime = t.StartTime
	}

	fields := bson.M{
		"user_id":                        t.UserID,
		"session_id":                     t.SessionID,
		"city_code":                      t.CityCode,
		"locate_addr":                    t.LocateAddr,
		"track_type":                     t.TrackType,
		"source_tag":                     t.SourceTag,
		"coordinate_system":              t.CoordinateSystem,
		"title":                          t.Title,
		"description":                    t.Description,
		"description_source":             t.DescriptionSource,
		"description_rule_version":       t.DescriptionRuleVersion,
		"shape_label":                    t.ShapeLabel,
		"start_time":                     t.StartTime,
		"end_time":                       t.EndTime,
		"distance":                       t.Distance,
		"duration":                       t.Duration,
		"calories_burned":                t.CaloriesBurned,
		"avg_speed_kmh":                  t.AvgSpeedKmh,
		"elevation_gain":                 t.ElevationGain,
		"step_count":                     t.StepCount,
		"recording_timeline":             t.RecordingTimeline,
		"raw_track_url":                  t.RawTrackURL,
		"track_screenshot_url":           t.TrackScreenshotURL,
		"track_no_map_bg_screenshot_url": t.TrackNoMapBgScreenshotURL,
		"is_running":                     t.IsRunning,
		"status":                         t.Status,
		"updated_at":                     t.UpdatedAt,
	}
	if writePreviews {
		fields["preview_images"] = t.PreviewImages
	}
	res, err := r.collection.UpdateOne(ctx, bson.M{"_id": t.ID}, bson.M{"$set": fields})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MongoTrackRepository) BackfillMissingCalories(ctx context.Context) (int64, error) {
	if r.collection == nil {
		return 0, nil
	}
	cursor, err := r.collection.Find(ctx, bson.M{
		"duration": bson.M{"$gt": 0},
		"$or": bson.A{
			bson.M{"calories_burned": bson.M{"$exists": false}},
			bson.M{"calories_burned": bson.M{"$lte": 0}},
		},
	})
	if err != nil {
		return 0, err
	}
	defer cursor.Close(ctx)

	writes := make([]mongo.WriteModel, 0)
	for cursor.Next(ctx) {
		var track models.Track
		if err := cursor.Decode(&track); err != nil {
			return 0, err
		}
		duration := track.Duration
		if track.RecordingTimeline != nil {
			duration = uint32(track.RecordingTimeline.RecordedMillis() / 1000)
		}
		calories := models.CalculateTrackCalories(track.TrackType, duration)
		if calories <= 0 {
			continue
		}
		writes = append(writes, mongo.NewUpdateOneModel().
			SetFilter(bson.M{
				"_id": track.ID,
				"$or": bson.A{
					bson.M{"calories_burned": bson.M{"$exists": false}},
					bson.M{"calories_burned": bson.M{"$lte": 0}},
				},
			}).
			SetUpdate(bson.M{"$set": bson.M{"calories_burned": calories}}))
	}
	if err := cursor.Err(); err != nil {
		return 0, err
	}
	if len(writes) == 0 {
		return 0, nil
	}
	result, err := r.collection.BulkWrite(ctx, writes)
	if err != nil {
		return 0, err
	}
	return result.ModifiedCount, nil
}

// FindByID finds a track by id.
func (r *MongoTrackRepository) FindByID(ctx context.Context, id string) (*models.Track, error) {
	var track models.Track
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(&track)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	normalizeTrackDescriptionMetadata(&track)
	return &track, nil
}

func (r *MongoTrackRepository) FindCompletedBySessionID(ctx context.Context, userID int64, sessionID string) (*models.Track, error) {
	if r.collection == nil {
		return nil, ErrNotFound
	}
	var track models.Track
	filter := bson.M{
		"user_id":    userID,
		"session_id": sessionID,
		"is_running": false,
		"status":     bson.M{"$ne": 0},
		"deleted_at": nil,
	}
	err := r.collection.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})).Decode(&track)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	normalizeTrackDescriptionMetadata(&track)
	return &track, nil
}

func (r *MongoTrackRepository) FindByIDs(ctx context.Context, ids []string) (map[string]*models.Track, error) {
	result := make(map[string]*models.Track, len(ids))
	ids = uniqueNonEmptyStrings(ids)
	if len(ids) == 0 {
		return result, nil
	}
	cursor, err := r.collection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		track := &models.Track{}
		if err := cursor.Decode(track); err != nil {
			return nil, err
		}
		normalizeTrackDescriptionMetadata(track)
		result[track.ID] = track
	}
	return result, cursor.Err()
}

// FindRunningByUserID finds the latest running track of a user.
func (r *MongoTrackRepository) FindRunningByUserID(ctx context.Context, userID int64) (*models.Track, error) {
	var track models.Track
	err := r.collection.FindOne(
		ctx,
		bson.M{"user_id": userID, "is_running": true},
		options.FindOne().SetSort(bson.D{{Key: "start_time", Value: -1}}),
	).Decode(&track)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &track, nil
}

// StatsByUserID returns (trackCount, totalDistance) for tracks owned by user.
// 口径与 ListByUserID 保持一致：排除删除与进行中轨迹；其中 trackCount 仅统计 raw_track_url 非空的轨迹。
func (r *MongoTrackRepository) StatsByUserID(ctx context.Context, userID int64) (int64, float64, error) {
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"user_id":    userID,
			"is_running": false,
			"status":     bson.M{"$in": []models.TrackStatus{models.TrackStatusNormal, models.TrackStatusPrivate}},
		}}},
		bson.D{{Key: "$group", Value: bson.M{
			"_id": nil,
			"cnt": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$and": bson.A{
					bson.M{"$ne": bson.A{"$raw_track_url", nil}},
					bson.M{"$ne": bson.A{"$raw_track_url", ""}},
				}},
				1,
				0,
			}}},
			"dist": bson.M{"$sum": "$distance"},
		}}},
	}
	cur, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return 0, 0, err
	}
	defer cur.Close(ctx)

	var out struct {
		Cnt  int64   `bson:"cnt"`
		Dist float64 `bson:"dist"`
	}
	if cur.Next(ctx) {
		if err := cur.Decode(&out); err != nil {
			return 0, 0, err
		}
		return out.Cnt, out.Dist, nil
	}
	if err := cur.Err(); err != nil {
		return 0, 0, err
	}
	return 0, 0, nil
}

// StatsSummaryByUserID returns user track statistics from tracks collection.
// 口径：排除删除与进行中轨迹，统计正常/私密轨迹的总里程、次数、总耗时和总热量。
func (r *MongoTrackRepository) StatsSummaryByUserID(ctx context.Context, userID int64) (*models.TrackUserStats, error) {
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"user_id":    userID,
			"is_running": false,
			"status":     bson.M{"$in": []models.TrackStatus{models.TrackStatusNormal, models.TrackStatusPrivate}},
		}}},
		bson.D{{Key: "$group", Value: bson.M{
			"_id":            nil,
			"track_count":    bson.M{"$sum": 1},
			"total_distance": bson.M{"$sum": "$distance"},
			"total_duration": bson.M{"$sum": "$duration"},
			"total_calories": bson.M{"$sum": "$calories_burned"},
		}}},
	}
	cur, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	stats := &models.TrackUserStats{}
	if cur.Next(ctx) {
		if err := cur.Decode(stats); err != nil {
			return nil, err
		}
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return stats, nil
}

// ListByUserID lists tracks of a user ordered by start time desc.
// It excludes deleted tracks and running tracks by default.
func (r *MongoTrackRepository) ListByUserID(ctx context.Context, userID int64, cursor *models.TrackListCursor, limit int) ([]*models.Track, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{
		"user_id":    userID,
		"is_running": false,
		"status":     bson.M{"$in": []models.TrackStatus{models.TrackStatusNormal, models.TrackStatusPrivate}},
	}
	if cursor != nil {
		filter["$or"] = []bson.M{
			{"start_time": bson.M{"$lt": cursor.StartTime}},
			{"start_time": cursor.StartTime, "id": bson.M{"$lt": cursor.ID}},
		}
	}
	return r.listTracks(ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "id", Value: -1}}).SetLimit(int64(limit)),
	)
}

// ListRecommend lists normal-status tracks ordered by start_time desc, id desc.
func (r *MongoTrackRepository) ListRecommend(ctx context.Context, _ int64, cityCode string, cursor *models.TrackListCursor, limit int) ([]*models.Track, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"status": models.TrackStatusNormal, "is_running": false}
	if cityCode != "" {
		filter["city_code"] = bson.M{"$in": config.CityCodeCandidates(cityCode)}
	}
	if cursor != nil {
		filter["$or"] = []bson.M{
			{"start_time": bson.M{"$lt": cursor.StartTime}},
			{"start_time": cursor.StartTime, "_id": bson.M{"$lt": cursor.ID}},
		}
	}
	return r.listTracks(ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)),
	)
}

// Search performs case-insensitive title search on normal-status tracks.
func (r *MongoTrackRepository) Search(ctx context.Context, keyword, cityCode, trackType string, cursor *models.TrackListCursor, limit int, distance ...models.TrackDistanceRange) ([]*models.Track, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"status": models.TrackStatusNormal}
	if cityCode != "" {
		filter["city_code"] = bson.M{"$in": config.CityCodeCandidates(cityCode)}
	}
	if trackType != "" {
		filter["track_type"] = trackType
	}
	if keyword != "" {
		filter["title"] = primitive.Regex{Pattern: regexp.QuoteMeta(keyword), Options: "i"}
	}
	applySearchDistanceMongo(filter, distance)
	if cursor != nil {
		filter["$or"] = []bson.M{
			{"start_time": bson.M{"$lt": cursor.StartTime}},
			{"start_time": cursor.StartTime, "_id": bson.M{"$lt": cursor.ID}},
		}
	}
	return r.listTracks(ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)),
	)
}

func (r *MongoTrackRepository) CountSearch(ctx context.Context, keyword, cityCode, trackType string, distance ...models.TrackDistanceRange) (int64, error) {
	filter := bson.M{"status": models.TrackStatusNormal, "raw_track_url": bson.M{"$exists": true, "$nin": bson.A{"", nil}}}
	if cityCode != "" {
		filter["city_code"] = bson.M{"$in": config.CityCodeCandidates(cityCode)}
	}
	if trackType != "" {
		filter["track_type"] = trackType
	}
	if keyword != "" {
		filter["title"] = primitive.Regex{Pattern: regexp.QuoteMeta(keyword), Options: "i"}
	}
	applySearchDistanceMongo(filter, distance)
	return r.collection.CountDocuments(ctx, filter)
}

// ListAll 返回全量未删除轨迹（按 start_time desc, id desc）。仅供管理后台使用。
func (r *MongoTrackRepository) ListAll(ctx context.Context, cursor *models.TrackListCursor, limit int) ([]*models.Track, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"status": bson.M{"$ne": models.TrackStatusDeleted}}
	if cursor != nil && !cursor.StartTime.IsZero() {
		filter["$or"] = []bson.M{
			{"start_time": bson.M{"$lt": cursor.StartTime}},
			{"start_time": cursor.StartTime, "id": bson.M{"$lt": cursor.ID}},
		}
	}
	return r.listTracks(ctx,
		filter,
		options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "id", Value: -1}}).SetLimit(int64(limit)),
	)
}

// CountAll 返回全量未删除轨迹数量。仅供管理后台使用。
func (r *MongoTrackRepository) CountAll(ctx context.Context) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"status": bson.M{"$ne": models.TrackStatusDeleted}})
}

func (r *MongoTrackRepository) ListAdminTracksByTitle(ctx context.Context, title string, cursor *models.TrackListCursor, limit int) ([]*models.Track, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"status": bson.M{"$ne": models.TrackStatusDeleted}, "title": primitive.Regex{Pattern: regexp.QuoteMeta(title), Options: "i"}}
	var total int64
	total, err := r.collection.CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, err
	}
	query := bson.M{"$and": bson.A{filter}}
	if cursor != nil && !cursor.StartTime.IsZero() {
		query["$and"] = bson.A{filter, bson.M{"$or": bson.A{bson.M{"start_time": bson.M{"$lt": cursor.StartTime}}, bson.M{"start_time": cursor.StartTime, "_id": bson.M{"$lt": cursor.ID}}}}}
	}
	items, err := r.listTracks(ctx, query, options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)))
	return items, total, err
}

func adminTrackMongoBase(filter AdminTrackListFilter) bson.M {
	query := bson.M{"status": bson.M{"$ne": models.TrackStatusDeleted}}
	if filter.Status != nil && *filter.Status == models.TrackStatusDeleted {
		query = bson.M{"status": models.TrackStatusDeleted}
	}
	if filter.Title != "" {
		query["title"] = primitive.Regex{Pattern: regexp.QuoteMeta(filter.Title), Options: "i"}
	}
	if filter.Keyword != "" {
		pattern := primitive.Regex{Pattern: regexp.QuoteMeta(filter.Keyword), Options: "i"}
		query["$or"] = bson.A{bson.M{"title": pattern}, bson.M{"_id": pattern}}
	}
	if filter.TrackType != "" {
		query["track_type"] = filter.TrackType
	}
	if filter.CityCode != "" {
		query["city_code"] = bson.M{"$in": config.CityCodeCandidates(filter.CityCode)}
	} else if len(filter.CityCodes) > 0 {
		query["city_code"] = bson.M{"$in": regionCodeCandidates(filter.CityCodes)}
	}
	if filter.Status != nil && *filter.Status != models.TrackStatusDeleted {
		query["status"] = *filter.Status
	}
	if filter.UserIDs != nil {
		query["user_id"] = bson.M{"$in": filter.UserIDs}
	}
	return query
}

func (r *MongoTrackRepository) ListAdminTracks(ctx context.Context, filter AdminTrackListFilter, cursor *models.TrackListCursor, limit int) ([]*models.Track, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	query := adminTrackMongoBase(filter)
	if filter.Missing != "" || filter.IsFeatured != nil {
		return r.listAdminTracksWithJoins(ctx, query, filter, cursor, limit)
	}
	var total int64
	total, err := r.collection.CountDocuments(ctx, query)
	if err != nil {
		return nil, 0, err
	}
	if cursor != nil && !cursor.StartTime.IsZero() {
		query = bson.M{"$and": bson.A{query, bson.M{"$or": bson.A{
			bson.M{"start_time": bson.M{"$lt": cursor.StartTime}},
			bson.M{"start_time": cursor.StartTime, "_id": bson.M{"$lt": cursor.ID}},
		}}}}
	}
	items, err := r.listTracks(ctx, query, options.Find().SetSort(bson.D{{Key: "start_time", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)))
	return items, total, err
}

// AdminHardDeleteTrack 物理删除已下架轨迹及其关联文档（与 MySQL 版同口径，尽力清理）。
// 仅允许删除 status=deleted 的记录。评论图片等 OSS 对象不在仓储层处理。
func (r *MongoTrackRepository) AdminHardDeleteTrack(ctx context.Context, trackID string) error {
	trackID = strings.TrimSpace(trackID)
	if trackID == "" {
		return ErrNotFound
	}
	var deletedTrack models.Track
	if err := r.collection.FindOne(ctx, bson.M{"_id": trackID}).Decode(&deletedTrack); err != nil {
		if err == mongo.ErrNoDocuments {
			return ErrNotFound
		}
		return err
	}
	if deletedTrack.Status != models.TrackStatusDeleted {
		return ErrConflict
	}
	res, err := r.collection.DeleteOne(ctx, bson.M{"_id": trackID, "status": models.TrackStatusDeleted})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		var count int64
		count, err = r.collection.CountDocuments(ctx, bson.M{"_id": trackID})
		if err != nil {
			return err
		}
		if count == 0 {
			return ErrNotFound
		}
		return ErrConflict
	}
	if deletedTrack.SessionID != "" {
		if err := NewMongoNavigationRepository(r.collection.Database().Collection("track_navigations")).DeleteNavigationResult(ctx, deletedTrack.UserID, deletedTrack.SessionID); err != nil {
			return err
		}
	}
	db := r.collection.Database()
	byTrackID := bson.M{"track_id": trackID}
	// 投稿：先取 submission_id 再删图片/事件。
	if subIDs, err := db.Collection("track_submissions").Distinct(ctx, "_id", byTrackID); err == nil && len(subIDs) > 0 {
		inSub := bson.M{"submission_id": bson.M{"$in": subIDs}}
		_, _ = db.Collection("track_submission_images").DeleteMany(ctx, inSub)
		_, _ = db.Collection("track_submission_events").DeleteMany(ctx, inSub)
	}
	// 评论反应按 comment_id 清理。
	if commentIDs, err := db.Collection("track_comments").Distinct(ctx, "_id", byTrackID); err == nil && len(commentIDs) > 0 {
		_, _ = db.Collection("track_comment_reactions").DeleteMany(ctx, bson.M{"comment_id": bson.M{"$in": commentIDs}})
	}
	for _, name := range []string{
		"track_photos", "track_submissions", "track_waypoints", "track_collects", "track_navigations",
		"track_map_index_jobs", "track_geo_indexes", "track_route_group_members",
		"track_scenic_spot_links", "track_likes", "track_comment_images",
		"track_comment_stats", "track_comments",
	} {
		if _, err := db.Collection(name).DeleteMany(ctx, byTrackID); err != nil {
			return err
		}
	}
	if _, err := db.Collection("track_place_records").DeleteMany(ctx, bson.M{"_id": "match:" + trackID}); err != nil {
		return err
	}
	return nil
}

func adminMongoTrackUploadFilter(start, end time.Time) bson.M {
	return bson.M{
		"created_at":    bson.M{"$gte": start, "$lt": end},
		"status":        bson.M{"$ne": models.TrackStatusDeleted},
		"is_running":    false,
		"raw_track_url": bson.M{"$exists": true, "$nin": bson.A{"", nil}},
	}
}

func (r *MongoTrackRepository) CountAdminUploadsBetween(ctx context.Context, start, end time.Time) (int64, error) {
	return r.collection.CountDocuments(ctx, adminMongoTrackUploadFilter(start, end))
}

func (r *MongoTrackRepository) CountAdminUploadUsersBetween(ctx context.Context, start, end time.Time) (int64, error) {
	values, err := r.collection.Distinct(ctx, "user_id", adminMongoTrackUploadFilter(start, end))
	if err != nil {
		return 0, err
	}
	return int64(len(values)), nil
}

func (r *MongoTrackRepository) ListAdminDailyUploadCounts(ctx context.Context, start, end time.Time) ([]models.AdminDailyCount, error) {
	timezone := start.Format("-07:00")
	cur, err := r.collection.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: adminMongoTrackUploadFilter(start, end)}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"$dateToString": bson.M{"date": "$created_at", "format": "%Y-%m-%d", "timezone": timezone}}, "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
	})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	items := make([]models.AdminDailyCount, 0)
	for cur.Next(ctx) {
		var row struct {
			Date  string `bson:"_id"`
			Count int64  `bson:"count"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		items = append(items, models.AdminDailyCount{Date: row.Date, Count: row.Count})
	}
	return items, cur.Err()
}

func (r *MongoTrackRepository) listTracks(ctx context.Context, filter interface{}, opts ...*options.FindOptions) ([]*models.Track, error) {
	cur, err := r.collection.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	res := make([]*models.Track, 0)
	for cur.Next(ctx) {
		var track models.Track
		if err := cur.Decode(&track); err != nil {
			return nil, err
		}
		normalizeTrackDescriptionMetadata(&track)
		res = append(res, &track)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

func normalizeTrackDescriptionMetadata(track *models.Track) {
	if track.DescriptionSource == "" {
		track.DescriptionSource = "auto"
	}
}

func (r *MongoTrackWaypointRepository) Create(ctx context.Context, waypoint *models.TrackWaypoint) error {
	if waypoint.TrackID == "" {
		return errors.New("track waypoint track_id is required")
	}
	if waypoint.CreatedAt.IsZero() {
		waypoint.CreatedAt = time.Now()
	}
	if waypoint.ID == 0 {
		r.mu.Lock()
		r.nextID++
		waypoint.ID = r.nextID
		r.mu.Unlock()
	}
	_, err := r.collection.InsertOne(ctx, waypoint)
	return err
}

func (r *MongoTrackWaypointRepository) ListByTrackID(ctx context.Context, trackID string) ([]*models.TrackWaypoint, error) {
	cur, err := r.collection.Find(ctx,
		bson.M{"track_id": trackID},
		options.Find().SetSort(bson.D{{Key: "node_time", Value: 1}, {Key: "id", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)

	res := make([]*models.TrackWaypoint, 0)
	for cur.Next(ctx) {
		var waypoint models.TrackWaypoint
		if err := cur.Decode(&waypoint); err != nil {
			return nil, err
		}
		res = append(res, &waypoint)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

// MongoUserRepository is a stub of UserRepository backed by MongoDB.
type MongoUserRepository struct {
	collection *mongo.Collection
}

// NewMongoUserRepository constructs a Mongo-backed UserRepository.
func NewMongoUserRepository(collection *mongo.Collection) *MongoUserRepository {
	return &MongoUserRepository{collection: collection}
}

func (r *MongoUserRepository) CreateIfNotExists(ctx context.Context, u *models.User) (*models.User, error) {
	if u.Phone != "" {
		phone, err := models.NormalizePhone(u.Phone)
		if err != nil {
			return nil, err
		}
		u.Phone = phone
		if err := r.requirePhoneConstraint(ctx); err != nil {
			return nil, err
		}
	}
	if existing, err := r.FindByID(ctx, u.ID); err == nil {
		if u.Phone != "" && existing.Phone != u.Phone {
			return nil, ErrAlreadyExists
		}
		return existing, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}
	u.UpdatedAt = u.CreatedAt
	if u.TokenVersion <= 0 {
		u.TokenVersion = 1
	}
	if _, err := r.collection.InsertOne(ctx, u); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			if existing, readErr := r.FindByID(ctx, u.ID); readErr == nil && (u.Phone == "" || existing.Phone == u.Phone) {
				return existing, nil
			}
		}
		return nil, phoneWriteError(err)
	}
	return cloneUser(u), nil
}

// FindByID is not implemented in this demo and returns an error.
func (r *MongoUserRepository) FindByID(ctx context.Context, id int64) (*models.User, error) {
	user := &models.User{}
	err := r.collection.FindOne(ctx, bson.M{"_id": id}).Decode(user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return user, err
}

func (r *MongoUserRepository) FindByIDs(ctx context.Context, ids []int64) (map[int64]*models.User, error) {
	result := make(map[int64]*models.User, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.collection.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	for rows.Next(ctx) {
		user := &models.User{}
		if err := rows.Decode(user); err != nil {
			return nil, err
		}
		result[user.ID] = user
	}
	return result, rows.Err()
}

func (r *MongoUserRepository) FindByPhone(ctx context.Context, phone string) (*models.User, error) {
	phone, err := models.NormalizePhone(phone)
	if err != nil {
		return nil, err
	}
	rows, err := r.collection.Find(ctx, bson.M{"phone": phone}, options.Find().SetLimit(2))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	var users []*models.User
	if err := rows.All(ctx, &users); err != nil {
		return nil, err
	}
	if len(users) == 0 {
		return nil, ErrNotFound
	}
	if len(users) > 1 {
		return nil, ErrPhoneAmbiguous
	}
	return cloneUser(users[0]), nil
}

func (r *MongoUserRepository) FindByNickname(ctx context.Context, nickname string) (*models.User, error) {
	var user models.User
	err := r.collection.FindOne(ctx, bson.M{"nickname": nickname}).Decode(&user)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	return &user, err
}

func (r *MongoUserRepository) Update(ctx context.Context, user *models.User) error {
	if user.TokenVersion <= 0 {
		user.TokenVersion = 1
	}
	user.UpdatedAt = time.Now()
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": user.ID}, bson.M{"$set": bson.M{
		"nickname": user.Nickname, "avatar_url": user.AvatarURL, "signature": user.Signature,
		"background_url": user.BackgroundURL, "gender": user.Gender,
		"birthday":        user.Birthday,
		"is_internal":     user.IsInternal,
		"client_language": user.ClientLanguage, "token_version": user.TokenVersion, "updated_at": user.UpdatedAt,
	}})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

// ListAll is not implemented in this demo and returns an error.
func (r *MongoUserRepository) ListAll(ctx context.Context, cursor *models.UserListCursor, limit int) ([]*models.User, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{}
	if cursor != nil {
		filter["$or"] = bson.A{bson.M{"created_at": bson.M{"$lt": cursor.CreatedAt}}, bson.M{"created_at": cursor.CreatedAt, "_id": bson.M{"$lt": cursor.ID}}}
	}
	rows, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	items := make([]*models.User, 0)
	for rows.Next(ctx) {
		item := &models.User{}
		if err := rows.Decode(item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *MongoUserRepository) ListAdminUsers(ctx context.Context, filter AdminUserListFilter, cursor *models.UserListCursor, limit int) ([]*models.User, int64, error) {
	if filter.UserIDs != nil && len(filter.UserIDs) == 0 && !filter.ExcludeUserIDs {
		return []*models.User{}, 0, nil
	}
	if limit <= 0 {
		limit = 20
	}
	query := bson.M{}
	if len(filter.UserIDs) > 0 {
		operator := "$in"
		if filter.ExcludeUserIDs {
			operator = "$nin"
		}
		query["_id"] = bson.M{operator: filter.UserIDs}
	}
	if filter.Title != "" {
		query["nickname"] = primitive.Regex{Pattern: regexp.QuoteMeta(filter.Title), Options: "i"}
	}
	if filter.IsInternal != nil {
		if *filter.IsInternal {
			query["is_internal"] = true
		} else {
			query["is_internal"] = bson.M{"$ne": true}
		}
	}
	if filter.CityCode != "" {
		query["city_code"] = bson.M{"$in": config.CityCodeCandidates(filter.CityCode)}
	}
	if filter.ProvinceCode != "" {
		query["province_code"] = bson.M{"$in": config.CityCodeCandidates(filter.ProvinceCode)}
	}
	switch filter.Gender {
	case "male", "female":
		query["gender"] = filter.Gender
	case "unknown":
		query["gender"] = bson.M{"$nin": bson.A{"male", "female"}}
	}
	if ranges := adminZodiacMonthDayRanges(filter.ZodiacSign); len(ranges) > 0 {
		query["birthday"] = bson.M{
			"$regex": `^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`,
			"$gte":   "1900-01-01",
			"$lte":   time.Now().Format(time.DateOnly),
		}
		parts := make(bson.A, 0, len(ranges))
		for _, bounds := range ranges {
			parts = append(parts, bson.M{"$and": bson.A{
				bson.M{"$gte": bson.A{bson.M{"$substrCP": bson.A{"$birthday", 5, 5}}, bounds[0]}},
				bson.M{"$lte": bson.A{bson.M{"$substrCP": bson.A{"$birthday", 5, 5}}, bounds[1]}},
			}})
		}
		query["$expr"] = bson.M{"$or": parts}
	}
	pipeline := mongo.Pipeline{{{Key: "$match", Value: query}}}
	if filter.Restricted != nil {
		now := time.Now()
		pipeline = append(pipeline,
			bson.D{{Key: "$lookup", Value: bson.D{
				{Key: "from", Value: "user_account_restrictions"},
				{Key: "let", Value: bson.D{{Key: "admin_user_id", Value: "$_id"}}},
				{Key: "pipeline", Value: mongo.Pipeline{{{Key: "$match", Value: bson.D{{Key: "$expr", Value: bson.D{{Key: "$and", Value: bson.A{
					bson.M{"$eq": bson.A{"$user_id", "$$admin_user_id"}},
					bson.M{"$eq": bson.A{"$status", models.AccountRestrictionStatusActive}},
					bson.M{"$or": bson.A{
						bson.M{"$eq": bson.A{bson.M{"$ifNull": bson.A{"$expires_at", nil}}, nil}},
						bson.M{"$gt": bson.A{"$expires_at", now}},
					}},
				}}}}}}}}},
				{Key: "as", Value: "admin_active_restrictions"},
			}}},
		)
		size := int64(0)
		operator := "$eq"
		if *filter.Restricted {
			operator = "$gt"
		}
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.D{{Key: "$expr", Value: bson.D{{Key: operator, Value: bson.A{bson.M{"$size": "$admin_active_restrictions"}, size}}}}}}})
	}
	itemStages := mongo.Pipeline{}
	if cursor != nil && !cursor.CreatedAt.IsZero() {
		itemStages = append(itemStages, bson.D{{Key: "$match", Value: bson.M{"$or": bson.A{
			bson.M{"created_at": bson.M{"$lt": cursor.CreatedAt}},
			bson.M{"created_at": cursor.CreatedAt, "_id": bson.M{"$lt": cursor.ID}},
		}}}})
	}
	itemStages = append(itemStages,
		bson.D{{Key: "$sort", Value: bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}}},
		bson.D{{Key: "$limit", Value: limit}},
	)
	pipeline = append(pipeline, bson.D{{Key: "$facet", Value: bson.D{
		{Key: "total", Value: mongo.Pipeline{{{Key: "$count", Value: "count"}}}},
		{Key: "items", Value: itemStages},
	}}})
	rows, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close(ctx)
	if !rows.Next(ctx) {
		return nil, 0, rows.Err()
	}
	var result struct {
		Items []*models.User `bson:"items"`
		Total []struct {
			Count int64 `bson:"count"`
		} `bson:"total"`
	}
	if err := rows.Decode(&result); err != nil {
		return nil, 0, err
	}
	var total int64
	if len(result.Total) > 0 {
		total = result.Total[0].Count
	}
	return result.Items, total, rows.Err()
}

// CountAll is not implemented in this demo and returns an error.
func (r *MongoUserRepository) CountAll(context.Context) (int64, error) {
	return 0, errors.New("MongoUserRepository.CountAll not implemented")
}

func (r *MongoUserRepository) CountAdminUsersBetween(ctx context.Context, start, end time.Time) (int64, error) {
	return r.collection.CountDocuments(ctx, bson.M{"created_at": bson.M{"$gte": start, "$lt": end}})
}

func (r *MongoUserRepository) ListAdminDailyUserCounts(ctx context.Context, start, end time.Time) ([]models.AdminDailyCount, error) {
	timezone := start.Format("-07:00")
	cur, err := r.collection.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"created_at": bson.M{"$gte": start, "$lt": end}}}},
		{{Key: "$group", Value: bson.M{"_id": bson.M{"$dateToString": bson.M{"date": "$created_at", "format": "%Y-%m-%d", "timezone": timezone}}, "count": bson.M{"$sum": 1}}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
	})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	items := make([]models.AdminDailyCount, 0)
	for cur.Next(ctx) {
		var row struct {
			Date  string `bson:"_id"`
			Count int64  `bson:"count"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, err
		}
		items = append(items, models.AdminDailyCount{Date: row.Date, Count: row.Count})
	}
	return items, cur.Err()
}

type MongoAccountRestrictionRepository struct {
	collection *mongo.Collection
}

func NewMongoAccountRestrictionRepository(collection *mongo.Collection) *MongoAccountRestrictionRepository {
	return &MongoAccountRestrictionRepository{collection: collection}
}

func (r *MongoAccountRestrictionRepository) EnsureIndexes(ctx context.Context) error {
	_, err := r.collection.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "status", Value: 1}, {Key: "expires_at", Value: 1}}},
		{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}},
	})
	return err
}

func (r *MongoAccountRestrictionRepository) CreateAccountRestriction(ctx context.Context, item *models.AccountRestriction) error {
	if item == nil || item.UserID <= 0 {
		return errors.New("account restriction user_id is required")
	}
	if item.ID <= 0 {
		var id [8]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		item.ID = 1 + int64(binary.BigEndian.Uint64(id[:])&((1<<62)-1))
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now()
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	if item.Status == "" {
		item.Status = models.AccountRestrictionStatusActive
	}
	_, err := r.collection.InsertOne(ctx, item)
	return err
}

func mongoActiveAccountRestriction(userID int64, now time.Time) bson.M {
	return bson.M{"user_id": userID, "status": models.AccountRestrictionStatusActive,
		"$or": bson.A{bson.M{"expires_at": nil}, bson.M{"expires_at": bson.M{"$gt": now}}}}
}

func (r *MongoAccountRestrictionRepository) FindActiveAccountRestriction(ctx context.Context, userID int64, now time.Time) (*models.AccountRestriction, error) {
	var item models.AccountRestriction
	err := r.collection.FindOne(ctx, mongoActiveAccountRestriction(userID, now),
		options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})).Decode(&item)
	if err == mongo.ErrNoDocuments {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (r *MongoAccountRestrictionRepository) ListAccountRestrictionsByUserID(ctx context.Context, userID int64, limit int) ([]*models.AccountRestriction, error) {
	if limit <= 0 {
		limit = 50
	}
	cursor, err := r.collection.Find(ctx, bson.M{"user_id": userID},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := make([]*models.AccountRestriction, 0)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *MongoAccountRestrictionRepository) RevokeActiveAccountRestrictions(ctx context.Context, userID int64, _ string, now time.Time) (int64, error) {
	return r.revokeAccountRestrictions(ctx, mongoActiveAccountRestriction(userID, now), now)
}

func (r *MongoAccountRestrictionRepository) RevokeAccountRestriction(ctx context.Context, userID, restrictionID int64, now time.Time) (int64, error) {
	filter := mongoActiveAccountRestriction(userID, now)
	filter["_id"] = restrictionID
	return r.revokeAccountRestrictions(ctx, filter, now)
}

func (r *MongoAccountRestrictionRepository) revokeAccountRestrictions(ctx context.Context, filter bson.M, now time.Time) (int64, error) {
	result, err := r.collection.UpdateMany(ctx, filter, bson.M{"$set": bson.M{
		"status": models.AccountRestrictionStatusRevoked, "updated_at": now, "revoked_at": now,
	}})
	if err != nil {
		return 0, err
	}
	return result.ModifiedCount, nil
}

// MongoCollectRepository implements CollectRepository backed by MongoDB.
type MongoCollectRepository struct {
	collection *mongo.Collection
}

// NewMongoCollectRepository constructs a Mongo-backed CollectRepository.
func NewMongoCollectRepository(collection *mongo.Collection) *MongoCollectRepository {
	if collection != nil {
		_, _ = collection.Indexes().CreateMany(context.Background(), []mongo.IndexModel{
			{Keys: bson.D{{Key: "user_id", Value: 1}, {Key: "track_id", Value: 1}}, Options: options.Index().SetName("uk_collect_user_track").SetUnique(true)},
			{Keys: bson.D{{Key: "track_id", Value: 1}}, Options: options.Index().SetName("idx_collects_track")},
		})
	}
	return &MongoCollectRepository{collection: collection}
}

func (r *MongoCollectRepository) IsCollected(ctx context.Context, userID int64, trackID string) (bool, error) {
	err := r.collection.FindOne(ctx, bson.M{"user_id": userID, "track_id": trackID}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	return err == nil, err
}

func (r *MongoCollectRepository) ListCollectedByTrackIDs(ctx context.Context, userID int64, trackIDs []string) (map[string]bool, error) {
	ids := uniqueNonEmptyStrings(trackIDs)
	result := make(map[string]bool, len(ids))
	for _, id := range ids {
		result[id] = false
	}
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.collection.Find(ctx, bson.M{"user_id": userID, "track_id": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{"track_id": 1}))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	for rows.Next(ctx) {
		var row struct {
			TrackID string `bson:"track_id"`
		}
		if err := rows.Decode(&row); err != nil {
			return nil, err
		}
		result[row.TrackID] = true
	}
	return result, rows.Err()
}

func (r *MongoCollectRepository) ListByUserID(ctx context.Context, userID int64, cursor *models.TrackCollectCursor, limit int) ([]*models.TrackCollect, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"user_id": userID}
	if cursor != nil {
		filter["$or"] = bson.A{bson.M{"created_at": bson.M{"$lt": cursor.CreatedAt}}, bson.M{"created_at": cursor.CreatedAt, "track_id": bson.M{"$lt": cursor.TrackID}}}
	}
	rows, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "track_id", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	items := make([]*models.TrackCollect, 0)
	for rows.Next(ctx) {
		item := &models.TrackCollect{}
		if err := rows.Decode(item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *MongoCollectRepository) RemoveByTrackID(ctx context.Context, trackID string) error {
	_, err := r.collection.DeleteMany(ctx, bson.M{"track_id": trackID})
	return err
}

func (r *MongoCollectRepository) CountByTrackIDs(ctx context.Context, trackIDs []string) (map[string]int64, error) {
	ids := uniqueNonEmptyStrings(trackIDs)
	result := make(map[string]int64, len(ids))
	for _, id := range ids {
		result[id] = 0
	}
	if len(ids) == 0 {
		return result, nil
	}
	pipeline := mongo.Pipeline{bson.D{{Key: "$match", Value: bson.M{"track_id": bson.M{"$in": ids}}}}, bson.D{{Key: "$group", Value: bson.M{"_id": "$track_id", "count": bson.M{"$sum": 1}}}}}
	rows, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	for rows.Next(ctx) {
		var row struct {
			TrackID string `bson:"_id"`
			Count   int64  `bson:"count"`
		}
		if err := rows.Decode(&row); err != nil {
			return nil, err
		}
		result[row.TrackID] = row.Count
	}
	return result, rows.Err()
}

func (r *MongoCollectRepository) AddCollect(ctx context.Context, userID int64, trackID string) error {
	_, err := r.collection.UpdateOne(ctx, bson.M{"user_id": userID, "track_id": trackID},
		bson.M{"$setOnInsert": models.TrackCollect{UserID: userID, TrackID: trackID, CreatedAt: time.Now()}}, options.Update().SetUpsert(true))
	if mongo.IsDuplicateKeyError(err) {
		return nil
	}
	return err
}

func (r *MongoCollectRepository) RemoveCollect(ctx context.Context, userID int64, trackID string) error {
	_, err := r.collection.DeleteOne(ctx, bson.M{"user_id": userID, "track_id": trackID})
	return err
}

// MongoFollowRepository is a stub of FollowRepository backed by MongoDB.
type MongoFollowRepository struct {
	collection *mongo.Collection
}

// NewMongoFollowRepository constructs a Mongo-backed FollowRepository.
func NewMongoFollowRepository(collection *mongo.Collection) *MongoFollowRepository {
	return &MongoFollowRepository{collection: collection}
}

func (r *MongoFollowRepository) IsFollowing(context.Context, int64, int64) (bool, error) {
	return false, errors.New("MongoFollowRepository.IsFollowing not implemented")
}

func (r *MongoFollowRepository) AddFollow(context.Context, int64, int64) error {
	return errors.New("MongoFollowRepository.AddFollow not implemented")
}

func (r *MongoFollowRepository) RemoveFollow(context.Context, int64, int64) error {
	return errors.New("MongoFollowRepository.RemoveFollow not implemented")
}

func (r *MongoFollowRepository) ListFollowing(ctx context.Context, userID int64, cursor *models.UserFollowCursor, limit int) ([]*models.UserFollow, error) {
	if limit <= 0 {
		limit = 20
	}
	filter := bson.M{"follower_user_id": userID}
	if cursor != nil {
		filter["$or"] = bson.A{bson.M{"created_at": bson.M{"$lt": cursor.CreatedAt}}, bson.M{"created_at": cursor.CreatedAt, "followee_user_id": bson.M{"$lt": cursor.UserID}}}
	}
	rows, err := r.collection.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "followee_user_id", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer rows.Close(ctx)
	items := make([]*models.UserFollow, 0)
	for rows.Next(ctx) {
		item := &models.UserFollow{}
		if err := rows.Decode(item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *MongoFollowRepository) ListFollowers(context.Context, int64, *models.UserFollowCursor, int) ([]*models.UserFollow, error) {
	return nil, errors.New("MongoFollowRepository.ListFollowers not implemented")
}

func (r *MongoFollowRepository) CountFollowing(context.Context, int64) (int64, error) {
	return 0, errors.New("MongoFollowRepository.CountFollowing not implemented")
}

func (r *MongoFollowRepository) CountFollowers(context.Context, int64) (int64, error) {
	return 0, errors.New("MongoFollowRepository.CountFollowers not implemented")
}

// MongoNavigationRepository implements NavigationRepository backed by MongoDB.
type MongoNavigationRepository struct {
	collection *mongo.Collection
}

// NewMongoNavigationRepository constructs a Mongo-backed NavigationRepository.
func NewMongoNavigationRepository(collection *mongo.Collection) *MongoNavigationRepository {
	return &MongoNavigationRepository{collection: collection}
}

func (r *MongoNavigationRepository) AddNavigation(ctx context.Context, userID int64, trackID string) error {
	if userID <= 0 || trackID == "" {
		return nil
	}
	_, err := r.collection.InsertOne(ctx, &models.TrackNavigation{
		ID: time.Now().UnixNano(), TrackID: trackID, NavigatorUserID: userID, CreatedAt: time.Now(),
	})
	return err
}

func (r *MongoNavigationRepository) CountByTrackIDs(ctx context.Context, trackIDs []string) (map[string]int64, error) {
	ids := uniqueNonEmptyStrings(trackIDs)
	result := make(map[string]int64, len(ids))
	for _, id := range ids {
		result[id] = 0
	}
	if len(ids) == 0 {
		return result, nil
	}
	pipeline := append(mongoActiveNavigations(bson.M{"track_id": bson.M{"$in": ids}}),
		bson.D{{Key: "$group", Value: bson.M{"_id": "$track_id", "count": bson.M{"$sum": 1}}}})
	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		var row struct {
			TrackID string `bson:"_id"`
			Count   int64  `bson:"count"`
		}
		if err := cursor.Decode(&row); err != nil {
			return nil, err
		}
		result[row.TrackID] = row.Count
	}
	return result, cursor.Err()
}

func (r *MongoNavigationRepository) ListByUserID(ctx context.Context, userID int64, limit int) ([]*models.TrackNavigation, error) {
	if limit <= 0 {
		limit = 1000
	}
	pipeline := append(mongoActiveNavigations(bson.M{"navigator_user_id": userID, "track_id": bson.M{"$ne": ""}}),
		bson.D{{Key: "$sort", Value: bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}}}, bson.D{{Key: "$limit", Value: int64(limit)}})
	cursor, err := r.collection.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := make([]*models.TrackNavigation, 0)
	for cursor.Next(ctx) {
		item := &models.TrackNavigation{}
		if err := cursor.Decode(item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, cursor.Err()
}

// MongoLoginLogRepository is a stub of LoginLogRepository backed by MongoDB.
type MongoLoginLogRepository struct {
	collection *mongo.Collection
}

// NewMongoLoginLogRepository constructs a Mongo-backed LoginLogRepository.
func NewMongoLoginLogRepository(collection *mongo.Collection) *MongoLoginLogRepository {
	return &MongoLoginLogRepository{collection: collection}
}

// Create is not implemented in this demo and returns an error.
func (r *MongoLoginLogRepository) Create(context.Context, *models.LoginLog) error {
	return errors.New("MongoLoginLogRepository.Create not implemented")
}

// ListByUserID is not implemented in this demo and returns an error.
func (r *MongoLoginLogRepository) ListByUserID(context.Context, int64, int) ([]*models.LoginLog, error) {
	return nil, errors.New("MongoLoginLogRepository.ListByUserID not implemented")
}

// MongoAppReleaseRepository is a stub of AppReleaseRepository backed by MongoDB.
type MongoAppReleaseRepository struct {
	collection *mongo.Collection
}

type MongoFeedbackRepository struct {
	collection *mongo.Collection
}

// NewMongoAppReleaseRepository constructs a Mongo-backed AppReleaseRepository.
func NewMongoAppReleaseRepository(collection *mongo.Collection) *MongoAppReleaseRepository {
	return &MongoAppReleaseRepository{collection: collection}
}

func NewMongoFeedbackRepository(collection *mongo.Collection) *MongoFeedbackRepository {
	return &MongoFeedbackRepository{collection: collection}
}

func (r *MongoAppReleaseRepository) Upsert(context.Context, *models.AppRelease) error {
	return errors.New("MongoAppReleaseRepository.Upsert not implemented")
}

func (r *MongoAppReleaseRepository) GetByID(context.Context, int64) (*models.AppRelease, error) {
	return nil, errors.New("MongoAppReleaseRepository.GetByID not implemented")
}

func (r *MongoAppReleaseRepository) GetByPlatformVersion(context.Context, models.AppReleasePlatform, int64) (*models.AppRelease, error) {
	return nil, errors.New("MongoAppReleaseRepository.GetByPlatformVersion not implemented")
}

func (r *MongoAppReleaseRepository) List(context.Context, models.AppReleaseListFilter) ([]*models.AppRelease, error) {
	return nil, errors.New("MongoAppReleaseRepository.List not implemented")
}

func (r *MongoAppReleaseRepository) GetLatestPublished(context.Context, models.AppReleasePlatform) (*models.AppRelease, error) {
	return nil, errors.New("MongoAppReleaseRepository.GetLatestPublished not implemented")
}

func (r *MongoAppReleaseRepository) UpdateLatestPublishedPolicy(context.Context, models.AppReleasePlatform, models.AppReleasePolicyUpdate) (*models.AppRelease, error) {
	return nil, errors.New("MongoAppReleaseRepository.UpdateLatestPublishedPolicy not implemented")
}

func (r *MongoAppReleaseRepository) Delete(context.Context, int64) error {
	return errors.New("MongoAppReleaseRepository.Delete not implemented")
}

func (r *MongoFeedbackRepository) Create(ctx context.Context, feedback *models.Feedback) error {
	if feedback == nil || feedback.FeedbackID == "" {
		return errors.New("feedback id is required")
	}
	now := time.Now()
	if feedback.CreatedAt.IsZero() {
		feedback.CreatedAt = now
	}
	if feedback.UpdatedAt.IsZero() {
		feedback.UpdatedAt = feedback.CreatedAt
	}
	if feedback.Status == "" {
		feedback.Status = models.FeedbackStatusPending
	}
	_, err := r.collection.InsertOne(ctx, feedback)
	if mongo.IsDuplicateKeyError(err) {
		return ErrAlreadyExists
	}
	return err
}

func (r *MongoFeedbackRepository) FindByFeedbackID(ctx context.Context, feedbackID string) (*models.Feedback, error) {
	var feedback models.Feedback
	err := r.collection.FindOne(ctx, bson.M{"feedback_id": feedbackID}).Decode(&feedback)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &feedback, nil
}

func (r *MongoFeedbackRepository) List(ctx context.Context, filter models.FeedbackListFilter) ([]*models.Feedback, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	query := bson.M{}
	if filter.UserID > 0 {
		query["user_id"] = filter.UserID
	}
	if filter.Status != "" {
		query["status"] = filter.Status
	}
	if filter.AppVersion != "" {
		query["app_version"] = filter.AppVersion
	}
	if filter.Kind == "correction" {
		query["correction"] = bson.M{"$type": "object"}
	}
	if filter.Kind == "feedback" {
		query["correction"] = nil
	}
	if filter.TrackID != "" {
		query["correction.track_id"] = filter.TrackID
	}
	if filter.OptionID != "" {
		query["correction.option_id"] = filter.OptionID
	}
	if filter.Cursor != nil && !filter.Cursor.CreatedAt.IsZero() && filter.Cursor.FeedbackID != "" {
		query["$or"] = bson.A{
			bson.M{"created_at": bson.M{"$lt": filter.Cursor.CreatedAt}},
			bson.M{"created_at": filter.Cursor.CreatedAt, "feedback_id": bson.M{"$lt": filter.Cursor.FeedbackID}},
		}
	}
	cur, err := r.collection.Find(ctx, query, options.Find().
		SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "feedback_id", Value: -1}}).
		SetLimit(int64(limit)),
	)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	res := make([]*models.Feedback, 0, limit)
	for cur.Next(ctx) {
		var item models.Feedback
		if err := cur.Decode(&item); err != nil {
			return nil, err
		}
		res = append(res, &item)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	return res, nil
}

func (r *MongoFeedbackRepository) CountByUserAndStatuses(ctx context.Context, userID int64, statuses []models.FeedbackStatus) (int64, error) {
	if userID <= 0 || len(statuses) == 0 {
		return 0, nil
	}
	count, err := r.collection.CountDocuments(ctx, bson.M{
		"user_id": userID,
		"status":  bson.M{"$in": statuses},
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *MongoFeedbackRepository) UpdateStatus(ctx context.Context, feedbackID string, status models.FeedbackStatus, reply string) error {
	res, err := r.collection.UpdateOne(ctx,
		bson.M{"feedback_id": feedbackID},
		bson.M{"$set": bson.M{"status": status, "reply": reply, "updated_at": time.Now()}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}
