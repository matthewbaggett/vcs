package cli

// A secret that vcs writes to a file is readable text. These words make each such file known.

import (
	"context"
	"errors"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/session"
)

var errNotStored = errors.New("vcs stored nothing. Set the token variable of the forge, or start a keyring service and run vcs auth setup again")

// keepToken keeps a token in the keyring. With no keyring, it asks before it writes a file, and
// --yes accepts. It returns the place in words.
func keepToken(ctx context.Context, env Env, key string, tok auth.Secret, yes bool) (string, error) {
	sys := env.Auth.System
	err := sys.SaveKeyring(ctx, key, tok)
	if err == nil {
		return auth.InKeyring, nil
	}
	if !errors.Is(err, auth.ErrNoKeyring) {
		return "", err
	}
	path := sys.TokenFile(key)
	fprintf(env.Stderr, "\n%v\n", err)
	fprintf(env.Stderr, "vcs can write the token to %s\n", path)
	fprintln(env.Stderr, "That file is readable text, with no encryption. Only your user can read it.")
	if !yes && !confirm(env, "Write that file?", false) {
		return "", errNotStored
	}
	if err := sys.SaveFile(ctx, key, tok); err != nil {
		return "", err
	}
	fprintf(env.Stderr, "Wrote %s\n", path)
	return path + " (no encryption; no system keyring answered)", nil
}

// keptToken says where a token that vcs holds is. A token in a file moves to the keyring when
// one answers now.
func keptToken(ctx context.Context, env Env, key string, tok auth.Secret) string {
	sys := env.Auth.System
	place := sys.Place(ctx, key)
	if place == auth.InKeyring {
		return place
	}
	if err := sys.SaveKeyring(ctx, key, tok); err == nil {
		fprintf(env.Stderr, "Moved the token to the system keyring, and deleted %s\n", place)
		return auth.InKeyring
	}
	return place + " (no encryption; no system keyring answered)"
}

// storeKey is the key under which vcs holds the token of a source, or "" when another program
// holds it.
func storeKey(f authForge, source string) string {
	switch source {
	case auth.SourceStore:
		return f.host
	case auth.SourceRepo:
		return auth.RepoKey(f.host, f.repo)
	case auth.SourceOwner:
		return auth.OwnerKey(f.host, f.repo)
	}
	return ""
}

// sayPlace says whether the keyring or a file holds the token that status shows.
func sayPlace(ctx context.Context, env Env, f authForge, source string) {
	key := storeKey(f, source)
	if key == "" {
		return
	}
	switch place := env.Auth.System.Place(ctx, key); place {
	case "":
	case auth.InKeyring:
		fprintf(env.Stderr, "%s: the token is in %s\n", f.host, place)
	default:
		fprintf(env.Stderr, "%s: the token is in the file %s\n", f.host, place)
	}
}

// listSecretFiles names each secret file of vcs, and never a value.
func listSecretFiles(env Env) {
	files := env.Auth.System.SecretFiles()
	if len(files) == 0 {
		return
	}
	fprintln(env.Stderr, "Secret files of vcs. Each is readable text with no encryption, and only your user can read it:")
	for _, f := range files {
		fprintf(env.Stderr, "  %s\n", f)
	}
}

// saidSession names the file that a new web session went to.
func saidSession(env Env, host string) {
	fprintf(env.Stderr, "Wrote the session cookie to %s. It is readable text with no encryption, and only your user can read it.\n", session.Path(env.ConfigDir, host))
}
