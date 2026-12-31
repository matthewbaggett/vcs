package cli

// Every secret that vcs stores is in one encrypted file. These words say where it is, where
// its key is, and what that protects.

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"git.grey.ooo/packages/vcs/pkg/auth"
	"git.grey.ooo/packages/vcs/pkg/vault"
)

var errNotStored = errors.New("vcs stored nothing. Set the token variable of the forge, or start a keyring service and run vcs auth setup again")

// vault is the store of the tokens and the web sessions.
func (e Env) vault() *vault.Vault {
	if e.Vault != nil {
		return e.Vault
	}
	return &vault.Vault{Dir: e.ConfigDir, KeyDir: filepath.Join(e.ConfigDir, "keys")}
}

// inVault says where the vault and its key are, and who can read a vault with a key file.
func inVault(v *vault.Vault) string {
	switch key := v.KeyPlace(); key {
	case "":
		return auth.InVault + " " + v.Path()
	case auth.InKeyring:
		return auth.InVault + " " + v.Path() + " (encrypted; its key is in " + key + ")"
	default:
		return auth.InVault + " " + v.Path() + " (encrypted; its key is in the file " + key + ", so any program of your user can read it)"
	}
}

// keepToken keeps a token in the vault. When the key of the vault cannot be in the keyring, it
// asks first, and --yes accepts. It returns the place in words.
func keepToken(ctx context.Context, env Env, key string, tok auth.Secret, yes bool) (string, error) {
	sys := env.Auth.System
	v := sys.Vault()
	err := sys.SaveKeyring(ctx, key, tok)
	if err == nil {
		return inVault(v), nil
	}
	if !errors.Is(err, auth.ErrNoKeyring) {
		return "", err
	}
	fprintf(env.Stderr, "\n%v\n", err)
	fprintf(env.Stderr, "vcs can keep the token in the encrypted file %s, with the key in a file under %s\n", v.Path(), v.KeyDir)
	fprintln(env.Stderr, "Any program that runs as your user can read both files, and so read the token.")
	if !yes && !confirm(env, "Keep the token that way?", false) {
		return "", errNotStored
	}
	if err := sys.SaveWithKeyFile(ctx, key, tok); err != nil {
		return "", err
	}
	place := inVault(v)
	fprintf(env.Stderr, "Wrote %s\n", v.Path())
	return place, nil
}

// keptToken says where a token that vcs holds is. A token in a vault with a key file moves to
// a keyring key when a keyring answers now.
func keptToken(ctx context.Context, env Env, key string, tok auth.Secret) string {
	sys := env.Auth.System
	v := sys.Vault()
	before := v.KeyPlace()
	if err := sys.SaveKeyring(ctx, key, tok); err == nil {
		if before != "" && before != auth.InKeyring {
			fprintf(env.Stderr, "Moved the key of the vault to the system keyring, and deleted %s\n", before)
		}
		return inVault(v)
	}
	if sys.Place(ctx, key) == auth.InKeyring {
		return auth.InKeyring
	}
	return inVault(v)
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

// sayPlace says whether the vault or the keyring holds the token that status shows.
func sayPlace(ctx context.Context, env Env, f authForge, source string) {
	key := storeKey(f, source)
	if key == "" {
		return
	}
	switch env.Auth.System.Place(ctx, key) {
	case auth.InKeyring:
		fprintf(env.Stderr, "%s: the token is in %s\n", f.host, auth.InKeyring)
	case auth.InOldFile:
		path := env.Auth.System.Vault().OldFile(vault.TokenEntry(key))
		fprintf(env.Stderr, "%s: the token is in the readable file %s\n", f.host, path)
	case auth.InVault:
		fprintf(env.Stderr, "%s: the token is in %s\n", f.host, inVault(env.Auth.System.Vault()))
	}
}

// listSecrets names each secret that vcs holds, and never a value.
func listSecrets(env Env) {
	v := env.Auth.System.Vault()
	names, err := v.Names()
	if err != nil {
		fprintf(env.Stderr, "vcs: %v\n", err)
	}
	if len(names) > 0 {
		fprintf(env.Stderr, "vcs holds these secrets in %s:\n", inVault(v))
		for _, n := range names {
			kind, key, _ := strings.Cut(n, "/")
			fprintf(env.Stderr, "  %s of %s\n", kind, key)
		}
	}
	if old := v.LegacyFiles(); len(old) > 0 {
		fprintln(env.Stderr, "An earlier vcs wrote these files as readable text. The next sign-in or sign-out moves a token file into the vault. A session file moves at vcs session login, import or logout:")
		for _, f := range old {
			fprintf(env.Stderr, "  %s\n", f)
		}
	}
}

// saidSession says that the sign-in worked. It names no file and no key. It still warns when
// the key is in a file, because any program of the user can then read the session.
func saidSession(env Env, host, user string) {
	if user != "" {
		user = " as " + user
	}
	fprintf(env.Stderr, "Signed in to %s%s.\n", host, user)
	if key := env.vault().KeyPlace(); key != "" && key != auth.InKeyring {
		// The key is in a file for this vault. A keyring can answer today all the same.
		fprintln(env.Stderr, "The key of the vault is in a file, so any program of your user can read the session. To move the key to a keyring, run vcs auth setup.")
	}
}
