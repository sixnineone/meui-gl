package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
)

func TestOrientationBrokerPublishesCurrentAndChanges(t *testing.T) {
	b := &orientationBroker{state: platform.OrientationPortrait, known: true, subs: map[int]func(platform.Orientation){}}
	var got []platform.Orientation
	stop := b.OnChange(func(o platform.Orientation) { got = append(got, o) })
	if len(got) != 1 || got[0] != platform.OrientationPortrait {
		t.Fatalf("immediate = %v", got)
	}
	b.set(platform.OrientationLandscape)
	b.set(platform.OrientationLandscape)
	b.set(platform.OrientationPortrait)
	stop()
	b.set(platform.OrientationPortraitFlipped)
	want := []platform.Orientation{
		platform.OrientationPortrait,
		platform.OrientationLandscape,
		platform.OrientationPortrait,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if b.Current() != platform.OrientationPortraitFlipped {
		t.Fatalf("current = %v", b.Current())
	}
}

func TestOrientationFromSDL(t *testing.T) {
	for v, want := range map[int]platform.Orientation{
		1: platform.OrientationLandscape,
		2: platform.OrientationLandscapeFlipped,
		3: platform.OrientationPortrait,
		4: platform.OrientationPortraitFlipped,
		0: platform.OrientationUnknown,
	} {
		if got := orientationFromSDL(v); got != want {
			t.Errorf("orientationFromSDL(%d) = %v, want %v", v, got, want)
		}
	}
}
