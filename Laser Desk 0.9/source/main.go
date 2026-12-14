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
	ReplyPort   int    `json:"replyPort"` // UDP port Laser Desk listens on for OSC from BEYOND (0 = off)
}

var (
	cfg     = config{Port: 8765, OscHost: "127.0.0.1", OscPort: 12000, OpenBrowser: true, ReplyPort: 12001}
	cfgMu   sync.Mutex
	dataDir string
	udp     *net.UDPConn
	udpMu   sync.Mutex
	sent    int64
	link    linkStats
)

// ---------------- bridge status (OSC out to BEYOND, OSC in from BEYOND) ----------------
type linkStats struct {
	mu        sync.Mutex
	outTotal  int64
	outLast   time.Time
	outErr    string
	outErrAt  time.Time
	probe     string // "listening", "closed", "remote", "" (not tested yet)
	probeAt   time.Time
	inTotal   int64
	inLast    time.Time
	inFrom    string
	inAddr    string
	inErr     string // listener could not start
	inPort    int
	replyConn *net.UDPConn
}

func (l *linkStats) sentOK() {
	l.mu.Lock()
	l.outTotal++
	l.outLast = time.Now()
	l.mu.Unlock()
}
func (l *linkStats) sendErr(err error) {
	l.mu.Lock()
	l.outErr, l.outErrAt = err.Error(), time.Now()
	l.mu.Unlock()
}
func (l *linkStats) received(from net.Addr, pkt []byte) {
	addr := ""
	if len(pkt) > 0 && (pkt[0] == '/' || pkt[0] == '#') {
		i := indexByte(pkt, 0)
		if i < 0 {
			i = len(pkt)
		}
		if i > 120 {
			i = 120
		}
		addr = string(pkt[:i])
	}
	l.mu.Lock()
	l.inTotal++
	l.inLast = time.Now()
	if from != nil {
		l.inFrom = from.String()
	}
	l.inAddr = addr
	l.mu.Unlock()
}
func indexByte(b []byte, c byte) int {
	for i, x := range b {
		if x == c {
			return i
		}
	}
	return -1
}

// readReplies reads whatever comes back to the socket we send from: some OSC
// programs answer to the sender's address. Errors such as "connection refused"
// (nothing listening at the target, reported by some systems) are recorded.
func readReplies(c *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			udpMu.Lock()
			current := udp == c
			udpMu.Unlock()
			if !current {
				return // replaced or closed
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			link.sendErr(err)
			time.Sleep(200 * time.Millisecond)
			continue
		}
		link.received(from, buf[:n])
	}
}

// startReplyListener listens for OSC that BEYOND sends to this PC
// (BEYOND's OSC output pointed at this computer and the reply port).
func startReplyListener() {
	cfgMu.Lock()
	port := cfg.ReplyPort
	cfgMu.Unlock()
	link.mu.Lock()
	if link.replyConn != nil {
		link.replyConn.Close()
		link.replyConn = nil
	}
	link.inPort, link.inErr = port, ""
	link.mu.Unlock()
	if port <= 0 {
		return
	}
	c, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
	if err != nil {
		link.mu.Lock()
		link.inErr = err.Error()
		link.mu.Unlock()
		fmt.Printf("  Warning: can't listen for OSC from BEYOND on port %d: %v\n", port, err)
		return
	}
	link.mu.Lock()
	link.replyConn = c
	link.mu.Unlock()
	go func() {
		buf := make([]byte, 65536)
		for {
			n, from, err := c.ReadFromUDP(buf)
			if err != nil {
				link.mu.Lock()
				mine := link.replyConn == c
				link.mu.Unlock()
				if !mine {
					return
				}
				time.Sleep(200 * time.Millisecond)
				continue
			}
			link.received(from, buf[:n])
		}
	}()
}

// isLocalHost reports whether host is this computer.
func isLocalHost(host string) bool {
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return false
	}
	ip := ips[0]
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if ipn, ok := a.(*net.IPNet); ok && ipn.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// probeLocalPort checks whether some program (BEYOND) holds the OSC input
// port on this PC: if we can't bind it, something is listening there.
// Only run on a test, never on a timer, so it can't get in BEYOND's way.
func probeLocalPort(host string, port int) string {
	if !isLocalHost(host) {
		return "remote"
	}
	link.mu.Lock()
	own := link.replyConn != nil && link.inPort == port
	link.mu.Unlock()
	if own {
		return "own" // the reply port is the same as BEYOND's input port
	}
	for _, a := range []string{fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf(":%d", port)} {
		ua, err := net.ResolveUDPAddr("udp", a)
		if err != nil {
			continue
		}
		c, err := net.ListenUDP("udp", ua)
		if err != nil {
			return "listening"
		}
		c.Close()
	}
	return "closed"
}

func bridgeStatus(test bool, popup bool) map[string]interface{} {
	cfgMu.Lock()
	host, port, replyPort := cfg.OscHost, cfg.OscPort, cfg.ReplyPort
	cfgMu.Unlock()
	before := func() int64 { link.mu.Lock(); defer link.mu.Unlock(); return link.inTotal }()
	tested := false
	if test {
		tested = true
		link.mu.Lock()
		link.outErr = ""
		link.mu.Unlock()
		p := probeLocalPort(host, port)
		link.mu.Lock()
		link.probe, link.probeAt = p, time.Now()
		link.mu.Unlock()
		if popup {
			sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk connection test")
		}
		// give BEYOND a moment to answer
		for i := 0; i < 12; i++ {
			time.Sleep(100 * time.Millisecond)
			link.mu.Lock()
			got := link.inTotal > before
			link.mu.Unlock()
			if got {
				break
			}
		}
	}
	ago := func(t time.Time) int64 {
		if t.IsZero() {
			return -1
		}
		return time.Since(t).Milliseconds()
	}
	udpMu.Lock()
	haveSock := udp != nil
	udpMu.Unlock()
	link.mu.Lock()
	defer link.mu.Unlock()
	outErr := link.outErr
	if !haveSock && outErr == "" {
		outErr = "OSC socket not open (check the BEYOND target address)"
	}
	return map[string]interface{}{
		"version": version,
		"target":  fmt.Sprintf("%s:%d", host, port),
		"tested":  tested,
		"out": map[string]interface{}{
			"sent":     link.outTotal,
			"lastAgo":  ago(link.outLast),
			"err":      outErr,
			"errAgo":   ago(link.outErrAt),
			"probe":    link.probe,
			"probeAgo": ago(link.probeAt),
		},
		"in": map[string]interface{}{
			"port":     replyPort,
			"err":      link.inErr,
			"count":    link.inTotal,
			"lastAgo":  ago(link.inLast),
			"from":     link.inFrom,
			"addr":     link.inAddr,
			"gotReply": tested && link.inTotal > before,
			"urls":     lanIPs(),
		},
	}
}

func lanIPs() []string {
	var out []string
	for _, u := range lanURLs(0) {
		u = strings.TrimPrefix(u, "http://")
		if i := strings.LastIndex(u, ":"); i > 0 {
			out = append(out, u[:i])
		}
	}
	return out
}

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
	go readReplies(c)
	return nil
}
func sendOSC(addr, typ string, v interface{}) {
	if !strings.HasPrefix(addr, "/beyond/") && !strings.HasPrefix(addr, "/b/") {
		return
	}
	pkt := oscPacket(addr, typ, v)
	udpMu.Lock()
	c := udp
	udpMu.Unlock()
	if c == nil {
		return
	}
	if _, err := c.Write(pkt); err != nil {
		link.sendErr(err)
		return
	}
	atomic.AddInt64(&sent, 1)
	link.sentOK()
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
	if err := writeFileAtomic(cfgPath(), b); err != nil {
		fmt.Println("  Warning: could not save settings:", err)
	}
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
	startReplyListener()
	go watchBeyond()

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
		info := map[string]interface{}{"osc": fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort), "oscHost": cfg.OscHost, "oscPort": cfg.OscPort, "replyPort": cfg.ReplyPort,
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
			OscHost   string `json:"oscHost"`
			OscPort   int    `json:"oscPort"`
			ReplyPort *int   `json:"replyPort"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil || in.OscHost == "" || in.OscPort <= 0 || in.OscPort > 65535 {
			http.Error(w, "bad config", 400)
			return
		}
		if in.ReplyPort != nil && (*in.ReplyPort < 0 || *in.ReplyPort > 65535) {
			http.Error(w, "bad reply port", 400)
			return
		}
		cfgMu.Lock()
		cfg.OscHost, cfg.OscPort = strings.TrimSpace(in.OscHost), in.OscPort
		replyChanged := in.ReplyPort != nil && *in.ReplyPort != cfg.ReplyPort
		if in.ReplyPort != nil {
			cfg.ReplyPort = *in.ReplyPort
		}
		saveConfig()
		cfgMu.Unlock()
		if replyChanged {
			startReplyListener()
		}
		if err := connectOSC(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		fmt.Printf("  %s  BEYOND target changed to %s:%d\n", time.Now().Format("15:04:05"), in.OscHost, in.OscPort)
		sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk connected")
		w.WriteHeader(204)
	})
	// bridge status: GET = current counters; POST = run a connection test
	// (probe BEYOND's port, send a test popup, wait briefly for an answer)
	mux.HandleFunc("/bridge", func(w http.ResponseWriter, r *http.Request) {
		nocache(w)
		w.Header().Set("Content-Type", "application/json")
		test := r.Method == http.MethodPost
		json.NewEncoder(w).Encode(bridgeStatus(test, test && r.URL.Query().Get("quiet") == ""))
	})
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		nocache(w)
		if r.Method == http.MethodPost {
			b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
			if err != nil {
				http.Error(w, "could not read the setup", 400)
				return
			}
			reason := ""
			if r.URL.Query().Get("backup") == "import" {
				reason = "before-import"
			}
			if err := saveState(b, reason); err != nil {
				fmt.Printf("  %s  Setup not saved: %v\n", time.Now().Format("15:04:05"), err)
				http.Error(w, err.Error(), 400)
				return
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
	// backups of desk-state.json: GET = list; POST {name} to /backups/restore
	mux.HandleFunc("/backups", func(w http.ResponseWriter, r *http.Request) {
		nocache(w)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"backups": listBackups(), "folder": backupDir()})
	})
	mux.HandleFunc("/backups/restore", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil {
			http.Error(w, "bad request", 400)
			return
		}
		b, err := restoreBackup(in.Name)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		fmt.Printf("  %s  Restored the desk setup from %s\n", time.Now().Format("15:04:05"), in.Name)
		nocache(w)
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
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
	if cfg.ReplyPort > 0 {
		fmt.Printf("  OSC from BEYOND : listening on UDP port %d (BEYOND's OSC output)\n", cfg.ReplyPort)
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
