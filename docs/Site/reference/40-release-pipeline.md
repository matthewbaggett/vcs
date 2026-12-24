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

## Flow

<figure>
<svg viewBox="0 0 640 230" role="img" aria-label="A push to main or a tag v star starts the build. The build makes a pre-release or a release, and a Docker image." style="max-width:100%;height:auto" font-family="sans-serif" font-size="14" fill="currentColor">
<defs><marker id="a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="currentColor"/></marker></defs>
<g fill="none" stroke="currentColor" stroke-width="1.5" marker-end="url(#a)"><path d="M150 40L220 75"/><path d="M150 130L220 95"/><path d="M360 75L430 40"/><path d="M360 95L430 130"/><path d="M290 105L430 195"/></g>
<g fill="none" stroke="currentColor" stroke-width="1.5"><rect x="10" y="20" width="140" height="40" rx="6"/><rect x="10" y="110" width="140" height="40" rx="6"/><rect x="220" y="65" width="140" height="40" rx="6"/><rect x="430" y="20" width="200" height="40" rx="6"/><rect x="430" y="110" width="200" height="40" rx="6"/><rect x="430" y="175" width="200" height="40" rx="6"/></g>
<g text-anchor="middle"><text x="80" y="45">Push to main</text><text x="80" y="135">Tag v*</text><text x="290" y="90">Build</text><text x="530" y="45">Pre-release dev-sha</text><text x="530" y="135">Release with the tag</text><text x="530" y="200">Image at ghcr.io</text></g>
</svg>
<figcaption>A push to main makes a pre-release. A tag makes a release. Both make an image.</figcaption>
</figure>

## Jobs

<figure>
<svg viewBox="0 0 640 220" role="img" aria-label="The build job feeds the publish job. On a tag, the build job also feeds the GitHub release job. The build job feeds the image job." style="max-width:100%;height:auto" font-family="sans-serif" font-size="14" fill="currentColor">
<defs><marker id="b" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0 0L10 5L0 10z" fill="currentColor"/></marker></defs>
<g fill="none" stroke="currentColor" stroke-width="1.5" marker-end="url(#b)"><path d="M150 75L260 40"/><path d="M150 75L260 110"/><path d="M80 95L260 180"/></g>
<g fill="none" stroke="currentColor" stroke-width="1.5"><rect x="10" y="55" width="140" height="40" rx="6"/><rect x="260" y="20" width="200" height="40" rx="6"/><rect x="260" y="90" width="200" height="40" rx="6"/><rect x="260" y="160" width="200" height="40" rx="6"/></g>
<g text-anchor="middle"><text x="80" y="80">Build the binaries</text><text x="360" y="45">Publish the release</text><text x="360" y="115">Publish to GitHub (tag)</text><text x="360" y="185">Publish the image</text></g>
</svg>
<figcaption>The build job feeds both release jobs and the image job.</figcaption>
</figure>

| Job id | Name | What it does |
|---|---|---|
| `build` | Build the binaries | Builds the binaries and the checksums file |
| `publish` | Publish the release | Makes the Forgejo release |
| `publish-github` | Publish the GitHub release | On a tag `v*`, makes the GitHub release |
| `dev-github` | Publish dev to GitHub | On a push to `main`, replaces the GitHub release `dev` |
| `image` | Publish the image | Builds the Docker image and pushes it |

## What it builds

Six binaries: Linux, macOS, and Windows, each on x86-64 and Arm. It also writes
`vcs_<version>_checksums.txt` with the sha256 sum of each file.

The build runs with `CGO_ENABLED=0`, `-trimpath`, and `-ldflags "-s -w -X main.version=<version>"`.
The `build`, `publish`, and `publish-github` jobs run in
`ghcr.io/matthewbaggett/act-runner:php8.5-tools`. The `image` job sets no container. It runs on the
host runner `ubuntu-latest`, which needs a Docker daemon.

## Secrets

| Secret | Used by | Without it |
|---|---|---|
| `RELEASE_TOKEN` | `publish` | The job uses the job token |
| `GH_RELEASE_TOKEN` | `publish-github`, `dev-github` | The job prints a notice and passes |
| `GHCR_TOKEN` | `image` | The job builds the image, prints a notice, and passes |

`GHCR_TOKEN` needs the `write:packages` scope.

## Quality gate

The workflow `.forgejo/workflows/gate.yml` runs the gate on each pull request and each push to
`main`. The gate runs the format check, vet, the tests, the coverage floor of 75%, the prose lint,
and the wiring check.

## Cut a release

The owner pushes a tag such as `v0.3.0`. The pipeline does the rest.
