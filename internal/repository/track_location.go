package repository

import (
	"context"
	"time"

	"github.com/tongyichu/track_server/internal/models"
	"go.mongodb.org/mongo-driver/bson"
)

// TrackLocationWriter compares the original metadata too, since MySQL updated_at
// alone cannot distinguish writes within the same second.
type TrackLocationWriter interface {
	UpdateTrackLocationIfUnchanged(context.Context, *models.Track, string, string) (bool, error)
}

func (r *MySQLTrackRepository) UpdateTrackLocationIfUnchanged(ctx context.Context, t *models.Track, city, addr string) (bool, error) {
	res, err := r.db.ExecContext(ctx, `UPDATE track_records SET city_code=?, locate_addr=?, updated_at=?
        WHERE id=? AND user_id=? AND updated_at=? AND BINARY raw_track_url=? AND status=? AND status IN (1,2)
        AND is_running=0 AND deleted_at IS NULL AND BINARY city_code=? AND BINARY locate_addr=?`,
		city, addr, time.Now(), t.ID, t.UserID, t.UpdatedAt, t.RawTrackURL, t.Status, t.CityCode, t.LocateAddr)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *MongoTrackRepository) UpdateTrackLocationIfUnchanged(ctx context.Context, t *models.Track, city, addr string) (bool, error) {
	if t.Status != models.TrackStatusNormal && t.Status != models.TrackStatusPrivate {
		return false, nil
	}
	original := func(s string) any {
		if s == "" {
			return bson.M{"$in": bson.A{"", nil}}
		}
		return s
	}
	filter := bson.M{"_id": t.ID, "user_id": t.UserID, "updated_at": t.UpdatedAt, "raw_track_url": t.RawTrackURL,
		"status": t.Status, "is_running": false, "deleted_at": bson.M{"$in": bson.A{nil, time.Time{}}},
		"city_code": original(t.CityCode), "locate_addr": original(t.LocateAddr)}
	result, err := r.collection.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"city_code": city, "locate_addr": addr, "updated_at": time.Now()}})
	if err != nil {
		return false, err
	}
	return result.MatchedCount > 0, nil
}

func (r *InMemoryTrackRepository) UpdateTrackLocationIfUnchanged(_ context.Context, expected *models.Track, city, addr string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.tracks[expected.ID]
	if t == nil || t.UserID != expected.UserID || !t.UpdatedAt.Equal(expected.UpdatedAt) || t.RawTrackURL != expected.RawTrackURL ||
		t.IsRunning || !t.DeletedAt.IsZero() || t.Status != expected.Status || (t.Status != models.TrackStatusNormal && t.Status != models.TrackStatusPrivate) ||
		t.CityCode != expected.CityCode || t.LocateAddr != expected.LocateAddr {
		return false, nil
	}
	next := *t
	next.CityCode, next.LocateAddr, next.UpdatedAt = city, addr, time.Now()
	r.tracks[t.ID] = &next
	return true, nil
}
