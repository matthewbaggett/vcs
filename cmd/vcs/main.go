// Command vcs is one command for Forgejo, Gitea, and GitHub.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/cli"
	"git.grey.ooo/packages/vcs/pkg/debuglog"
	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/forge/forgejo"
	"git.grey.ooo/packages/vcs/pkg/forge/gitea"
	"git.grey.ooo/packages/vcs/pkg/forge/github"
	"git.grey.ooo/packages/vcs/pkg/keyfind"
	"git.grey.ooo/packages/vcs/pkg/lint"
	"git.grey.ooo/packages/vcs/pkg/session"
	"git.grey.ooo/packages/vcs/pkg/update"
	"github.com/matthewbaggett/vale/v3/pkg/vale"
	"golang.org/x/term"
)

// version is the release tag. The build sets it with -ldflags "-X main.version=<tag>".
var version = ""

// buildVersion names this build. A plain `go build` has no tag, so it reads the commit that
// the toolchain stamped into the binary.
func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return "dev"
}

func isTTY(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func configDir() string {
	if d := os.Getenv("VCS_CONFIG_DIR"); d != "" {
		return d
	}
	home, err := os.UserConfigDir()
	if err != nil {
		return ".vcs"
	}
	return filepath.Join(home, "vcs")
}

// authSystem is the real machine, as the auth package sees it.
func authSystem() *auth.System {
	home, _ := os.UserHomeDir()
	return &auth.System{Getenv: os.Getenv, Home: home, ConfigDir: configDir(), Keyring: auth.OSKeyring{}, Run: auth.Exec}
}

// token is the token that a verb uses for a repository, or "".
func token(kind forge.Kind, host, repo string) string {
	f, _ := authSystem().Current(context.Background(), kind, host, repo)
	return f.Token.Reveal()
}

// openBrowser shows an address. It does not wait for the browser.
func openBrowser(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("no display")
		}
	}
	return exec.CommandContext(context.Background(), name, args...).Start()
}

// detectKind finds the forge of a host. It keeps the answer for each host in the config
// directory, so only the first run asks the network.
func detectKind(host string) (forge.Kind, error) {
	// An older vcs took Forgejo for Gitea under the name forge-<host>, so that file is not read.
	cache := filepath.Join(configDir(), "kind-"+strings.NewReplacer("/", "_", ":", "_").Replace(host))
	if b, err := os.ReadFile(cache); err == nil {
		switch k := forge.Kind(strings.TrimSpace(string(b))); k {
		case forge.KindForgejo, forge.KindGitea, forge.KindGitHub, forge.KindGitHubEnterprise:
			return k, nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	k, err := forge.Detect(ctx, nil, host)
	if err != nil {
		return "", err
	}
	if os.MkdirAll(filepath.Dir(cache), 0o700) == nil {
		_ = os.WriteFile(cache, []byte(string(k)+"\n"), 0o600)
	}
	return k, nil
}

// backgroundVariable marks the second process that runs the daily update check.
const backgroundVariable = "VCS_UPDATE_BACKGROUND"

func updater(self string) *update.Updater {
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = configDir()
	} else {
		cache = filepath.Join(cache, "vcs")
	}
	return &update.Updater{Version: buildVersion(), Self: self, CacheDir: cache, ConfigDir: configDir()}
}

// daily prints the notice of an earlier check, and starts a new check once a day. It does not
// wait for that process, and it says nothing when the start fails.
func daily(u *update.Updater, args []string, terminal bool, stderr io.Writer) {
	if !u.Enabled(os.Getenv, terminal) || (len(args) > 0 && args[0] == "update") {
		return
	}
	notice, check := u.Daily()
	if notice != "" {
		_, _ = fmt.Fprintln(stderr, notice)
	}
	if !check {
		return
	}
	cmd := exec.CommandContext(context.Background(), u.Self)
	cmd.Env = append(os.Environ(), backgroundVariable+"=1")
	detach(cmd)
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func main() {
	self, _ := os.Executable()
	if os.Getenv(backgroundVariable) != "" {
		updater(self).Background(context.Background())
		return
	}
	env := cli.Env{
		Update:     updater(self),
		Self:       self,
		Stdout:     os.Stdout,
		Stderr:     os.Stderr,
		Stdin:      os.Stdin,
		ConfigDir:  configDir(),
		Vault:      authSystem().Vault(),
		Version:    buildVersion(),
		Getenv:     os.Getenv,
		IsTerminal: isTTY(os.Stdin) && isTTY(os.Stdout),
		Width: func() int {
			w, _, err := term.GetSize(int(os.Stdout.Fd()))
			if err != nil {
				return 0
			}
			return w
		},
		ReadPassword: func() (string, error) {
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			return string(b), err
		},
		KnownUser: func(host string) string {
			home, err := os.UserHomeDir()
			if err != nil {
				return ""
			}
			return session.KnownUser(home, host)
		},
		Keys: &keyfind.Finder{Home: homeDir(), OS: runtime.GOOS, Run: func(ctx context.Context, name string, args ...string) (string, error) {
			out, err := exec.CommandContext(ctx, name, args...).Output()
			return string(out), err
		}},
		Exec: func(ctx context.Context, name string, args []string, stdout, stderr io.Writer) int {
			cmd := exec.CommandContext(ctx, name, args...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
			if err := cmd.Run(); err != nil {
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					return ee.ExitCode()
				}
				_, _ = fmt.Fprintf(stderr, "vcs: %v\n", err)
				return 1
			}
			return 0
		},
		RemoteURL: func() (string, error) {
			out, err := exec.CommandContext(context.Background(), "git", "remote", "get-url", "origin").Output()
			return strings.TrimSpace(string(out)), err
		},
		Auth:        &cli.AuthEnv{System: authSystem(), Kind: detectKind, Open: openBrowser},
		NewClient:   client(os.Stderr),
		QuietClient: client(io.Discard),
		WatchDir:    updater("").CacheDir,
		TokenClient: tokenClient,
		FollowPR:    followPR(self),
		NotifyClient: func(server, repo, token string) forge.Client {
			return forgejo.New(forgejo.Config{BaseURL: server, Repo: repo, Token: token})
		},
	}
	env.Debug = &debuglog.Log{Dir: configDir(), Vault: env.Vault, Warn: os.Stderr}
	env.Debug.Environ(os.Environ())
	// Each driver takes the default transport, so this one place sees each request.
	http.DefaultTransport = env.Debug.Transport(http.DefaultTransport)
	env.NewVale = func(config string) (*lint.Vale, error) {
		v, err := lint.NewVale(vale.Options{ConfigPath: config})
		if err != nil {
			return nil, err
		}
		// The .vcs.yml next to the Vale config gives the ignore patterns of the staged check.
		cfg, err := lint.LoadConfig(filepath.Dir(config))
		if err != nil {
			return nil, err
		}
		v.SetIgnore(cfg.IgnoreExprs())
		v.SetAllow(cfg.Allow)
		return v, nil
	}
	// lexi reads the .alexrc, and Vale reads the .vale.ini, of the working directory. A
	// --vale-config flag, or VCS_VALE_CONFIG, names another Vale config and its directory.
	wd, _ := os.Getwd()
	checkers, cfg, err := lint.Setup(wd, cli.ValeConfigArg(os.Args[1:], os.Getenv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "vcs: the prose linter cannot start: %v\n", err)
		os.Exit(cli.ExitUnavailable)
	}
	env.Checkers, env.Advisory = checkers, cfg.IsAdvisory
	code := cli.Run(context.Background(), os.Args[1:], env)
	daily(env.Update, os.Args[1:], term.IsTerminal(int(os.Stderr.Fd())), os.Stderr)
	os.Exit(code)
}

// homeDir is the home folder of the user, or "" when the system names none.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

// tokenClient builds the driver of a forge from a token alone, for the watcher.
func tokenClient(kind, base, repo, token string) (forge.Client, error) {
	switch forge.Kind(kind) {
	case forge.KindGitHub:
		return github.New(github.Config{Repo: repo, Token: token}), nil
	case forge.KindForgejo:
		return forgejo.New(forgejo.Config{BaseURL: base, Repo: repo, Token: token}), nil
	case forge.KindGitea:
		return gitea.New(forgejo.Config{BaseURL: base, Repo: repo, Token: token}), nil
	}
	return nil, forge.ErrUnsupported
}

// client builds the driver of a host. It writes the reason for a host that it cannot name to warn.
func client(warn io.Writer) func(host, repo string) (forge.Client, error) {
	return func(host, repo string) (forge.Client, error) {
		kind, err := detectKind(host)
		if err != nil {
			_, _ = fmt.Fprintf(warn, "vcs: %v\n", err)
			return nil, forge.ErrUnsupported
		}
		// A vault that does not open gives no token and no session. Say why.
		if _, err := authSystem().Vault().Names(); err != nil {
			_, _ = fmt.Fprintf(warn, "vcs: %v\n", err)
		}
		// The Gitea driver builds on the Forgejo one. GitHub has its own. GitHub Enterprise has none yet.
		switch kind {
		case forge.KindGitHub:
			return github.New(github.Config{Repo: repo, Token: token(kind, host, repo)}), nil
		case forge.KindForgejo, forge.KindGitea:
		default:
			return nil, forge.ErrUnsupported
		}
		cfg := forgejo.Config{BaseURL: "https://" + host, Repo: repo, Token: token(kind, host, repo)}
		if why := authSystem().Withheld(context.Background(), kind, host, repo); why != "" {
			_, _ = fmt.Fprintf(warn, "vcs: %s\n", why)
		}
		// A netrc default entry names no server, as a token of the environment does not.
		if cfg.Token == "" && authSystem().Chosen(context.Background(), host, repo) {
			cfg.Login, cfg.Password = forge.NetrcLogin(host)
		}
		// A short limit, because this runs before the command of the user.
		keep, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		session.KeepAlive(keep, authSystem().Vault(), cfg.BaseURL, host)
		cancel()
		// A missing session is not an error here. A verb that needs one says so.
		cfg.CookieName, cfg.Cookie, _ = session.Load(authSystem().Vault(), host)
		cfg.Renew = func(ctx context.Context) (string, string, error) {
			return session.Renew(ctx, authSystem().Vault(), cfg.BaseURL, host)
		}
		if kind == forge.KindGitea {
			return gitea.New(cfg), nil
		}
		return forgejo.New(cfg), nil
	}
}
