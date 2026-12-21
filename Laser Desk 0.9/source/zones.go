package main

// Reading BEYOND's projection zone names, so the desk can copy them.
//
// BEYOND has no OSC command that sends zone names back, but BEYOND Ultimate
// has a built-in HTTP server (BEYOND: Settings > HTTP Server settings, port
// 8088 by default). Its zone list is GET /apiv1/psobject?name=zone.
// Zone numbers on that server (zone.<n>, /apiv1/zone?index=n) start at 0,
// the same index Laser Desk sends in /beyond/zone/<n>/... OSC addresses.
// The list's exact JSON layout isn't documented, so the reader below looks
// for the list of objects that carry a "name" and keeps their order.

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type beyondZone struct {
	Index int    `json:"index"` // 0-based, as in /beyond/zone/<index>/ (BEYOND shows index+1)
	Name  string `json:"name"`
}

var zoneHTTP = &http.Client{Timeout: 4 * time.Second}

// fetchBeyondZones asks BEYOND's HTTP server for its zone list.
// step tells the page what failed: "connect" (no answer at that address),
// "http" (answered with an error), "parse" (answered but no zone names found).
func fetchBeyondZones(host string, port int) (zones []beyondZone, url, step string, err error) {
	if host == "" || host == "0.0.0.0" || host == "255.255.255.255" {
		host = "127.0.0.1"
	}
	url = fmt.Sprintf("http://%s/apiv1/psobject?name=zone", net.JoinHostPort(host, strconv.Itoa(port)))
	resp, err := zoneHTTP.Get(url)
	if err != nil {
		return nil, url, "connect", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, url, "connect", err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, url, "http", fmt.Errorf("BEYOND answered %s %s", resp.Status, msg)
	}
	zones, err = parseZoneList(body)
	if err != nil {
		return nil, url, "parse", err
	}
	return zones, url, "", nil
}

// parseZoneList finds the zone names in BEYOND's answer.
func parseZoneList(body []byte) ([]beyondZone, error) {
	var root interface{}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("BEYOND's answer isn't JSON: %v", err)
	}
	best := findZoneList(root, "", 0)
	if best == nil || len(best.zones) == 0 {
		return nil, fmt.Errorf("no zone names in BEYOND's answer")
	}
	return best.zones, nil
}

type zoneCand struct {
	zones []beyondZone
	score int
}

// findZoneList walks the JSON and returns the best-looking list of named objects.
func findZoneList(v interface{}, key string, depth int) *zoneCand {
	if depth > 6 {
		return nil
	}
	var best *zoneCand
	consider := func(c *zoneCand) {
		if c != nil && (best == nil || c.score > best.score) {
			best = c
		}
	}
	keyBonus := 0
	if k := strings.ToLower(key); k == "zone" || k == "zones" || k == "items" || k == "list" || k == "data" {
		keyBonus = 1000
	}
	switch t := v.(type) {
	case []interface{}:
		var zs []beyondZone
		named := 0
		for i, it := range t {
			m, ok := it.(map[string]interface{})
			if !ok {
				continue
			}
			if name, ok := objName(m); ok {
				named++
				zs = append(zs, beyondZone{Index: i, Name: name})
			}
		}
		if named > 0 {
			consider(&zoneCand{zones: zs, score: keyBonus + named})
		}
		for _, it := range t {
			consider(findZoneList(it, "", depth+1))
		}
	case map[string]interface{}:
		// a map keyed by zone number: {"0": {"name": ...}, "1": {...}}
		var zs []beyondZone
		for k, it := range t {
			n, err := strconv.Atoi(strings.TrimSpace(k))
			m, ok := it.(map[string]interface{})
			if err != nil || !ok || n < 0 {
				continue
			}
			if name, ok := objName(m); ok {
				zs = append(zs, beyondZone{Index: n, Name: name})
			}
		}
		if len(zs) > 0 {
			sort.Slice(zs, func(a, b int) bool { return zs[a].Index < zs[b].Index })
			consider(&zoneCand{zones: zs, score: keyBonus + len(zs)})
		}
		for k, it := range t {
			consider(findZoneList(it, k, depth+1))
		}
	}
	return best
}

// objName returns the object's "name" (any capitalisation), trimmed.
func objName(m map[string]interface{}) (string, bool) {
	for k, v := range m {
		if strings.EqualFold(k, "name") || strings.EqualFold(k, "zonename") {
			if s, ok := v.(string); ok {
				return strings.TrimSpace(s), true
			}
		}
	}
	return "", false
}

// handleBeyondZones: GET /beyond/zones[?port=8088] -> {"ok":true,"zones":[...]} or {"ok":false,...}.
// A port given here is remembered for next time.
func handleBeyondZones(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if p := r.URL.Query().Get("port"); p != "" {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n <= 65535 {
			cfgMu.Lock()
			if cfg.BeyondHTTPPort != n {
				cfg.BeyondHTTPPort = n
				saveConfig()
			}
			cfgMu.Unlock()
		}
	}
	cfgMu.Lock()
	host, port := cfg.OscHost, cfg.BeyondHTTPPort
	cfgMu.Unlock()
	if port <= 0 {
		port = 8088
	}
	zones, url, step, err := fetchBeyondZones(host, port)
	out := map[string]interface{}{"ok": err == nil, "url": url, "port": port, "host": host}
	if err != nil {
		out["step"], out["error"] = step, err.Error()
		fmt.Printf("  %s  could not read zone names from BEYOND (%s): %v\n", time.Now().Format("15:04:05"), url, err)
	} else {
		out["zones"] = zones
		fmt.Printf("  %s  read %d zone names from BEYOND\n", time.Now().Format("15:04:05"), len(zones))
	}
	json.NewEncoder(w).Encode(out)
}
