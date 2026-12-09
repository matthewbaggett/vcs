package cli

import (
	"fmt"
	"io"
)

// The verbs print their result to a stream that the caller owns, usually stdout or stderr.
// A failed write to a closed pipe has no recovery here, and the exit code already carries
// the verb's outcome. So these helpers drop the write error in one place, with this reason,
// and each call site stays short.

func fprintf(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }

func fprintln(w io.Writer, a ...any) { _, _ = fmt.Fprintln(w, a...) }

func fprint(w io.Writer, a ...any) { _, _ = fmt.Fprint(w, a...) }
