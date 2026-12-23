package guard

import "strings"

// Long reports whether arg names the long flag full. Git also takes the start of a long flag, such
// as --mes for --message. A start that two flags share makes git stop, so a match on it is safe.
// The value is the text after =, when the argument has one.
func Long(arg, full string) (value string, hasValue, ok bool) {
	name, value, hasValue := strings.Cut(arg, "=")
	ok = len(name) > 2 && strings.HasPrefix(name, "--") && strings.HasPrefix(full, name)
	return value, hasValue, ok
}

// Is reports whether arg names the long flag full, with or without a value.
func Is(arg, full string) bool {
	_, _, ok := Long(arg, full)
	return ok
}
