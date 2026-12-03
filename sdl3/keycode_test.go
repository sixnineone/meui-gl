package sdl3

import (
	"testing"

	"github.com/sixnineone/meui/platform"
	mobilegles "github.com/sixnineone/meui-render-gl"
)

// The platform vocabulary is meui-owned now; this test is the adapter's promise
// that every value it defines agrees with the pump's HID numbers.
func TestPlatformKeycodesMatchThePump(t *testing.T) {
	cases := []struct {
		name string
		p    platform.KeyCode
		m    mobilegles.Keycode
	}{
		{"Return", platform.KeyReturn, mobilegles.KeyEnter},
		{"NumPadEnter", platform.KeyNumPadEnter, mobilegles.KeypadEnter},
		{"Home", platform.KeyHome, mobilegles.KeyHome},
		{"End", platform.KeyEnd, mobilegles.KeyEnd},
		{"Insert", platform.KeyInsert, mobilegles.KeyInsert},
		{"Delete", platform.KeyDelete, mobilegles.KeyDelete},
		{"PageUp", platform.KeyPageUp, mobilegles.KeyPageUp},
		{"PageDown", platform.KeyPageDown, mobilegles.KeyPageDown},
		{"F", platform.KeyF, mobilegles.KeyF},
		{"F1", platform.KeyF1, mobilegles.KeyF1},
		{"F12", platform.KeyF12, mobilegles.KeyF12},
		{"Minus", platform.KeyMinus, mobilegles.KeyMinus},
		{"Equal", platform.KeyEqual, mobilegles.KeyEqual},
		{"OpenBracket", platform.KeyOpenBracket, mobilegles.KeyOpenBracket},
		{"CloseBracket", platform.KeyCloseBracket, mobilegles.KeyCloseBracket},
		{"Backslash", platform.KeyBackslash, mobilegles.KeyBackslash},
		{"Semicolon", platform.KeySemicolon, mobilegles.KeySemicolon},
		{"Apostrophe", platform.KeyApostrophe, mobilegles.KeyApostrophe},
		{"Grave", platform.KeyGrave, mobilegles.KeyGrave},
		{"Comma", platform.KeyComma, mobilegles.KeyComma},
		{"Period", platform.KeyPeriod, mobilegles.KeyPeriod},
		{"Slash", platform.KeySlash, mobilegles.KeySlash},
		{"KeypadPlus", platform.KeypadPlus, mobilegles.KeypadPlus},
		{"KeypadMinus", platform.KeypadMinus, mobilegles.KeypadMinus},
		{"KeypadEquals", platform.KeypadEquals, mobilegles.KeypadEquals},
		{"Up", platform.KeyUp, mobilegles.KeyUp},
		{"Down", platform.KeyDown, mobilegles.KeyDown},
		{"Left", platform.KeyLeft, mobilegles.KeyLeft},
		{"Right", platform.KeyRight, mobilegles.KeyRight},
		{"Space", platform.KeySpace, mobilegles.KeySpace},
		{"Tab", platform.KeyTab, mobilegles.KeyTab},
		{"Escape", platform.KeyEscape, mobilegles.KeyEscape},
		{"Backspace", platform.KeyBackspace, mobilegles.KeyBackspace},
		{"Enter", platform.KeyEnter, mobilegles.KeyEnter},
	}
	for _, c := range cases {
		if int(c.p) != int(c.m) {
			t.Errorf("%s: platform says %d, the pump produces %d", c.name, c.p, c.m)
		}
	}
}
