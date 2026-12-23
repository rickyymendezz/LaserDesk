package main

import (
	"fmt"
	"sync"
	"time"
)

// While a flash, strobe or chase runs, the desk tells us what BEYOND should go
// back to without it, and repeats that several times a second. If the desk goes
// quiet (Wi-Fi drops, the iPad sleeps, the cable comes out), we send those
// values ourselves, so a held flash can't stay on.

const holdTimeout = 1500 * time.Millisecond

type oscMsg struct {
	A string      `json:"a"`
	V interface{} `json:"v"`
	T string      `json:"t"`
}

type hold struct {
	safe []oscMsg
	seen time.Time
}

type holdWatch struct {
	mu       sync.Mutex
	holds    map[string]hold // one per open desk
	released map[string]bool // desks to tell that BEYOND was changed behind their back
	send     func(oscMsg)
}

func newHoldWatch(send func(oscMsg)) *holdWatch {
	return &holdWatch{holds: map[string]hold{}, released: map[string]bool{}, send: send}
}

// apply sends what a desk posted and notes what it is holding. The lock covers
// the sending too, so a release can never land in the middle of a newer post.
// It reports whether the desk must send everything again.
func (h *holdWatch) apply(id string, msgs, safe []oscMsg, now time.Time) (resend bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range msgs {
		h.send(m)
	}
	if id == "" {
		return false
	}
	if len(safe) > 0 {
		h.holds[id] = hold{safe, now}
	} else {
		delete(h.holds, id)
	}
	resend = h.released[id]
	delete(h.released, id)
	return resend
}

// check releases every desk that has gone quiet and returns how many there were.
func (h *holdWatch) check(now time.Time) (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, x := range h.holds {
		if now.Sub(x.seen) < holdTimeout {
			continue
		}
		for _, m := range x.safe {
			h.send(m)
		}
		delete(h.holds, id)
		h.released[id] = true
		n++
	}
	return n
}

func (h *holdWatch) run() {
	for range time.Tick(100 * time.Millisecond) {
		if h.check(time.Now()) > 0 {
			// On its own, because a click in the black window pauses its text, and that must not hold up the next release.
			go fmt.Printf("  %s  Lost the desk during a flash or strobe: released it\n", time.Now().Format("15:04:05"))
		}
	}
}
