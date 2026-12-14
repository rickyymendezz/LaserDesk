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
	ListenPort  int    `json:"listenPort"` // where Laser Desk listens for OSC coming back from BEYOND
	OpenBrowser bool   `json:"openBrowser"`
}

const defaultListenPort = 12001

var (
	cfg     = config{Port: 8765, OscHost: "127.0.0.1", OscPort: 12000, ListenPort: defaultListenPort, OpenBrowser: true}
	cfgMu   sync.Mutex
	dataDir string
	udp     *net.UDPConn // one socket: sends to BEYOND and receives what BEYOND sends back
	udpDest *net.UDPAddr
	udpMu   sync.Mutex
	sent    int64
)

// ---------------- bridge status (what we can honestly know about the link) ----------------
type bridgeStat struct {
	mu          sync.Mutex
	sentTotal   int64
	lastSent    time.Time
	lastErr     string
	lastErrAt   time.Time
	listening   bool   // true when the listen port is ours
	listenErr   string // why we couldn't take the listen port
	boundPort   int    // the local port our socket actually uses
	wantPort    int    // the listen port we last tried to take
	recvTotal   int64
	lastRecv    time.Time
	lastRecvA   string // OSC address of the last message received
	lastRecvIP  string
	portCheck   string // "listening", "free", "remote", "unknown"
	portCheckAt time.Time
}

var bst bridgeStat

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

// connectOSC points the bridge at BEYOND. The socket is reopened when force is
// set (the Refresh button) or when the listen port changed; otherwise only the
// target changes.
func connectOSC(force bool) error {
	cfgMu.Lock()
	target := fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort)
	lp := cfg.ListenPort
	cfgMu.Unlock()
	addr, err := net.ResolveUDPAddr("udp4", target)
	if err != nil {
		return err
	}
	udpMu.Lock()
	defer udpMu.Unlock()
	bst.mu.Lock()
	same := udp != nil && bst.wantPort == lp
	bst.mu.Unlock()
	if udp == nil || force || !same {
		if udp != nil { // let go of the old socket first so its port can be taken again
			udp.Close()
			udp = nil
		}
		c, lerr := net.ListenUDP("udp4", &net.UDPAddr{Port: lp})
		if lerr != nil || lp <= 0 {
			// listen port taken (or turned off): still send, from any free port
			c, err = net.ListenUDP("udp4", &net.UDPAddr{})
			if err != nil {
				return err
			}
		}
		udp = c
		bst.mu.Lock()
		bst.boundPort = c.LocalAddr().(*net.UDPAddr).Port
		bst.wantPort = lp
		bst.listening = lerr == nil && lp > 0
		bst.listenErr = ""
		if lerr != nil {
			bst.listenErr = fmt.Sprintf("port %d is in use by another program", lp)
		}
		bst.mu.Unlock()
		go recvLoop(c)
	}
	udpDest = addr
	return nil
}

// recvLoop counts every OSC packet that arrives on our socket (from BEYOND's
// /b/ feedback, a PangoScript OscOut, or anything else sending to this port).
func recvLoop(c *net.UDPConn) {
	buf := make([]byte, 65536)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			udpMu.Lock()
			closed := udp != c
			udpMu.Unlock()
			if closed {
				return
			}
			time.Sleep(50 * time.Millisecond) // e.g. a Windows "port unreachable" report: keep listening
			continue
		}
		a := oscAddress(buf[:n])
		bst.mu.Lock()
		bst.recvTotal++
		bst.lastRecv = time.Now()
		bst.lastRecvA = a
		bst.lastRecvIP = from.IP.String()
		bst.mu.Unlock()
	}
}

// oscAddress returns the address of an OSC message, or "#bundle".
func oscAddress(b []byte) string {
	if len(b) == 0 || (b[0] != '/' && b[0] != '#') {
		return "(not OSC)"
	}
	i := 0
	for i < len(b) && i < 200 && b[i] != 0 {
		i++
	}
	return string(b[:i])
}

func sendOSC(addr, typ string, v interface{}) {
	if !strings.HasPrefix(addr, "/beyond/") && !strings.HasPrefix(addr, "/b/") {
		return
	}
	pkt := oscPacket(addr, typ, v)
	udpMu.Lock()
	c, dest := udp, udpDest
	var err error
	if c != nil && dest != nil {
		_, err = c.WriteToUDP(pkt, dest)
	}
	udpMu.Unlock()
	if c == nil || dest == nil {
		return
	}
	bst.mu.Lock()
	if err != nil {
		bst.lastErr, bst.lastErrAt = err.Error(), time.Now()
	} else {
		bst.sentTotal++
		bst.lastSent = time.Now()
		atomic.AddInt64(&sent, 1)
	}
	bst.mu.Unlock()
}

// isLocalHost reports whether host is this PC (127.x, localhost or one of its own addresses).
func isLocalHost(ip net.IP) bool {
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

// checkBeyondPort: when BEYOND is on this PC, see whether any program holds its
// OSC input port. We briefly try to take the port ourselves; if Windows refuses,
// something (almost surely BEYOND) is listening there. This can't be done for
// another PC, and it can't tell BEYOND apart from another program on that port.
func checkBeyondPort() string {
	udpMu.Lock()
	dest := udpDest
	udpMu.Unlock()
	res := "unknown"
	if dest != nil {
		if !isLocalHost(dest.IP) {
			res = "remote"
		} else {
			bst.mu.Lock()
			own := bst.boundPort == dest.Port
			bst.mu.Unlock()
			if own {
				res = "unknown"
			} else {
				res = "free"
				for _, ip := range []net.IP{dest.IP, net.IPv4zero} {
					c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: dest.Port})
					if err != nil {
						res = "listening"
						break
					}
					c.Close()
				}
			}
		}
	}
	bst.mu.Lock()
	bst.portCheck, bst.portCheckAt = res, time.Now()
	bst.mu.Unlock()
	return res
}

func ago(t time.Time) int64 {
	if t.IsZero() {
		return -1
	}
	return time.Since(t).Milliseconds()
}

func bridgeStatus() map[string]interface{} {
	cfgMu.Lock()
	target, lp := fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort), cfg.ListenPort
	cfgMu.Unlock()
	bst.mu.Lock()
	defer bst.mu.Unlock()
	return map[string]interface{}{
		"target": target, "listenPort": lp, "listening": bst.listening, "listenErr": bst.listenErr, "boundPort": bst.boundPort,
		"sent": bst.sentTotal, "lastSentMs": ago(bst.lastSent), "sendErr": bst.lastErr, "sendErrMs": ago(bst.lastErrAt),
		"recv": bst.recvTotal, "lastRecvMs": ago(bst.lastRecv), "lastRecvAddr": bst.lastRecvA, "lastRecvFrom": bst.lastRecvIP,
		"portCheck": bst.portCheck, "portCheckMs": ago(bst.portCheckAt), "lanIPs": lanIPs(),
	}
}

func lanIPs() []string {
	var out []string
	for _, u := range lanURLs(0) {
		h := strings.TrimPrefix(u, "http://")
		out = append(out, h[:strings.LastIndex(h, ":")])
	}
	return out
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
	if cfg.ListenPort == 0 {
		cfg.ListenPort = defaultListenPort // configs saved by older builds
		saveConfig()
	}
	if err := connectOSC(false); err != nil {
		fmt.Println("  Warning: could not set up OSC:", err)
	}
	checkBeyondPort()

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
		info := map[string]interface{}{"osc": fmt.Sprintf("%s:%d", cfg.OscHost, cfg.OscPort), "oscHost": cfg.OscHost, "oscPort": cfg.OscPort, "listenPort": cfg.ListenPort,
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
			OscHost    string `json:"oscHost"`
			OscPort    int    `json:"oscPort"`
			ListenPort int    `json:"listenPort"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in); err != nil || in.OscHost == "" || in.OscPort <= 0 || in.OscPort > 65535 || in.ListenPort < 0 || in.ListenPort > 65535 {
			http.Error(w, "bad config", 400)
			return
		}
		cfgMu.Lock()
		cfg.OscHost, cfg.OscPort = strings.TrimSpace(in.OscHost), in.OscPort
		if in.ListenPort > 0 {
			cfg.ListenPort = in.ListenPort
		}
		saveConfig()
		cfgMu.Unlock()
		if err := connectOSC(false); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		checkBeyondPort()
		fmt.Printf("  %s  BEYOND target changed to %s:%d\n", time.Now().Format("15:04:05"), in.OscHost, in.OscPort)
		sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk connected")
		w.WriteHeader(204)
	})
	// bridge status: GET = current numbers; POST /bridge/test = the Refresh button
	mux.HandleFunc("/bridge", func(w http.ResponseWriter, r *http.Request) {
		nocache(w)
		// while BEYOND's port looks taken, keep checking so a closed BEYOND shows up.
		// Once it looks free we stop, so we never sit on the port while BEYOND starts;
		// the Refresh button checks again.
		bst.mu.Lock()
		stale := bst.portCheck == "listening" && time.Since(bst.portCheckAt) > 10*time.Second
		bst.mu.Unlock()
		if stale {
			checkBeyondPort()
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(bridgeStatus())
	})
	mux.HandleFunc("/bridge/test", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		nocache(w)
		if err := connectOSC(true); err != nil {
			bst.mu.Lock()
			bst.lastErr, bst.lastErrAt = err.Error(), time.Now()
			bst.mu.Unlock()
		}
		checkBeyondPort()
		start := time.Now()
		sendOSC("/beyond/general/DisplayPopup", "s", "Laser Desk bridge test")
		// give BEYOND a moment to answer, if it's set up to
		for time.Since(start) < 1500*time.Millisecond {
			bst.mu.Lock()
			got := bst.lastRecv.After(start)
			bst.mu.Unlock()
			if got {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		st := bridgeStatus()
		st["tested"] = true
		fmt.Printf("  %s  bridge test: BEYOND port %v, %v messages received from BEYOND so far\n", time.Now().Format("15:04:05"), st["portCheck"], st["recv"])
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(st)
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
	bst.mu.Lock()
	if bst.listening {
		fmt.Printf("  Listening on    : port %d for OSC from BEYOND\n", bst.boundPort)
	} else {
		fmt.Printf("  Listening on    : off (%s)\n", bst.listenErr)
	}
	bst.mu.Unlock()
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
