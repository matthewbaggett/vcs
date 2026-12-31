package debuglog

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const removed = "[removed]"

// minSecret is the shortest value that the redaction takes for a secret. A shorter one would
// cut ordinary text apart.
const minSecret = 6

var (
	// sensitiveName matches the name of a field, a flag, or a variable that holds a secret.
	sensitiveName = regexp.MustCompile(`(?i)token|secret|passw|passwd|sha1|authorization|cookie|private[_-]?key|api[_-]?key|credential|csrf|^otp$|^key$|^data$|_pat$`)
	// sensitivePath matches an address whose bodies never go to the log.
	sensitivePath = regexp.MustCompile(`(?i)secrets|tokens|login|sign[_-]?up|two_factor|oauth|registration|/keys|/hooks|/variables|password`)
	patterns      = []struct {
		re   *regexp.Regexp
		with string
	}{
		{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|$)`), removed},
		{regexp.MustCompile(`\b(gh[pousr]_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{16,}|xox[abpr]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16})`), removed},
		{regexp.MustCompile(`\beyJ[\w-]{6,}\.[\w-]{6,}\.[\w-]{6,}`), removed},
		{regexp.MustCompile(`(?i)\b((?:proxy-)?authorization|set-cookie|cookie)(\s*:\s*)[^\r\n"']+`), "$1$2" + removed},
		{regexp.MustCompile(`(?i)\b(bearer|token|basic)(\s+)[A-Za-z0-9._~+/=-]{16,}`), "$1$2" + removed},
		{regexp.MustCompile(`(?i)([A-Za-z0-9_-]*(?:token|secret|passw(?:or)?d|api[_-]?key|cookie|private[_-]?key|signature|x-amz-[a-z-]+)[A-Za-z0-9_-]*["']?\s*[=:]\s*["']?)[^\s"'&,;\[\]{}]{6,}`), "${1}" + removed},
		{regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/\s"']+@`), "${1}" + removed + "@"},
	}
	secretQuery = regexp.MustCompile(`(?i)token|secret|passw|signature|^sig$|x-amz-|api[_-]?key|^code$`)
	safeQuery   = map[string]bool{"page": true, "limit": true, "per_page": true, "state": true, "type": true, "ref": true, "sha": true, "since": true, "before": true, "sort": true, "order": true, "branch": true, "status": true, "event": true, "q": true, "labels": true, "milestone": true, "draft": true, "head": true, "base": true, "filter": true, "direction": true, "attempt": true, "name": true, "head_sha": true, "run_number": true, "workflow_id": true, "actor": true, "path": true, "mode": true, "id": true, "uid": true, "owner": true, "all": true, "q_keyword": true, "recursive": true, "poster": true, "created_by": true}
	// safeHeaders are the only headers that the log keeps.
	safeHeaders = []string{"Accept", "Content-Type", "Content-Length", "Date", "ETag", "Last-Modified", "If-None-Match", "If-Modified-Since", "Link", "Retry-After", "User-Agent", "X-Total-Count", "X-RateLimit-Limit", "X-RateLimit-Remaining", "X-RateLimit-Reset", "X-RateLimit-Used", "X-RateLimit-Resource", "X-GitHub-Request-Id"}
)

// longestFirst puts a value inside another after it, so no rest stays.
func longestFirst(a, b string) int { return len(b) - len(a) }

// redactor removes secrets from text. It knows the values that this process used, and the
// shapes of common secrets.
type redactor struct{ secrets []string }

// add records one secret value, in each form that it can take in an address or a header.
func (r *redactor) add(value string) {
	value = strings.TrimSpace(value)
	if len(value) < minSecret || value == removed {
		return
	}
	quoted, _ := json.Marshal(value)
	for _, v := range []string{value, url.QueryEscape(value), url.PathEscape(value), base64.StdEncoding.EncodeToString([]byte(value)), strings.Trim(string(quoted), `"`)} {
		if !slices.Contains(r.secrets, v) {
			r.secrets = append(r.secrets, v)
		}
	}
	slices.SortFunc(r.secrets, longestFirst)
}

// addStored records a value of the vault. A web session is JSON, so each of its texts counts.
func (r *redactor) addStored(value string) {
	r.add(value)
	var v any
	if json.Unmarshal([]byte(value), &v) == nil {
		r.walk(v, func(s string) string {
			if len(s) >= 16 {
				r.add(s)
			}
			return s
		})
	}
}

// addHeaders records the credentials that one request or answer carries.
func (r *redactor) addHeaders(h http.Header) {
	for name, values := range h {
		for _, value := range values {
			switch http.CanonicalHeaderKey(name) {
			case "Cookie":
				for _, c := range strings.Split(value, ";") {
					_, v, _ := strings.Cut(c, "=")
					r.add(v)
				}
			case "Set-Cookie":
				pair, _, _ := strings.Cut(value, ";")
				_, v, _ := strings.Cut(pair, "=")
				r.add(v)
			case "Authorization", "Proxy-Authorization":
				scheme, v, found := strings.Cut(value, " ")
				if !found {
					v = scheme
				}
				r.add(v)
				if strings.EqualFold(scheme, "basic") {
					if raw, err := base64.StdEncoding.DecodeString(v); err == nil {
						user, pass, _ := strings.Cut(string(raw), ":")
						r.add(string(raw))
						r.add(pass)
						// A netrc line can hold a token as the user name.
						if len(user) >= 20 {
							r.add(user)
						}
					}
				}
			default:
				if sensitiveName.MatchString(name) {
					r.add(value)
				}
			}
		}
	}
}

func (r *redactor) known(s string) string {
	for _, v := range r.secrets {
		s = strings.ReplaceAll(s, v, removed)
	}
	return s
}

func (r *redactor) text(s string) string {
	s = r.known(s)
	for _, p := range patterns {
		s = p.re.ReplaceAllString(s, p.with)
	}
	return s
}

// walk changes each text of a JSON value.
func (r *redactor) walk(v any, text func(string) string) any {
	switch x := v.(type) {
	case string:
		return text(x)
	case []any:
		for i := range x {
			x[i] = r.walk(x[i], text)
		}
	case map[string]any:
		for k, item := range x {
			x[k] = r.walk(item, text)
		}
	}
	return v
}

// hide removes each field with a sensitive name from a JSON value, and learns its text.
func (r *redactor) hide(v any) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = r.hide(x[i])
		}
	case map[string]any:
		for k, item := range x {
			if !sensitiveName.MatchString(k) {
				x[k] = r.hide(item)
				continue
			}
			// "data" and "key" hold a secret as a text, and an answer of many items too.
			if low := strings.ToLower(k); low == "data" || low == "key" {
				if _, text := item.(string); !text {
					x[k] = r.hide(item)
					continue
				}
			}
			switch s := item.(type) {
			case bool, nil, float64:
			case string:
				r.add(s)
				x[k] = removed
			default:
				x[k] = removed
			}
		}
	}
	return v
}

// body redacts one body. JSON keeps its shape.
func (r *redactor) body(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&v) != nil || d.More() {
		return r.text(string(raw))
	}
	v = r.walk(r.hide(v), r.text)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return removed
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// address redacts an address. It keeps the values of the query names that hold no secret.
func (r *redactor) address(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return removed
	}
	u.User = nil
	u.Fragment, u.RawFragment = "", ""
	if u.RawQuery != "" {
		var parts []string
		for _, p := range strings.Split(u.RawQuery, "&") {
			name, value, has := strings.Cut(p, "=")
			if has && !safeQuery[name] {
				// Only a value that is surely a secret leaves other records too. Else a commit or a
				// name would go from each of them.
				if v, err := url.QueryUnescape(value); err == nil && secretQuery.MatchString(name) {
					r.add(v)
				}
				p = name + "=" + removed
			}
			parts = append(parts, p)
		}
		u.RawQuery = strings.Join(parts, "&")
	}
	return r.text(u.String())
}

func (r *redactor) headers(h http.Header) map[string]string {
	out := map[string]string{}
	for _, name := range safeHeaders {
		if v := h.Values(name); len(v) > 0 {
			out[name] = r.text(strings.Join(v, ", "))
		}
	}
	// A redirect target can be a signed address.
	if v := h.Get("Location"); v != "" {
		out["Location"] = r.address(v)
	}
	return out
}

// args redacts a command line. The value of a flag with a sensitive name goes too.
func (r *redactor) args(args []string) []string {
	out := make([]string, len(args))
	hideNext := false
	for i, a := range args {
		name, value, has := strings.Cut(a, "=")
		flag := strings.HasPrefix(name, "-") && sensitiveName.MatchString(name) && name != "--key"
		switch {
		case hideNext:
			r.add(a)
			out[i], hideNext = removed, false
		case flag && has:
			r.add(value)
			out[i] = name + "=" + removed
		default:
			out[i], hideNext = r.text(a), flag
		}
	}
	return out
}
