package subway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"
)

var (
	ErrBusy        = errors.New("subway network update is already running")
	ErrUnsupported = errors.New("no update source for this city")
	ErrIncomplete  = errors.New("subway source is older or incomplete")
)

var citySources = map[string]struct{ network, routeFilter string }{
	"cn:110000": {"北京地铁", `[route~"^(subway|light_rail)$"]`},
	"cn:330100": {"杭州地铁", `["route"="subway"]`},
	"cn:610100": {"西安地铁", `["route"="subway"]`},
	"cn:510100": {"成都地铁", `["route"="subway"]`},
}

type Store struct {
	dir     string
	client  *http.Client
	refresh sync.Mutex
}

type Update struct {
	Version       time.Time `json:"version"`
	Changed       bool      `json:"changed"`
	AddedStations int       `json:"added_stations"`
	AddedLines    int       `json:"added_lines"`
}

func NewStore(dir string) *Store {
	return &Store{dir: dir, client: &http.Client{Timeout: 36 * time.Second}}
}

func (s *Store) Load(region string) ([]byte, error) {
	if !ValidRegionID(region) {
		return nil, os.ErrNotExist
	}
	if s != nil && s.dir != "" {
		if data, err := os.ReadFile(s.path(region)); err == nil {
			return data, nil
		}
	}
	return Load(region)
}

func (s *Store) path(region string) string {
	return filepath.Join(s.dir, strings.ReplaceAll(region, ":", "_")+".json")
}

func (s *Store) Refresh(ctx context.Context, region string) (Update, error) {
	city, ok := citySources[region]
	if s == nil || s.dir == "" || !ok {
		return Update{}, ErrUnsupported
	}
	if !s.refresh.TryLock() {
		return Update{}, ErrBusy
	}
	defer s.refresh.Unlock()

	previousBytes, err := s.Load(region)
	var previous Network
	if err != nil {
		return Update{}, err
	}
	if err := json.Unmarshal(previousBytes, &previous); err != nil {
		return Update{}, err
	}
	source, err := s.fetch(ctx, city.network, city.routeFilter, previous.Version)
	if err != nil {
		return Update{}, err
	}
	date := source.Header.Version
	if date.IsZero() || date.Before(previous.Version) || date.After(time.Now().Add(15*time.Minute)) {
		return Update{}, ErrIncomplete
	}
	if date.Equal(previous.Version) {
		return Update{Version: previous.Version}, nil
	}
	next := buildNetwork(region, source)
	oldLines, oldStations := size(previous)
	newLines, newStations := size(next)
	if len(next.Paths) == 0 || len(next.Paths)*10 < len(previous.Paths)*9 ||
		len(newLines)*10 < len(oldLines)*9 || len(newStations)*10 < len(oldStations)*9 {
		return Update{}, ErrIncomplete
	}
	if reflect.DeepEqual(previous.Paths, next.Paths) {
		return Update{Version: previous.Version}, nil
	}
	if err := ctx.Err(); err != nil {
		return Update{}, err
	}
	data, err := json.Marshal(next)
	if err != nil {
		return Update{}, err
	}
	if err := s.save(region, data); err != nil {
		return Update{}, err
	}
	return Update{Version: date, Changed: true,
		AddedStations: added(newStations, oldStations), AddedLines: added(newLines, oldLines)}, nil
}

func Compile(region string, data []byte) (Network, error) {
	if !ValidRegionID(region) {
		return Network{}, ErrUnsupported
	}
	source, err := decodeSource(data)
	if err != nil {
		return Network{}, err
	}
	network := buildNetwork(region, source)
	if len(network.Paths) == 0 {
		return Network{}, ErrIncomplete
	}
	return network, nil
}

func decodeSource(data []byte) (sourceData, error) {
	var source sourceData
	if json.Unmarshal(data, &source) != nil || source.Remark != "" ||
		source.Header.Version.IsZero() || len(source.Elements) == 0 {
		return sourceData{}, ErrIncomplete
	}
	return source, nil
}

func (s *Store) fetch(ctx context.Context, network, routeFilter string, currentVersion time.Time) (sourceData, error) {
	query := fmt.Sprintf(`[out:json][timeout:32];relation%s["network"="%s"];(._;>;);out body;`, routeFilter, network)
	var latest sourceData
	var lastError error
	for _, endpoint := range []string{
		"https://maps.mail.ru/osm/tools/overpass/api/interpreter",
		"https://overpass.private.coffee/api/interpreter",
	} {
		source, err := s.fetchEndpoint(ctx, endpoint, query)
		if err != nil {
			lastError = err
			continue
		}
		if source.Header.Version.After(currentVersion) {
			return source, nil
		}
		if source.Header.Version.After(latest.Header.Version) {
			latest = source
		}
	}
	if !latest.Header.Version.IsZero() {
		return latest, nil
	}
	return sourceData{}, lastError
}

func (s *Store) fetchEndpoint(ctx context.Context, endpoint string, query string) (sourceData, error) {
	uri := endpoint + "?" + url.Values{"data": {query}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, uri, nil)
	if err != nil {
		return sourceData{}, err
	}
	req.Header.Set("User-Agent", "TrackServer SubwayNetwork (manual city update)")
	resp, err := s.client.Do(req)
	if err != nil {
		return sourceData{}, fmt.Errorf("fetch subway source: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return sourceData{}, fmt.Errorf("subway source returned %d", resp.StatusCode)
	}
	const maxSize = 20 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return sourceData{}, err
	}
	if len(body) > maxSize {
		return sourceData{}, ErrIncomplete
	}
	return decodeSource(body)
}

func (s *Store) save(region string, data []byte) error {
	if err := os.MkdirAll(s.dir, 0750); err != nil {
		return err
	}
	file, err := os.CreateTemp(s.dir, ".subway-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), s.path(region))
}

func size(network Network) (map[string]bool, map[string]bool) {
	lines, stations := make(map[string]bool), make(map[string]bool)
	for _, path := range network.Paths {
		lines[path.Name] = true
		for _, stop := range path.Stops {
			stations[stop.Name] = true
		}
	}
	return lines, stations
}

func added(next, previous map[string]bool) int {
	count := 0
	for name := range next {
		if !previous[name] {
			count++
		}
	}
	return count
}
