"""The CI workflow, generated from the registry."""

import ast
import json
import os
import re
import unittest
from unittest import mock

from gate.ci import generate
from gate.runner import registry
from gate.runner.registry import Row


def row(row_id, job, tiers=("T2", "T3", "T4"), command=("true",)):
    fields = {"blocking": True, "timeout_s": 60, "needs": (), "scope": ("tools",), "expected_scope": ("git", "x")}
    fields.update(min_wants=0, lands_in="S1.1a-2", exclusive=False, command=command)
    return Row(id=row_id, job=job, tiers=tiers, **fields)


# How the registry names the proofs wrapper: every row running it reads the real modules from the module cache.
PROOFS_COMMAND = ("python3.15", "-I", "-B", "-X", "utf8", "gate/proofs/row.py", "{files}")


def proofs_row(row_id):
    """A row running the proofs wrapper at T4, in a job of its own named as the row."""
    return row(row_id, row_id, ("T4",), PROOFS_COMMAND)


ROWS = [row("gofmt", "lint"), row("unit", "test"), proofs_row("proofs"), row("t0only", "early", ("T0",))]
NIGHTLY = [*ROWS, row("fuzz-parser", "nightly", ("nightly",))]
GO_SUM_RESTORE_STEP = "      - run: git checkout -- go.sum gate/proofs/go.sum\n"
CANARY_WORKFLOW = ".github/workflows/canary.yml"


def jobs_of(text: str) -> dict[str, str]:
    """The rendered workflow's job blocks by name: the text from each `  <job>:` header to the next."""
    marks = [m for m in re.finditer(r"^  ([a-z][a-z0-9-]*):\n    runs-on", text, re.M)]
    return {
        m.group(1): text[m.start() : (marks[i + 1].start() if i + 1 < len(marks) else len(text))]
        for i, m in enumerate(marks)
    }


def runners_of(text: str) -> dict[str, str]:
    """Each rendered job's runs-on, by job name."""
    return dict(re.findall(r"^  ([a-z][a-z0-9-]*):\n    runs-on: (.+)$", text, re.M))


# A macOS job's runs-on in the gate and the nightly: the project's own machine while the variable names its label, never
# for a pull request from a fork, and GitHub's otherwise.
OWN_OR_HOSTED_MACOS = (
    "${{ (github.event_name != 'pull_request' || github.event.pull_request.head.repo.full_name == github.repository)"
    " && vars.CEP_MACOS_RUNNER || 'macos-latest' }}"
)


class Render(unittest.TestCase):
    def setUp(self):
        self.text = generate.render(ROWS)

    def test_the_same_registry_gives_the_same_bytes(self):
        self.assertEqual(generate.render(list(ROWS)), self.text)

    def test_one_job_per_registry_job_at_t4_in_registry_order(self):
        jobs = re.findall(r"^  ([a-z][a-z0-9-]*):$", self.text[self.text.index("\njobs:\n") :], re.M)
        self.assertEqual(jobs, ["lint", "test", "proofs", "strict-gate"])

    def test_strict_gate_needs_every_job_and_always_runs(self):
        block = self.text[self.text.index("  strict-gate:") :]
        self.assertIn("needs: [lint, test, proofs]", block)
        self.assertEqual(block.count("if: always()"), 2)  # the job, and the summarize step

    def test_every_action_is_pinned_by_a_full_sha(self):
        uses = re.findall(r"uses: (\S+)", self.text)
        self.assertTrue(uses)
        for ref in uses:
            self.assertRegex(
                ref, r"^actions/(checkout|cache(/restore|/save)?|upload-artifact|download-artifact)@[0-9a-f]{40}$"
            )

    def test_every_merge_base_row_checks_out_history_in_its_job_only(self):
        # A merge-base row such as apidiff compares against the merge base with main; a shallow checkout has no
        # main, so the row would pass on every CI run with nothing compared. The set is pinned whole, and each
        # member's job pays for the full history, no other.
        self.assertEqual(generate.NEEDS_HISTORY, frozenset({"aging", "apidiff", "lawdelta"}))
        for row_id in sorted(generate.NEEDS_HISTORY):
            with self.subTest(row_id):
                text = generate.render([*ROWS, row(row_id, "lint", ("T4",))])
                lint = text[text.index("  lint:") : text.index("  test:")]
                self.assertIn("          fetch-depth: 0", lint)
                self.assertNotIn("fetch-depth", text[text.index("  test:") :])

    def test_the_nightly_job_running_aging_checks_out_mains_history(self):
        # A nightly dispatched on a branch would run aging in a one-commit checkout
        # with no origin/main, so its part-level move check would find no merge base and be red at the nightly tier.
        text = generate.render([row("aging", "lint", ("nightly",)), row("unit", "test", ("nightly",))], "nightly")
        lint = text[text.index("  lint:") : text.index("  test:")]
        self.assertIn("          fetch-depth: 0", lint)
        self.assertNotIn("fetch-depth", text[text.index("  test:") :])

    def test_the_history_set_is_the_rows_whose_code_reaches_a_merge_base(self):
        # NEEDS_HISTORY is derived, not remembered. A row needs main's history when its code
        # closure (its instrument's `code` list in gate/law.json, which holds every gate module the row imports)
        # calls merge_base( or read_base(; git.py's own `def merge_base` is a definition, not a call. A row reaching
        # the call through another module (aging: rows/aging.py -> parts.read_base -> git.merge_base) is caught
        # because that module is in its closure too.
        with open(os.path.join(generate.REPO, "gate", "law.json"), encoding="utf-8") as f:
            instruments = json.load(f)["instruments"]

        def calls_a_merge_base(path: str) -> bool:
            with open(os.path.join(generate.REPO, path), encoding="utf-8") as f:
                tree = ast.parse(f.read(), path)
            for node in ast.walk(tree):
                if isinstance(node, ast.Call):
                    func = node.func
                    name = func.attr if isinstance(func, ast.Attribute) else getattr(func, "id", None)
                    if name in ("merge_base", "read_base"):
                        return True
            return False

        scanned = [p for i in instruments for p in i["code"] if p.endswith(".py")]
        # Positive witness: the scan had its chance, git.py (which defines merge_base) is in some closure.
        self.assertIn("gate/runner/git.py", scanned)
        derived = {i["row"] for i in instruments if any(calls_a_merge_base(p) for p in i["code"] if p.endswith(".py"))}
        self.assertEqual(frozenset(derived), generate.NEEDS_HISTORY, sorted(derived))

    def test_the_job_running_deps_downloads_modules(self):
        # CI warms the module cache by a generated setup step in the deps row's job,
        # in the repository and in gate/proofs, so the offline deps row never fails on a cold cache.
        self.assertEqual(generate.NEEDS_MODULES, frozenset({"deps", "vulns"}))
        text = generate.render([*ROWS, row("deps", "lint", ("T4",))])
        lint = text[text.index("  lint:") : text.index("  test:")]
        self.assertEqual(lint.count("      - run: go mod download all\n"), 2, lint)
        self.assertIn("      - run: go mod download all\n        working-directory: gate/proofs\n", lint)
        self.assertGreater(lint.index("go mod download"), lint.index("make setup tools"), lint)
        self.assertLess(lint.index("go mod download"), lint.index("bootstrap.py exec"), lint)
        # Both go.sum files are restored right after the download.
        self.assertIn(
            generate.MODULE_DOWNLOAD + "\n        working-directory: gate/proofs\n" + GO_SUM_RESTORE_STEP, lint
        )
        # A job holding a NEEDS_MODULES row downloads modules (lint: deps; proofs: the deps driver); no other does.
        for job, body in jobs_of(text).items():
            self.assertEqual(
                body.count("      - run: go mod download all\n"), 2 if job in ("lint", "proofs") else 0, job
            )
            self.assertEqual(body.count(GO_SUM_RESTORE_STEP), 1 if job in ("lint", "proofs") else 0, job)
        default = jobs_of(self.text)  # no deps row: only the proofs job warms (the driver reads the real modules)
        self.assertNotIn("go mod download", default["lint"])
        self.assertEqual(default["proofs"].count("      - run: go mod download all\n"), 2)

    def test_every_job_of_a_row_running_the_proofs_wrapper_downloads_modules(self):
        # The drivers are divided over several rows, each in a job of its own, and any of them may hold a driver
        # that reads the real modules: the job is marked by the wrapper its row runs, whatever the row is called.
        text = generate.render([*ROWS, proofs_row("proofs-2"), proofs_row("proofs-3")])
        jobs = jobs_of(text)
        self.assertEqual(list(jobs), ["lint", "test", "proofs", "proofs-2", "proofs-3", "strict-gate"])
        for job, body in jobs.items():
            with self.subTest(job):
                warms = job in ("proofs", "proofs-2", "proofs-3")
                self.assertEqual(body.count("      - run: go mod download all\n"), 2 if warms else 0, body)
                self.assertEqual(
                    body.count(
                        generate.MODULE_DOWNLOAD + "\n        working-directory: gate/proofs\n" + GO_SUM_RESTORE_STEP
                    ),
                    1 if warms else 0,
                    body,
                )
        self.assertIn("needs: [lint, test, proofs, proofs-2, proofs-3]", jobs["strict-gate"])

    def test_a_row_named_proofs_that_runs_another_command_downloads_nothing(self):
        text = generate.render([row("gofmt", "lint"), row("proofs", "proofs", ("T4",))])
        self.assertIn("  proofs:\n", text)  # the witness: the job is rendered
        self.assertNotIn("go mod download", text)

    def test_the_real_proofs_rows_run_the_wrapper_that_marks_them(self):
        rows = registry.load(os.path.join(generate.REPO, generate.REGISTRY))
        marked = [r.id for r in rows if generate.PROOFS_WRAPPER in r.command]
        self.assertIn("proofs", marked)
        self.assertEqual(marked, [r.id for r in rows if r.id == "proofs" or r.id.startswith("proofs-")])
        jobs = jobs_of(generate.render(rows))
        for job in dict.fromkeys(r.job for r in rows if r.id in marked):
            with self.subTest(job):
                self.assertEqual(jobs[job].count("      - run: go mod download all\n"), 2, jobs[job])

    def test_the_tool_cache_is_where_a_developer_has_it(self):
        # A cache inside the checkout would put the project's go.mod above every tool, so go would follow its
        # toolchain line and a parity witness would pass differently on CI than on a developer's machine.
        self.assertNotIn("VORSAR_CEP_TOOLS_CACHE", self.text)
        self.assertNotIn(".tools-cache", self.text)
        self.assertIn("path: ~/.cache/vorsar/cep/tools", self.text)

    def test_a_nightly_tier_gives_a_second_scheduled_workflow_with_only_its_rows(self):
        # The nightly workflow is generated like the gate's, from the registry.
        targets = dict(generate.targets(NIGHTLY))
        self.assertEqual(
            sorted(targets), [CANARY_WORKFLOW, ".github/workflows/gate.yml", ".github/workflows/nightly.yml"]
        )
        gate, nightly = targets[".github/workflows/gate.yml"], targets[".github/workflows/nightly.yml"]
        self.assertEqual(gate, generate.render(ROWS))  # the pull-request workflow never sees a nightly row
        jobs = re.findall(r"^  ([a-z][a-z0-9-]*):$", nightly[nightly.index("\njobs:\n") :], re.M)
        self.assertEqual(jobs, ["nightly", "strict-gate"])
        for needle in ("name: nightly", "schedule:", "workflow_dispatch:", "--tier nightly --job nightly",
                       "summarize --registry gate/registry.json --tier nightly"):  # fmt: skip  # needles as a table
            with self.subTest(needle):
                self.assertIn(needle, nightly)
        self.assertNotIn("pull_request", nightly)

    def test_the_summary_downloads_each_jobs_records_by_name_into_its_own_directory(self):
        # Download-artifact with a pattern extracts a single match straight into its path, but each of several into
        # a subdirectory, so a one-job workflow's records would never reach summarize's records-<job>-<attempt>/
        # layout. One download per job, by name, into its own directory, gives that layout whatever the job count.
        nightly = dict(generate.targets(NIGHTLY))[".github/workflows/nightly.yml"]
        for name, text, jobs in (("gate", self.text, ["lint", "test", "proofs"]), ("nightly", nightly, ["nightly"])):
            block = text[text.index("  strict-gate:") :]
            with self.subTest(name):
                self.assertNotIn("pattern:", block)
                for job in jobs:
                    self.assertIn(f"name: records-{job}-${{{{ github.run_attempt }}}}", block)
                    self.assertIn(f"path: .gate/artifacts/records-{job}-${{{{ github.run_attempt }}}}", block)
                self.assertEqual(block.count("download-artifact@"), len(jobs))

    def test_the_macos_job_runs_on_macos_and_every_other_on_linux(self):
        # The determinism proof's second OS is macOS; the runner is keyed by (T4, job).
        runners = runners_of(generate.render([*ROWS, row("determinism-macos", "determinism-macos", ("T4",))], "T4"))
        self.assertEqual(runners["determinism-macos"], OWN_OR_HOSTED_MACOS)
        self.assertEqual(
            {j: r for j, r in runners.items() if j != "determinism-macos"},
            {
                "lint": "ubuntu-latest",
                "test": "ubuntu-latest",
                "proofs": "ubuntu-latest",
                "strict-gate": "ubuntu-latest",
            },
        )

    def test_a_job_on_the_projects_own_machine_leaves_githubs_cache_alone(self):
        # That machine keeps its tools and Go's caches on disk from one job to the next, so there the store would only
        # send hundreds of megabytes over its own line. Every cache step of such a job asks for GitHub's machine, and no
        # step of another job does.
        text = generate.render([*ROWS, row("determinism-macos", "determinism-macos", ("T4",))], "T4")
        for job, body in jobs_of(text).items():
            steps = [s for s in re.split(r"^      - ", body, flags=re.M)[1:] if s.startswith("uses: actions/cache")]
            for step in steps:
                with self.subTest(job=job, step=step.split("@")[0]):
                    conditions = re.findall(r"^        if: (.+)$", step, flags=re.M)
                    asks = any("runner.environment == 'github-hosted'" in c for c in conditions)
                    self.assertEqual(asks, job == "determinism-macos", step)
            if job != "strict-gate":
                self.assertEqual(len(steps), 3, job)  # the tools, Go's caches restored, Go's caches saved

    def test_the_canary_runs_on_githubs_machines_alone(self):
        # It runs tool versions nobody has reviewed yet, so none of its jobs may reach the project's own machine; the
        # gate's same job may, which is the witness that the variable is what is looked for.
        rows = registry.load(os.path.join(generate.REPO, generate.REGISTRY))
        self.assertIn("vars.", generate.render(rows, "T4"))
        canary = generate.render_canary(rows)
        self.assertNotIn("vars.", canary)
        self.assertEqual(runners_of(canary)["determinism-macos"], "macos-latest")

    def test_runner_overrides_are_keyed_by_tier_and_job(self):
        # A runner belongs to a (tier, job), so job j's nightly run goes to macOS while its T4
        # run stays on Linux.
        rows = [*ROWS, row("jrow", "j", ("T4", "nightly"))]
        with mock.patch.object(generate, "RUNNER_OVERRIDES", {("nightly", "j"): "macos-latest"}):
            gate, nightly = (runners_of(generate.render(rows, tier)) for tier in ("T4", "nightly"))
        self.assertEqual(gate["j"], "ubuntu-latest")
        self.assertEqual(nightly["j"], "macos-latest")
        self.assertEqual(nightly["strict-gate"], "ubuntu-latest")

    def test_the_nightly_test_job_runs_on_macos_and_the_t4_test_job_on_linux(self):
        # Over the real registry: the test job's rows run at T4 on Linux and at night on
        # macOS, one job each; the nightly cap is the generator's rule over their 1,740 s: ceil((1740*1.2+60)/60)+10.
        eight = ["unit", "coverage-inclusion", "differential", "semantics", "conformance", "baseline"]
        eight += ["notbuilt", "tripwire"]
        rows = registry.load(os.path.join(generate.REPO, generate.REGISTRY))
        for tier, runs_on in (("nightly", OWN_OR_HOSTED_MACOS), ("T4", "ubuntu-latest")):
            with self.subTest(tier):
                self.assertEqual([r.id for r in registry.select(rows, tier, None) if r.job == "test"], eight)
                text = generate.render(rows, tier)
                self.assertEqual(runners_of(text)["test"], runs_on)
                self.assertIn(f"--tier {tier} --job test ", jobs_of(text)["test"])
        nightly = jobs_of(generate.render(rows, "nightly"))["test"]
        self.assertIn("    timeout-minutes: 46\n", nightly)

    def test_each_pytests_job_runs_on_macos_at_night_and_on_linux_at_t4(self):
        # Over the real registry: each row of the gate's test modules is a job of its own, so they run on separate
        # runners; each cap is the generator's rule over the row's 1,320 s: ceil((1320*1.2+60)/60)+10.
        rows = registry.load(os.path.join(generate.REPO, generate.REGISTRY))
        for job in ("pytests", "pytests-runner", "pytests-bench"):
            for tier, runs_on in (("nightly", OWN_OR_HOSTED_MACOS), ("T4", "ubuntu-latest")):
                with self.subTest(job=job, tier=tier):
                    self.assertEqual([r.id for r in registry.select(rows, tier, None) if r.job == job], [job])
                    text = generate.render(rows, tier)
                    self.assertEqual(runners_of(text)[job], runs_on)
                    self.assertIn(f"--tier {tier} --job {job} ", jobs_of(text)[job])
                    self.assertIn("    timeout-minutes: 38\n", jobs_of(text)[job])

    def test_every_job_of_a_row_of_test_modules_runs_on_macos_at_night(self):
        # Whatever rows run the pytests wrapper, and however many: none of their jobs is left on Linux at night.
        rows = registry.load(os.path.join(generate.REPO, generate.REGISTRY))
        jobs = sorted({r.job for r in rows if "gate/runner/rows/pytests.py" in r.command})
        self.assertGreaterEqual(len(jobs), 2, jobs)
        for job in jobs:
            with self.subTest(job=job):
                self.assertEqual(generate.runner("nightly", job), OWN_OR_HOSTED_MACOS)
        with mock.patch.dict(generate.RUNNER_OVERRIDES, clear=False) as overrides:
            del overrides[("nightly", jobs[-1])]
            self.assertEqual(generate.runner("nightly", jobs[-1]), "ubuntu-latest")  # the witness: the pin can fail

    def test_the_nightly_concurrency_group_carries_the_ref(self):
        # A dispatched branch run neither waits for nor replaces main's scheduled run.
        nightly = generate.render(NIGHTLY, "nightly")
        self.assertIn("concurrency:\n  group: nightly-${{ github.ref }}\n  cancel-in-progress: false\nenv:", nightly)
        self.assertIn(
            "concurrency:\n  group: gate-${{ github.ref }}\n"
            "  cancel-in-progress: ${{ github.event_name == 'pull_request' }}\nenv:",
            self.text,
        )

    def test_without_nightly_rows_there_is_the_gate_and_its_canary(self):
        self.assertEqual([p for p, _ in generate.targets(ROWS)], [".github/workflows/gate.yml", CANARY_WORKFLOW])

    def test_the_gate_workflow_is_read_only_and_runs_on_every_change(self):
        needles = (
            "runs-on: ubuntu-latest",
            "permissions:\n  contents: read",
            "persist-credentials: false",
            "cancel-in-progress: ${{ github.event_name == 'pull_request' }}",
            "make setup",
            "--run-id ${{ github.run_id }}-${{ github.run_attempt }}",
            "--commit ${{ github.sha }}",
        )
        for needle in needles:
            with self.subTest(needle):
                self.assertIn(needle, self.text)
        self.assertNotIn("paths:", self.text)


class ScanRowSteps(unittest.TestCase):
    """The vulns row's CI steps: the module download, the vulndb copy and the module cache key."""

    def vulns_lint_job(self) -> str:
        text = generate.render([*ROWS, row("vulns", "lint", ("T4",))])
        return text[text.index("  lint:") : text.index("  test:")]

    def test_the_vulns_row_needs_modules_and_the_vulndb_copy(self):
        self.assertIn("vulns", generate.NEEDS_MODULES)
        self.assertEqual(generate.NEEDS_VULNDB, frozenset({"vulns"}))

    def test_the_vulndb_step_never_fails_the_job_and_comes_before_the_runner(self):
        lint = self.vulns_lint_job()
        self.assertIn("      - run: make vulndb\n        continue-on-error: true\n", lint)
        self.assertGreater(lint.index("make vulndb"), lint.index("make setup tools"), lint)
        self.assertLess(lint.index("make vulndb"), lint.index("bootstrap.py exec"), lint)
        for job, body in jobs_of(generate.render(ROWS)).items():
            with self.subTest(job):
                self.assertNotIn("make vulndb", body)  # only a job holding the vulns row fetches

    def test_the_module_cache_key_hashes_both_modules(self):
        files = "hashFiles('go.mod', 'go.sum', 'gate/proofs/go.mod', 'gate/proofs/go.sum')"
        lint = self.vulns_lint_job()
        self.assertIn(f"          key: go-${{{{ runner.os }}}}-lint-${{{{ {files} }}}}-", lint)
        self.assertIn(f"          restore-keys: go-${{{{ runner.os }}}}-lint-${{{{ {files} }}}}-", lint)

    def test_both_go_sums_are_restored_after_the_download_and_before_the_runner(self):
        # `go mod download all` writes 14 lines into the root go.sum in CI, and no single download form both leaves
        # go.sum unchanged and lets every offline go read run, so the download is followed by restoring both go.sum
        # files, in the root. No go.sum-writing step may follow the restore.
        text = generate.render([*ROWS, row("deps", "lint", ("T4",))])
        checked = []
        for job, body in jobs_of(text).items():
            with self.subTest(job):
                if "go mod download" not in body:
                    continue
                checked.append(job)
                self.assertEqual(body.count(GO_SUM_RESTORE_STEP), 1, body)
                restore = body.index(GO_SUM_RESTORE_STEP)
                self.assertGreater(restore, body.rindex("go mod download all"), body)
                self.assertLess(restore, body.index("bootstrap.py exec"), body)
                self.assertNotIn("working-directory", body[restore : body.index("bootstrap.py exec")], body)
        self.assertEqual(checked, ["lint", "proofs"])  # the witness: the jobs that download were checked


GO_CACHE_PATHS = "          path: |\n            ~/.cache/go-build\n            ~/go/pkg/mod\n"
NOT_YET_SAVED_ON_MAIN = "        if: github.ref == 'refs/heads/main' && steps.go-cache.outputs.cache-hit != 'true'\n"


def go_cache_key(job: str) -> str:
    files = "hashFiles('go.mod', 'go.sum', 'gate/proofs/go.mod', 'gate/proofs/go.sum')"
    return f"go-${{{{ runner.os }}}}-{job}-${{{{ {files} }}}}-"


class GoCache(unittest.TestCase):
    """Each job that runs rows has its own Go build and module cache: restored in every run, saved by a run on main
    that did not restore this commit's own. A job that runs no row builds nothing with go and has no such cache."""

    def rendered(self) -> list[tuple[str, dict[str, str]]]:
        """The jobs that run rows, by tier."""
        found = []
        for tier in ("T4", "nightly"):
            jobs = jobs_of(generate.render(NIGHTLY, tier))
            self.assertIn("strict-gate", jobs)
            found.append((tier, {job: body for job, body in jobs.items() if job != "strict-gate"}))
            self.assertTrue(found[-1][1])
        return found

    def test_a_job_that_runs_no_row_has_no_go_cache(self):
        canary = jobs_of(generate.render_canary([*ROWS, row("deps", "lint", ("T4",))]))
        summaries = [jobs_of(generate.render(NIGHTLY, tier))["strict-gate"] for tier in ("T4", "nightly")]
        for body in (*summaries, canary["candidate"], canary["summary"]):
            with self.subTest(body.split("\n", 1)[0]):
                self.assertNotIn("go-build", body)
                self.assertNotIn("key: go-", body)
                self.assertNotIn("actions/cache/save", body)
                self.assertIn("          path: ~/.cache/vorsar/cep/tools\n", body)

    def test_each_jobs_go_cache_is_keyed_by_its_own_job(self):
        for tier, jobs in self.rendered():
            for job, body in jobs.items():
                with self.subTest(tier=tier, job=job):
                    key = go_cache_key(job)
                    self.assertEqual(body.count(f"          key: {key}${{{{ github.sha }}}}\n"), 2, body)
                    self.assertEqual(body.count(f"          restore-keys: {key}\n"), 1, body)
                    self.assertEqual(len(re.findall(r"(?:key|restore-keys): go-", body)), 3, body)

    def test_the_go_cache_is_restored_before_setup_and_never_saved_by_that_step(self):
        _, sha, _ = generate.ACTIONS["cache"]
        for tier, jobs in self.rendered():
            for job, body in jobs.items():
                with self.subTest(tier=tier, job=job):
                    restore = f"      - uses: actions/cache/restore@{sha}"
                    self.assertEqual(body.count(restore), 1, body)
                    step = body[body.index(restore) :]
                    self.assertTrue(
                        step.split("\n", 1)[1].startswith("        id: go-cache\n        with:\n"), step[:300]
                    )
                    self.assertTrue(step.split("\n", 3)[3].startswith(GO_CACHE_PATHS), step[:300])
                    self.assertLess(body.index(restore), body.index("make setup tools"))

    def test_the_go_cache_is_saved_after_the_run_on_main_and_not_over_this_commits_own(self):
        _, sha, _ = generate.ACTIONS["cache"]
        for tier, jobs in self.rendered():
            for job, body in jobs.items():
                with self.subTest(tier=tier, job=job):
                    save = f"      - uses: actions/cache/save@{sha}"
                    self.assertEqual(body.count(save), 1, body)
                    step = body[body.index(save) :].split("\n      - ")[0]
                    lines = step.split("\n", 1)[1]
                    self.assertTrue(lines.startswith(NOT_YET_SAVED_ON_MAIN + "        with:\n" + GO_CACHE_PATHS), step)
                    self.assertIn(f"          key: {go_cache_key(job)}${{{{ github.sha }}}}", step)
                    self.assertNotIn("restore-keys", step)
                    self.assertGreater(body.index(save), body.index("bootstrap.py exec"), body)

    def test_the_tool_cache_is_still_saved_by_any_run(self):
        _, sha, _ = generate.ACTIONS["cache"]
        for tier, jobs in self.rendered():
            for job, body in jobs.items():
                with self.subTest(tier=tier, job=job):
                    tools = f"      - uses: actions/cache@{sha}"
                    self.assertEqual(body.count(tools), 1, body)
                    self.assertIn("          path: ~/.cache/vorsar/cep/tools\n", body[body.index(tools) :][:200])

    def test_the_canary_restores_each_jobs_go_cache_and_saves_none(self):
        rows = [*ROWS, row("deps", "lint", ("T4",))]
        jobs = jobs_of(generate.render_canary(rows))
        self.assertEqual(sorted(jobs), ["candidate", "lint", "proofs", "summary", "test"])
        for job, body in jobs.items():
            if job in ("candidate", "summary"):
                continue
            with self.subTest(job=job):
                self.assertNotIn("actions/cache/save", body)
                self.assertEqual(body.count(f"          restore-keys: {go_cache_key(job)}\n"), 1, body)


class Canary(unittest.TestCase):
    """The weekly canary's workflow: the T4 jobs exactly as the gate runs them."""

    CANARY_ROWS = [*ROWS, row("deps", "lint", ("T4",)), row("determinism-macos", "determinism-macos", ("T4",))]

    def setUp(self):
        targets = dict(generate.targets(self.CANARY_ROWS))
        self.gate, self.text = targets[".github/workflows/gate.yml"], targets[CANARY_WORKFLOW]
        self.jobs = jobs_of(self.text)

    def steps(self, job: str) -> list[str]:
        return self.jobs[job].split("\n      - ")[1:]

    def test_the_canary_is_a_target_beside_the_gate(self):
        self.assertEqual(
            [p for p, _ in generate.targets(self.CANARY_ROWS)], [".github/workflows/gate.yml", CANARY_WORKFLOW]
        )
        self.assertEqual(self.text, generate.render_canary(list(self.CANARY_ROWS)))

    def test_triggers_permissions_and_concurrency(self):
        head = self.text[: self.text.index("\njobs:\n")]
        self.assertIn(
            "on:\n  schedule:\n    - cron: '0 6 * * 1'\n  workflow_dispatch:\n"
            "  pull_request:\n    paths: ['gate/canary/**']\npermissions:\n  contents: read\n"
            "concurrency:\n  group: canary-${{ github.ref }}\n  cancel-in-progress: false\n",
            head,
        )
        self.assertNotIn("push:", head)

    def test_its_t4_jobs_are_the_gates_on_the_same_systems_at_github_each_after_the_candidate(self):
        gate = jobs_of(self.gate)
        t4 = [j for j in gate if j != "strict-gate"]
        self.assertEqual(list(self.jobs), ["candidate", *t4, "summary"])
        for job in t4:
            with self.subTest(job):
                body = self.jobs[job]
                runs_on = gate[job].split("\n")[1].replace(OWN_OR_HOSTED_MACOS, "macos-latest")
                self.assertIn(runs_on + "\n", body)
                self.assertIn(gate[job].split("\n")[2] + "\n    needs: candidate\n", body)  # timeout-minutes
                self.assertIn(f"--tier T4 --job {job} ", body)
                self.assertIn(f"name: records-{job}-${{{{ github.run_attempt }}}}", body)

    def test_each_t4_job_swaps_in_the_candidate_before_setup(self):
        for job in [j for j in self.jobs if j not in ("candidate", "summary")]:
            with self.subTest(job):
                body = self.jobs[job]
                download = body.index("download-artifact@")
                self.assertIn("          name: candidate\n          path: candidate\n", body[download:])
                cp = body.index("      - run: cp candidate/tools.json tools.json\n")
                self.assertLess(download, cp)
                self.assertLess(cp, body.index("actions/cache/restore@"))  # the tool cache keyed by the candidate
                self.assertLess(cp, body.index("make setup tools"))

    def test_the_gates_setup_steps_survive_in_the_canarys_jobs(self):
        self.assertEqual(self.jobs["lint"].count(GO_SUM_RESTORE_STEP), 1)
        self.assertEqual(self.jobs["proofs"].count(GO_SUM_RESTORE_STEP), 1)
        self.assertNotIn("go mod download", self.jobs["test"])

    def test_caches_are_restored_never_saved(self):
        _, sha, _ = generate.ACTIONS["cache"]
        self.assertNotIn("actions/cache@", self.text)
        self.assertNotIn("actions/cache/save", self.text)
        uses = re.findall(r"uses: (actions/cache\S*)", self.text)
        self.assertTrue(uses)
        self.assertEqual(set(uses), {f"actions/cache/restore@{sha}"})

    def test_every_action_is_pinned_by_a_full_sha(self):
        uses = re.findall(r"uses: (\S+)", self.text)
        self.assertTrue(uses)
        for ref in uses:
            self.assertRegex(ref, r"^actions/(checkout|cache/restore|upload-artifact|download-artifact)@[0-9a-f]{40}$")

    def test_the_token_is_on_the_feeds_step_only(self):
        # The step holding the token runs no downloaded binary; the build step has none.
        self.assertEqual(self.text.count("GITHUB_TOKEN"), 1, self.text)
        self.assertNotIn("secrets.", self.text)
        feeds = [s for s in self.steps("candidate") if "GITHUB_TOKEN" in s]
        self.assertEqual(len(feeds), 1)
        self.assertEqual(
            feeds[0],
            "name: feeds\n        env:\n          GITHUB_TOKEN: ${{ github.token }}\n"
            "        run: python3 -I -B gate/bootstrap.py exec -- canary-feeds --out candidate/feeds.json",
        )
        build = [s for s in self.steps("candidate") if "canary-candidate" in s]
        self.assertEqual(
            build,
            [
                "name: build\n        run: python3 -I -B gate/bootstrap.py exec -- canary-candidate "
                "--feeds candidate/feeds.json --out candidate/"
            ],
        )
        self.assertNotIn("env:", build[0])

    def test_the_candidate_job_uploads_its_artifact_always(self):
        body = self.jobs["candidate"]
        self.assertIn("    runs-on: ubuntu-latest\n", body)  # python-build-standalone's archives need Linux
        self.assertLess(body.index("make setup tools"), body.index("name: feeds"))
        self.assertLess(body.index("name: feeds"), body.index("name: build"))
        upload = body[body.index("upload-artifact@") :]
        self.assertIn("        if: always()\n        with:\n          name: candidate\n", upload)
        self.assertIn("          path: candidate/\n", upload)
        self.assertIn("          overwrite: true\n", upload)

    def test_the_summary_needs_every_job_runs_always_and_reads_needs(self):
        body = self.jobs["summary"]
        t4 = [j for j in self.jobs if j not in ("candidate", "summary")]
        self.assertIn(f"    needs: [{', '.join(['candidate', *t4])}]\n    if: always()\n", body)
        for job in t4:
            with self.subTest(job):
                self.assertIn(f"          name: records-{job}-${{{{ github.run_attempt }}}}\n", body)
                self.assertIn(f"          path: .gate/artifacts/records-{job}-${{{{ github.run_attempt }}}}\n", body)
        self.assertIn("          name: candidate\n          path: candidate\n", body)
        last = self.steps("summary")[-1]
        self.assertEqual(
            last,
            "if: always()\n        env:\n          NEEDS: ${{ toJSON(needs) }}\n"
            "        run: python3 -I -B gate/bootstrap.py exec -- canary-summary --artifacts .gate/artifacts "
            '--candidate candidate --attempt ${{ github.run_attempt }} --summary "$GITHUB_STEP_SUMMARY"\n',
        )

    def test_the_same_registry_gives_the_same_bytes(self):
        self.assertEqual(generate.render_canary(list(reversed(list(reversed(self.CANARY_ROWS))))), self.text)
