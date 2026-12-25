# Changelog

Each release, with the newest first. The release process writes this file.

## Version 0.0.18

Released 2026-12-24.

- Make session login easier ([#267](https://git.grey.ooo/packages/vcs/pulls/267))

  - A good session needs nothing. `vcs` says so and stops. Pass `--user` for another account.
  - The prompt offers the user of the token that `vcs` stored, when no `tea` or `fj` login names one.
  - With a second factor, `login` asks for the browser cookie at a hidden prompt.
  - `vcs session import` in a terminal asks at a hidden prompt too.
  - A vault that does not open stops the login before it asks for the password.

- Get CI artifacts on GitHub, and unzip them ([#268](https://git.grey.ooo/packages/vcs/pulls/268))

## Version 0.0.17

Released 2026-12-24.

- Use less RAM in CI ([#219](https://git.grey.ooo/packages/vcs/pulls/219))
- Pin vcs 0.0.15 and add the vcs-installed step to hk ([#221](https://git.grey.ooo/packages/vcs/pulls/221))
- Add a dev release ([#220](https://git.grey.ooo/packages/vcs/pulls/220))
- Give the right lexi source in the docs ([#195](https://git.grey.ooo/packages/vcs/pulls/195))
- Add GitHub to pr merge ([#223](https://git.grey.ooo/packages/vcs/pulls/223))
- Add --merge to pr tick ([#225](https://git.grey.ooo/packages/vcs/pulls/225))
- Add more issue verbs to GitHub ([#234](https://git.grey.ooo/packages/vcs/pulls/234))
- Add labels and goals to GitHub ([#235](https://git.grey.ooo/packages/vcs/pulls/235))
- Heal a PR on GitHub ([#236](https://git.grey.ooo/packages/vcs/pulls/236))
- Draw an agent session on the site ([#241](https://git.grey.ooo/packages/vcs/pulls/241))
- Bring the repo admin verbs to main ([#244](https://git.grey.ooo/packages/vcs/pulls/244))
- Wake an agent on new PR events ([#240](https://git.grey.ooo/packages/vcs/pulls/240))
- Plan a vcs watcher that polls for every client ([#248](https://git.grey.ooo/packages/vcs/pulls/248))

- Keep all secrets in one locked file ([#246](https://git.grey.ooo/packages/vcs/pulls/246))

  | | Before | After |
  |---|---|---|
  | Files | `tokens/<name>` and `session.<host>.json`, one for each secret | One file, `secrets.vault` |
  | At rest | Readable text | Encrypted |
  | To open it | Nothing to do | Nothing to do. No password and no prompt |
  | Key | None | The system keyring. With no keyring, a file under `~/.local/share/vcs/keys/` |
  | Old files | | The first use moves them in. `vcs` deletes them after the new file reads back |
  | Keyring tokens | One entry for each token | They move into the file. The keyring keeps the one key |

- Draw the job graph of a run ([#247](https://git.grey.ooo/packages/vcs/pulls/247))
- Draw the jobs of a CI run with vcs ci graph ([#249](https://git.grey.ooo/packages/vcs/pulls/249))
- Accept --help and -h on each command ([#250](https://git.grey.ooo/packages/vcs/pulls/250))
- Leave old secrets in place on a read ([#251](https://git.grey.ooo/packages/vcs/pulls/251))
- Add a release noun ([#252](https://git.grey.ooo/packages/vcs/pulls/252))
- Do not stop a release when the net drops ([#256](https://git.grey.ooo/packages/vcs/pulls/256))
- Refuse a value on a boolean flag ([#257](https://git.grey.ooo/packages/vcs/pulls/257))
- Make the release script use vcs ([#258](https://git.grey.ooo/packages/vcs/pulls/258))
- Start and stop a timer on an issue ([#260](https://git.grey.ooo/packages/vcs/pulls/260))

- Warn instead of stopping on a doctor fix ([#261](https://git.grey.ooo/packages/vcs/pulls/261))

  `vcs git commit` now prints each doctor fix as a warning, and the commit goes on. There is no flag and no settings key.

  ```
  vcs: warning: doctor: deny-fj: add to permissions.deny in .claude/settings.json: Bash(fj), Bash(fj *)
  vcs: warning: check doctor: the Claude Code settings let an agent skip vcs. The commit goes on. Make each change above, or run vcs doctor to see every check
  ```

  `vcs doctor` run by itself keeps its exit code.

- Use the gh token on GitHub when vcs holds none ([#263](https://git.grey.ooo/packages/vcs/pulls/263))
- Show the time of a stopped local timer ([#264](https://git.grey.ooo/packages/vcs/pulls/264))

## Version 0.0.16

Released 2026-12-23.

- Show the token steps of auth setup one at a time ([#191](https://git.grey.ooo/packages/vcs/pulls/191))
- Fix the text on two site pages ([#192](https://git.grey.ooo/packages/vcs/pulls/192))
- Read a dotted key in mise.toml ([#198](https://git.grey.ooo/packages/vcs/pulls/198))
- Close three small safety gaps ([#194](https://git.grey.ooo/packages/vcs/pulls/194))
- Check once a day for a new release and add vcs update ([#199](https://git.grey.ooo/packages/vcs/pulls/199))
- Name each secret file and ask before writing a token file ([#200](https://git.grey.ooo/packages/vcs/pulls/200))
- Check the wiring before a commit ([#201](https://git.grey.ooo/packages/vcs/pulls/201))
- Let a project add a branch type ([#203](https://git.grey.ooo/packages/vcs/pulls/203))
- Show which rule lets a merge run ([#204](https://git.grey.ooo/packages/vcs/pulls/204))
- Add two new check verbs ([#205](https://git.grey.ooo/packages/vcs/pulls/205))
- Add vcs guard ([#209](https://git.grey.ooo/packages/vcs/pulls/209))
- Name the watch command ([#210](https://git.grey.ooo/packages/vcs/pulls/210))
- Show each CI job in watch ([#211](https://git.grey.ooo/packages/vcs/pulls/211))
- Report a red run in an issue ([#208](https://git.grey.ooo/packages/vcs/pulls/208))
- Scan for known faults in CI ([#213](https://git.grey.ooo/packages/vcs/pulls/213))
- Show the work loop ([#216](https://git.grey.ooo/packages/vcs/pulls/216))
- Start a workflow run on GitHub ([#217](https://git.grey.ooo/packages/vcs/pulls/217))

## Version 0.0.15

Released 2026-12-23.

- Fix the README heading and run golangci-lint before each commit ([#155](https://git.grey.ooo/packages/vcs/pulls/155))
- Ignore the Forgejo artifact v3 finding in actionlint ([#156](https://git.grey.ooo/packages/vcs/pulls/156))
- Shorten the milestone create hint for the prose lint ([#157](https://git.grey.ooo/packages/vcs/pulls/157))
- Add lint config and a Vale config flag ([#159](https://git.grey.ooo/packages/vcs/pulls/159))
- Add thread reply and resolve verbs ([#158](https://git.grey.ooo/packages/vcs/pulls/158))
- Add a header and JSON to pr status ([#160](https://git.grey.ooo/packages/vcs/pulls/160))
- Add pr review and fix inline delete ([#161](https://git.grey.ooo/packages/vcs/pulls/161))
- Bump agent-standards to the newest main ([#163](https://git.grey.ooo/packages/vcs/pulls/163))
- Record the hk flags for each hk version ([#164](https://git.grey.ooo/packages/vcs/pulls/164))
- Lint code comments in the gate ([#165](https://git.grey.ooo/packages/vcs/pulls/165))
- Add the detect verb for mise tools and tasks ([#166](https://git.grey.ooo/packages/vcs/pulls/166))
- Show what a project checks ([#167](https://git.grey.ooo/packages/vcs/pulls/167))
- Pick the scope of a run from git ([#169](https://git.grey.ooo/packages/vcs/pulls/169))
- Run one stage with hk ([#173](https://git.grey.ooo/packages/vcs/pulls/173))
- fix: the doctor now sees what hk puts in git config ([#176](https://git.grey.ooo/packages/vcs/pulls/176))
- Read the text of -am and trailers ([#180](https://git.grey.ooo/packages/vcs/pulls/180))
- Fix a grep race in a test ([#181](https://git.grey.ooo/packages/vcs/pulls/181))
- Run the commit checks before git commit ([#175](https://git.grey.ooo/packages/vcs/pulls/175))
- Add vcs auth setup to find or collect each token ([#172](https://git.grey.ooo/packages/vcs/pulls/172))
- Run the push checks before git push ([#177](https://git.grey.ooo/packages/vcs/pulls/177))
- Read shortened git flags ([#184](https://git.grey.ooo/packages/vcs/pulls/184))
- docs: add the image job to the build pipeline docs ([#185](https://git.grey.ooo/packages/vcs/pulls/185))
- Run a common check set for a project with no hk.pkl ([#178](https://git.grey.ooo/packages/vcs/pulls/178))
- Add a check for the git scripts ([#179](https://git.grey.ooo/packages/vcs/pulls/179))
- Fix the pr watch next step ([#182](https://git.grey.ooo/packages/vcs/pulls/182))
- Add vcs git pull ([#188](https://git.grey.ooo/packages/vcs/pulls/188))

## Version 0.0.14

Released 2026-12-12.

- Add a lint baseline and fix all findings ([#141](https://git.grey.ooo/packages/vcs/pulls/141))
- Add vcs doctor to check the agent rules ([#144](https://git.grey.ooo/packages/vcs/pulls/144))
- Add vcs commit aliases and a rule-source note ([#150](https://git.grey.ooo/packages/vcs/pulls/150))
- Add vcs ci dispatch ([#153](https://git.grey.ooo/packages/vcs/pulls/153))
- Add vcs git stash verbs ([#154](https://git.grey.ooo/packages/vcs/pulls/154))

## Version 0.0.13

Released 2026-12-01.

- Add the plan to detect git checks ([#122](https://git.grey.ooo/packages/vcs/pulls/122))
- Add git checks that run the quality gate through hk ([#121](https://git.grey.ooo/packages/vcs/pulls/121))
- Add tests that need no network, and a report ([#132](https://git.grey.ooo/packages/vcs/pulls/132))
- Own the verbs of the last six agent-standards scripts ([#139](https://git.grey.ooo/packages/vcs/pulls/139))
- Add a safe list for the agent ([#140](https://git.grey.ooo/packages/vcs/pulls/140))

## Version 0.0.12

Released 2026-11-30.

- Add vcs vale, which matches the Vale command line ([#120](https://git.grey.ooo/packages/vcs/pulls/120))

## Version 0.0.11

Released 2026-11-26.

- Publish the vcs image to ghcr.io ([#100](https://git.grey.ooo/packages/vcs/pulls/100))
- Fix the web login and add a prompt ([#101](https://git.grey.ooo/packages/vcs/pulls/101))
- Add a better help command ([#103](https://git.grey.ooo/packages/vcs/pulls/103))
- Give language enforcement a lead role in the README and the site ([#98](https://git.grey.ooo/packages/vcs/pulls/98))
- Rebuild the committed site to turn main green ([#105](https://git.grey.ooo/packages/vcs/pulls/105))
- Load the image into the daemon in the image job ([#104](https://git.grey.ooo/packages/vcs/pulls/104))
- Know the session cookie name of git.grey.ooo ([#106](https://git.grey.ooo/packages/vcs/pulls/106))
- Skip the Readability rules for a short text ([#113](https://git.grey.ooo/packages/vcs/pulls/113))
- Fix the link step of a second upload ([#114](https://git.grey.ooo/packages/vcs/pulls/114))
- Refuse pr ready and pr draft on a closed pull request ([#115](https://git.grey.ooo/packages/vcs/pulls/115))
- Fix pr watch for a foreign repo and a merged pull request ([#116](https://git.grey.ooo/packages/vcs/pulls/116))
- Add a live test suite that runs the verbs on a real forge ([#117](https://git.grey.ooo/packages/vcs/pulls/117))
- Add vcs lexi and vcs alex ([#118](https://git.grey.ooo/packages/vcs/pulls/118))

## Version 0.0.10

Released 2026-11-24.

- Mark the wrapped scripts done in the plan ([#94](https://git.grey.ooo/packages/vcs/pulls/94))
- Mark the heal script done in the thin scripts plan ([#95](https://git.grey.ooo/packages/vcs/pulls/95))
- Show the message of the server in a refused call ([#96](https://git.grey.ooo/packages/vcs/pulls/96))

## Version 0.0.9

Released 2026-11-24.

- Update the thin-scripts map ([#87](https://git.grey.ooo/packages/vcs/pulls/87))
- Add vcs runners list ([#88](https://git.grey.ooo/packages/vcs/pulls/88))
- Add vcs secret list, set, and delete ([#89](https://git.grey.ooo/packages/vcs/pulls/89))
- Add vcs protection list, a new verb ([#90](https://git.grey.ooo/packages/vcs/pulls/90))
- Add vcs workflow dispatch, so a run can start by hand ([#91](https://git.grey.ooo/packages/vcs/pulls/91))
- Add vcs pr bind, so a session can start work on a branch ([#92](https://git.grey.ooo/packages/vcs/pulls/92))
- Add vcs package verbs ([#93](https://git.grey.ooo/packages/vcs/pulls/93))

## Version 0.0.8

Released 2026-11-24.

- Print the timeline of an issue ([#84](https://git.grey.ooo/packages/vcs/pulls/84))
- Print the newest issues ([#85](https://git.grey.ooo/packages/vcs/pulls/85))
- Write the README ([#86](https://git.grey.ooo/packages/vcs/pulls/86))

## Version 0.0.7

Released 2026-11-24.

- Add vcs pr statuses ([#83](https://git.grey.ooo/packages/vcs/pulls/83))

## Version 0.0.6

Released 2026-11-24.

- Print a note when a git verb fails ([#76](https://git.grey.ooo/packages/vcs/pulls/76))
- Add the id and url columns to issue view ([#78](https://git.grey.ooo/packages/vcs/pulls/78))
- Match vcs pr watch to watch-pr.sh ([#80](https://git.grey.ooo/packages/vcs/pulls/80))
- List the kept differences of the git verbs ([#81](https://git.grey.ooo/packages/vcs/pulls/81))
- Print the tag with vcs version ([#82](https://git.grey.ooo/packages/vcs/pulls/82))

## Version 0.0.5

Released 2026-11-24.

- Add the comment verbs ([#68](https://git.grey.ooo/packages/vcs/pulls/68))
- Add a trace line to write verbs ([#72](https://git.grey.ooo/packages/vcs/pulls/72))
- Add pr edit --base and comment id output ([#74](https://git.grey.ooo/packages/vcs/pulls/74))
- Add pr draft, close, and rebase ([#71](https://git.grey.ooo/packages/vcs/pulls/71))

## Version 0.0.4

Released 2026-11-23.

- Add --query to issue list ([#66](https://git.grey.ooo/packages/vcs/pulls/66))

## Version 0.0.3

Released 2026-11-23.

- Add --pushed to pr status ([#65](https://git.grey.ooo/packages/vcs/pulls/65))

## Version 0.0.2

Released 2026-11-23.

- Add pr merge ([#39](https://git.grey.ooo/packages/vcs/pulls/39))
- Add the issue edit verb ([#40](https://git.grey.ooo/packages/vcs/pulls/40))
- Add verbs to list, view, and make a milestone ([#42](https://git.grey.ooo/packages/vcs/pulls/42))
- Add the time and stopwatch verbs ([#43](https://git.grey.ooo/packages/vcs/pulls/43))
- Add the label verbs ([#41](https://git.grey.ooo/packages/vcs/pulls/41))
- Add the git verbs ([#44](https://git.grey.ooo/packages/vcs/pulls/44))
- Add the pr tick verb ([#46](https://git.grey.ooo/packages/vcs/pulls/46))
- Add the pr heal verb ([#47](https://git.grey.ooo/packages/vcs/pulls/47))
- Close three gaps of the git verbs ([#49](https://git.grey.ooo/packages/vcs/pulls/49))
- Add branch rename --remote ([#50](https://git.grey.ooo/packages/vcs/pulls/50))
- Update the thin-scripts map ([#51](https://git.grey.ooo/packages/vcs/pulls/51))
- Add a docs site ([#53](https://git.grey.ooo/packages/vcs/pulls/53))
- Draw the site charts ([#55](https://git.grey.ooo/packages/vcs/pulls/55))
- Drop the Vale replace ([#56](https://git.grey.ooo/packages/vcs/pulls/56))
- Remove the computer name from the site ([#60](https://git.grey.ooo/packages/vcs/pulls/60))
- Link the public downloads on the site ([#62](https://git.grey.ooo/packages/vcs/pulls/62))
- Show output on each command page ([#61](https://git.grey.ooo/packages/vcs/pulls/61))
- Read the tea login token ([#64](https://git.grey.ooo/packages/vcs/pulls/64))

## Version 0.0.1

Released 2026-11-23.

- Install the agent rules ([#1](https://git.grey.ooo/packages/vcs/pulls/1))
- Add the build plan ([#2](https://git.grey.ooo/packages/vcs/pulls/2))
- Wire Vale for the prose lint ([#14](https://git.grey.ooo/packages/vcs/pulls/14))
- Add a CI workflow that runs the quality gate ([#16](https://git.grey.ooo/packages/vcs/pulls/16))
- Add the thin scripts plan ([#34](https://git.grey.ooo/packages/vcs/pulls/34))
- Add `forge.Client`, the Forgejo driver, and the read verbs ([#11](https://git.grey.ooo/packages/vcs/pulls/11))
- Add ci rerun, attach, and the session package ([#13](https://git.grey.ooo/packages/vcs/pulls/13))
- Add vcs pr watch ([#17](https://git.grey.ooo/packages/vcs/pulls/17))
- Build the dev and release binaries in CI ([#22](https://git.grey.ooo/packages/vcs/pulls/22))
- Detect the forge and share one driver for Forgejo and Gitea ([#31](https://git.grey.ooo/packages/vcs/pulls/31))
- Add the GitHub driver with the read verbs ([#24](https://git.grey.ooo/packages/vcs/pulls/24))
- Add the CI artifact verbs ([#23](https://git.grey.ooo/packages/vcs/pulls/23))
- Publish tagged releases to GitHub and Forgejo ([#33](https://git.grey.ooo/packages/vcs/pulls/33))
- Add pr list, issue list, issue view and `ci failed` ([#36](https://git.grey.ooo/packages/vcs/pulls/36))
- Add a coverage floor to the gate ([#37](https://git.grey.ooo/packages/vcs/pulls/37))
- Use a new name for the token ([#38](https://git.grey.ooo/packages/vcs/pulls/38))
