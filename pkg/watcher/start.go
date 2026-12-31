package watcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Launch is one program that starts the watcher, with its folder and its whole environment.
type Launch struct {
	Path string
	Args []string
	Dir  string
	Env  []string
}

// kept names the variables that the watcher gets. No token and no agent variable is here.
var kept = []string{
	"HOME", "PATH", "DBUS_SESSION_BUS_ADDRESS", "VCS_NO_KEYRING",
	"http_proxy", "https_proxy", "no_proxy", "all_proxy",
	"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY",
	"SSL_CERT_FILE", "SSL_CERT_DIR",
	// Windows programs need these to find their folders.
	"SystemRoot", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP",
}

// SmallEnv keeps the entries of environ that the watcher needs, and the XDG_ variables.
func SmallEnv(environ []string) []string {
	var out []string
	for _, e := range environ {
		name, _, ok := strings.Cut(e, "=")
		if ok && (strings.HasPrefix(name, "XDG_") || slices.Contains(kept, name)) {
			out = append(out, e)
		}
	}
	return out
}

// unit is the Launch that runs l as a unit of its own, with the systemd-run at path. So the
// watcher does not end when the service of the caller stops.
func unit(path string, l Launch) Launch {
	args := []string{"--user", "--quiet", "--collect", "--working-directory=" + l.Dir}
	for _, e := range l.Env {
		// A name with no value takes the value from the environment of systemd-run. So a proxy
		// password stays out of the process list.
		name, _, _ := strings.Cut(e, "=")
		args = append(args, "--setenv="+name)
	}
	args = append(args, "--", l.Path)
	return Launch{Path: path, Args: append(args, l.Args...), Dir: l.Dir, Env: l.Env}
}

// Starter starts a watcher when none runs.
type Starter struct {
	// Dir is the folder of the socket. See Dir.
	Dir string
	// Version is the build of the client.
	Version string
	// Launch is the program to run, with no service manager around it.
	Launch Launch
	// SystemdRun is the path of systemd-run, or empty where there is none.
	SystemdRun string
	// Wait is how long to wait for the socket.
	Wait time.Duration
	// run starts one program. A test changes it. Nil means start.
	run func(ctx context.Context, l Launch, wait bool) error
}

// NewStarter returns the Starter that runs `<self> watcher run` for this user.
func NewStarter(dir, version, self string, environ []string) (*Starter, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find the home folder: %w", err)
	}
	// Only Linux with systemd has systemd-run, so no system check comes first.
	systemd, err := exec.LookPath("systemd-run")
	if err != nil {
		systemd = ""
	}
	return &Starter{
		Dir: dir, Version: version, SystemdRun: systemd, Wait: 5 * time.Second,
		Launch: Launch{Path: self, Args: []string{"watcher", "run"}, Dir: home, Env: SmallEnv(environ)},
	}, nil
}

// Up returns when a watcher answers. It starts one first when none runs. Two clients at once
// start one watcher.
func (s *Starter) Up(ctx context.Context) error {
	if err := s.ping(ctx); !errors.Is(err, ErrNotRunning) {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	if err := private(s.Dir); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.Dir, "start.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	// Closing the file frees the lock.
	defer func() { _ = lock.Close() }()
	ctx, cancel := context.WithTimeout(ctx, s.Wait)
	defer cancel()
	for tryLock(lock) != nil {
		if err := pause(ctx); err != nil {
			return errors.New("another client holds the start lock of the watcher")
		}
	}
	// Another client can have started it while this one waited for the lock.
	if err := s.ping(ctx); !errors.Is(err, ErrNotRunning) {
		return err
	}
	if err := s.launch(ctx); err != nil {
		return fmt.Errorf("start the watcher: %w", err)
	}
	for {
		if err := s.ping(ctx); !errors.Is(err, ErrNotRunning) {
			return err
		}
		if err := pause(ctx); err != nil {
			return fmt.Errorf("the watcher did not answer in %s", s.Wait)
		}
	}
}

func (s *Starter) ping(ctx context.Context) error {
	_, err := Ask(ctx, s.Dir, s.Version, "status")
	return err
}

// launch runs the watcher as a systemd unit, else in a session of its own.
func (s *Starter) launch(ctx context.Context) error {
	run := s.run
	if run == nil {
		run = start
	}
	// A user with no systemd session, as in a container, gets the plain start.
	if s.SystemdRun != "" && run(ctx, unit(s.SystemdRun, s.Launch), true) == nil {
		return nil
	}
	return run(ctx, s.Launch, false)
}

// start runs one program with no input and no output. With wait it returns the result of the
// program. Without it, the program goes on in a new session.
func start(ctx context.Context, l Launch, wait bool) error {
	if wait {
		cmd := exec.CommandContext(ctx, l.Path, l.Args...)
		cmd.Dir, cmd.Env = l.Dir, l.Env
		return cmd.Run()
	}
	// The program must outlive the context of the caller.
	cmd := exec.CommandContext(context.WithoutCancel(ctx), l.Path, l.Args...)
	cmd.Dir, cmd.Env = l.Dir, l.Env
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// pause waits a moment, or returns the error of ctx.
func pause(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(20 * time.Millisecond):
		return nil
	}
}
