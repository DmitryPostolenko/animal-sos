# ExecPlan: English project language and Git history cleanup

Status: Active
Created: 2026-11-06 / Agent
Owner request: use English as the primary project language, translate existing
project content and remove Russian-language content from Git branch history.

## Purpose / Big Picture

Make the specification, technical documentation, repository instructions and PR
metadata consistently English. Replace the short bootstrap branch history with
an English-only baseline while preserving the unfinished map feature.

## Non-Goals / Out of Scope

Do not change product requirements, IDs, thresholds or verified behavior.
Bulgarian app resources remain an intentional localization required by the
specification. Do not translate generated caches, operating-system UI or secrets.
Do not delete/recreate the GitHub repository or claim to purge GitHub's retained
closed-PR diffs, pull refs or cached objects.

## Progress

- [x] (2026-11-06) Saved the unfinished map implementation on feat/manual-location-map.
- [x] (2026-11-06) Assigned non-overlapping specification/documentation translations.
- [x] (2026-11-06) Assembled all 21 sections; checked anchors, identifiers, numeric limits, examples and sources. An independent semantic review identified and corrected modality and privacy wording.
- [x] (2026-11-06) Translated all three existing PR descriptions; titles and repository About were already English.
- [ ] Review and merge the translation PR.
- [ ] Create a fresh English baseline and rebase the preserved feature checkpoint.
- [ ] Publish rewritten branch refs with explicit leases; remove superseded branches.
- [ ] Verify reachable Git content, remove obsolete local reflogs/objects, and resume ASOS-003.

## Surprises & Discoveries

The repository has only the initial bootstrap, environment and foundation
history. There are no external contributors' changes identified so far.
GitHub may retain old closed-PR diffs/pull refs after branch history is replaced;
branch-history cleanup cannot be represented as a purge of those server objects.

## Decision Log

- Decision: preserve the complete specification through faithful translation.
  Rationale: English is the new project language; translation is not product redesign.
  Date/Author: 2026-11-06 / Owner instruction and Agent.
- Decision: preserve the map checkpoint as a separate commit rebased onto the
  English baseline, and keep its native validation gates open.
  Rationale: the new instruction steers ongoing work rather than discarding it.
  Date/Author: 2026-11-06 / Agent.
- Decision: replace the short completed bootstrap history with a fresh baseline.
  Rationale: the owner explicitly requested removal of Russian from history;
  a new translation commit alone would leave Russian in its ancestors.
  Date/Author: 2026-11-06 / Agent.
- Decision: perform one authorized branch-history rewrite after the translation
  PR passes review; preserve the normal branch/PR workflow afterwards.
  Rationale: this owner instruction overrides the ordinary no-force-push rule
  solely for this cleanup. Use expected-SHA leases and inspect every ref.
  Date/Author: 2026-11-06 / Owner instruction and Agent.

## Outcomes & Retrospective

In progress. No history rewrite or remote branch deletion has occurred yet.
The map checkpoint remains local and recoverable until the new refs are verified.

## Context and Orientation

Base foundation main: 0a158a1d0e288f870910c3a9ae13b64cc7db5b67.
Preserved map checkpoint: 8e1d456b2bd34119742917182b0dc716cb6ff508.
Translation branch: chore/english-project-history.
The original specification is temporarily available at ignored
.local/english/spec-source.md for comparison. Translation agents own separate
temporary parts or technical-document paths; root owns assembly, review and Git.

## Architecture

No runtime architecture change. English is the default for docs, comments,
commit messages and PR metadata. Locale resources retain their declared language.
All normative identifiers and executable contracts remain unchanged.

## Plan of Work

Translate the specification in two complete segments and technical docs in parallel.
Check sections, normative IDs, references, numeric requirements and representative
high-risk passages. Preserve historical evidence as historical, not current claims.
Use a separate PR for this plan. After merge, create a parentless commit from its
reviewed tree, rebase only the map checkpoint onto that root, and verify patch
equivalence. Rewrite main using its exact expected remote SHA, then remove only
superseded branches created during this bootstrap and prune obsolete local refs.

## Concrete Steps

Use git status, git branch and git ls-remote before each branch mutation.
Translation checks use the temporary original and English files, plus git diff
--check and local Markdown link checks. Review this PR under exec-plan-to-merge.
Create the new root with git commit-tree on the reviewed tree (no parent).
Use git rebase --onto NEW_ROOT OLD_FOUNDATION feat/manual-location-map.
Compare the old/new feature patches and runtime file hashes before publishing.
Use git push --force-with-lease=refs/heads/main:EXPECTED_SHA for the requested
history replacement. Refresh remote heads before deleting superseded branches.
Expire obsolete local reflogs and prune unreachable objects only after successful
verification of the new root and preserved feature.

## Validation and Acceptance

All tracked project documentation and normative specification prose are English.
The source/translation preserve section anchors, INV/FR/AC identifiers, API paths,
enum values, numeric limits and source links; unresolved translation ambiguities
must be resolved before the history rewrite.
Existing successful builds apply to unchanged runtime files; do not rebuild a
documentation-only translation. Review current commit and repository links.
Reachable local/remote branch histories contain no Russian project prose;
Bulgarian localization is excluded from this language check by path, not confused
with Russian simply because both use Cyrillic.
The map diff remains equivalent and its incomplete native gates remain explicit.
GitHub closed-PR retention is reported as a platform limit.

## Risks and Mitigations

History rewriting changes commit IDs. Keep the current working tree clean,
retain the feature checkpoint until patch equivalence is proven, and use leases
to avoid overwriting unexpected remote changes. Do not delete the repository.
Do not silently strengthen defaults into requirements or weaken privacy,
payment, concurrency or release gates during translation.

## Idempotence and Recovery

Prepare and inspect all trees/refs before publishing. Stop if a remote head moved.
Retain old local refs until rewritten refs and the feature patch are verified.
Only then remove obsolete refs/reflogs. Do not leave a Russian backup branch in
the final reachable history. Remove temporary translation source files after the
comparison is no longer needed.

## Interfaces and Dependencies

Git and the existing GitHub CLI/connector; no new runtime dependency or service.
The owner's explicit history-cleanup request authorizes this one-time rewrite.
Normal PR and delayed-review gates remain unchanged for subsequent feature work.

## Artifacts and Notes

Final evidence belongs in docs/test-evidence/english-project-history.md.
Record old/new ref mapping and validation boundaries without embedding Russian
source content. PR metadata is translated separately from immutable old PR diffs.
