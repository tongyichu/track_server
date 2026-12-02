package subway

import (
	"cmp"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Point [2]float64

type Stop struct {
	Name  string
	Point Point
	Index int
}

func (s Stop) MarshalJSON() ([]byte, error) {
	return json.Marshal([4]any{s.Name, s.Point[0], s.Point[1], s.Index})
}

func (s *Stop) UnmarshalJSON(data []byte) error {
	fields := [4]any{&s.Name, &s.Point[0], &s.Point[1], &s.Index}
	return json.Unmarshal(data, &fields)
}

type Path struct {
	Relation int64   `json:"relation"`
	Name     string  `json:"name"`
	Network  string  `json:"network,omitempty"`
	Stops    []Stop  `json:"stops"`
	Shape    []Point `json:"shape"`
}

type Network struct {
	RegionID string    `json:"region_id"`
	Version  time.Time `json:"version"`
	Paths    []Path    `json:"paths"`
}

type osmMember struct {
	Type string `json:"type"`
	Ref  int64  `json:"ref"`
	Role string `json:"role"`
}

type osmElement struct {
	Type    string            `json:"type"`
	ID      int64             `json:"id"`
	Lat     float64           `json:"lat"`
	Lon     float64           `json:"lon"`
	Nodes   []int64           `json:"nodes"`
	Members []osmMember       `json:"members"`
	Tags    map[string]string `json:"tags"`
}

type sourceData struct {
	Header struct {
		Version time.Time `json:"timestamp_osm_base"`
	} `json:"osm3s"`
	Remark   string       `json:"remark"`
	Elements []osmElement `json:"elements"`
}

func buildNetwork(region string, source sourceData) Network {
	nodes := make(map[int64]osmElement)
	ways := make(map[int64][]int64)
	for _, item := range source.Elements {
		switch item.Type {
		case "node":
			nodes[item.ID] = item
		case "way":
			ways[item.ID] = item.Nodes
		}
	}
	network := Network{RegionID: region, Version: source.Header.Version}
	for _, item := range source.Elements {
		if item.Type != "relation" || !operatingRailRoute(item.Tags, source.Header.Version) {
			continue
		}
		name := routeName(region, item.Tags)
		if name == "" {
			continue
		}
		var parts [][]int64
		var stops, platforms []int64
		for _, m := range item.Members {
			switch {
			case m.Type == "way" && (m.Role == "" || m.Role == "route" || m.Role == "forward" || m.Role == "backward"):
				part := ways[m.Ref]
				if len(part) > 1 && slices.IndexFunc(part, func(id int64) bool { _, ok := nodes[id]; return !ok }) == -1 {
					parts = append(parts, part)
				}
			case m.Type == "node" && (m.Role == "stop" || m.Role == "stop_entry_only" || m.Role == "stop_exit_only"):
				if _, ok := nodes[m.Ref]; ok {
					stops = append(stops, m.Ref)
				}
			case (m.Type == "node" || m.Type == "way") && strings.HasPrefix(m.Role, "platform"):
				if m.Type == "node" {
					if _, ok := nodes[m.Ref]; ok {
						platforms = append(platforms, m.Ref)
					}
				} else if ids := ways[m.Ref]; len(ids) > 0 {
					if _, ok := nodes[ids[len(ids)/2]]; ok {
						platforms = append(platforms, ids[len(ids)/2])
					}
				}
			}
		}
		if len(stops) < 2 {
			stops = platforms
		}
		if len(parts) == 0 || len(stops) < 2 {
			continue
		}
		runs := joinWays(parts, false)
		if alternate := joinWays(parts, true); len(alternate) < len(runs) {
			runs = alternate
		}
		for _, run := range runs {
			forward := rotateRing(run, stops[0], nodes)
			reverse := slices.Clone(run)
			slices.Reverse(reverse)
			reverse = rotateRing(reverse, stops[0], nodes)
			aligned := alignStops(forward, stops, nodes)
			if alternative := alignStops(reverse, stops, nodes); len(alternative) > len(aligned) {
				forward, aligned = reverse, alternative
			}
			if len(aligned) < 2 {
				continue
			}
			first, last := aligned[0].Index, aligned[len(aligned)-1].Index
			shape := make([]Point, last-first+1)
			for i, id := range forward[first : last+1] {
				shape[i] = nodePoint(nodes[id])
			}
			for i := range aligned {
				aligned[i].Index -= first
			}
			path := Path{Relation: item.ID, Name: name, Stops: aligned, Shape: shape}
			if region == "cn:710000" {
				path.Network = taiwanNetwork(item.Tags)
			}
			network.Paths = append(network.Paths, path)
		}
	}
	slices.SortStableFunc(network.Paths, func(a, b Path) int { return cmp.Compare(a.Relation, b.Relation) })
	return network
}

var metroPrefix = regexp.MustCompile(`^[\p{Han}]{0,6}(?:轨道交通|地铁|轻轨)\s*`)
var numberPrefix = regexp.MustCompile(`^([0-9]+)(?:\s|$)`)

func operatingRailRoute(tags map[string]string, version time.Time) bool {
	switch tags["route"] {
	case "subway", "light_rail", "monorail":
	default:
		return false
	}
	switch tags["state"] {
	case "construction", "proposed", "disused", "abandoned":
		return false
	}
	if tags["disused"] == "yes" || tags["abandoned"] == "yes" || tags["construction"] == "yes" {
		return false
	}
	for _, field := range []string{"opening_date", "start_date"} {
		if date, err := time.Parse(time.DateOnly, tags[field]); err == nil && date.After(version) {
			return false
		}
	}
	return true
}

var hongKongLines = map[string]string{
	"AEL": "機場快綫", "DRL": "迪士尼綫", "EAL": "東鐵綫", "ISL": "港島綫",
	"KTL": "觀塘綫", "SIL": "南港島綫", "TCL": "東涌綫", "TKL": "將軍澳綫",
	"TML": "屯馬綫", "TWL": "荃灣綫",
}
var macauLines = map[string]string{"Hengqin": "橫琴線", "Seac Pai Van": "石排灣線", "Taipa": "氹仔線"}

func taiwanNetwork(tags map[string]string) string {
	title := tags["network"] + " " + tags["operator"] + " " + tags["name"]
	switch {
	case strings.Contains(title, "三鶯線") || strings.Contains(title, "環狀線") ||
		strings.Contains(title, "新北捷運") || strings.Contains(title, "淡海輕軌") || strings.Contains(title, "安坑輕軌"):
		return "新北捷運"
	case strings.Contains(title, "桃園") || strings.Contains(title, "Taoyuan"):
		return "桃園捷運"
	case strings.Contains(title, "臺中") || strings.Contains(title, "台中") || strings.Contains(title, "Taichung"):
		return "臺中捷運"
	case strings.Contains(title, "高雄") || strings.Contains(title, "Kaohsiung"):
		return "高雄捷運"
	default:
		return "臺北捷運"
	}
}

func taiwanRoute(tags map[string]string) string {
	ref := strings.ToUpper(tags["ref"])
	switch taiwanNetwork(tags) {
	case "桃園捷運":
		if strings.Contains(tags["name"], "直達") {
			return "機場捷運直達車"
		}
		return "機場捷運普通車"
	case "臺中捷運":
		return "綠線"
	case "高雄捷運":
		return map[string]string{"R": "紅線", "O": "橘線", "C": "環狀輕軌"}[ref]
	case "新北捷運":
		if strings.Contains(tags["name"], "藍海") {
			return "淡海輕軌藍海線"
		}
		return map[string]string{"Y": "環狀線", "LB": "三鶯線", "V": "淡海輕軌綠山線", "K": "安坑輕軌"}[ref]
	default:
		if strings.Contains(tags["name"], "新北投") {
			return "新北投支線"
		}
		if strings.Contains(tags["name"], "小碧潭") {
			return "小碧潭支線"
		}
		return map[string]string{"R": "淡水信義線", "G": "松山新店線", "BL": "板南線", "BR": "文湖線", "O": "中和新蘆線"}[ref]
	}
}

func routeName(region string, tags map[string]string) string {
	for _, lines := range []map[string]string{hongKongLines, macauLines} {
		if name := lines[tags["ref"]]; name != "" {
			return name
		}
	}
	if region == "cn:710000" {
		if name := taiwanRoute(tags); name != "" {
			return name
		}
	}
	title := tags["name"]
	if z := tags["name:zh"]; z != "" {
		title = z
	}
	if tags["ref"] == "F1" && strings.Contains(title, "滨海快线") {
		for _, variant := range []string{"大站快车", "直达快车", "普通列车"} {
			if strings.Contains(title, variant) {
				return "滨海快线" + variant
			}
		}
		return "滨海快线"
	}
	for _, delimiter := range []string{":", "：", "→", "->", "=>", "（", "("} {
		if head, _, ok := strings.Cut(title, delimiter); ok {
			title = head
		}
	}
	title = strings.TrimSpace(metroPrefix.ReplaceAllString(strings.TrimSpace(title), ""))
	title = strings.TrimSuffix(strings.TrimSuffix(title, "-上行"), "-下行")
	if match := numberPrefix.FindStringSubmatch(title); len(match) > 1 {
		return match[1] + "号线"
	}
	if title == "" {
		ref := tags["ref"]
		if _, err := strconv.Atoi(ref); err == nil {
			return ref + "号线"
		}
		return ref
	}
	return strings.Fields(title)[0]
}

func joinWays(parts [][]int64, reverseFirst bool) [][]int64 {
	first := slices.Clone(parts[0])
	if reverseFirst {
		slices.Reverse(first)
	}
	runs := [][]int64{first}
	for _, part := range parts[1:] {
		run := runs[len(runs)-1]
		end := run[len(run)-1]
		switch {
		case part[0] == end:
			runs[len(runs)-1] = append(run, part[1:]...)
		case part[len(part)-1] == end:
			for i := len(part) - 2; i >= 0; i-- {
				run = append(run, part[i])
			}
			runs[len(runs)-1] = run
		default:
			runs = append(runs, slices.Clone(part))
		}
	}
	return runs
}

func rotateRing(run []int64, first int64, nodes map[int64]osmElement) []int64 {
	if run[0] != run[len(run)-1] {
		return run
	}
	cycle := run[:len(run)-1]
	pivot, _ := nearestNode(cycle, nodePoint(nodes[first]), nodes)
	rotated := append(slices.Clone(cycle[pivot:]), cycle[:pivot+1]...)
	return rotated
}

func alignStops(run, stopIDs []int64, nodes map[int64]osmElement) []Stop {
	indexes := make(map[int64][]int)
	for i, id := range run {
		indexes[id] = append(indexes[id], i)
	}
	var stops []Stop
	previous := -1
	for _, id := range stopIDs {
		node := nodes[id]
		name := node.Tags["name:zh"]
		if name == "" {
			name = node.Tags["name:zh-Hant"]
		}
		if name == "" {
			name = node.Tags["name"]
		}
		if name == "" {
			continue
		}
		point := nodePoint(node)
		matches := indexes[id]
		if len(matches) == 0 {
			nearest, meters := nearestNode(run, point, nodes)
			if meters > 65 {
				continue
			}
			matches = []int{nearest}
		}
		for _, i := range matches {
			if i > previous {
				stops = append(stops, Stop{Name: name, Point: point, Index: i})
				previous = i
				break
			}
		}
	}
	return stops
}

func nearestNode(run []int64, target Point, nodes map[int64]osmElement) (int, float64) {
	bestIndex, best := 0, math.Inf(1)
	longitudeScale := 111195 * math.Cos(target[1]*math.Pi/180)
	for i, id := range run {
		node := nodes[id]
		meters := math.Hypot((node.Lon-target[0])*longitudeScale, (node.Lat-target[1])*111195)
		if meters < best {
			bestIndex, best = i, meters
		}
	}
	return bestIndex, best
}

func nodePoint(node osmElement) Point {
	return Point{math.Round(node.Lon*1e6) / 1e6, math.Round(node.Lat*1e6) / 1e6}
}
