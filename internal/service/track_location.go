package service

import (
	"context"
	"errors"
	"strings"

	"github.com/tongyichu/track_server/internal/config"
	"github.com/tongyichu/track_server/internal/maparea"
	"github.com/tongyichu/track_server/internal/models"
	"github.com/tongyichu/track_server/internal/repository"
)

// UnusableTrackAddress matches whole fallback values, never substrings of place names.
func UnusableTrackAddress(addr string) bool {
	value := strings.TrimSpace(addr)
	switch strings.ToLower(value) {
	case "", "-", "--", "已定位", "正在定位", "定位中", "未定位", "定位失败", "模拟定位", "位置未知", "未知位置", "未知", "暂无位置", "located", "locating", "unknown location", "unknown", "null":
		return true
	}
	return coordinateLocation.MatchString(value)
}

// TrackStartLocation accepts the already normalized GCJ02 start, including historical
// geo indexes. Only a catalog match can contribute a city or district.
func TrackStartLocation(lat, lng float64) (string, string) {
	area := maparea.DefaultCatalog().ResolveDistrict(lat, lng)
	if area == nil {
		return "", ""
	}
	code, _ := config.ResolveCityCode(area.CityCode)
	city, district := config.CityNameByCode(code), area.Name()
	if district == "" {
		return code, city
	}
	if !isDepartureDistrict(area) || strings.HasPrefix(district, city) {
		return code, district
	}
	return code, city + district
}

func fillIndexedTrackLocation(ctx context.Context, tracks repository.TrackRepository, t *models.Track, index *models.TrackGeoIndex) error {
	missingCity := strings.TrimSpace(t.CityCode) == ""
	missingAddr := UnusableTrackAddress(t.LocateAddr)
	if !missingCity && !missingAddr {
		return nil
	}
	city, addr := TrackStartLocation(index.StartLat, index.StartLng)
	if !missingCity || city == "" {
		city = t.CityCode
	}
	if !missingAddr || addr == "" {
		addr = t.LocateAddr
	}
	if city == t.CityCode && addr == t.LocateAddr {
		return nil
	}
	writer, ok := tracks.(repository.TrackLocationWriter)
	if !ok {
		return errors.New("track location writer unavailable")
	}
	changed, err := writer.UpdateTrackLocationIfUnchanged(ctx, t, city, addr)
	if err != nil {
		return err
	}
	if !changed {
		return errors.New("track changed during start location repair")
	}
	index.CityCode = city
	return nil
}
