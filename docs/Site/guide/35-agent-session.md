# An agent session

An agent works for a long time on one issue after the next. It leaves `vcs` to do the work, and comes back to it for each step. The example numbers, names, and files are not real. See also [the work loop](work-loop.md).

## The loop

<figure style="margin:1.5rem 0;overflow-x:auto">
<svg class="ring" viewBox="0 0 680 960" role="img" aria-label="Work sits in the middle. Six stages ring it: take an issue, commit, open the pull request, checks, review, and finish. Commit, push, checks and review can send the agent back to work." style="display:block;width:100%;min-width:600px;max-width:680px;height:auto;margin:0 auto">
<style>.ring text{fill:var(--fg);font-size:12px;text-anchor:middle}.ring .h{font-size:14px;font-weight:600}.ring .m{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}.ring .l{text-anchor:start}.ring rect,.ring circle{stroke-width:1}.ring .work{fill:#7f77dd33;stroke:#7f77dd}.ring .step{fill:#1d9e7522;stroke:#1d9e75}.ring .side{fill:#87878722;stroke:#878787}.ring .time{fill:#ef9f2744;stroke:#ef9f27}.ring .ok{fill:#63992233;stroke:#639922}.ring .bad{fill:#e24b4a22;stroke:#e24b4a}.ring path,.ring line{fill:none;stroke:#878787;stroke-width:1.5}.ring .ring{stroke-width:1;stroke-dasharray:2 5}.ring .back{stroke:#e24b4a}.ring .head{fill:#878787;stroke:none}.ring .headr{fill:#e24b4a;stroke:none}</style>
<defs><marker id="ring-a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="head" d="M0 0L10 5L0 10z"/></marker><marker id="ring-r" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="headr" d="M0 0L10 5L0 10z"/></marker></defs>
<path class="ring" d="M442 80Q540 84 540 179"/>
<path class="ring" d="M566 289Q622 390 566 491"/>
<path class="ring" d="M540 601Q540 706 444 706"/>
<path class="ring" d="M238 706Q140 706 140 601"/>
<path class="ring" d="M114 491Q58 390 114 289"/>
<path class="ring" d="M140 181Q140 80 236 80"/>
<path class="head" d="M534 172L540 184L546 172Z"/>
<path class="head" d="M563 482L563 495L574 488Z"/>
<path class="head" d="M451 700L439 706L451 712Z"/>
<path class="head" d="M134 612L140 600L146 612Z"/>
<path class="head" d="M106 298L117 286L117 299Z"/>
<path class="head" d="M229 74L241 80L229 86Z"/>
<path d="M340 152V308" marker-end="url(#ring-a)"/>
<path d="M398 331Q412 272 438 252" marker-end="url(#ring-a)"/>
<path d="M415 430Q430 478 438 506" marker-end="url(#ring-a)"/>
<path d="M326 470Q312 560 326 646" marker-end="url(#ring-a)"/>
<path d="M265 430Q250 508 242 530" marker-end="url(#ring-a)"/>
<path class="back" d="M440 276Q432 325 417 350" marker-end="url(#ring-r)"/>
<path class="back" d="M438 532Q412 500 398 450" marker-end="url(#ring-r)"/>
<path class="back" d="M354 646Q368 560 354 472" marker-end="url(#ring-r)"/>
<path class="back" d="M242 508Q248 462 263 431" marker-end="url(#ring-r)"/>
<circle class="work" cx="340" cy="390" r="80"/>
<text x="340" y="378" class="h">Work</text>
<text x="340" y="400">edit, test,</text>
<text x="340" y="416">refactor ↻</text>
<rect class="step" x="240" y="28" width="200" height="122" rx="12"/>
<text x="340" y="52" class="h">Take an issue</text>
<text x="340" y="76" class="m">vcs issue view 14</text>
<text x="340" y="96" class="m">vcs issue edit 14</text>
<text x="340" y="116" class="m">vcs board move 3 Doing 14</text>
<text x="340" y="136" class="m">vcs git branch create</text>
<rect class="step" x="440" y="183" width="200" height="104" rx="12"/>
<text x="540" y="207" class="h">Commit</text>
<text x="540" y="231" class="m">vcs git add .</text>
<text x="540" y="251" class="m">vcs git commit</text>
<rect class="time" x="450" y="257" width="180" height="19" rx="4"/>
<text x="540" y="271" class="m">vcs time add 14 45m</text>
<rect class="step" x="440" y="495" width="200" height="104" rx="12"/>
<text x="540" y="519" class="h">Open the PR</text>
<text x="540" y="543" class="m">vcs git push</text>
<text x="540" y="563" class="m">vcs pr create --draft</text>
<text x="540" y="583" class="m">vcs attach 13 shot.png</text>
<rect class="step" x="240" y="648" width="200" height="122" rx="12"/>
<text x="340" y="672" class="h">Checks</text>
<text x="340" y="696" class="m">vcs pr watch 13</text>
<text x="340" y="716" class="m">vcs ci failed 13</text>
<text x="340" y="736" class="m">vcs ci log 902</text>
<text x="340" y="756" class="m">vcs ci rerun 77</text>
<rect class="step" x="40" y="495" width="200" height="104" rx="12"/>
<text x="140" y="519" class="h">Review</text>
<text x="140" y="543" class="m">vcs pr feedback list</text>
<text x="140" y="563" class="m">vcs comment reply 88</text>
<text x="140" y="583" class="m">vcs pr ready 13</text>
<rect class="step" x="40" y="183" width="200" height="104" rx="12"/>
<text x="140" y="207" class="h">Finish</text>
<text x="140" y="231" class="m">vcs pr merge 13</text>
<rect class="time" x="50" y="237" width="180" height="19" rx="4"/>
<text x="140" y="251" class="m">vcs time total 14</text>
<text x="140" y="271" class="m">vcs issue create</text>
<text x="340" y="804">Now and then</text>
<rect class="side" x="40" y="818" width="190" height="104" rx="12"/>
<text x="135" y="842" class="h">Ship</text>
<text x="135" y="866" class="m">vcs ci dispatch</text>
<text x="135" y="886" class="m">vcs ci artifacts</text>
<text x="135" y="906" class="m">vcs package upload</text>
<rect class="side" x="245" y="818" width="190" height="104" rx="12"/>
<text x="340" y="842" class="h">Plan</text>
<text x="340" y="866" class="m">vcs label create</text>
<text x="340" y="886" class="m">vcs milestone create</text>
<text x="340" y="906" class="m">vcs board view</text>
<rect class="side" x="450" y="818" width="190" height="104" rx="12"/>
<text x="545" y="842" class="h">Set up</text>
<text x="545" y="866" class="m">vcs secret set</text>
<text x="545" y="886" class="m">vcs protection list</text>
<text x="545" y="906" class="m">vcs doctor</text>
<rect class="time" x="210" y="936" width="14" height="14" rx="3"/>
<text x="230" y="948" class="l">time tracking</text>
<line class="back" x1="360" y1="943" x2="386" y2="943"/>
<text x="394" y="948" class="l">sends you back to work</text>
</svg>
<figcaption>The work is in the middle. A red arrow sends the agent back to it.</figcaption>
</figure>

Some commands take more arguments than the picture shows. To move a card or to run CI again on Forgejo, first run `vcs session login`.

## What vcs checks

Each commit, push, and text passes checks before it leaves the machine. See [language enforcement](language-enforcement.md).

<figure style="margin:1.5rem 0;overflow-x:auto">
<svg class="gate" viewBox="0 0 680 720" role="img" aria-label="A Claude Code hook refuses raw git and gh commands. Then commit, push and text-sending verbs each pass their own checks. A finding stops the command." style="display:block;width:100%;min-width:600px;max-width:680px;height:auto;margin:0 auto">
<style>.gate text{fill:var(--fg);font-size:12px;text-anchor:middle}.gate .h{font-size:14px;font-weight:600}.gate .m{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}.gate .l{text-anchor:start}.gate rect,.gate circle{stroke-width:1}.gate .work{fill:#7f77dd33;stroke:#7f77dd}.gate .step{fill:#1d9e7522;stroke:#1d9e75}.gate .side{fill:#87878722;stroke:#878787}.gate .time{fill:#ef9f2744;stroke:#ef9f27}.gate .ok{fill:#63992233;stroke:#639922}.gate .bad{fill:#e24b4a22;stroke:#e24b4a}.gate path,.gate line{fill:none;stroke:#878787;stroke-width:1.5}.gate .ring{stroke-width:1;stroke-dasharray:2 5}.gate .back{stroke:#e24b4a}.gate .head{fill:#878787;stroke:none}.gate .headr{fill:#e24b4a;stroke:none}</style>
<defs><marker id="gate-a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="head" d="M0 0L10 5L0 10z"/></marker><marker id="gate-r" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path class="headr" d="M0 0L10 5L0 10z"/></marker></defs>
<rect class="side" x="150" y="20" width="380" height="56" rx="8"/>
<text x="340" y="42" class="h">vcs guard, a Claude Code hook</text>
<text x="340" y="62">refuses raw gh and git commit, push, merge</text>
<path d="M340 76V98H135V118" marker-end="url(#gate-a)"/>
<path d="M340 76V118" marker-end="url(#gate-a)"/>
<path d="M340 98H545V118" marker-end="url(#gate-a)"/>
<path d="M135 198V208" marker-end="url(#gate-a)"/>
<path d="M135 266V286" marker-end="url(#gate-a)"/>
<path d="M135 344V364" marker-end="url(#gate-a)"/>
<path d="M135 422V442" marker-end="url(#gate-a)"/>
<path d="M135 500V522" marker-end="url(#gate-a)"/>
<path d="M340 198V208" marker-end="url(#gate-a)"/>
<path d="M340 266V522" marker-end="url(#gate-a)"/>
<path d="M545 198V208" marker-end="url(#gate-a)"/>
<path d="M545 266V286" marker-end="url(#gate-a)"/>
<path d="M545 344V364" marker-end="url(#gate-a)"/>
<path d="M545 422V522" marker-end="url(#gate-a)"/>
<text x="135" y="136" class="h">vcs git commit</text>
<text x="340" y="136" class="h">vcs git push</text>
<text x="545" y="136" class="h">pr, issue, comment</text>
<rect class="step" x="40" y="142" width="190" height="56" rx="8"/>
<text x="135" y="164" class="h">Guard</text>
<text x="135" y="184">branch, main, no bypass</text>
<rect class="step" x="40" y="210" width="190" height="56" rx="8"/>
<text x="135" y="232" class="h">Message language</text>
<text x="135" y="252">lexi, Vale, no AI credit</text>
<rect class="step" x="40" y="288" width="190" height="56" rx="8"/>
<text x="135" y="310" class="h">Staged Markdown</text>
<text x="135" y="330">Vale, from the index</text>
<rect class="step" x="40" y="366" width="190" height="56" rx="8"/>
<text x="135" y="388" class="h">Project checks</text>
<text x="135" y="408">branch name script and more</text>
<rect class="step" x="40" y="444" width="190" height="56" rx="8"/>
<text x="135" y="466" class="h">Commit hooks</text>
<text x="135" y="486">hk, or the common set</text>
<rect class="step" x="245" y="142" width="190" height="56" rx="8"/>
<text x="340" y="164" class="h">Guard</text>
<text x="340" y="184">no force, no bypass</text>
<rect class="step" x="245" y="210" width="190" height="56" rx="8"/>
<text x="340" y="232" class="h">Pre-push hooks</text>
<text x="340" y="252">hk, or secrets and tests</text>
<rect class="step" x="450" y="142" width="190" height="56" rx="8"/>
<text x="545" y="164" class="h">lexi</text>
<text x="545" y="184">inclusive language, always</text>
<rect class="step" x="450" y="210" width="190" height="56" rx="8"/>
<text x="545" y="232" class="h">Vale</text>
<text x="545" y="252">when .vale.ini exists</text>
<rect class="step" x="450" y="288" width="190" height="56" rx="8"/>
<text x="545" y="310" class="h">Credit guard</text>
<text x="545" y="330">no AI credit line</text>
<rect class="step" x="450" y="366" width="190" height="56" rx="8"/>
<text x="545" y="388" class="h">Verdict</text>
<text x="545" y="408">advisory rules only warn</text>
<rect class="ok" x="40" y="524" width="190" height="56" rx="8"/>
<text x="135" y="546" class="h">Committed</text>
<text x="135" y="566">the change is local</text>
<rect class="ok" x="245" y="524" width="190" height="56" rx="8"/>
<text x="340" y="546" class="h">Pushed</text>
<text x="340" y="566">next: vcs pr watch</text>
<rect class="ok" x="450" y="524" width="190" height="56" rx="8"/>
<text x="545" y="546" class="h">Sent</text>
<text x="545" y="566">the forge holds the text</text>
<rect class="bad" x="40" y="612" width="600" height="56" rx="8"/>
<text x="340" y="634" class="h">A finding stops the command, and nothing leaves</text>
<text x="340" y="654">exit 65: words or a declared step. exit 1: another check. exit 64: a refused flag.</text>
<text x="340" y="700">↻ read the finding, fix it, and run the command again</text>
</svg>
<figcaption>Each path has its own checks. One finding stops the command.</figcaption>
</figure>
