package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/tongyichu/track_server/internal/models"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const scenicSpotBoundarySchema = `CREATE TABLE IF NOT EXISTS scenic_spot_boundaries (
	spot_id VARCHAR(64) NOT NULL PRIMARY KEY,
	version BIGINT NOT NULL,
	data_json JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`

func (r *MySQLScenicSpotRepository) GetScenicSpotBoundary(ctx context.Context, id string) (*models.ScenicSpotBoundary, error) {
	var raw []byte
	err := r.db.QueryRowContext(ctx, "SELECT data_json FROM scenic_spot_boundaries WHERE spot_id=?", id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var out models.ScenicSpotBoundary
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *MySQLScenicSpotRepository) PutScenicSpotBoundary(ctx context.Context, value *models.ScenicSpotBoundary, expected int64) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if expected == 0 {
		_, err = r.db.ExecContext(ctx, "INSERT INTO scenic_spot_boundaries (spot_id,version,data_json) VALUES (?,?,?)", value.SpotID, value.Version, string(raw))
		if errors.Is(mapMySQLConflict(err), ErrAlreadyExists) {
			return ErrConflict
		}
		return err
	}
	res, err := r.db.ExecContext(ctx, "UPDATE scenic_spot_boundaries SET version=?,data_json=? WHERE spot_id=? AND version=?", value.Version, string(raw), value.SpotID, expected)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return ErrConflict
	}
	return err
}

func (r *MongoScenicSpotRepository) GetScenicSpotBoundary(ctx context.Context, id string) (*models.ScenicSpotBoundary, error) {
	var out models.ScenicSpotBoundary
	err := r.boundaries.FindOne(ctx, bson.M{"_id": id}).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *MongoScenicSpotRepository) PutScenicSpotBoundary(ctx context.Context, value *models.ScenicSpotBoundary, expected int64) error {
	if expected == 0 {
		_, err := r.boundaries.InsertOne(ctx, value)
		if mongo.IsDuplicateKeyError(err) {
			return ErrConflict
		}
		return err
	}
	res, err := r.boundaries.ReplaceOne(ctx, bson.M{"_id": value.SpotID, "version": expected}, value)
	if err == nil && res.MatchedCount == 0 {
		return ErrConflict
	}
	return err
}

func (r *MemoryScenicSpotRepository) GetScenicSpotBoundary(_ context.Context, id string) (*models.ScenicSpotBoundary, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if value := r.boundaries[id]; value != nil {
		return cloneScenic(value), nil
	}
	return nil, ErrNotFound
}

func (r *MemoryScenicSpotRepository) PutScenicSpotBoundary(_ context.Context, value *models.ScenicSpotBoundary, expected int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	current := r.boundaries[value.SpotID]
	if current == nil && expected != 0 || current != nil && current.Version != expected {
		return ErrConflict
	}
	r.boundaries[value.SpotID] = cloneScenic(value)
	return nil
}
