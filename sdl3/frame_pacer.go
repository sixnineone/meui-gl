package sdl3

import (
	"os"
	"strconv"
	"time"
)

// framePacer spaces composite frames without busy-looping. It is a floor, not
// a guarantee: if paint or swap already consumed the interval, Wait returns
// immediately. That keeps a 60 Hz cap from turning a vsynced backend into
// 30 Hz.
type framePacer struct {
	interval time.Duration
	next     time.Time
}

func newFramePacer(fps int) *framePacer {
	if fps <= 0 {
		return nil
	}
	return &framePacer{interval: time.Second / time.Duration(fps)}
}

// newFramePacerFromEnv reads MEUI_FPS. Unset/empty defaults to 60; "0" (or a
// negative value) disables pacing. Invalid values fall back to 60 rather than
// silently uncapping a production loop.
func newFramePacerFromEnv() *framePacer {
	raw := os.Getenv("MEUI_FPS")
	if raw == "" {
		// With an explicit vsync there is no need to sleep to 60 Hz too:
		// the swap itself is the frame clock.
		if os.Getenv("MEUI_VSYNC") == "1" {
			return nil
		}
		return newFramePacer(60)
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return newFramePacer(60)
	}
	if n <= 0 {
		return nil
	}
	return newFramePacer(n)
}

// Wait blocks until the next frame deadline. start is the time the current
// frame began. If the process was suspended or a frame ran far past its
// deadline, the schedule is reset instead of trying to catch up in a burst.
func (p *framePacer) Wait(start time.Time) {
	if p == nil || p.interval <= 0 {
		return
	}
	deadline := p.next
	if deadline.IsZero() || start.Sub(deadline) > 4*p.interval {
		deadline = start.Add(p.interval)
	}
	now := time.Now()
	if now.Before(deadline) {
		time.Sleep(deadline.Sub(now))
	}
	p.next = deadline.Add(p.interval)
}
