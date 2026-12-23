package cli

import (
	"context"

	"git.grey.ooo/packages/vcs/pkg/update"
)

func init() {
	NounPurpose["update"] = "Update vcs to the newest release."
	Examples["update"] = "$ vcs update\nUpdated vcs from v0.0.15 to v0.0.16."
	Tree = append(Tree, Verb{
		Noun: "update", Name: "",
		Usage:   "vcs update [--check] [--auto on|off] [--daily on|off]",
		Summary: "Replace this binary with the newest release. It compares the download with the release checksums, and puts it in place in one rename. A binary that mise or another package manager installed stays as it is. Once a day, other commands read " + update.DefaultAPI + " and give a notice on standard error when a release is newer. That request sends the address and the User-Agent `vcs`, with no token. The daily check is off in CI, in a git script, in a development build, without a terminal on standard error, and with a value in " + update.OffVariable + ". The automatic update is off until you turn it on.",
		Output:  "One line that says what happened.",
		Flags: []Flag{
			{"--check", "Say whether a release is newer. Change nothing."},
			{"--auto on|off", "Turn the automatic update on or off. The daily check does the update."},
			{"--daily on|off", "Turn the daily check on or off."},
		},
		Exits: []string{"0 up to date, updated, or vcs saved the setting", "1 the call failed, or this binary cannot update itself", "64 usage error"},
		Hints: map[string]string{
			OutOK:          "",
			OutFail:        "tell the user what the message says. Do not change the binary by another route",
			OutUsage:       "run vcs update --check",
			OutUnavailable: "",
		},
	})
}

func updateVerb(ctx context.Context, v Verb, o opts, env Env) int {
	u := env.Update
	if u == nil {
		fprintln(env.Stderr, "vcs: this build has no update support")
		return ExitFail
	}
	check := o.flags["check"] == "true"
	auto, setAuto := o.flags["auto"]
	daily, setDaily := o.flags["daily"]
	onOff := func(s string, given bool) bool { return !given || s == "on" || s == "off" }
	if len(o.pos) != 0 || !onOff(auto, setAuto) || !onOff(daily, setDaily) || (check && (setAuto || setDaily)) {
		return usage(env, v)
	}
	if setAuto || setDaily {
		s := u.Settings()
		if setAuto {
			s.Auto = auto == "on"
		}
		if setDaily {
			s.NoCheck = daily == "off"
		}
		if err := u.SaveSettings(s); err != nil {
			return fail(env, err)
		}
		word := map[bool]string{true: "on", false: "off"}
		fprintf(env.Stdout, "daily check %s, automatic update %s\n", word[!s.NoCheck], word[s.Auto])
		if s.Auto && s.NoCheck {
			fprintln(env.Stderr, "vcs: the automatic update needs the daily check. Run vcs update --daily on")
		}
		return ExitOK
	}

	if !u.Released() {
		fprintf(env.Stderr, "vcs: %s is a development build, so it has no release to compare\n", u.Version)
		return ExitFail
	}
	rel, err := u.Latest(ctx)
	if err != nil {
		return fail(env, err)
	}
	if !update.Newer(rel.Tag, u.Version) {
		fprintf(env.Stdout, "vcs %s is up to date.\n", u.Version)
		return ExitOK
	}
	if check {
		fprintf(env.Stdout, "vcs %s is out. You have %s. To update, run: %s\n", rel.Tag, u.Version, u.Command())
		return ExitOK
	}
	if u.Manager() != "" || !u.Writable() {
		fprintf(env.Stderr, "vcs: %s is out, and vcs cannot replace this binary. Run: %s\n", rel.Tag, u.Command())
		return ExitFail
	}
	if err := u.Apply(ctx, rel); err != nil {
		return fail(env, err)
	}
	fprintf(env.Stdout, "Updated vcs from %s to %s.\n", u.Version, rel.Tag)
	return ExitOK
}
