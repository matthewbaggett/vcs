# Release pipeline

The workflow `.forgejo/workflows/build.yml` builds the binaries and publishes them. It also builds a Docker image.

## Triggers

| Event | Result |
|---|---|
| A push to `main` | A pre-release named `dev-<short sha>`, and the pre-release `dev` |
| A push of a tag `v*` | A release with the tag name |

A tag also makes a GitHub release, when the repository holds the secret `GH_RELEASE_TOKEN`.

Each of these events also builds the image `ghcr.io/matthewbaggett/vcs`. A push to `main` tags it
`dev-<short sha>` and `dev`. A tag `v*` tags it with the version and `latest`. The pipeline pushes
the image when the repository holds the secret `GHCR_TOKEN`.

## A run that stops half way

The script `.forgejo/scripts/release.sh` makes each release with `vcs release`. It uses the Linux
binary that the same run builds, so a fault in that binary stops the publish jobs. A new release is a
draft until it holds
all its files, so it never counts as `latest` with a file missing. The script tries each upload five
times. To repair a release, run the job again. The script uses the same release, and replaces each
file of the same name.

After a network error, the script tries a read, a delete, or the publish call again. It does not
send a create again at once. It reads the release list first, because the forge can make a release
and lose the answer.

## The names latest and dev

| Name | Holds |
|---|---|
| `latest` | The newest stable `v*` release |
| `dev` | The newest build of `main` |

Each push to `main` removes the release `dev` and its tag, and makes them again with the new files.
It does this on Forgejo, and on GitHub with the secret `GH_RELEASE_TOKEN`. A run for an older commit of `main` changes nothing. It is a pre-release, so it
never counts as `latest`, and `vcs update` does not move to it.

## Jobs

<figure>
<svg viewBox="0 0 680 250" role="img" aria-label="A push to main or a tag v star starts the build job. The publish job and the image job run for both. The dev-github job runs for a push to main only. The publish-github job runs for a tag only." style="max-width:100%;height:auto" font-family="sans-serif" font-size="14" fill="currentColor">
<defs><marker id="release-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="currentColor"/></marker></defs>
<g fill="none" stroke="currentColor" stroke-width="1.5" marker-end="url(#release-arrow)"><path d="M340 70V105H100V138"/><path d="M340 105H260V138"/><path d="M340 105H420V138"/><path d="M340 105H580V138"/></g>
<g stroke="currentColor" stroke-width="1.5" fill="none"><rect x="200" y="20" width="280" height="50" rx="6"/><rect x="30" y="140" width="140" height="66" rx="6"/><rect x="510" y="140" width="140" height="66" rx="6"/><rect x="190" y="140" width="140" height="66" rx="6" fill="#1d9e75" fill-opacity="0.22" stroke="#1d9e75"/><rect x="350" y="140" width="140" height="66" rx="6" fill="#7f77dd" fill-opacity="0.22" stroke="#7f77dd"/></g>
<g text-anchor="middle"><text x="340" y="41" font-weight="bold">Build the binaries</text><text x="340" y="60" font-size="12">push to main, or tag v*</text><text x="100" y="162" font-weight="bold">Forgejo release</text><text x="100" y="181" font-size="12">main: dev-sha, dev</text><text x="100" y="197" font-size="12">tag: the tag</text><text x="260" y="162" font-weight="bold">GitHub dev</text><text x="260" y="181" font-size="12">main only</text><text x="420" y="162" font-weight="bold">GitHub release</text><text x="420" y="181" font-size="12">tag only</text><text x="580" y="162" font-weight="bold">ghcr.io image</text><text x="580" y="181" font-size="12">main: dev-sha, dev</text><text x="580" y="197" font-size="12">tag: tag, latest</text><text x="340" y="236" font-size="12">No fill: both events. Green: a push to main only. Purple: a tag only.</text></g>
</svg>
<figcaption>The build job feeds four jobs. The event chooses which of them run. The figure leaves out the
changelog job, which runs on a tag after the publish job.</figcaption>
</figure>

| Job id | Name | What it does |
|---|---|---|
| `build` | Build the binaries | Builds the binaries and the checksums file |
| `publish` | Publish the release | Makes the Forgejo release |
| `publish-github` | Publish the GitHub release | On a tag `v*`, makes the GitHub release |
| `dev-github` | Publish dev to GitHub | On a push to `main`, replaces the GitHub release `dev` |
| `image` | Publish the image | Builds the Docker image and pushes it |
| `changelog` | Open the changelog pull request | On a tag `v*`, adds the release to `CHANGELOG.md` by a pull request |

## What it builds

Six binaries: Linux, macOS, and Windows, each on x86-64 and Arm. It also writes
`vcs_<version>_checksums.txt` with the sha256 sum of each file.

The build runs with `CGO_ENABLED=0`, `-trimpath`, and `-ldflags "-s -w -X main.version=<version>"`.
The `build`, `publish`, `publish-github`, `dev-github`, and `changelog` jobs run in
`ghcr.io/matthewbaggett/act-runner:php8.5-tools`. The `image` job sets no container. It runs on the
host runner `ubuntu-latest`, which needs a Docker daemon.

## Secrets

| Secret | Used by | Without it |
|---|---|---|
| `RELEASE_TOKEN` | `publish`, `changelog` | `publish` uses the job token. `changelog` fails |
| `GH_RELEASE_TOKEN` | `publish-github`, `dev-github` | The job prints a notice and passes |
| `GHCR_TOKEN` | `image` | The job builds the image, prints a notice, and passes |

`GHCR_TOKEN` needs the `write:packages` scope.

## Quality gate

The workflow `.forgejo/workflows/gate.yml` runs the gate on each pull request and each push to
`main`. The gate runs the format check, vet, and the Go lint. It scans for known faults and runs the tests.
It checks the changelog files and the coverage floor of 75%. It ends with the prose lint and the
wiring check.

## Cut a release

The owner pushes a tag such as `v0.3.0`. The pipeline does the rest.
