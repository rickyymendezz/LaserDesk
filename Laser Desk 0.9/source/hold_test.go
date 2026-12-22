package main

import (
	"testing"
	"time"
)

func TestHoldWatch(t *testing.T) {
	var got []string
	h := newHoldWatch(func(m oscMsg) { got = append(got, m.A) })
	t0 := time.Now()
	on, safe := []oscMsg{{A: "on"}}, []oscMsg{{A: "safe"}}

	h.apply("ipad", on, safe, t0)
	h.apply("ipad", nil, safe, t0.Add(time.Second)) // heartbeat
	if h.check(t0.Add(2*time.Second)) != 0 {
		t.Fatal("released while the desk was still there")
	}
	h.apply("pc", on, nil, t0.Add(2*time.Second)) // another desk must not cancel it
	if h.check(t0.Add(3*time.Second)) != 1 || got[len(got)-1] != "safe" {
		t.Fatal("not released after the desk went quiet", got)
	}
	if h.check(t0.Add(9*time.Second)) != 0 {
		t.Fatal("released twice")
	}
	if !h.apply("ipad", nil, nil, t0.Add(10*time.Second)) || h.apply("ipad", nil, nil, t0.Add(11*time.Second)) {
		t.Fatal("the desk must be told to resend exactly once")
	}
	h.apply("ipad", on, safe, t0.Add(12*time.Second))
	h.apply("ipad", on, nil, t0.Add(13*time.Second)) // finger lifted
	if h.check(t0.Add(20*time.Second)) != 0 {
		t.Fatal("released after a normal lift")
	}
}
