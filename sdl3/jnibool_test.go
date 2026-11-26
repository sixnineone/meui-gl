package sdl3

import "testing"

// TestJNIBoolMapping pins the mapping that the system-bar calls got wrong.
//
// The C helpers return 1 for a true, 0 for a false, and a NEGATIVE error code when
// the call could not be made. The system-bar methods compared the result against 0,
// so every successful call reported the OPPOSITE of the platform's answer — and it
// was invisible, because the demo ignores the return value and the platform applied
// the request either way. This test is the reason the mapping lives in a named
// function: it runs with no device and no JNI environment.
func TestJNIBoolMapping(t *testing.T) {
	for _, c := range []struct {
		code int
		want bool
	}{
		{1, true},   // the Java method returned true
		{0, false},  // it returned false
		{-1, false}, // no activity / refused: an error is NOT a yes
		{-2, false}, // no activity
		{-3, false}, // the JNI call itself failed
	} {
		if got := jniBool(c.code); got != c.want {
			t.Errorf("jniBool(%d) = %v, want %v", c.code, got, c.want)
		}
	}
}

// TestJNIOKDistinguishesAnErrorFromANo keeps the "could not ask" case separable from
// "the platform said no", which is the distinction that made the original bug read as
// a device refusing rather than as a broken call.
func TestJNIOKDistinguishesAnErrorFromANo(t *testing.T) {
	if !jniOK(1) || !jniOK(0) {
		t.Error("a successful call (0 or 1) must report OK")
	}
	if jniOK(-1) || jniOK(-3) {
		t.Error("a negative error code must NOT report OK")
	}
}
