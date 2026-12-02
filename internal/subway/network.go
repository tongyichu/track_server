package subway

import (
	"embed"
	"regexp"
	"strings"
)

//go:embed data/*.json
var networks embed.FS

var regionPattern = regexp.MustCompile(`^[a-z]{2}:[0-9]{6}$`)

func ValidRegionID(id string) bool {
	return regionPattern.MatchString(id)
}

func Load(id string) ([]byte, error) {
	return networks.ReadFile("data/" + strings.ReplaceAll(id, ":", "_") + ".json")
}

func AvailableRegions() []string {
	entries, _ := networks.ReadDir("data")
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		id := strings.ReplaceAll(strings.TrimSuffix(entry.Name(), ".json"), "_", ":")
		if ValidRegionID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}
