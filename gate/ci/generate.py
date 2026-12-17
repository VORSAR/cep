"""The GitHub Actions workflow, generated from the registry.

    gate/run.py generate-ci        (make ci-workflow)

One job per registry `job` at T4, each running that job's rows with the same runner as `make strict-gate`; then one
`strict-gate` job that always runs and judges every job's records against the registry (gate/runner/summarize.py).
That job is the one required check. The `ci-fresh` row fails when the tracked file differs from this output, so the
workflow can never drift from the registry. Only the four actions the owner approved are used, each pinned by full
commit SHA.

Beside the gate, the weekly canary: the same T4 jobs run on a candidate tools.json of each pin's
newest patch release, then a summary that sorts the reds into pins to update and breaks. It is a report, never a
required check, and restores caches without saving them.
"""

import os
from collections.abc import Sequence

from gate.runner import registry
from gate.runner.registry import Row

REPO = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
REGISTRY = "gate/registry.json"
WORKFLOW = ".github/workflows/gate.yml"
GATE_WORKFLOW_TIER = "T4"
# Each tier with rows of its own gets a workflow: the gate on pull requests and main, nightly on a schedule
# (rows marked nightly never run on a pull request).
WORKFLOWS = {"T4": WORKFLOW, "nightly": ".github/workflows/nightly.yml"}
# The weekly canary, rendered beside the gate's workflow from the same T4 jobs.
CANARY = ".github/workflows/canary.yml"
CANARY_CRON = "0 6 * * 1"  # Mondays, 06:00 UTC
# The candidate job's directory and artifact: feeds.json, tools.json, upgrades.json, or error.txt.
CANDIDATE_JOB = "candidate"

# name: (repository, full commit SHA, the release it is). Licences: all MIT.
ACTIONS = {
    "checkout": ("actions/checkout", "3d3c42e5aac5ba805825da76410c181273ba90b1", "v7.0.1"),
    "cache": ("actions/cache", "55cc8345863c7cc4c66a329aec7e433d2d1c52a9", "v6.1.0"),
    "upload": ("actions/upload-artifact", "cf430e030ddbb5b0abf93d22962f4752f3646cd9", "v7.0.2"),
    "download": ("actions/download-artifact", "9000827ccba6bdab643e8b6fd33ac0654aef8333", "v8.0.2"),
}
RUN_ID = "${{ github.run_id }}-${{ github.run_attempt }}"
HOSTED_MACOS = "macos-latest"
# GitHub's macOS machines are short at times, and a job none takes within 15 minutes is cancelled, which is red. So a
# macOS job runs on the project's own machine while the repository variable names its label, which it does only while
# that machine's runners are up. The repository is public: a pull request from a fork is anyone's code, and always gets
# GitHub's machine.
OWN_OR_HOSTED_MACOS = (
    "${{ (github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository)"
    f" && vars.CEP_MACOS_RUNNER || '{HOSTED_MACOS}' }}}}"
)
# A job's runner when it is not ubuntu-latest, by (tier, job): the determinism proof's second OS at T4 (macOS) and
# the test job at the nightly tier.
# The gate's own test modules run in jobs of their own, which go to macOS at night as the test job does.
RUNNER_OVERRIDES: dict[tuple[str, str], str] = {
    ("T4", "determinism-macos"): OWN_OR_HOSTED_MACOS,
    ("nightly", "test"): OWN_OR_HOSTED_MACOS,
    ("nightly", "pytests"): OWN_OR_HOSTED_MACOS,
    ("nightly", "pytests-runner"): OWN_OR_HOSTED_MACOS,
    ("nightly", "pytests-bench"): OWN_OR_HOSTED_MACOS,
}
# The tool cache stays where a developer has it, outside the checkout: inside it, the project's go.mod would sit
# above every tool and change what go does (seen on the first CI run).
TOOLS_CACHE = "~/.cache/vorsar/cep/tools"


# The project's own machine keeps its tools and Go's caches on disk from one job to the next, and its line to GitHub's
# cache store is slow enough to run a job into its time limit. So there a job leaves the store alone.
AT_GITHUB = "runner.environment == 'github-hosted'"


def runner(tier: str, job: str, *, canary: bool = False) -> str:
    """The canary runs tool versions nobody has reviewed yet, so its macOS jobs stay on GitHub's machines."""
    chosen = RUNNER_OVERRIDES.get((tier, job), "ubuntu-latest")
    return HOSTED_MACOS if canary and chosen == OWN_OR_HOSTED_MACOS else chosen


def _uses(name: str, sub: str = "") -> str:
    """An approved action at its pinned SHA; `sub` names an action inside its repository (actions/cache/restore)."""
    repo, sha, version = ACTIONS[name]
    return f"uses: {repo}{sub}@{sha}  # {version}"


def _cache(restore_only: bool) -> str:
    """The canary restores caches and never saves one (confirm (g)): actions/cache/restore at the pinned SHA."""
    return _uses("cache", "/restore" if restore_only else "")


# Rows that compare against the merge base with main: their job checks out the full history (a shallow checkout has
# no main, so apidiff would pass with nothing compared; lawdelta fails outright; aging's part-level move check is red
# with no merge base, as a nightly dispatched on a branch met). Every other job keeps the one-commit checkout.
NEEDS_HISTORY = frozenset({"aging", "apidiff", "lawdelta"})
# Rows that read the module cache offline: their job downloads every module of both tracked go.mod files at setup
# so a cold cache is never a verdict.
# vulns: the scan loads both modules' builds.
NEEDS_MODULES = frozenset({"deps", "vulns"})
# So does every row that runs the proofs wrapper, whatever its id: the drivers are divided over several rows, and
# the deps driver, which fingerprints the real modules from the cache, may be in any of them.
PROOFS_WRAPPER = "gate/proofs/row.py"
MODULE_DOWNLOAD = "      - run: go mod download all"
# `go mod download all` writes go.sum lines for modules no build needs; no other form measured both leaves go.sum
# unchanged and lets every offline go read run, so the download is followed by restoring both files. The deps row's
# T4 go.sum line proves nothing is left.
GO_SUM_RESTORE = "      - run: git checkout -- go.sum gate/proofs/go.sum"
MODULE_STEPS = [MODULE_DOWNLOAD, MODULE_DOWNLOAD, "        working-directory: gate/proofs", GO_SUM_RESTORE]
# Rows that read the vulnerability database's local copy: their job fetches it at setup. The
# step never fails the job: with no fresh copy the vulns row itself is red, naming why (a failed fetch is a verdict
# of the row, never of setup).
NEEDS_VULNDB = frozenset({"vulns"})
VULNDB_FETCH = ["      - run: make vulndb", "        continue-on-error: true"]
# The module cache's key: both tracked modules, so a change to gate/proofs' requirements is a new key too.
MODULE_FILES = "hashFiles('go.mod', 'go.sum', 'gate/proofs/go.mod', 'gate/proofs/go.sum')"
GO_CACHE_PATHS = ["          path: |", "            ~/.cache/go-build", "            ~/go/pkg/mod"]
NOT_YET_SAVED_ON_MAIN = "        if: github.ref == 'refs/heads/main' && steps.go-cache.outputs.cache-hit != 'true'"


def _needs_modules(row: Row) -> bool:
    return row.id in NEEDS_MODULES or PROOFS_WRAPPER in row.command


def _go_cache_prefix(job: str) -> str:
    """The key of a job's Go build and module cache up to the commit. Each job has its own: under one shared key
    only the first job to finish saved, and the shortest job's cache holds the least of what the long jobs build."""
    return f"go-${{{{ runner.os }}}}-{job}-${{{{ {MODULE_FILES} }}}}-"


def _go_cache_restore(job: str, own: bool) -> list[str]:
    """Every run restores the job's newest cache: this commit's, else the latest one main saved for the job. `own`: the
    job may run on the project's own machine."""
    prefix = _go_cache_prefix(job)
    return [
        f"      - {_uses('cache', '/restore')}",
        *([f"        if: {AT_GITHUB}"] if own else []),
        "        id: go-cache",
        "        with:",
        *GO_CACHE_PATHS,
        f"          key: {prefix}${{{{ github.sha }}}}",
        f"          restore-keys: {prefix}",
    ]


def _go_cache_save(job: str, own: bool) -> list[str]:
    """Only a run on main that got this far saves, so the cache store holds one set of caches per commit of main
    and a pull request's pushes add none; a pull request builds on main's caches and rebuilds what it changed. A
    run that restored this commit's own cache saves nothing: a key is written once, so a second save of it (a
    nightly on a commit the gate already ran, a re-run) could only build the archive and be refused."""
    return [
        f"      - {_uses('cache', '/save')}",
        NOT_YET_SAVED_ON_MAIN + (f" && {AT_GITHUB}" if own else ""),
        "        with:",
        *GO_CACHE_PATHS,
        f"          key: {_go_cache_prefix(job)}${{{{ github.sha }}}}",
    ]


def _candidate_download(continue_on_error: bool = False) -> list[str]:
    return [
        f"      - {_uses('download')}",
        *(["        continue-on-error: true"] if continue_on_error else []),
        "        with:",
        f"          name: {CANDIDATE_JOB}",
        f"          path: {CANDIDATE_JOB}",
    ]


def _setup_steps(
    job: str | None,
    history: bool = False,
    modules: bool = False,
    vulndb: bool = False,
    *,
    restore_only: bool = False,
    swap: bool = False,
    own: bool = False,
) -> list[str]:
    """`job` keys the Go cache; None for a job that runs no row, which builds nothing with go and has no Go cache.
    `restore_only`: the tool cache is restored and not saved. `swap`: the canary's T4 job puts the candidate
    tools.json in place before anything reads tools.json. `own`: the job may run on the project's own machine, which
    leaves GitHub's cache store alone."""
    return [
        f"      - {_uses('checkout')}",
        "        with:",
        "          persist-credentials: false",
        *(["          fetch-depth: 0"] if history else []),
        *([*_candidate_download(), f"      - run: cp {CANDIDATE_JOB}/tools.json tools.json"] if swap else []),
        f"      - {_cache(restore_only)}",
        *([f"        if: {AT_GITHUB}"] if own else []),
        "        with:",
        f"          path: {TOOLS_CACHE}",
        "          key: tools-${{ runner.os }}-${{ hashFiles('tools.json') }}",
        *(_go_cache_restore(job, own) if job else []),
        "      - run: make setup tools",
        *(MODULE_STEPS if modules else []),
        *(VULNDB_FETCH if vulndb else []),
    ]


def _job(
    job: str,
    timeout_min: int,
    tier: str,
    history: bool = False,
    modules: bool = False,
    vulndb: bool = False,
    canary: bool = False,
) -> list[str]:
    run_dir = f".gate/ci/{job}"
    runs_on = runner(tier, job, canary=canary)
    own = runs_on == OWN_OR_HOSTED_MACOS
    return [
        f"  {job}:",
        f"    runs-on: {runs_on}",
        f"    timeout-minutes: {timeout_min}",
        *([f"    needs: {CANDIDATE_JOB}"] if canary else []),
        "    steps:",
        *_setup_steps(job, history, modules, vulndb, restore_only=canary, swap=canary, own=own),
        f"      - run: python3 -I -B gate/bootstrap.py exec -- --tier {tier} --job {job} "
        f"--run-id {RUN_ID} --commit ${{{{ github.sha }}}} --run-dir {run_dir}",
        *([] if canary else _go_cache_save(job, own)),
        f"      - {_uses('upload')}",
        "        if: always()",
        "        with:",
        f"          name: records-{job}-${{{{ github.run_attempt }}}}",
        f"          path: {run_dir}/",
        "          if-no-files-found: ignore",
    ]


def _downloads(jobs: Sequence[str]) -> list[str]:
    """One download per job, by name, into its own records-<job>-<attempt>/ directory: summarize's layout whatever the
    job count. A pattern download extracts a single match straight into its path (seen on the nightly's first run).
    A job that uploaded nothing leaves no directory, and its rows read missing."""
    steps = []
    for job in jobs:
        name = f"records-{job}-${{{{ github.run_attempt }}}}"
        steps += [
            f"      - {_uses('download')}",
            "        continue-on-error: true",
            "        with:",
            f"          name: {name}",
            f"          path: .gate/artifacts/{name}",
        ]
    return steps


def _strict_gate(jobs: Sequence[str], tier: str) -> list[str]:
    return [
        "  strict-gate:",
        "    runs-on: ubuntu-latest",
        "    timeout-minutes: 15",
        f"    needs: [{', '.join(jobs)}]",
        "    if: always()",
        "    steps:",
        *_setup_steps(None),
        *_downloads(jobs),
        "      - if: always()",
        f"        run: python3 -I -B gate/bootstrap.py exec -- summarize --registry {REGISTRY} --tier {tier} "
        f"--artifacts .gate/artifacts --run-id {RUN_ID} --commit ${{{{ github.sha }}}} "
        '--attempt ${{ github.run_attempt }} --image "$ImageOS $ImageVersion"',
    ]


def render(rows: Sequence[Row], tier: str = GATE_WORKFLOW_TIER) -> str:
    """The workflow's exact bytes for the registry rows at one tier."""
    chosen = registry.select(list(rows), tier, None)
    jobs = list(dict.fromkeys(r.job for r in chosen))
    nightly = tier == "nightly"
    lines = [
        f"# Generated from {REGISTRY} by make ci-workflow. Do not edit: the ci-fresh row checks it.",
        f"name: {'nightly' if nightly else 'gate'}",
        "on:",
        *(
            ["  schedule:", "    - cron: '0 3 * * *'", "  workflow_dispatch:"]
            if nightly
            else ["  pull_request:", "  push:", "    branches: [main]"]
        ),
        "permissions:",
        "  contents: read",
        "concurrency:",
        *(
            ["  group: nightly-${{ github.ref }}", "  cancel-in-progress: false"]
            if nightly
            else ["  group: gate-${{ github.ref }}", "  cancel-in-progress: ${{ github.event_name == 'pull_request' }}"]
        ),
        "env:",
        "  CGO_ENABLED: '0'",
        "jobs:",
    ]
    lines += _jobs(chosen, tier)
    lines += _strict_gate(jobs, tier)
    return "\n".join(lines) + "\n"


def _jobs(chosen: Sequence[Row], tier: str, canary: bool = False) -> list[str]:
    lines: list[str] = []
    for job in dict.fromkeys(r.job for r in chosen):
        job_rows = [r for r in chosen if r.job == job]
        # A job's cap: its rows' watchdogs summed, plus a margin for setup (ADR-0015 §1.2: + 20%, at least 60 s).
        seconds = sum(r.timeout_s for r in job_rows)
        history = any(r.id in NEEDS_HISTORY for r in job_rows)
        modules = any(_needs_modules(r) for r in job_rows)
        vulndb = any(r.id in NEEDS_VULNDB for r in job_rows)
        timeout_min = max(10, -(-(seconds * 6 // 5 + 60) // 60) + 10)
        lines += _job(job, timeout_min, tier, history, modules, vulndb, canary)
    return lines


def _exec(command: str) -> str:
    return f"python3 -I -B gate/bootstrap.py exec -- {command}"


def _candidate_job() -> list[str]:
    """Reads the feeds with the read-only token, then builds the candidate with none, on Linux:
    python-build-standalone's Linux archives hold names that differ only by case. Its directory uploads
    whatever happened, error.txt included."""
    return [
        f"  {CANDIDATE_JOB}:",
        "    runs-on: ubuntu-latest",
        "    timeout-minutes: 30",
        "    steps:",
        *_setup_steps(None, restore_only=True),
        "      - name: feeds",
        "        env:",
        "          GITHUB_TOKEN: ${{ github.token }}",
        f"        run: {_exec(f'canary-feeds --out {CANDIDATE_JOB}/feeds.json')}",
        "      - name: build",
        f"        run: {_exec(f'canary-candidate --feeds {CANDIDATE_JOB}/feeds.json --out {CANDIDATE_JOB}/')}",
        f"      - {_uses('upload')}",
        "        if: always()",
        "        with:",
        f"          name: {CANDIDATE_JOB}",
        f"          path: {CANDIDATE_JOB}/",
        "          if-no-files-found: ignore",
        "          overwrite: true",
    ]


def _canary_summary(jobs: Sequence[str]) -> list[str]:
    """Always runs, after every job, and reads each job's result from toJSON(needs)."""
    command = (
        f"canary-summary --artifacts .gate/artifacts --{CANDIDATE_JOB} {CANDIDATE_JOB} "
        f"--attempt ${{{{ github.run_attempt }}}} "
        '--summary "$GITHUB_STEP_SUMMARY"'
    )
    return [
        "  summary:",
        "    runs-on: ubuntu-latest",
        "    timeout-minutes: 15",
        f"    needs: [{', '.join([CANDIDATE_JOB, *jobs])}]",
        "    if: always()",
        "    steps:",
        *_setup_steps(None, restore_only=True),
        *_downloads(jobs),
        *_candidate_download(continue_on_error=True),
        "      - if: always()",
        "        env:",
        "          NEEDS: ${{ toJSON(needs) }}",
        f"        run: {_exec(command)}",
    ]


def render_canary(rows: Sequence[Row]) -> str:
    """The weekly canary's exact bytes: the candidate job, the gate's T4 jobs each on the
    candidate tools.json, and the summary. The T4 jobs are the gate's exactly, on the same runners."""
    chosen = registry.select(list(rows), GATE_WORKFLOW_TIER, None)
    jobs = list(dict.fromkeys(r.job for r in chosen))
    lines = [
        f"# Generated from {REGISTRY} by make ci-workflow. Do not edit: the ci-fresh row checks it.",
        "name: canary",
        "on:",
        "  schedule:",
        f"    - cron: '{CANARY_CRON}'",
        "  workflow_dispatch:",
        "  pull_request:",
        "    paths: ['gate/canary/**']",
        "permissions:",
        "  contents: read",
        "concurrency:",
        "  group: canary-${{ github.ref }}",
        "  cancel-in-progress: false",
        "env:",
        "  CGO_ENABLED: '0'",
        "jobs:",
        *_candidate_job(),
        *_jobs(chosen, GATE_WORKFLOW_TIER, canary=True),
        *_canary_summary(jobs),
    ]
    return "\n".join(lines) + "\n"


def targets(rows: Sequence[Row]) -> list[tuple[str, str]]:
    """Every workflow the registry calls for, as (path, bytes): one per tier in WORKFLOWS that has rows, and the
    canary after the gate's."""
    out = []
    for tier, path in WORKFLOWS.items():
        if any(tier in r.tiers for r in rows):
            out.append((path, render(rows, tier)))
            if tier == GATE_WORKFLOW_TIER:
                out.append((CANARY, render_canary(rows)))
    return out


def main(argv: Sequence[str]) -> int:
    if argv:
        print(f"generate-ci takes no arguments, got {' '.join(argv)}")
        print("GATE FAILED")
        print("exit: 2")
        return 2
    for rel, text in targets(registry.load(os.path.join(REPO, REGISTRY))):
        path = os.path.join(REPO, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        print(f"wrote {rel}")
    print("GATE PASSED")
    print("exit: 0")
    return 0
