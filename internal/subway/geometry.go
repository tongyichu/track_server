package subway

import (
	"encoding/json"
	"math"
	"slices"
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
		if item.Type != "relation" || (item.Tags["route"] != "subway" && item.Tags["route"] != "light_rail") {
			continue
		}
		name := routeName(item.Tags["name"])
		if name == "" {
			continue
		}
		var parts [][]int64
		var stops []int64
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
			}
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
			network.Paths = append(network.Paths, Path{Relation: item.ID, Name: name, Stops: aligned, Shape: shape})
		}
	}
	return network
}

func routeName(title string) string {
	for _, delimiter := range []string{":", "：", "→", "->"} {
		if head, _, ok := strings.Cut(title, delimiter); ok {
			title = head
		}
	}
	title = strings.TrimSpace(title)
	for _, city := range []string{"北京", "杭州", "西安", "成都"} {
		if strings.HasPrefix(title, city+"地铁") || strings.HasPrefix(title, city+"轻轨") {
			title = strings.TrimPrefix(title, city)
			break
		}
	}
	title = strings.TrimPrefix(strings.TrimPrefix(title, "地铁"), "轻轨")
	if fields := strings.Fields(title); len(fields) != 0 {
		return fields[0]
	}
	return ""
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
