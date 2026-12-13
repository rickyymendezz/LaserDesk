// Laser Desk — a color / phaser / strobe desk for Pangolin BEYOND.
// One program: serves the desk page (this PC + iPad/tablets on the same Wi-Fi)
// and relays its commands to BEYOND as OSC over UDP.
package main

import (
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const version = "0.9"

//go:embed desk.html
var deskHTML []byte

type config struct {
	Port        int    `json:"port"`
	OscHost     string `json:"oscHost"`
	OscPort     int    `json:"oscPort"`
	OpenBrowser bool   `json:"openBrowser"`
}

var (
	cfg     = config{Port: 8765, OscHost: "127.0.0.1", OscPort: 12000, OpenBrowser: true}
	cfgMu   sync.Mutex
	dataDir string
	udp     *net.UDPConn
	udpMu   sync.Mutex
	sent    int64
)

// ---------------- OSC encoding ----------------
func oscString(s string) []byte {
	b := []byte(s)
	n := (len(b)/4 + 1) * 4
	out := make([]byte, n)
	copy(out, b)
	return out
}
func oscPacket(addr, typ string, v interface{}) []byte {
	p := oscString(addr)
	switch typ {
	case "n":
		return append(p, oscString(",")...)
	case "i":
		p = append(p, oscString(",i")...)
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, uint32(int32(toFloat(v))))
		return append(p, b...)
	case "s":
		p = append(p, oscString(",s")...)
		return append(p, oscString(fmt.Sprint(v))...)
	default:
		p = append(p, oscString(",f")...)
		b := make([]byte, 4)
		binary.BigEndian.PutUint32(b, math.Float32bits(float32(toFloat(v))))
		return append(p, b...)
	}
}
func toFloat(v interface{}) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		var f float64
		fmt.Sscan(x, &f)
		return f
	case bool:
		if x {
			return 1
		}
	}
	return 0
}

func connectOSC() error {
	cfgMu.Lock()
	target := fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort)
	cfgMu.Unlock()
	addr, err := net.ResolveUDPAddr("udp", target)
	if err != nil {
		return err
	}
	c, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return err
	}
	udpMu.Lock()
	if udp != nil {
		udp.Close()
	}
	udp = c
	udpMu.Unlock()
	return nil
}
func sendOSC(addr, typ string, v interface{}) {
	if !strings.HasPrefix(addr, "/beyond/") && !strings.HasPrefix(addr, "/b/") {
		return
	}
	pkt := oscPacket(addr, typ, v)
	udpMu.Lock()
	if udp != nil {
		udp.Write(pkt)
		atomic.AddInt64(&sent, 1)
	}
	udpMu.Unlock()
}

// ---------------- files ----------------
func cfgPath() string   { return filepath.Join(dataDir, "config.json") }
func statePath() string { return filepath.Join(dataDir, "desk-state.json") }
func loadConfig() {
	if b, err := os.ReadFile(cfgPath()); err == nil {
		json.Unmarshal(b, &cfg)
	}
	saveConfig()
}
func saveConfig() {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(cfgPath(), b, 0644)
}

func lanURLs(port int) []string {
	var out []string
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil || ipn.IP.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, fmt.Sprintf("http://%s:%d/", ipn.IP.String(), port))
		}
	}
	return out
}

// the page: a picker.html next to the exe overrides the built-in one (for quick updates)
func page() []byte {
	if exe, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "picker.html")); err == nil {
			return b
		}
	}
	return deskHTML
}

func openApp(url string) {
	if runtime.GOOS != "windows" {
		exec.Command("xdg-open", url).Start()
		return
	}
	cands := []string{
		os.ExpandEnv(`${ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe`),
		os.ExpandEnv(`${ProgramFiles}\Microsoft\Edge\Application\msedge.exe`),
		os.ExpandEnv(`${ProgramFiles}\Google\Chrome\Application\chrome.exe`),
		os.ExpandEnv(`${ProgramFiles(x86)}\Google\Chrome\Application\chrome.exe`),
		os.ExpandEnv(`${LocalAppData}\Google\Chrome\Application\chrome.exe`),
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			if exec.Command(c, "--app="+url, "--new-window").Start() == nil {
				return
			}
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func main() {
	noBrowser := flag.Bool("nobrowser", false, "don't open the desk window")
	flag.Parse()

	base, err := os.UserConfigDir()
	if err != nil {
		base = "."
	}
	dataDir = filepath.Join(base, "LaserDesk")
	os.MkdirAll(dataDir, 0755)
	loadConfig()

	fmt.Println()
	fmt.Println("  ===========================================")
	fmt.Println("    LASER DESK " + version + "  -  BEYOND OSC console")
	fmt.Println("  ===========================================")
	fmt.Println()

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		fmt.Printf("  Laser Desk is already running (port %d is busy). Opening the desk window.\n", cfg.Port)
		openApp(fmt.Sprintf("http://localhost:%d/", cfg.Port))
		time.Sleep(2 * time.Second)
		return
	}
	if err := connectOSC(); err != nil {
		fmt.Println("  Warning: could not set up OSC:", err)
	}

	mux := http.NewServeMux()
	nocache := func(w http.ResponseWriter) { w.Header().Set("Cache-Control", "no-store") }
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			http.NotFound(w, r)
			return
		}
		nocache(w)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page())
	})
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		cfgMu.Lock()
		defer cfgMu.Unlock()
		nocache(w)
		fmt.Fprintf(w, "ok %s:%d", cfg.OscHost, cfg.OscPort)
	})
	mux.HandleFunc("/info", func(w http.ResponseWriter, r *http.Request) {
		cfgMu.Lock()
		info := map[string]interface{}{"osc": fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort), "oscHost": cfg.OscHost, "oscPort": cfg.OscPort,
			"lan": true, "urls": lanURLs(cfg.Port), "app": "exe", "version": version, "data": dataDir}
		cfgMu.Unlock()
		nocache(w)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(info)
	})
	mux.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var in struct {
			OscHost string `json:"oscHost"`
			OscPort int    `json:"oscPort"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil || in.OscHost == "" || in.OscPort <= 0 || in.OscPort > 65535 {
			http.Error(w, "bad config", 400)
			return
		}
		cfgMu.Lock()
		cfg.OscHost, cfg.OscPort = strings.TrimSpace(in.OscHost), in.OscPort
		saveConfig()
		cfgMu.Unlock()
		if err := connectOSC(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		fmt.Printf("  %s  BEYOND target changed to %s:%d\n", time.Now().Format("15:04:05"), in.OscHost, in.OscPort)
		sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk connected")
		w.WriteHeader(204)
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		nocache(w)
		if r.Method == http.MethodPost {
			b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
			if err == nil && json.Valid(b) {
				os.WriteFile(statePath(), b, 0644)
			}
			w.WriteHeader(204)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if b, err := os.ReadFile(statePath()); err == nil {
			w.Write(b)
		} else {
			w.Write([]byte("{}"))
		}
	})
	mux.HandleFunc("/osc", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var msgs []struct {
			A string      `json:"a"`
			V interface{} `json:"v"`
			T string      `json:"t"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&msgs); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		for _, m := range msgs {
			sendOSC(m.A, m.T, m.V)
		}
		w.WriteHeader(204)
	})

	cfgMu.Lock()
	fmt.Printf("  Desk on this PC : http://localhost:%d/\n", cfg.Port)
	fmt.Printf("  Sending OSC to  : %s:%d  (change it in the desk: SETUP > Bridge)\n", cfg.OscHost, cfg.OscPort)
	cfgMu.Unlock()
	if urls := lanURLs(cfg.Port); len(urls) > 0 {
		fmt.Println("  iPad / tablet   : open Safari and go to")
		for _, u := range urls {
			fmt.Println("                    " + u)
		}
	}
	fmt.Println("  Settings folder : " + dataDir)
	fmt.Println()
	fmt.Println("  Keep this window open while you use the desk. Close it to stop.")
	fmt.Println()

	sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk connected")
	if cfg.OpenBrowser && !*noBrowser {
		go func() { time.Sleep(300 * time.Millisecond); openApp(fmt.Sprintf("http://localhost:%d/", cfg.Port)) }()
	}
	go func() {
		for range time.Tick(5 * time.Second) {
			if n := atomic.SwapInt64(&sent, 0); n > 0 {
				fmt.Printf("  %s  sent %d messages to BEYOND\n", time.Now().Format("15:04:05"), n)
			}
		}
	}()
	if err := http.Serve(ln, mux); err != nil {
		fmt.Println("  Server stopped:", err)
		time.Sleep(5 * time.Second)
	}
}
