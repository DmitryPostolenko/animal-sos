# ExecPlan: private repository and project foundation

Status: Completed
Created: 2026-11-06 / Agent
Scope: repository bootstrap, documentation and GitHub delivery; partial preparation for ASOS-001.

## Purpose / Big Picture

Give the owner a private GitHub repository with the original specification, an
implementation breakdown and rules that let development start without recovering
the chat history. Store the documents in Git, link them correctly and adapt them
to the Animal SOS stack.

## Non-Goals / Out of Scope

No KMP, backend or admin implementation; no version selection without a spike;
no paid resources, production deployment, real SOS reports or pushes. Leave
PrioPick and global skills alone. The full ASOS-001 environment inventory remains.

## Progress

- [x] (2026-11-06) Read the specification, current plan, donor workflow and global exec-plan-to-merge.
- [x] (2026-11-06) Verified the GitHub account DmitryPostolenko.
- [x] (2026-11-06) Created the private remote with a README and the chore/project-foundation branch.
- [x] (2026-11-06) Prepared documents; checked links, 36 ASOS IDs, the DAG, AC-01–36 and credential patterns.
- [x] (2026-11-06) Pushed commit 0901d906b35157b425a91da489effd32e2eadcf9; local and remote SHAs matched, visibility PRIVATE.
- [x] (2026-11-06) Updated evidence, completed the local documentation scope and moved the plan to completed.

PR delivery and review follow the selected skill after the local scope is done
and are recorded in the PR and final report. Its gates still apply.

## Surprises & Discoveries

The restricted environment reported an invalid token. A GitHub CLI check
outside the sandbox confirmed working authorization through the keyring, so
reauthentication was unnecessary. The GitHub connector did not offer repository
creation; gh was used. PrioPick has a different product, SQLDelight and a
mobile-only architecture, so its documents provided structure for the Animal SOS
documents rather than product requirements.

## Decision Log

- Decision: create a private repository through GitHub CLI with an initial README
  and deliver the remaining files through a separate branch and PR.
  Rationale: carry out the explicit request while preserving the ban on direct pushes to main.
  Date/Author: 2026-11-06 / Agent.
- Decision: keep the specification in the root, the shared backlog in
  docs/implementation-plan.md and short ExecPlans in docs/plans.
  Rationale: one source of product requirements and resumable tasks.
  Date/Author: 2026-11-06 / Agent.
- Decision: do not copy local environment scripts, SDK versions or model settings.
  Rationale: the Animal SOS toolchain had yet to be checked.
  Date/Author: 2026-11-06 / Agent.

## Outcomes & Retrospective

The private repository was created. The specification, plan and adapted
documents were pushed to the feature branch. Structural and Git whitespace
checks passed. Self-review of the then-current head
0901d906b35157b425a91da489effd32e2eadcf9 found no actionable defects.
Moving the plan to completed reflects the local scope. The selected skill
checks PR delivery separately at its current head before merge.
No product builds or provider, device or store evidence were produced.

## Context and Orientation

Initially, only Animal_SOS_MVP_TZ.md and docs/implementation-plan.md existed.
This task added README, AGENTS, .agent/PLANS, routed standards, PR and review
templates, ignore and editor settings, progress and compatibility placeholders.
At bootstrap, API and code names were English and the technical prose was
originally in Russian.

## Architecture

Documentation layer:
Specification → shared backlog → selected ExecPlan → evidence/progress.
AGENTS routes to the standards. The standards describe the selected stack and
boundaries without duplicating the complete DTOs or product specification.
The product runtime architecture did not change and had yet to be implemented.

## Plan of Work

Create the private remote, get the README and create a feature branch. Adapt
the PrioPick standards routing and replace its product, storage and backend
assumptions. Clarify the historical status of the shared plan. Check links,
ASOS/AC coverage and the diff. Commit and push, then run the selected PR workflow.

## Concrete Steps

Working directory: the Animal SOS root.

Already run:

- gh repo create DmitryPostolenko/animal-sos --private --add-readme
  with a project description;
- gh repo view DmitryPostolenko/animal-sos --json nameWithOwner,url,visibility,defaultBranchRef;
- git init -b main;
- git remote add origin git@github.com:DmitryPostolenko/animal-sos.git;
- git fetch origin main;
- git switch -c chore/project-foundation --no-track origin/main.

Also run: git diff --check; git diff --cached --check; explicit git add by scope;
git commit; git push -u origin chore/project-foundation; git ls-remote --heads
origin chore/project-foundation. Pass the PR body as a structured tool argument
or use --body-file with gh.

## Validation and Acceptance

- Repository DmitryPostolenko/animal-sos has PRIVATE visibility.
- The remote feature branch matches the local commit after push.
- 36 unique ASOS IDs, no cycles in the DAG and traceability for AC-01–36.
- Local Markdown links point to existing documents.
- No secrets, runtime implementation, donor code or donor product assumptions.
- git diff --check and the staged check pass.
- Self-review at the current head and the skill's review gates still apply.
- CI is absent and is not reported as passing.

## Risks and Mitigations

The main risk is documentation drift. The source specification was preserved and
the actual state distinguished from the target structure. The repository was
created as private and credentials were not carried over. This PR does not
establish SDK compatibility or release acceptance.

## Idempotence and Recovery

Before rerunning, check the current branch, files and remote. Do not reinitialize
the repository or create a duplicate. Correct documents in a separate commit;
do not force-push or delete the remote as part of this bootstrap. .DS_Store
remains a local ignored file.

## Interfaces and Dependencies

Git, GitHub CLI and existing authorization; available exec-plan-to-merge skill.
No new runtime dependencies. Specification INV/FR/AC are unchanged.

## Artifacts and Notes

Remote: https://github.com/DmitryPostolenko/animal-sos
Branch: chore/project-foundation
Structural validation: PASS (ASOS IDs, dependency DAG, AC mapping, local Markdown file links, credential-pattern scan).
Original specification SHA256 at bootstrap (historical, before English translation): 18cfe5a22bc21ef7a7fd1d0fe0e20e87835d242ce2c80c4eac8ebc7f821cbdaf.
The original specification contained 13 intentional Markdown hard-break lines;
.gitattributes exempted only this source file from blank-at-EOL checks without
rewriting its bytes.
Git whitespace checks: PASS.
Initial pushed commit (historical, before the English history cleanup): 0901d906b35157b425a91da489effd32e2eadcf9; remote branch SHA matched.
Visibility rechecked after push: PRIVATE.
Self-review on that head: no actionable findings.
Product builds/device/provider checks: NOT RUN. GitHub Actions: not configured.
Final PR delivery and latest-head self-review are recorded in the PR and final report.
