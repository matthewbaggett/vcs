package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/watcher"
)

// sharedRun runs a pr verb with a watcher that sends each message and then stays open.
func sharedRun(t *testing.T, c forge.Client, env func(string) string, sent []watcher.Message, args ...string) (int, string, []string) {
	t.Helper()
	var out, errs bytes.Buffer
	var asked []string
	e := Env{
		Stdout: &out, Stderr: &errs, IsTerminal: true, Getenv: env, Exec: realExec,
		RemoteURL: func() (string, error) { return "https://git.example/o/r.git", nil },
		NewClient: func(string, string) (forge.Client, error) { return c, nil },
		Sleep:     func(context.Context, time.Duration) {},
		FollowPR: func(ctx context.Context, host, repo string, _, _ int, each func(watcher.Message) bool) error {
			asked = append(asked, host+"/"+repo)
			if len(sent) == 0 {
				return errors.New("no watcher")
			}
			for _, m := range sent {
				each(m)
			}
			<-ctx.Done()
			return ctx.Err()
		},
	}
	code := Run(context.Background(), args, e)
	return code, out.String() + errs.String(), asked
}

func snapshot(t *testing.T, s prSnapshot) watcher.Message {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return watcher.Message{Type: "snapshot", PR: 7, Snapshot: raw}
}

func TestWatchTakesTheSnapshotOfTheWatcher(t *testing.T) {
	watchRepo(t, false)
	green := forge.WatchState{State: "open", HeadSHA: "abcdef123456", Base: "main", Checks: []forge.Check{{Context: "ci", Status: "success"}}}
	calls := 0
	c := struct {
		wfake
		forge.FeedbackReader
		forge.EventReader
	}{wfake: wfake{calls: &calls, states: []forge.WatchState{green}}}
	sent := []watcher.Message{snapshot(t, prSnapshot{PR: 7, Watch: green, LocalMerge: true})}
	none := func(string) string { return "" }

	code, out, asked := sharedRun(t, c, none, sent, "pr", "watch", "7")
	if code != ExitOK || calls != 0 || len(asked) != 1 || asked[0] != "git.example/o/r" {
		t.Fatalf("code %d, %d reads, asked %v\n%s", code, calls, asked, out)
	}
	// With no watcher, or with the watcher turned off, the client reads the forge itself.
	code, out, _ = sharedRun(t, c, none, nil, "pr", "watch", "7")
	if code != ExitOK || calls != 1 {
		t.Fatalf("code %d, %d reads\n%s", code, calls, out)
	}
	off := func(k string) string {
		if k == "VCS_WATCHER" {
			return "off"
		}
		return ""
	}
	code, out, asked = sharedRun(t, c, off, sent, "pr", "watch", "7")
	if code != ExitOK || calls != 2 || len(asked) != 0 {
		t.Fatalf("code %d, %d reads, asked %v\n%s", code, calls, asked, out)
	}
	// An error of the watcher drops the snapshot.
	bad := []watcher.Message{sent[0], {Type: "error", Error: "no"}}
	code, out, _ = sharedRun(t, c, none, bad, "pr", "watch", "7")
	if code != ExitOK {
		t.Fatalf("code %d\n%s", code, out)
	}
}

// named is a client that only gives the name of its user. Any other forge read would panic.
type named struct {
	fake
	forge.FeedbackReader
	forge.EventReader
}

func (named) CurrentUser(context.Context) (string, error) { return "bot", nil }

func TestEventsTakesTheSnapshotOfTheWatcher(t *testing.T) {
	watchRepo(t, true)
	sent := []watcher.Message{snapshot(t, prSnapshot{
		PR: 7, LocalMerge: true,
		Watch: forge.WatchState{State: "open", HeadSHA: "abcdef123456", Base: "main"},
	})}
	code, out, _ := sharedRun(t, named{}, func(string) string { return "" }, sent, "pr", "events", "7")
	// The folder of the client finds the conflict, since the watcher runs no git.
	if code != ExitOK || !strings.Contains(out, `"event":"conflict"`) {
		t.Fatalf("code %d\n%s", code, out)
	}
}

func TestASilentWatcherDoesNotHoldTheClient(t *testing.T) {
	old := firstAnswer
	firstAnswer = time.Millisecond
	t.Cleanup(func() { firstAnswer = old })
	s := &shared{heard: make(chan struct{})}
	if _, ok := s.latest(context.Background()); ok || !s.late {
		t.Fatal("a silent watcher must give no snapshot")
	}
	s.take(snapshot(t, prSnapshot{PR: 7}))
	if got, ok := s.latest(context.Background()); !ok || got.PR != 7 {
		t.Fatalf("%v %+v", ok, got)
	}
}
