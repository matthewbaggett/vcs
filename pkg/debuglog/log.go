package debuglog

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"

	"git.grey.ooo/packages/vcs/pkg/vault"
)

// The kinds of a record.
const (
	Command  = "command"
	Request  = "request"
	Event    = "event"
	News     = "news"
	Forecast = "forecast"
	Fault    = "fault"
)

// Kinds lists each kind.
var Kinds = []string{Command, Request, Event, News, Forecast, Fault}

// Record is one line of the log.
type Record struct {
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	Session string    `json:"session,omitempty"`
	Project string    `json:"project,omitempty"`
	Branch  string    `json:"branch,omitempty"`

	Args  []string `json:"args,omitempty"`
	Exit  *int     `json:"exit,omitempty"`
	Agent string   `json:"agent,omitempty"`

	Method   string            `json:"method,omitempty"`
	URL      string            `json:"url,omitempty"`
	Status   int               `json:"status,omitempty"`
	Millis   int64             `json:"ms,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
	Answered map[string]string `json:"answerHeaders,omitempty"`
	Body     string            `json:"body,omitempty"`
	Answer   string            `json:"answer,omitempty"`

	Text string `json:"text,omitempty"`
}

// bodyLimit is the largest body that the log keeps. The log keeps none of a longer one, because
// a part of a secret gets past the redaction.
const bodyLimit = 256 << 10

var errNoKey = errors.New("no vault holds a key for it yet. Sign in with vcs auth setup")

// flushAfter is how long a record waits in memory in a command that runs long.
const flushAfter = 2 * time.Second

// defaultHosts log with no flag, unless debug_hosts of the user file says other.
var defaultHosts = []string{"git.grey.ooo"}

// Hosts reads debug_hosts of config.toml in the config directory. An empty list turns the
// default off. A file that does not parse turns it off too.
func Hosts(configDir string) []string {
	var c struct {
		Hosts *[]string `toml:"debug_hosts"`
	}
	raw, err := os.ReadFile(filepath.Join(configDir, "config.toml"))
	if err != nil {
		return defaultHosts
	}
	if _, err := toml.Decode(string(raw), &c); err != nil {
		return nil
	}
	if c.Hosts == nil {
		return defaultHosts
	}
	return *c.Hosts
}

// Log gathers the records of one process and writes them to the file. A nil Log does nothing.
type Log struct {
	// Dir is the config directory, and Vault gives the key.
	Dir   string
	Vault *vault.Vault
	// Now reads the clock. A nil value reads the real one.
	Now func() time.Time
	// Warn gets the reason when the log cannot take records that the person asked for.
	Warn io.Writer

	mu      sync.Mutex
	on      *bool // --debug, or nil with no flag
	hosts   []string
	base    Record
	pending []Record
	redact  redactor
	timer   *time.Timer
}

// Start sets what each later record carries. flag is --debug, or nil.
func (l *Log) Start(flag *bool, session, project, branch string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.on, l.hosts = flag, Hosts(l.Dir)
	l.base = Record{Session: session, Project: project, Branch: branch}
}

// Enabled tells whether the log keeps the records of a host.
func (l *Log) Enabled(host string) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enabled(host)
}

func (l *Log) enabled(host string) bool {
	if l.on != nil {
		return *l.on
	}
	return slices.ContainsFunc(l.hosts, func(h string) bool {
		return strings.EqualFold(h, host) || strings.EqualFold("api."+h, host)
	})
}

// Secret records a value that must never reach the file.
func (l *Log) Secret(value string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.redact.add(value)
}

// Environ records the value of each variable whose name says that it holds a secret. Each
// entry is a name, an equals sign, and the value.
func (l *Log) Environ(environ []string) {
	for _, kv := range environ {
		if name, value, _ := strings.Cut(kv, "="); sensitiveName.MatchString(name) || strings.HasSuffix(strings.ToUpper(name), "_KEY") {
			// A path, such as that of a key file or an agent socket, is no secret.
			if !filepath.IsAbs(value) {
				l.Secret(value)
			}
		}
	}
}

// Add keeps one record of a host, when the log is on for that host.
func (l *Log) Add(host string, r Record) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.enabled(host) {
		return
	}
	if r.Time.IsZero() {
		r.Time = l.now()
	}
	r.Session, r.Project, r.Branch = l.base.Session, l.base.Project, l.base.Branch
	l.pending = append(l.pending, r)
	if l.timer == nil {
		l.timer = time.AfterFunc(flushAfter, l.Flush)
	}
}

func (l *Log) now() time.Time {
	if l.Now != nil {
		return l.Now().UTC()
	}
	return time.Now().UTC()
}

// Flush redacts the waiting records and writes them. The redaction comes last, so a secret
// that a later request showed also leaves the earlier records. A failed write never stops the
// command: it says why, and drops the records.
func (l *Log) Flush() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	if len(l.pending) == 0 {
		return
	}
	pending := l.pending
	l.pending = nil
	err := l.write(pending)
	if err != nil && l.on != nil && l.Warn != nil {
		_, _ = io.WriteString(l.Warn, "vcs: debug log: "+l.redact.text(err.Error())+"\n")
	}
}

func (l *Log) write(pending []Record) error {
	key, id, err := l.Vault.Subkey(KeyLabel)
	if err != nil {
		return err
	}
	if key == nil {
		return errNoKey
	}
	// With no list of the stored secrets, nothing can promise that none is in a record.
	stored, err := l.Vault.Values()
	if err != nil {
		return err
	}
	for _, v := range stored {
		l.redact.addStored(v)
	}
	// A field of a later record can show a secret that an earlier one quotes. The pass over each
	// whole line, below, takes that one out.
	for i := range pending {
		l.clean(&pending[i])
	}
	lines := make([][]byte, 0, len(pending))
	for i := range pending {
		var line bytes.Buffer
		enc := json.NewEncoder(&line)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(pending[i]); err != nil {
			return err
		}
		lines = append(lines, []byte(l.redact.known(line.String())))
	}
	f := &File{Path: filepath.Join(l.Dir, FileName), Key: key, KeyID: id}
	return f.Append(lines)
}

func (l *Log) clean(r *Record) {
	r.Args = l.redact.args(r.Args)
	if r.URL != "" {
		r.URL = l.redact.address(r.URL)
	}
	r.Body = l.redact.body([]byte(r.Body))
	r.Answer = l.redact.body([]byte(r.Answer))
	r.Text = l.redact.text(r.Text)
	r.Branch = l.redact.text(r.Branch)
}

// Transport records each request of base to a host that the log is on for.
func (l *Log) Transport(base http.RoundTripper) http.RoundTripper {
	return transport{l, base}
}

type transport struct {
	log  *Log
	base http.RoundTripper
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := req.URL.Hostname()
	l := t.log
	// A request learns its credentials even when the log is off for its host, because a later
	// record of another host can quote them.
	l.mu.Lock()
	l.redact.addHeaders(req.Header)
	if pass, ok := req.URL.User.Password(); ok {
		l.redact.add(pass)
	}
	on := l.enabled(host)
	headers := l.redact.headers(req.Header)
	l.mu.Unlock()
	if !on {
		return t.base.RoundTrip(req)
	}
	private := sensitivePath.MatchString(req.URL.Path)
	r := Record{Kind: Request, Time: l.now(), Method: req.Method, URL: req.URL.String(), Headers: headers}
	if !private && req.GetBody != nil && textual(req.Header.Get("Content-Type")) && req.ContentLength <= bodyLimit {
		if body, err := req.GetBody(); err == nil {
			raw, err := io.ReadAll(io.LimitReader(body, bodyLimit+1))
			_ = body.Close()
			if err == nil && len(raw) <= bodyLimit {
				r.Body = string(raw)
			}
		}
	}
	start := time.Now()
	res, err := t.base.RoundTrip(req)
	r.Millis = time.Since(start).Milliseconds()
	if err != nil {
		l.Add(host, r)
		l.mu.Lock()
		address := l.redact.address(req.URL.String())
		l.mu.Unlock()
		l.Add(host, Record{Kind: Fault, Text: req.Method + " " + address + ": " + err.Error()})
		return res, err
	}
	l.mu.Lock()
	l.redact.addHeaders(res.Header)
	r.Status, r.Answered = res.StatusCode, l.redact.headers(res.Header)
	l.mu.Unlock()
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 ||
		res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0" {
		l.Add(host, Record{Kind: Fault, Status: res.StatusCode, URL: req.URL.String(), Text: res.Status})
	}
	// A switched protocol needs the body as it is, to write to it.
	if private || res.StatusCode == http.StatusSwitchingProtocols || !textual(res.Header.Get("Content-Type")) {
		l.Add(host, r)
		return res, nil
	}
	res.Body = &tee{body: res.Body, done: func(raw []byte) {
		r.Answer = string(raw)
		l.Add(host, r)
	}}
	return res, nil
}

// textual tells whether a body of a content type can go to the log. A form holds a password,
// and a web page holds a form token.
func textual(contentType string) bool {
	t, _, err := mime.ParseMediaType(contentType)
	return err == nil && (t == "application/json" || strings.HasSuffix(t, "+json") || t == "text/plain")
}

// tee copies an answer as the caller reads it, and hands it over at the end or at the close.
// An answer that the caller did not read whole goes without its body.
type tee struct {
	body  io.ReadCloser
	kept  bytes.Buffer
	whole bool
	over  bool
	once  sync.Once
	done  func([]byte)
}

func (t *tee) Read(p []byte) (int, error) {
	n, err := t.body.Read(p)
	if !t.over {
		if t.kept.Len()+n > bodyLimit {
			t.over = true
			t.kept.Reset()
		} else {
			t.kept.Write(p[:n])
		}
	}
	if err == io.EOF {
		t.whole = true
		t.finish()
	}
	return n, err
}

func (t *tee) Close() error {
	t.finish()
	return t.body.Close()
}

func (t *tee) finish() {
	t.once.Do(func() {
		raw := t.kept.Bytes()
		// A JSON decoder stops before the end, so a whole JSON value counts too.
		if t.over || !t.whole && !json.Valid(raw) {
			raw = nil
		}
		t.done(raw)
	})
}
