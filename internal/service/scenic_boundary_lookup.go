package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/peterstace/simplefeatures/geom"
	"github.com/tongyichu/track_server/internal/models"
)

var (
	ErrScenicBoundaryLookupBusy = errors.New("边界查询正在进行，请稍后重试")
	ErrScenicBoundaryProvider   = errors.New("OpenStreetMap 边界暂时无法查询，可重试或手动导入")
	scenicBoundaryLookupMu      sync.Mutex
	scenicBoundaryLastLookup    time.Time
	scenicBoundaryHTTP          = &http.Client{Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
)

const scenicOverpassURL = "https://overpass.openstreetmap.fr/api/interpreter"

type ScenicBoundaryCandidate struct {
	Name      string                    `json:"name"`
	DistanceM int                       `json:"distance_m"`
	AreaKM2   float64                   `json:"area_km2"`
	Boundary  models.ScenicBoundaryData `json:"boundary"`
}

type boundaryOSMPosition struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type boundaryOSMElement struct {
	ID       int64                 `json:"id"`
	Type     string                `json:"type"`
	Tags     map[string]string     `json:"tags"`
	Geometry []boundaryOSMPosition `json:"geometry"`
	Members  []struct {
		Type     string                `json:"type"`
		Role     string                `json:"role"`
		Geometry []boundaryOSMPosition `json:"geometry"`
	} `json:"members"`
}

func (s *ScenicSpotCatalogService) FindScenicBoundaryCandidates(ctx context.Context, id string) ([]ScenicBoundaryCandidate, error) {
	spot, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !scenicSpotClientVisible(spot) {
		return nil, invalidScenicSpot("仅可为有效景点查找边界")
	}
	mapPoint := scenicMapPoint(spot.Latitude, spot.Longitude, spot.CoordinateSystem)
	if mapPoint == nil {
		return nil, invalidScenicSpot("景点暂无有效坐标，先保存位置或手动绘制范围")
	}
	anchor := mapGCJ02ToWGS84(models.TrackPoint{Latitude: mapPoint.Latitude, Longitude: mapPoint.Longitude})
	names := make(map[string]bool)
	patterns := make([]string, 0, 6)
	for _, name := range append([]string{spot.Name}, spot.Aliases...) {
		name = strings.TrimSpace(name)
		if name == "" || names[name] || strings.ContainsAny(name, "\r\n") {
			continue
		}
		names[name] = true
		patterns = append(patterns, regexp.QuoteMeta(name))
		if len(patterns) == 6 {
			break
		}
	}
	if len(patterns) == 0 {
		return nil, invalidScenicSpot("先保存景点名称，再查找边界")
	}
	if !scenicBoundaryLookupMu.TryLock() {
		return nil, ErrScenicBoundaryLookupBusy
	}
	defer scenicBoundaryLookupMu.Unlock()
	if time.Since(scenicBoundaryLastLookup) < 2*time.Second {
		return nil, ErrScenicBoundaryLookupBusy
	}
	scenicBoundaryLastLookup = time.Now()

	// Scope public Overpass requests to the saved park's vicinity. Preview never writes back automatically.
	lonScale := math.Max(0.25, math.Cos(anchor.Latitude*math.Pi/180))
	bbox := fmt.Sprintf("%.6f,%.6f,%.6f,%.6f", math.Max(-90, anchor.Latitude-0.075),
		math.Max(-180, anchor.Longitude-0.075/lonScale), math.Min(90, anchor.Latitude+0.075),
		math.Min(180, anchor.Longitude+0.075/lonScale))
	nameFilter := "[~\"^(name|name:zh|name:zh-Hans|name:en)$\"~" + strconv.Quote("^("+strings.Join(patterns, "|")+")$") + "]"
	query := "[out:json][timeout:7];(way" + nameFilter + "(" + bbox + ");relation" + nameFilter +
		"[\"type\"~\"^(multipolygon|boundary)$\"](" + bbox + "););out geom 30;"
	requestURL := scenicOverpassURL + "?" + url.Values{"data": {query}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, ErrScenicBoundaryProvider
	}
	req.Header.Set("User-Agent", "TrackScenicBoundary/1.0")
	resp, err := scenicBoundaryHTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrScenicBoundaryProvider
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ErrScenicBoundaryProvider
	}
	var result struct {
		Elements []boundaryOSMElement `json:"elements"`
		Remark   string               `json:"remark"`
		OSM3S    struct {
			Timestamp string `json:"timestamp_osm_base"`
		} `json:"osm3s"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result) != nil || result.Remark != "" {
		return nil, ErrScenicBoundaryProvider
	}
	if _, err := time.Parse(time.RFC3339, result.OSM3S.Timestamp); err != nil {
		return nil, ErrScenicBoundaryProvider
	}
	items := make([]ScenicBoundaryCandidate, 0, 8)
	for _, feature := range result.Elements {
		if !isScenicOSMArea(feature.Tags) {
			continue
		}
		payload := feature.boundary()
		if len(payload) == 0 {
			continue
		}
		data, err := normalizeScenicBoundary(payload, "wgs84")
		if err != nil {
			continue
		}
		valid, err := geom.UnmarshalGeoJSON(data, geom.NoValidate{})
		if err != nil {
			continue
		}
		centre, ok := valid.Envelope().Center().XY()
		if !ok {
			continue
		}
		kilometresPerDegree := 111.195
		distance := 1000 * kilometresPerDegree * math.Hypot((centre.X-anchor.Longitude)*lonScale, centre.Y-anchor.Latitude)
		id := feature.Type + "/" + strconv.FormatInt(feature.ID, 10)
		if !scenicOSMSourceID.MatchString(id) {
			continue
		}
		name := feature.Tags["name:zh"]
		if name == "" {
			name = feature.Tags["name"]
		}
		if name == "" {
			name = spot.Name
		}
		items = append(items, ScenicBoundaryCandidate{Name: name, DistanceM: int(math.Round(distance)),
			AreaKM2: valid.Area() * lonScale * kilometresPerDegree * kilometresPerDegree,
			Boundary: models.ScenicBoundaryData{CoordinateSystem: "wgs84", Source: "openstreetmap", SourceID: id,
				SourceURL: "https://www.openstreetmap.org/" + id, Revision: result.OSM3S.Timestamp, Geometry: data}})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].DistanceM < items[j].DistanceM })
	if len(items) > 8 {
		items = items[:8]
	}
	return items, nil
}

func isScenicOSMArea(tags map[string]string) bool {
	if tags["area"] == "no" || tags["boundary"] == "administrative" {
		return false
	}
	switch tags["leisure"] {
	case "park", "garden", "nature_reserve":
		return true
	}
	switch tags["tourism"] {
	case "attraction", "theme_park", "zoo":
		return true
	}
	switch tags["boundary"] {
	case "protected_area", "national_park":
		return true
	}
	return false
}

func (feature boundaryOSMElement) boundary() json.RawMessage {
	if feature.Type == "way" {
		ring := osmBoundaryRing(feature.Geometry)
		if len(ring) < 4 || ring[0] != ring[len(ring)-1] {
			return nil
		}
		data, _ := boundaryGeoJSON("Polygon", boundaryPolygon{ring})
		return data
	}
	if feature.Type != "relation" || len(feature.Members) > 400 {
		return nil
	}
	var outer, inner []boundaryRing
	for _, member := range feature.Members {
		if member.Role != "outer" && member.Role != "inner" && member.Role != "" {
			continue
		}
		if member.Type != "way" {
			if member.Role == "" {
				continue
			}
			return nil
		}
		segment := osmBoundaryRing(member.Geometry)
		if len(segment) < 2 {
			return nil
		}
		if member.Role == "inner" {
			inner = append(inner, segment)
		} else {
			outer = append(outer, segment)
		}
	}
	shells, ok := stitchBoundaryRings(outer)
	if !ok || len(shells) == 0 {
		return nil
	}
	holes, ok := stitchBoundaryRings(inner)
	if !ok {
		return nil
	}
	polygons := make([]boundaryPolygon, len(shells))
	for i, shell := range shells {
		polygons[i] = boundaryPolygon{shell}
	}
	for _, hole := range holes {
		best, area := -1, math.Inf(1)
		for i, shell := range shells {
			if candidate := ringArea(shell); candidate < area && boundaryRingContains(shell, hole[0]) {
				best, area = i, candidate
			}
		}
		if best < 0 {
			return nil
		}
		polygons[best] = append(polygons[best], hole)
	}
	if len(polygons) == 1 {
		data, _ := boundaryGeoJSON("Polygon", polygons[0])
		return data
	}
	data, _ := boundaryGeoJSON("MultiPolygon", polygons)
	return data
}

func boundaryGeoJSON(kind string, coordinates any) ([]byte, error) {
	return json.Marshal(struct {
		Type        string `json:"type"`
		Coordinates any    `json:"coordinates"`
	}{kind, coordinates})
}

func osmBoundaryRing(points []boundaryOSMPosition) boundaryRing {
	ring := make(boundaryRing, 0, len(points))
	for _, point := range points {
		ring = append(ring, boundaryPosition{point.Lon, point.Lat})
	}
	return ring
}

func stitchBoundaryRings(segments []boundaryRing) ([]boundaryRing, bool) {
	var rings []boundaryRing
	for len(segments) > 0 {
		ring := append(boundaryRing(nil), segments[0]...)
		segments = segments[1:]
		for ring[0] != ring[len(ring)-1] {
			last := ring[len(ring)-1]
			index := -1
			for i, segment := range segments {
				if segment[0] == last {
					index = i
					ring = append(ring, segment[1:]...)
					break
				}
				if segment[len(segment)-1] == last {
					index = i
					for j := len(segment) - 2; j >= 0; j-- {
						ring = append(ring, segment[j])
					}
					break
				}
			}
			if index == -1 || len(ring) > maxScenicBoundaryVertices {
				return nil, false
			}
			segments = append(segments[:index], segments[index+1:]...)
		}
		if len(ring) < 4 {
			return nil, false
		}
		rings = append(rings, ring)
	}
	return rings, true
}

func boundaryRingContains(ring boundaryRing, p boundaryPosition) bool {
	in := false
	for i := 1; i < len(ring); i++ {
		a, b := ring[i-1], ring[i]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

func ringArea(ring boundaryRing) float64 {
	var twice float64
	for i := 1; i < len(ring); i++ {
		twice += ring[i-1][0]*ring[i][1] - ring[i][0]*ring[i-1][1]
	}
	return math.Abs(twice) / 2
}
