# Plan: How `vcs` gets drivers for more forges

This plan answers [issue 297](https://git.grey.ooo/packages/vcs/issues/297). It adds no code.
The owner chose the order and approved the plan on 2026-12-25. The facts come from a search on 2026-12-25. A `?` marks a fact
that nobody confirmed on an official page. Check it again before you build on it.

## Answer

First cut the seams, so that a forge is one package. Then build GitLab. Codeberg needs no
driver. Do not build Gerrit or SourceHut until a user asks, because neither has a pull request
as `vcs` knows it.

| Order | Work | Why here |
|---|---|---|
| 0 | Cut the seams | Each later driver depends on it |
| 1 | Codeberg: test and document | It runs Forgejo |
| 2 | GitLab | The most used of the rest, and it has a test image |
| 3 | Bitbucket Data Center | It has a test image. A separate API from the Cloud one |
| 4 | Azure DevOps | The next most used. No test image |
| 5 | Bitbucket Cloud | No test image. No issues, so it is small |
| Later | Gerrit, then SourceHut | A different review model |

The Stack Overflow survey of 2025 gives GitHub 81.1%, GitLab 35.6%, and Azure DevOps 16.6%. It
gives no checked figure for the others.

## What stands in the way today

A new forge cannot be one package today.

| Place | Assumption |
|---|---|
| `pkg/forge/remote.go` | A repository is `owner/name`, two parts |
| `pkg/forge/detect.go` | A fixed list of kinds and probes |
| `cmd/vcs/main.go` | A `switch` on the kind makes the client, and a list checks the cached kind |
| `pkg/auth` | A token key has at most two path parts. GitHub has its own branches |
| `pkg/cli/auth.go`, `authflow.go` | Sign-in branches on GitHub by name |
| `forge.Client` | Each driver must have boards, CI, and attachments |

Addresses differ. GitLab has nested groups. Azure DevOps has an organization, a project, and a
repository. Bitbucket Data Center has a project key. SourceHut has `~user`.

## The change to the driver interface

Each driver package registers itself with one value:

| Field | Job |
|---|---|
| `Kind` | The name, as in `forge = "gitlab"` |
| `Detect` | Say whether a host is this forge |
| `ParseRemote` | Turn a remote address into a host and a repository path |
| `Tokens` | The variables and the files that hold a token, and the sign-in hints |
| `New` | Make the client |

- A new forge adds one package, and one import line in `pkg/forge/all`.
- `forge.Client` keeps the pull request reads and writes that each forge has. Boards, CI, issues,
  and attachments become optional interfaces, as merge and list already are.
- A verb that a driver lacks exits 69, as now.
- The repository path is one opaque string. Only the driver splits it.
- Run and job IDs become strings. Bitbucket Cloud uses a different shape of ID (?).

## Verbs for each forge

`yes` means the API has it. `part` means a smaller or different thing. `no` means none.

| `vcs` | GitLab | Azure DevOps | Bitbucket Cloud | Bitbucket Data Center | Gerrit | SourceHut |
|---|---|---|---|---|---|---|
| `pr` create | yes | yes | yes | yes | part: a push | no: mail |
| `pr` view, list | yes | yes | yes | yes | yes | part |
| `pr` draft, ready | yes | yes | yes | yes (?) | yes | no |
| `pr` merge | yes | yes | yes | yes | part: submit | no |
| `comment` | yes | yes | yes | yes | yes | part: mail |
| `thread` resolve | yes (?) | yes | yes | part (?) | part (?) | no |
| `issue` | yes | part: work items (?) | **no** | no (?) | no (?) | part: tickets |
| `label` | yes | part: tags | no (?) | no (?) | part: hashtags | part |
| `milestone` | yes | part: iterations (?) | no (?) | no (?) | no (?) | no (?) |
| `time`, `stopwatch` | yes | part (?) | no (?) | no (?) | no (?) | no (?) |
| `board` | yes | part (?) | no (?) | no (?) | no (?) | no (?) |
| `ci` runs, jobs, logs | yes | yes | part | part: status only | no | yes |
| `ci` rerun | yes (?) | part: by stage | (?) | no | no | (?) |
| `workflow` run | part: trigger | yes (?) | yes (?) | no | no | yes (?) |
| `secret` | yes | part: variable groups (?) | part (?) | no (?) | no (?) | yes (?) |
| `release` | yes | no (?) | part: downloads | no (?) | no (?) | part (?) |
| `package` | yes | part (?) | no (?) | no (?) | no (?) | no (?) |
| `protection` | yes | part: policies (?) | part (?) | part (?) | part (?) | no (?) |
| `runners` | yes | part (?) | (?) | no (?) | no (?) | no (?) |
| `attach` | yes | yes (?) | (?) | yes (?) | no (?) | (?) |

The `git`, `guard`, `hooks`, `check`, `lexi`, and `vale` verbs need no driver. Gerrit is the
exception for `git push`: a change goes to `refs/for/<branch>`.

## Interfaces and sign-in

Representational State Transfer (REST) is the usual style of web call. 
| Forge | Style | Token for a command line | Go library and license |
|---|---|---|---|
| GitLab | REST and GraphQL | Personal, project, or group token | `gitlab-org/api/client-go`, Apache-2.0 |
| Azure DevOps | REST | Entra token, or a personal token | `microsoft/azure-devops-go-api`, MIT |
| Bitbucket Cloud | REST | API token | `ktrysmt/go-bitbucket`, Apache-2.0 |
| Bitbucket Data Center | REST | HTTP access token | `gfleury/go-bitbucket-v1`, MIT |
| Gerrit | REST and SSH | Basic authentication with a token | `andygrunwald/go-gerrit`, MIT |
| SourceHut | GraphQL | Personal token | None found |

The two drivers in the tree use no third-party client. Keep that choice unless a library saves a
large part of the work.

## The test stack

| Forge | Image | Compressed size | Memory | License of the server |
|---|---|---|---|---|
| GitLab | `gitlab/gitlab-ce` | 1.3 GB | 8 GB at least | MIT for the community edition |
| Bitbucket Data Center | `atlassian/bitbucket` | 0.75 GB | 2 to 4 GB (?) | Proprietary. A public test key stops after 3 hours |
| Gerrit | `gerritcodereview/gerrit` | 0.56 GB | 2 GB (?) | Apache-2.0 |
| SourceHut | No official image | - | - | Affero license, version 3 |
| Azure DevOps | None found | - | - | Proprietary |
| Bitbucket Cloud | None, a hosted service | - | - | Proprietary |

For a forge with no image, tests replay stored answers. A live check needs an account, which the
owner creates. Do not download an image until the owner agrees.

## Cost

The two drivers hold about 5,100 lines of code and 3,500 lines of tests. These sizes are
estimates from that base.

| Work | New code | Upkeep risk |
|---|---|---|
| Seams | A change of a few hundred lines | Low |
| GitLab | As large as one driver today | Medium: many features move |
| Azure DevOps | Three quarters of one | High: sign-in changes. Global personal tokens stop on 2027-01-27 |
| Bitbucket Cloud | Half of one | High: Atlassian removed issues, wikis, and old sign-in ways in 2026 |
| Bitbucket Data Center | Half of one | Medium: from 2029 it sells only in a hybrid license |
| Gerrit | Half of one, plus a new push flow | Medium |
| SourceHut | Half of one, plus mail | High: no library, and patches go by mail |

## Traps

- GitLab can refuse a request while its header still shows requests left.
- Azure DevOps cuts a pull request description at 4,000 characters.
- Gerrit starts each JSON answer with `)]}'`. Remove it first.
- Gerrit can submit other changes of a topic together with one change.
- Codeberg limits runners for its own CI. A project may need its own runner.

## The watcher

A driver also gives the watcher of [watcher.md](watcher.md) the state of a pull request, and how
the forge reports its rate limit. A driver that lacks a part leaves it out of the forecast and
the merge order.

## Choices

| Choice | Decision |
|---|---|
| The order | Forges that a container can test come first, as in [the answer](#answer) |
| Gerrit and SourceHut | Wait for a user. Then Gerrit first, because it has a test image |
| A forge with no test image | Stored answers in CI, and a live check by hand |
| Third-party client libraries | None, unless one saves much work |

## Sources

- [GitLab API](https://docs.gitlab.com/api/api_resources/) and
  [rate limits](https://docs.gitlab.com/administration/settings/user_and_ip_rate_limits/)
- [Azure DevOps sign-in](https://learn.microsoft.com/en-us/azure/devops/integrate/get-started/authentication/authentication-guidance)
  and [token change](https://devblogs.microsoft.com/devops/reduce-pat-usage-in-azure-devops-2026-refresh/)
- [Bitbucket Cloud issues and wikis end](https://community.atlassian.com/forums/discussion/3193882/announcing-sunset-of-bitbucket-issues-and-wikis)
- [Bitbucket Data Center license](https://www.atlassian.com/migration/bitbucket-hybrid-license)
- [Atlassian test keys](https://developer.atlassian.com/platform/marketplace/timebomb-licenses-for-testing-server-apps/)
- [Gerrit web calls](https://gerrit-review.googlesource.com/Documentation/rest-api.html)
- [SourceHut GraphQL](https://man.sr.ht/graphql.md)
- [Codeberg questions](https://docs.codeberg.org/getting-started/faq/)
- [Stack Overflow survey 2025](https://survey.stackoverflow.co/2025/technology/)
