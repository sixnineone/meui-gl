package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

func TestLifecycleBrokerPublishesCurrentAndChanges(t *testing.T) {
	b := &lifecycleBroker{state: platform.LifecycleActive, subs: map[int]func(platform.LifecycleState){}}
	var got []platform.LifecycleState
	stop := b.OnChange(func(s platform.LifecycleState) { got = append(got, s) })
	if len(got) != 1 || got[0] != platform.LifecycleActive {
		t.Fatalf("immediate state = %v", got)
	}
	b.set(platform.LifecycleBackground)
	b.set(platform.LifecycleBackground) // no duplicate
	b.set(platform.LifecycleActive)
	stop()
	b.set(platform.LifecycleTerminating)
	want := []platform.LifecycleState{platform.LifecycleActive, platform.LifecycleBackground, platform.LifecycleActive}
	if len(got) != len(want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("states = %v, want %v", got, want)
		}
	}
	if b.State() != platform.LifecycleTerminating {
		t.Fatalf("state = %v", b.State())
	}
}

func TestLifecycleStopIsIdempotent(t *testing.T) {
	b := &lifecycleBroker{state: platform.LifecycleActive, subs: map[int]func(platform.LifecycleState){}}
	stop := b.OnChange(func(platform.LifecycleState) {})
	stop()
	stop()
	b.set(platform.LifecycleBackground)
}
