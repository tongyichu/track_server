package subway

import (
	"fmt"
	"regexp"
	"strings"
)

type citySource struct {
	networks    []string
	modes       string
	bounds      string
	namePattern string
}

var citySources = map[string]citySource{
	"cn:110000": {networks: []string{"北京地铁"}, modes: "subway|light_rail"},
	"cn:120000": {networks: []string{"天津地铁"}},
	"cn:130100": {networks: []string{"石家庄地铁"}},
	"cn:140100": {networks: []string{"太原轨道交通"}},
	"cn:150100": {networks: []string{"呼和浩特地铁"}},
	"cn:210100": {networks: []string{"沈阳地铁"}},
	"cn:210200": {networks: []string{"大连地铁"}, modes: "subway|light_rail"},
	"cn:220100": {networks: []string{"长春轨道交通"}, modes: "subway|light_rail"},
	"cn:230100": {bounds: "45.47,126.32,46.04,127.10"},
	"cn:310000": {networks: []string{"上海地铁"}},
	"cn:320100": {networks: []string{"南京地铁"}, bounds: "31.70,118.36,32.25,119.12", namePattern: "^南京地铁"},
	"cn:320200": {networks: []string{"无锡地铁"}},
	"cn:320300": {networks: []string{"徐州地铁"}},
	"cn:320400": {networks: []string{"常州地铁"}, bounds: "31.64,119.77,31.98,120.12", namePattern: "^常州地铁"},
	"cn:320500": {networks: []string{"苏州轨道交通"}},
	"cn:320600": {networks: []string{"南通轨道交通"}, bounds: "31.80,120.70,32.11,121.25"},
	"cn:330100": {networks: []string{"杭州地铁"}},
	"cn:330200": {networks: []string{"宁波市轨道交通"}},
	"cn:330600": {networks: []string{"绍兴轨道交通"}},
	"cn:340100": {networks: []string{"合肥轨道交通"}},
	"cn:350100": {networks: []string{"福州地铁"}},
	"cn:350200": {bounds: "24.35,117.88,24.94,118.44"},
	"cn:360100": {networks: []string{"南昌地铁"}},
	"cn:370100": {networks: []string{"济南轨道交通"}},
	"cn:370200": {networks: []string{"青岛地铁"}},
	"cn:410100": {networks: []string{"郑州地铁"}},
	"cn:410300": {networks: []string{"洛阳轨道交通"}},
	"cn:420100": {networks: []string{"武汉地铁"}},
	"cn:430100": {networks: []string{"长沙地铁"}},
	"cn:440100": {networks: []string{"广州地铁"}},
	"cn:440300": {networks: []string{"深圳地铁"}},
	"cn:440600": {networks: []string{"佛山地铁"}},
	"cn:441900": {networks: []string{"东莞轨道交通"}},
	"cn:450100": {networks: []string{"南宁轨道交通"}},
	"cn:500000": {networks: []string{"重庆轨道交通"}, modes: "subway|monorail"},
	"cn:510100": {networks: []string{"成都地铁"}},
	"cn:520100": {bounds: "25.95,106.34,26.90,106.96"},
	"cn:530100": {networks: []string{"昆明地铁"}},
	"cn:610100": {networks: []string{"西安地铁"}},
	"cn:620100": {bounds: "35.85,103.21,36.24,104.10", namePattern: "兰州"},
	"cn:650100": {bounds: "43.57,87.30,44.06,87.86", namePattern: "ۈرۈمچى|乌鲁木齐"},
	"cn:710000": {networks: []string{"臺北捷運", "新北捷運", "桃園捷運", "臺中捷運", "高雄捷運"}, modes: "subway|light_rail", bounds: "24.92,121.43,25.19,121.66"},
	"cn:810000": {networks: []string{"港鐵 MTR"}},
	"cn:820000": {networks: []string{"澳門輕軌 Metro Ligeiro de Macau"}, modes: "light_rail"},
}

func (city citySource) query() string {
	modes := city.modes
	if modes == "" {
		modes = "subway"
	}
	rail := fmt.Sprintf(`relation["route"~"^(%s)$"]`, modes)
	var filters []string
	if len(city.networks) > 0 {
		names := make([]string, len(city.networks))
		for i, name := range city.networks {
			names[i] = regexp.QuoteMeta(name)
		}
		filters = append(filters, rail+fmt.Sprintf(`["network"~"^(%s)$"];`, strings.Join(names, "|")))
	}
	if city.bounds != "" {
		filter := rail
		if len(city.networks) > 0 {
			filter += `[!"network"]`
		}
		if city.namePattern != "" {
			filter += fmt.Sprintf(`["name"~"%s"]`, city.namePattern)
		}
		filters = append(filters, filter+"("+city.bounds+");")
	}
	return "[out:json][timeout:32];(" + strings.Join(filters, "") + ");(._;>;);out body;"
}
