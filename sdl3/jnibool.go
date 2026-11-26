package sdl3

// jniBool maps the JNI helpers' int return to the seam's bool.
//
// The C helpers return 1 for a true, 0 for a false, and a NEGATIVE error code when
// the call could not be made at all (no activity, or a failed method lookup).
// Comparing against 0 — which the system-bar calls did — reports the exact opposite
// of the platform's answer for every successful call, and it is invisible because a
// caller that ignores the result behaves identically either way.
//
// It is a named function in an UNTAGGED file on purpose: the mapping is the part that
// can be wrong, and this way a test pins it without a device or a JNI environment.
func jniBool(code int) bool { return code == 1 }

// jniOK reports whether the call was made at all, as distinct from its answer. A
// caller that wants to tell "the platform said no" from "the platform could not be
// asked" uses this; the seam's bool shape keeps only the answer.
func jniOK(code int) bool { return code >= 0 }
