"""Generate a WGS84 city subway package from an Overpass JSON response."""
import json
import math
import re
import sys
from pathlib import Path

source, dest, region, network = sys.argv[1:]
osm = json.loads(Path(source).read_text())
nodes = {item["id"]: item for item in osm["elements"] if item["type"] == "node"}
ways = {item["id"]: item["nodes"] for item in osm["elements"] if item["type"] == "way"}


def coord(node):
    return (node["lon"], node["lat"])


def distance(a, b):
    return math.hypot((a[0] - b[0]) * 85_000, (a[1] - b[1]) * 111_000)


def join_ways(parts, reverse_first):
    runs = [parts[0][::-1] if reverse_first else parts[0][:]]
    for part in parts[1:]:
        end = runs[-1][-1]
        if part[0] == end:
            runs[-1].extend(part[1:])
        elif part[-1] == end:
            runs[-1].extend(part[-2::-1])
        else:
            runs.append(part[:])
    return runs


def align_stops(run, stops):
    indexes = {}
    for index, node in enumerate(run):
        indexes.setdefault(node, []).append(index)
    aligned = []
    for stop in stops:
        node = nodes[stop]
        matches = indexes.get(stop)
        if not matches:
            nearest = min(range(len(run)), key=lambda i: distance(coord(node), coord(nodes[run[i]])))
            if distance(coord(node), coord(nodes[run[nearest]])) > 65:
                continue
            matches = [nearest]
        previous = aligned[-1][0] if aligned else -1
        index = next((candidate for candidate in matches if candidate > previous), None)
        if index is None:
            continue
        tags = node.get("tags", {})
        name = tags.get("name:zh") or tags.get("name")
        if name:
            aligned.append((index, name, coord(node)))
    return aligned


def paths():
    for item in osm["elements"]:
        tags = item.get("tags", {})
        if item["type"] != "relation" or tags.get("network") != network:
            continue
        if tags.get("route") not in {"subway", "light_rail"}:
            continue
        title = re.split("[：:]|→|->", tags.get("name", ""), maxsplit=1)[0]
        label = re.sub(r"^(?:北京)?(?:地铁|轻轨)\s*", "", title).strip()
        if not label:
            continue
        label = label.split()[0]
        parts = [ways[member["ref"]] for member in item["members"]
                 if member["type"] == "way" and member["role"] in {"", "route", "forward", "backward"}
                 and member["ref"] in ways and all(node in nodes for node in ways[member["ref"]])]
        stops = [member["ref"] for member in item["members"]
                 if member["type"] == "node" and member["role"] in {"stop", "stop_entry_only", "stop_exit_only"}
                 and member["ref"] in nodes]
        if not parts or len(stops) < 2:
            continue
        runs = min((join_ways(parts, False), join_ways(parts, True)), key=len)
        for run in runs:
            if len(run) < 2:
                continue
            variants = []
            for oriented in (run, run[::-1]):
                if oriented[0] == oriented[-1]:
                    cycle = oriented[:-1]
                    first = nodes[stops[0]]
                    pivot = min(range(len(cycle)), key=lambda i: distance(coord(first), coord(nodes[cycle[i]])))
                    oriented = cycle[pivot:] + cycle[:pivot + 1]
                variants.append((oriented, align_stops(oriented, stops)))
            oriented, aligned = max(variants, key=lambda pair: len(pair[1]))
            if len(aligned) >= 2:
                yield item["id"], label, oriented, aligned


def round_coord(point):
    return [round(x, 6) for x in point]


results = []
for relation, label, run, stops in paths():
    start = stops[0][0]
    last = stops[-1][0]
    results.append({
        "relation": relation,
        "name": label,
        "stops": [[name, *round_coord(point), index - start] for index, name, point in stops],
        "shape": [round_coord(coord(nodes[node])) for node in run[start:last + 1]],
    })

if not results:
    raise SystemExit("No usable operating route geometries")
version = osm["osm3s"]["timestamp_osm_base"]
Path(dest).write_text(json.dumps({
    "region_id": region, "version": version, "paths": results,
}, ensure_ascii=False, separators=(",", ":")) + "\n")
