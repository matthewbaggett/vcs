package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"git.grey.ooo/packages/vcs/pkg/forge"
	"git.grey.ooo/packages/vcs/pkg/guard"
)

// releaseTagRe is the form of a tag that release create takes.
var releaseTagRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+/@-]{0,127}$`)

// releaseFlags holds the flags of the release verbs, and the verbs that take each one.
var releaseFlags = map[string]string{
	"limit": "list", "title": "create edit", "body": "create edit", "body-file": "create edit",
	"target": "create edit", "draft": "create edit", "prerelease": "create edit",
	"publish": "edit", "stable": "edit", "no-trace": "create edit", "replace": "upload download", "with-tag": "delete", "dir": "download",
}

// releaseTag says whether a tag has the form that the verbs send in an address.
func releaseTag(tag string) bool {
	return releaseTagRe.MatchString(tag) && !strings.Contains(tag, "..")
}

// releaseCheck checks the arguments of the release verbs before any call. It reads the body, and
// it checks the text that the verb sends. A negative answer means go on. Any other answer is an exit code.
func releaseCheck(env Env, v Verb, o *opts) int {
	for flag, verbs := range releaseFlags {
		if o.flags[flag] != "" && !strings.Contains(" "+verbs+" ", " "+v.Name+" ") {
			return usage(env, v)
		}
	}
	switch v.Name {
	case "list":
		if len(o.pos) != 0 {
			return usage(env, v)
		}
		if _, ok := intFlag(*o, "limit", 30); !ok {
			return usage(env, v)
		}
		return -1
	case "view", "delete":
		if len(o.pos) != 1 || !oneLine(o.pos[0]) {
			return usage(env, v)
		}
		// The tag goes into an address, so it must have the form of a tag.
		if o.flags["with-tag"] != "" && !releaseTag(o.pos[0]) {
			return usage(env, v)
		}
		return -1
	case "upload":
		if len(o.pos) < 2 || !oneLine(o.pos[0]) {
			return usage(env, v)
		}
		return releaseFiles(env, o.pos[1:])
	case "download":
		if len(o.pos) < 1 || len(o.pos) > 2 || !oneLine(o.pos[0]) || o.flags["dir"] == "" {
			return usage(env, v)
		}
		if fi, err := os.Stat(o.flags["dir"]); err != nil || !fi.IsDir() {
			fprintf(env.Stderr, "vcs: not a folder: %s\n", o.flags["dir"])
			return ExitUsage
		}
		return -1
	case "create":
		if len(o.pos) < 1 || !releaseTag(o.pos[0]) {
			return usage(env, v)
		}
	case "edit":
		change := o.flags["title"] + o.flags["body"] + o.flags["body-file"] + o.flags["target"] +
			o.flags["draft"] + o.flags["publish"] + o.flags["prerelease"] + o.flags["stable"]
		if len(o.pos) != 1 || !oneLine(o.pos[0]) || change == "" ||
			(o.flags["draft"] != "" && o.flags["publish"] != "") || (o.flags["prerelease"] != "" && o.flags["stable"] != "") {
			return usage(env, v)
		}
	}
	if o.flags["body"] != "" && o.flags["body-file"] != "" {
		return usage(env, v)
	}
	if f := o.flags["body-file"]; f != "" {
		raw, err := readText(env, f)
		if err != nil {
			fprintf(env.Stderr, "vcs: cannot read a body from %s\n", f)
			return ExitUsage
		}
		o.flags["body"] = raw
	}
	if code := releaseFiles(env, o.pos[1:]); code >= 0 {
		return code
	}
	if r := guard.Credit(o.flags["title"] + "\n" + o.flags["body"]); len(r) > 0 {
		fprintf(env.Stderr, "vcs: guard: %s\n", r[0])
		return ExitLint
	}
	for _, text := range []string{o.flags["title"], o.flags["body"]} {
		if text == "" {
			continue
		}
		if code := lintText(env, text); code != ExitOK {
			return code
		}
	}
	// A release page is for its readers, so the caller can leave the trace line out.
	if o.flags["no-trace"] == "" {
		o.flags["body"] = stampTrace(env, o.flags, o.flags["body"])
	}
	return -1
}

// releaseFiles checks each file of an upload, so that a bad one stops the verb before any call.
// A negative answer means go on.
func releaseFiles(env Env, files []string) int {
	seen := map[string]bool{}
	for _, file := range files {
		fi, err := os.Lstat(file)
		base := filepath.Base(file)
		why := ""
		switch {
		case err != nil:
			why = "no such file"
		case fi.Mode()&os.ModeSymlink != 0:
			why = "the file is a link. Give the file itself"
		case !fi.Mode().IsRegular():
			why = "not a plain file"
		case !pkgFileRe.MatchString(base) || strings.Contains(base, ".."):
			why = "the file name is not allowed. Use letters, digits, '.', '_', '+' and '-', and no '..'. Rename a copy"
		case fi.Size() == 0:
			why = "the file is empty"
		case seen[base]:
			why = "two files have this name"
		}
		if why != "" {
			fprintf(env.Stderr, "vcs: %s: %s\n", why, file)
			return ExitUsage
		}
		seen[base] = true
	}
	return -1
}

// releaseState is one word for a release: draft, prerelease, or published.
func releaseState(r forge.Release) string {
	switch {
	case r.Draft:
		return "draft"
	case r.Prerelease:
		return "prerelease"
	}
	return "published"
}

// releaseDate is the day of publication, or else of creation.
func releaseDate(r forge.Release) string {
	if r.Draft || r.Published == "" {
		return r.Created
	}
	return r.Published
}

func releaseRow(env Env, r forge.Release) {
	row(env, r.Tag, releaseState(r), r.Title, releaseDate(r), strconv.Itoa(len(r.Assets)), r.URL)
}

// releaseJSON is releaseRow as one object.
func releaseJSON(env Env, r forge.Release) {
	jsonRow(env, column{"tag", r.Tag}, column{"state", releaseState(r)}, column{"title", r.Title}, column{"date", releaseDate(r)},
		column{"assets", len(r.Assets)}, column{"url", r.URL})
}

// releaseFind returns the one release of a tag. It reads the list, because the address of a tag
// does not show a draft. Two releases with one tag stop the verb.
func releaseFind(ctx context.Context, rm forge.ReleaseManager, tag string) (forge.Release, int, error) {
	all, err := rm.ReleaseList(ctx, 0)
	if err != nil {
		return forge.Release{}, 0, err
	}
	var found forge.Release
	n := 0
	for _, r := range all {
		if r.Tag == tag {
			found = r
			n++
		}
	}
	return found, n, nil
}

// releaseUpload sends each file to a release. With replace it removes the old file of the same
// name first, because no host takes a new file over an old one.
func releaseUpload(ctx context.Context, rm forge.ReleaseManager, env Env, rel forge.Release, files []string, replace bool) int {
	old := map[string][]int64{}
	for _, a := range rel.Assets {
		old[a.Name] = append(old[a.Name], a.ID)
	}
	if !replace {
		for _, file := range files {
			if name := filepath.Base(file); len(old[name]) > 0 {
				fprintf(env.Stderr, "vcs: the release %s has a file %s already. Nothing was sent. Pass --replace to replace it\n", rel.Tag, name)
				return ExitFail
			}
		}
	}
	for _, file := range files {
		name := filepath.Base(file)
		f, err := os.Open(file)
		if err != nil {
			fprintf(env.Stderr, "vcs: cannot read %s\n", file)
			return ExitFail
		}
		fi, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return fail(env, err)
		}
		word := "uploaded"
		for _, id := range old[name] {
			if err := rm.ReleaseAssetDelete(ctx, rel.ID, id); err != nil {
				_ = f.Close()
				fprintf(env.Stderr, "vcs: the removal of the old file %s failed\n", name)
				return fail(env, err)
			}
			word = "replaced"
		}
		a, err := rm.ReleaseAssetUpload(ctx, rel, name, f, fi.Size())
		_ = f.Close()
		if err != nil {
			fprintf(env.Stderr, "vcs: the upload of %s failed\n", name)
			if word == "replaced" {
				fprintf(env.Stderr, "vcs: the old file %s is gone. Run the upload again\n", name)
			}
			return fail(env, err)
		}
		if a.Name != name {
			fprintf(env.Stderr, "vcs: the host named the file %s, not %s\n", a.Name, name)
		}
		row(env, word, a.Name, a.URL)
	}
	return ExitOK
}

func releaseRun(ctx context.Context, c forge.Client, env Env, v Verb, o opts) int {
	rm, ok := c.(forge.ReleaseManager)
	if !ok {
		fprintln(env.Stderr, "vcs: this host has no release verbs yet")
		return ExitUnavailable
	}
	dl, canDownload := c.(forge.ReleaseDownloader)
	if v.Name == "download" && !canDownload {
		fprintln(env.Stderr, "vcs: this host has no release download yet")
		return ExitUnavailable
	}
	if v.Name == "list" {
		limit, _ := intFlag(o, "limit", 30)
		all, err := rm.ReleaseList(ctx, limit)
		if err != nil {
			return fail(env, err)
		}
		for _, r := range all {
			if o.flags["json"] == "true" {
				releaseJSON(env, r)
				continue
			}
			releaseRow(env, r)
		}
		return ExitOK
	}
	tag := o.pos[0]
	if v.Name == "delete" && o.flags["with-tag"] != "" {
		return releaseRemove(ctx, rm, env, tag)
	}
	rel, n, err := releaseFind(ctx, rm, tag)
	if err != nil {
		return fail(env, err)
	}
	if v.Name == "create" {
		if n > 0 {
			fprintf(env.Stderr, "vcs: a release of the tag %s exists. Change it with vcs release edit, or add files with vcs release upload\n", tag)
			return ExitFail
		}
		return releaseCreate(ctx, rm, env, o)
	}
	switch {
	case n == 0:
		fprintf(env.Stderr, "vcs: no release has the tag %s\n", tag)
		return ExitFail
	case n > 1:
		fprintf(env.Stderr, "vcs: %d releases have the tag %s. vcs cannot tell which one you mean. Remove the extra one on the web page\n", n, tag)
		return ExitFail
	}
	switch v.Name {
	case "view":
		if o.flags["json"] == "true" {
			releaseViewJSON(env, rel)
			break
		}
		releaseRow(env, rel)
		for _, a := range rel.Assets {
			row(env, "asset", a.Name, strconv.FormatInt(a.Size, 10), a.URL)
		}
		fprintf(env.Stdout, "\n%s\n", strings.TrimRight(cleanText(rel.Body), "\n"))
	case "edit":
		var in forge.ReleaseEdit
		if t := o.flags["title"]; t != "" {
			in.Title = &t
		}
		if b := o.flags["body"]; b != "" {
			in.Body = &b
		}
		if t := o.flags["target"]; t != "" {
			in.Target = &t
		}
		yes, no := true, false
		if o.flags["draft"] != "" {
			in.Draft = &yes
		}
		if o.flags["publish"] != "" {
			in.Draft = &no
		}
		if o.flags["prerelease"] != "" {
			in.Prerelease = &yes
		}
		if o.flags["stable"] != "" {
			in.Prerelease = &no
		}
		r, err := rm.ReleaseEdit(ctx, rel.ID, in)
		if err != nil {
			return fail(env, err)
		}
		row(env, "edited", tag, r.URL)
	case "delete":
		if err := rm.ReleaseDelete(ctx, rel.ID); err != nil {
			return fail(env, err)
		}
		row(env, "deleted", tag)
	case "upload":
		return releaseUpload(ctx, rm, env, rel, o.pos[1:], o.flags["replace"] != "")
	case "download":
		name := ""
		if len(o.pos) == 2 {
			name = o.pos[1]
		}
		return releaseDownload(ctx, dl, env, rel, name, o.flags["dir"], o.flags["replace"] != "")
	}
	return ExitOK
}

// safeAssetName says whether the name of a release file is a plain base name. The host gives the
// name, so a name that can point out of the folder is not used.
func safeAssetName(name string) bool {
	return name != "." && filepath.IsLocal(name) && filepath.Base(name) == name &&
		!strings.ContainsAny(name, `/\:`) && !strings.ContainsFunc(name, unicode.IsControl)
}

// releaseDownload writes each wanted file of a release into dir. It checks every name and every
// target before the first call, so a bad one leaves the folder as it was.
func releaseDownload(ctx context.Context, dl forge.ReleaseDownloader, env Env, rel forge.Release, name, dir string, replace bool) int {
	var want []forge.ReleaseAsset
	for _, a := range rel.Assets {
		if name == "" || a.Name == name {
			want = append(want, a)
		}
	}
	if len(want) == 0 {
		if name == "" {
			fprintf(env.Stderr, "vcs: the release %s has no file\n", rel.Tag)
		} else {
			fprintf(env.Stderr, "vcs: the release %s has no file %q\n", rel.Tag, name)
		}
		return ExitFail
	}
	seen := map[string]bool{}
	for _, a := range want {
		if !safeAssetName(a.Name) {
			fprintf(env.Stderr, "vcs: the file name %q is not safe. Nothing was downloaded\n", a.Name)
			return ExitFail
		}
		if seen[a.Name] {
			fprintf(env.Stderr, "vcs: two files of the release have the name %q. Nothing was downloaded\n", a.Name)
			return ExitFail
		}
		seen[a.Name] = true
		path := filepath.Join(dir, a.Name)
		switch fi, err := os.Lstat(path); {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			fprintf(env.Stderr, "vcs: %v\n", err)
			return ExitFail
		case fi.IsDir():
			fprintf(env.Stderr, "vcs: %s is a folder. Nothing was downloaded\n", path)
			return ExitFail
		case !replace:
			fprintf(env.Stderr, "vcs: %s exists. Nothing was downloaded. Pass --replace to replace it\n", path)
			return ExitFail
		}
	}
	for _, a := range want {
		path := filepath.Join(dir, a.Name)
		n, err := downloadFile(ctx, dl, a, path, replace)
		if err != nil {
			fprintf(env.Stderr, "vcs: the download of %s failed\n", a.Name)
			return fail(env, err)
		}
		row(env, path, strconv.FormatInt(n, 10))
	}
	return ExitOK
}

// downloadFile writes one file to a temporary file next to path, and gives it the name path only
// when it is complete. So path never holds a part of a file.
func downloadFile(ctx context.Context, dl forge.ReleaseDownloader, a forge.ReleaseAsset, path string, replace bool) (int64, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vcs-download-*")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	n, err := dl.ReleaseAssetGet(ctx, a, tmp)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	// A size of 0 is a host that does not know the size, such as for a link to another site.
	if err == nil && a.Size > 0 && n != a.Size {
		err = fmt.Errorf("the file has %d bytes, and the release says %d", n, a.Size)
	}
	if err != nil {
		return 0, err
	}
	if replace {
		return n, os.Rename(tmp.Name(), path)
	}
	// A hard link fails when path exists, so a file that appeared meanwhile stays. A file system
	// with no hard links gets a check and a rename.
	err = os.Link(tmp.Name(), path)
	if err == nil || errors.Is(err, fs.ErrExist) {
		return n, err
	}
	if _, serr := os.Lstat(path); !errors.Is(serr, fs.ErrNotExist) {
		return 0, fmt.Errorf("%s exists", path)
	}
	return n, os.Rename(tmp.Name(), path)
}

// releaseRemove removes each release of a tag, and then the tag. It passes when there is
// nothing to remove, so a second run after a lost answer passes too.
func releaseRemove(ctx context.Context, rm forge.ReleaseManager, env Env, tag string) int {
	all, err := rm.ReleaseList(ctx, 0)
	if err != nil {
		return fail(env, err)
	}
	for _, r := range all {
		if r.Tag != tag {
			continue
		}
		if err := rm.ReleaseDelete(ctx, r.ID); err != nil && !errors.Is(err, forge.ErrNotFound) {
			return fail(env, err)
		}
	}
	if err := rm.ReleaseTagDelete(ctx, tag); err != nil {
		return fail(env, err)
	}
	row(env, "deleted", tag)
	return ExitOK
}

// releaseCreate makes a release. With files, it makes a draft first and publishes it after the
// last upload, so that a release with missing files is never public.
func releaseCreate(ctx context.Context, rm forge.ReleaseManager, env Env, o opts) int {
	tag, files := o.pos[0], o.pos[1:]
	draft := o.flags["draft"] != ""
	title := o.flags["title"]
	if title == "" {
		title = tag
	}
	rel, err := rm.ReleaseCreate(ctx, forge.NewRelease{Tag: tag, Title: title, Body: o.flags["body"], Target: o.flags["target"],
		Draft: draft || len(files) > 0, Prerelease: o.flags["prerelease"] != ""})
	if err != nil {
		return fail(env, err)
	}
	if code := releaseUpload(ctx, rm, env, rel, files, false); code != ExitOK {
		fprintf(env.Stderr, "vcs: the release %s stays a draft. Add the files with vcs release upload %s <file> --replace, then run vcs release edit %s --publish\n", tag, tag, tag)
		return code
	}
	if !draft && len(files) > 0 {
		no := false
		if rel, err = rm.ReleaseEdit(ctx, rel.ID, forge.ReleaseEdit{Draft: &no}); err != nil {
			fprintf(env.Stderr, "vcs: the files are uploaded, but the release %s stays a draft. Run vcs release edit %s --publish\n", tag, tag)
			return fail(env, err)
		}
	}
	row(env, "created", tag, rel.URL)
	return ExitOK
}
