---
name: release
description: Release a new version of gostwriter. PR-first flow — code and the version bump land on main via a green, merged pull request BEFORE any tag is pushed or artifact published. Supports full (image + chart) and chart-only releases. Run in foreground (run_in_background: false) so step progress is visible in real time.
allowedTools:
  - Read
  - Edit
  - Bash(git *)
  - Bash(gh *)
  - Bash(helm *)
  - Bash(make *)
  - Bash(go *)
  - Bash(grep *)
  - Bash(timeout *)
  - Bash(sleep *)
  - Bash(for *)
  - Bash(seq *)
---

## Release process for gostwriter

Execute the steps in order. Do not skip steps. Report one status line after each
step: `[Step N/6] ✓ <what was done>` (or `[Step N/6] ✗ <reason>` on failure).

> **Core principle — commit, push, and go green FIRST.** If there are any
> uncommitted or unpushed code/chart changes, they must land on `main` via a
> **pull request whose CI is green and which has been merged** BEFORE any tag is
> pushed or any artifact is published. Never tag or publish from a dirty or
> unmerged working tree. The version bump is part of that PR so CI validates the
> bumped chart. If the working tree is already clean and everything is on `main`,
> skip the PR flow (Step 3) and go straight to publishing (Step 4).

### Repo specifics (read before starting)

- **Single chart** at `charts/gostwriter/`, single image `ghcr.io/jo-hoe/gostwriter`.
  No operator, no CRDs, no ui image — do not look for them.
- **Two independent release workflows** (this is the central fact of this repo):
  - **`Release Charts`** (`.github/workflows/chart-release.yml`) runs
    `chart-releaser` on a **push to `main` filtered by `paths:
    charts/gostwriter/Chart.yaml`**. It creates a GitHub release for the chart
    and publishes `index.yaml` to the GitHub Pages site
    `https://jo-hoe.github.io/gostwriter`. **Its trigger is the Chart.yaml bump
    landing on `main` — i.e. the PR merge, not a tag.**
  - **`Release Image`** (`.github/workflows/image-release.yml`) is triggered only
    by a **tag matching `v[0-9]+.[0-9]+.[0-9]+`**. It uses
    `docker/metadata-action` with `type=semver,pattern={{version}}`, so **the
    published image tags strip the leading `v`**: tag `v<X.Y.Z>` → image tags
    `<X.Y.Z>` and `<X.Y>`. Never refer to the image as `:v<version>`. Its final
    step also creates the GitHub Release for the `v<X.Y.Z>` tag.
- **The two workflows are not ordered** — there is no `needs:` between them. The
  chart pins the image to `appVersion`
  (`charts/gostwriter/templates/deployment.yaml:40` →
  `{{ default .Chart.AppVersion .Values.image.tag }}`), so for a **full** release
  the chart can briefly reference an image tag that the image build has not
  finished pushing yet. This is an accepted, bounded race (see Step 4): merge the
  PR, then **immediately** push the tag so the image build starts right behind
  the chart-releaser run; the image appears minutes later and the reference
  self-heals.
- **Auto-merge is DISABLED** on this repo (`allow_auto_merge: false`). Do **not**
  use `gh pr merge --auto`. The flow is: wait for green checks, then merge
  explicitly. Squash merges are allowed.
- **`lint` and `test`** run on every push to `main` and on PRs. `test` runs on
  ubuntu **and** windows (matrix), so a PR has three required check runs: `lint`,
  `test (1.26.x, ubuntu-latest)`, `test (1.26.x, windows-latest)`.

### Polling rules (apply to EVERY `gh` wait — never let a step hang)

A single bad poll loop can hang a release for minutes. Obey these everywhere you
wait on CI:

- **Never use the jq `//` default operator in `-q`** (e.g. `.conclusion //
  "pending"`). Under Git-Bash the `//` is rewritten by MSYS path conversion and
  the whole expression breaks, so every poll returns a parse error and the loop
  sleeps its full ceiling. Query `status` and `conclusion` as **separate**
  `--json` fields and default in the shell with `${var:-pending}`.
- **Wrap every `gh` call in `timeout 25 gh ...`** so one hung network call can't
  stall the loop.
- **Hard iteration cap** — at most 12 iterations, 30s apart (~6 min ceiling).
  Always `break`/`exit` at the cap; never loop unbounded.
- **Run long waits as a background task** (`run_in_background: true`) so the turn
  is never blocked for minutes. Read the task's output file to collect the
  result, or react to its completion notification. Do not foreground-poll for
  more than one quick status check.
- Treat an empty/`null` conclusion as `pending`, never as an error.

Reusable status snippet (status + conclusion as separate fields, no `//`):
```bash
S=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json status -q .status 2>/dev/null)
C=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json conclusion -q .conclusion 2>/dev/null)
echo "run: ${S:-?}/${C:-pending}"
```

### Step 1 — Classify release and determine version

Report: `[Step 1/6] Determining version and release type...`

```bash
grep -E '^version:|^appVersion:' charts/gostwriter/Chart.yaml
git tag --sort=-v:refname | head -3
LAST=$(git tag --sort=-v:refname | head -1)
git diff "$LAST"..HEAD --name-only -- charts/gostwriter/ internal/ cmd/ go.mod go.sum Dockerfile
git log "$LAST"..HEAD --oneline
git status --short   # also inspect the uncommitted working tree
```

Classify the release type from the changed file list **and** the working tree:
- **No release** — only `.claude/`, docs (`*.md` outside charts), or CI files
  changed. No version bump. If there are uncommitted non-release changes, still
  land them via the Step 3 PR (no bump in that PR), then stop. If the tree is
  clean, report no release needed and stop.
- **Full** — any file under `internal/`, `cmd/`, `go.mod`, `go.sum`, or
  `Dockerfile` changed → bump both `version` and `appVersion`, and (in Step 4)
  push a semver tag so a new image is built.
- **Chart-only** — only files under `charts/gostwriter/` changed → bump `version`
  only, keep `appVersion`, and do **not** push a tag (the chart publishes on the
  Chart.yaml merge).

Determine the semver increment from the commit log. Note commits here are
gitmoji-prefixed (e.g. `:arrow_up: bump…`, `:sparkles: add…`):
- Any commit with `BREAKING CHANGE` in the message → **major**
- Any commit that adds a feature — `feat:` or `:sparkles:` (and no breaking
  change) → **minor**
- Everything else (`fix:`, `:bug:`, `chore:`, refactors, dependency bumps) →
  **patch**

Confirm the target version with the user if it is not obvious from the changes.

Report: `[Step 1/6] ✓ Release type: <full|chart-only>, new version: <new>, appVersion: <app>`

### Step 2 — Regenerate Helm docs and bump Chart.yaml

Report: `[Step 2/6] Regenerating helm docs and bumping Chart.yaml...`

**Regenerate the chart README first** (Docker must be running). The README is
helm-docs-generated (version/appVersion badges) and must be refreshed so it does
not drift from `Chart.yaml`:
```bash
make generate-helm-docs   # Makefile:43 — runs jnorwood/helm-docs via Docker
```
This updates `charts/gostwriter/README.md`.

Then edit `charts/gostwriter/Chart.yaml`:
- **Full:** set both `version` and `appVersion` to `<new-version>`.
- **Chart-only:** set only `version`; leave `appVersion` unchanged.

Re-run `make generate-helm-docs` after editing `Chart.yaml` so the README badges
reflect the new version, or edit the badges by hand if Docker is unavailable —
the README version must match `Chart.yaml`.

> The bump is committed **inside the PR** (Step 3), not on `main` directly, so CI
> validates the bumped chart before it can trigger `Release Charts`.

Report: `[Step 2/6] ✓ Helm docs regenerated, Chart.yaml bumped to <new-version>`

### Step 3 — Open a PR, wait for green CI, and merge (explicit)

Report: `[Step 3/6] Opening release PR...`

> This is the gate: code and the bump land on `main` only through a green, merged
> PR. Tagging/publishing (Steps 4–5) happen only AFTER the merge.

**3.1 — Branch** off the latest `main`:
```bash
git fetch origin
git switch -c release/v<new-version> origin/main   # or reuse an existing feature branch
```

**3.2 — Commit** the release changes (code AND the Step 2 bump + regenerated
README) on the branch. Inspect `git diff --cached` and `git log --oneline -5` to
write an accurate message. One combined commit or a code commit plus a
`:arrow_up: bump chart and appVersion to <new-version>` commit are both fine
since the PR merges as a unit. Match the repo's gitmoji commit style, and follow
the user's global rule of **no emojis in the message body text** (the gitmoji
`:code:` prefixes are the repo convention and are fine).

**3.3 — Push and open the PR:**
```bash
git push -u origin release/v<new-version>
timeout 25 gh pr create --repo jo-hoe/gostwriter --base main --fill \
  --title "release: v<new-version>" \
  --body "Release v<new-version>. <one-line summary of what changed.>"
PR=$(timeout 25 gh pr view --repo jo-hoe/gostwriter --json number -q .number)
echo "PR=#$PR"
```

**3.4 — Wait for green CI, then merge explicitly.** Auto-merge is OFF, so do NOT
use `--auto`. Background-poll the three required checks (`lint`, `test` ubuntu,
`test` windows), then merge. Run the wait as a **background task** (polling
rules):
```bash
for i in $(seq 1 12); do
  STATE=$(timeout 25 gh pr view "$PR" --repo jo-hoe/gostwriter --json state -q .state 2>/dev/null)
  CHECKS=$(timeout 25 gh pr view "$PR" --repo jo-hoe/gostwriter --json statusCheckRollup -q '[.statusCheckRollup[].conclusion] | join(",")' 2>/dev/null)
  echo "[Step 3/6] Poll $i/12 — PR state: ${STATE:-?}, checks: ${CHECKS:-pending}"
  if echo "$CHECKS" | grep -qiE 'failure|cancelled|timed_out'; then
    echo "[Step 3/6] ✗ PR checks failed: $CHECKS"
    timeout 25 gh pr checks "$PR" --repo jo-hoe/gostwriter 2>&1 | tail -20
    exit 1
  fi
  # All three required checks green (ignore SKIPPED dependabot auto-merge check).
  GREEN=$(echo "$CHECKS" | grep -o 'SUCCESS' | wc -l)
  [ "$GREEN" -ge 3 ] && { echo "CHECKS_GREEN"; break; }
  [ "$i" -eq 12 ] && { echo "[Step 3/6] ✗ ceiling reached without green checks"; exit 1; }
  sleep 30
done
timeout 25 gh pr merge "$PR" --repo jo-hoe/gostwriter --squash --delete-branch
```
Confirm the merge landed, then sync local `main`:
```bash
STATE=$(timeout 25 gh pr view "$PR" --repo jo-hoe/gostwriter --json state -q .state 2>/dev/null)
echo "PR state after merge: ${STATE:-?}"   # expect MERGED
git switch main && git pull --ff-only origin main
```
If checks fail, report the failing check and stop — do NOT tag or publish.

For a **no-release** classification that only had dirty non-release files: the PR
carries just those files (no bump), merge it green here, then stop — there is
nothing to publish.

Report: `[Step 3/6] ✓ PR #<n> merged to main (CI green)`

### Step 4 — Publish

Report: `[Step 4/6] Publishing...`

The Chart.yaml bump already landed on `main` in Step 3, so **`Release Charts` is
already triggered** for any release that bumped the chart. Branch on type:

- **Chart-only:** do **not** push a tag. The `Release Charts` run is already in
  flight from the merge. Skip to Step 5.

- **Full:** tag the merged `main` HEAD and push the tag **immediately** so the
  image build starts right behind the chart-releaser run (the accepted brief
  race — both run concurrently; the image lands minutes later).
  ```bash
  git switch main && git pull --ff-only origin main
  git tag v<new-version>
  git push origin v<new-version>        # triggers Release Image
  ```
  Background-wait (polling rules) on the `Release Image` run for the
  `v<new-version>` tag ref to reach `completed/success`:
  ```bash
  RUN_ID=$(timeout 25 gh run list --repo jo-hoe/gostwriter --branch v<new-version> \
    --workflow "Release Image" --limit 1 --json databaseId -q '.[0].databaseId')
  for i in $(seq 1 12); do
    S=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json status -q .status 2>/dev/null)
    C=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json conclusion -q .conclusion 2>/dev/null)
    echo "[Step 4/6] Poll $i/12 — Release Image: ${S:-?}/${C:-pending}"
    [ "$S" = "completed" ] && [ "$C" = "success" ] && { echo "IMAGE_OK"; break; }
    if [ "$S" = "completed" ] && [ "$C" != "success" ]; then
      echo "image workflow failed: $C"
      timeout 60 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --log-failed 2>&1 | tail -40
      exit 1
    fi
    [ "$i" -eq 12 ] && { echo "[Step 4/6] ✗ ceiling reached"; exit 1; }
    sleep 30
  done
  ```
  The published image tags strip the `v`: `<new-version>` and
  `<major>.<minor>`. Never report `:v<new-version>`.

Report: `[Step 4/6] ✓ <chart-only: chart publish in flight | full: image v<new> built, tags <new> and <major.minor>>`

### Step 5 — Wait for and confirm the chart publish

Report: `[Step 5/6] Confirming chart publish...`

Background-wait (polling rules) on the `Release Charts` run (triggered by the
Chart.yaml bump on `main` in Step 3) to reach `completed/success`:
```bash
RUN_ID=$(timeout 25 gh run list --repo jo-hoe/gostwriter --branch main \
  --workflow "Release Charts" --limit 1 --json databaseId -q '.[0].databaseId')
for i in $(seq 1 12); do
  S=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json status -q .status 2>/dev/null)
  C=$(timeout 25 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --json conclusion -q .conclusion 2>/dev/null)
  echo "[Step 5/6] Poll $i/12 — Release Charts: ${S:-?}/${C:-pending}"
  [ "$S" = "completed" ] && [ "$C" = "success" ] && { echo "CHART_OK"; break; }
  if [ "$S" = "completed" ] && [ "$C" != "success" ]; then
    echo "chart workflow failed: $C"
    timeout 60 gh run view "$RUN_ID" --repo jo-hoe/gostwriter --log-failed 2>&1 | tail -40
    exit 1
  fi
  [ "$i" -eq 12 ] && { echo "[Step 5/6] ✗ ceiling reached"; exit 1; }
  sleep 30
done
```

Then verify the published chart. This repo publishes charts to **GitHub Pages via
chart-releaser, NOT to an OCI registry** — do NOT use `helm show chart oci://…`;
it returns "not found" for every version here. Confirm it is served from the
gh-pages Helm repo (Pages may lag a little after the run; retry within the cap):
```bash
helm repo add gostwriter https://jo-hoe.github.io/gostwriter 2>/dev/null; helm repo update gostwriter
helm search repo gostwriter/gostwriter --version <new-version>
```
For a **full** release, the image workflow also created a GitHub Release for the
tag, so confirm it:
```bash
timeout 25 gh release view v<new-version> --repo jo-hoe/gostwriter
```
For a **chart-only** release there is no new image GitHub Release — rely on the
gh-pages index search above (and, if present, the chart-releaser release
`gostwriter-<new-version>`).

If chart verification fails, report the error and stop.

Report: `[Step 5/6] ✓ Chart <new-version> published to gh-pages`

### Step 6 — Final report and cleanup

Report: `[Step 6/6] Verifying and cleaning up...`

Confirm and summarize:
- PR: `#<n>` merged to `main` with green CI.
- Chart: gh-pages index lists `gostwriter-<new-version>` at
  `https://jo-hoe.github.io/gostwriter`.
- Image: `ghcr.io/jo-hoe/gostwriter:<new-version>` and `:<major>.<minor>` for a
  full release, or `unchanged at <current-app-version>` for chart-only.

Clean up the release branch. `--delete-branch` at merge removed the remote copy;
the squash-merged local branch will look "not fully merged", so force-delete it
if it is still around:
```bash
git branch -D release/v<new-version> 2>/dev/null || true
git push origin --delete release/v<new-version> 2>/dev/null || true   # only if it lingers
```

Report: `[Step 6/6] ✓ Release v<new-version> complete`
