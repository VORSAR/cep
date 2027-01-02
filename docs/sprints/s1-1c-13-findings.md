# S1.1c-13 — every survey finding and its end

**What this is:** the close-out list [the owner asked for](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built) (2026-12-06, answer 8) and the evidence for the card's exit 7, "every finding id has one disposition". State of 2026-12-26: `main` @ a9fb0318 and this close-out, #114. **Exit 7 is met: each of the 878 survey findings has one end.** The ten findings of [the architecture review of the Python proof tools](#ar--the-python-proof-tools-architecture-review) are listed too: 7 are fixed (#115, #116, #119 and, for AR-3, #114) and 3 go to S1.1c-15.

**What is counted,** from [the survey](../reviews/s1-1c-7-survey-findings.md), by [the card](s1-1c-13-plan-check.md#12-the-card) and [the design note](s1-1c-13-design.md) §5.2: every G3 and G4 finding; the G7 and G8 findings whose place is a test, a test helper or a proof driver; the 30 renames in [S1.1c-7's record](s1-1c-7-record.md); the test names in [S1.1c-12's table](s1-1c-12-renames.md) and its one forward to this sprint. The owner's answer of 2026-12-04 added the history ids in production comments: the 13 G7 findings there that quote one. The other G7 and G8 findings on production code are S1.1c-15's. Also listed: the ten findings of [the blind architecture review of the Python proof tools](../reviews/s1-1c-13-python-proof-architecture.md), AR-1 to -10, whose ends the owner's answers of 2026-12-18, in the afternoon and at night, and of 2026-12-19, in the evening, set; they are no survey findings.

**Where the sources differ:** the card counts 169 G7 findings in tests and the table's QA review 170; the one between them names test and production files alike and is counted here. The card counts 57 names from S1.1c-12; its table gives 50 and the one forward, and the card's own list was lost.

**How the ends were found:** a script followed each file and name from the survey's commit (6602ee3) through every later commit and its rename map. What it could not settle, and every G7 and G8 finding, was read in the code; so were 87 of the 366 name findings it did settle: 42 taken by hash, and every one that asks for more than a new name. A finding done in part has the end of the part that is left, and its line names the commits of the part that is done. **On the S4.x list** means: rated later, not done, and kept on [the one list](#still-to-do-the-list-the-s4x-sprints-pick-from) that every S4.x sprint picks from ([owner, 2026-12-17](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), answer 2). **OPEN** means: the owner wants it fixed in this sprint, and no commit named here does what is left.

**Who forwarded:** "owner, 2026-12-07" is the standing rule that a rename the proof refuses keeps the old name and goes to S1.1c-15 ([the pilot's and the refactor's answers](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built)); "the names backlog" is a merge or a fold the proof refused, which the lanes listed beside those names; no answer of the owner names it.

| Group | fixed | forwarded | rejected | on the S4.x list | OPEN | All |
| --- | --: | --: | --: | --: | --: | --: |
| G3 — history names in tests | 247 | 8 | 1 | 2 | 0 | 258 |
| G4 — other weak names in tests | 202 | 16 | 0 | 16 | 0 | 234 |
| G7 — comments in test files | 169 | 1 | 0 | 0 | 0 | 170 |
| G7 — history ids in production comments | 12 | 0 | 0 | 1 | 0 | 13 |
| G8 — duplication and misplaced code in tests | 95 | 2 | 9 | 16 | 0 | 122 |
| The renames S1.1c-7 carried | 30 | 0 | 0 | 0 | 0 | 30 |
| The test names S1.1c-12 left here | 25 | 23 | 2 | 1 | 0 | 51 |
| AR — the Python proof tools' architecture review | 7 | 3 | 0 | 0 | 0 | 10 |
| **All** | **787** | **53** | **12** | **36** | **0** | **888** |

Every commit is on `main` and named by its sha there, but for the seven the last table places on `debt/batch-14`. [The last table](#the-commits) gives every subject.

## G3 — history names in tests

**Fixed (247):**

| Commits | Findings |
| --- | --- |
| `d3ad5077` | G3-26, G3-61, G3-62 |
| `f3b4071c` | G3-72 |
| `9335eb71` | G3-7 |
| `3e369b7d` | G3-8 |
| `af45ad6b` | G3-242 |
| `449f118c` | G3-243, G3-245, G3-246, G3-247, G3-248, G3-249 |
| `2acabb0f` | G3-228 |
| `64cfc5d6` | G3-221, G3-224 |
| `945f8f8a` | G3-226 |
| `6ef4b90d` | G3-216 |
| `73f1f5d8` | G3-213, G3-214, G3-222 |
| `4ad0f5bd` | G3-227 |
| `58bcaf9a` | G3-230 |
| `ce1586c1` | G3-198 |
| `0cebca64` | G3-187, G3-191 |
| `391ea7c0` | G3-193 |
| `605c6e5a` | G3-162, G3-163, G3-165, G3-166, G3-167, G3-168, G3-169, G3-170 |
| `720a2834` | G3-195 |
| `112cbfa8` | G3-190 |
| `9a16c20a` | G3-199 |
| `6d60482f` | G3-161, G3-164 |
| `c727c6d0` | G3-212 |
| `2482991f` | G3-174, G3-175, G3-176 |
| `2f69cdb0` | G3-177, G3-178, G3-179, G3-180, G3-181, G3-182, G3-183, G3-184, G3-185, G3-186, G3-206 |
| `0cdabfea` | G3-205 |
| `41ff833e` | G3-201 |
| `efdfe169` | G3-203, G3-208, G3-209 |
| `dbe706a8` | G3-211 |
| `117303e5` | G3-172, G3-200 |
| `dcbb34a4` | G3-1 |
| `dbe7da8a` | G3-90, G3-91, G3-92, G3-93, G3-94, G3-95, G3-96, G3-97, G3-98, G3-99, G3-100, G3-101, G3-102, G3-103, G3-104 |
| `230ff5cb` | G3-105, G3-106, G3-107 |
| `ddf483ba` | G3-233 |
| `4a8ad85d` | G3-236 |
| `2b1419b4` | G3-240 |
| `9a35397c` | G3-9 |
| `3117ffae` | G3-108, G3-109, G3-110, G3-111, G3-112, G3-113, G3-114, G3-115, G3-121, G3-122 |
| `f03f0c1b` | G3-117, G3-120 |
| `166e3f4e` | G3-152 |
| `720c891f` | G3-128, G3-129, G3-130, G3-131, G3-132, G3-133, G3-134, G3-135, G3-136, G3-137, G3-138, G3-139, G3-140, G3-142, G3-143, G3-149 |
| `6a355597` | G3-146, G3-147, G3-148 |
| `794df05f` | G3-144 |
| `1f4c99e3` | G3-145 |
| `db119e82` | G3-250, G3-251, G3-252, G3-253 |
| `d5e38cdd` | G3-257, G3-258 |
| `be546e4f` | G3-254 |
| `a2a835b3` | G3-4 |
| `9abb2d07` | G3-6 |
| `71f93d34` | G3-255 |
| `cecf0926` | G3-32, G3-34, G3-49 |
| `d07f90ea` | G3-35, G3-47, G3-50, G3-54, G3-63, G3-64, G3-66, G3-67, G3-68 |
| `bc07dafb` | G3-36, G3-39, G3-59, G3-60 |
| `6241e740` | G3-37, G3-38, G3-40, G3-41, G3-43, G3-44 |
| `06e2d721` | G3-27, G3-28, G3-29, G3-42, G3-75, G3-77 |
| `f788e52c` | G3-30 |
| `4b8bb03b` | G3-69, G3-71, G3-73 |
| `a5b09c4d` | G3-51, G3-55 |
| `a3004a97` | G3-11 |
| `25a0ed35` | G3-22, G3-24, G3-25 |
| `3b7a735d` | G3-79, G3-80, G3-86 |
| `87a537a2` | G3-17 |
| `bed5a06e` | G3-13, G3-14 |
| `4cdceab3` | G3-45 |
| `fedb11d3` | G3-31 |
| `d1156278` | G3-83 |
| `c3be5b53` | G3-10 |
| `57aecef4` | G3-78 |
| `b184fb6c` | G3-82 |
| `72c4192a` | G3-19 |
| `21ace130` | G3-15 |
| `2c449cbe` | G3-16 |
| `7d1c906f` | G3-18 |
| `fe052b41` | G3-85 |
| `4efa052f` | G3-53 |
| `71455e20` | G3-33, G3-48 |
| `60646adb` | G3-46 |
| `0d90bdc3` | G3-52 |
| `a42a4fd2` | G3-56 |
| `f251341a` | G3-57 |
| `cd880099` | G3-116 |
| `f96feabe` | G3-65 |
| `4a3ec44f` | G3-70 |
| `0119bfee` | G3-74 |
| `016e309b` | G3-76 |
| `d7eba940`, `794df05f` | G3-155 |
| `d7eba940`, `1f4c99e3` | G3-151 |
| `78a85fc8`, `a90034c3` | G3-2 |
| `449f118c`, `8a6f2da0` | G3-244 |
| `a3720dbf`, `6ef4b90d` | G3-220 |
| `64cfc5d6`, `aba32caf` | G3-229 |
| `9827cffd`, `6ef4b90d` | G3-217 |
| `73f1f5d8`, `24a10c40` | G3-231 |
| `f2d12e7e`, `d272535b` | G3-194 |
| `0cebca64`, `605c6e5a` | G3-188 |
| `391ea7c0`, `17f52950` | G3-189 |
| `112cbfa8`, `a7a0daea` | G3-196 |
| `7c1e2111`, `96844739` | G3-202 |
| `aaf99737`, `cdf97d1f` | G3-124, G3-125, G3-126 |
| `a32427e2`, `cc56d94f` | G3-158 |
| `cc56d94f`, `f31f1d71` | G3-157 |
| `f31f1d71`, `17db1796` | G3-160 |
| `e1699f15`, `ddf483ba` | G3-232, G3-234 |
| `8398de6f`, `643bacdb` | G3-235 |
| `bd805a2d`, `3572cde3` | G3-239 |
| `3572cde3`, `5bc4dad3` | G3-238 |
| `5a79b232`, `90a884da` | G3-173 |
| `1f4c99e3`, `734f7344` | G3-154 |
| `bc07dafb`, `5638deb2` | G3-58 |
| `25a0ed35`, `cb680048` | G3-23 |
| `3b7a735d`, `db39f7b9` | G3-84 |
| `87a537a2`, `20f95d1a` | G3-12 |
| `a43e418c`, `efdfe169`, `dbe706a8` | G3-210 |
| `2bc67b04`, `2acabb0f`, `45f4e414` | G3-218 |
| `480105ac`, `78a85fc8`, `3e369b7d` | G3-5 |
| `5f664914`, `3e369b7d`, `7eb88ae0` | G3-3 |
| `1ce8a389`, `b64a62a3`, `4ad0f5bd` | G3-223 |
| `95676653`, `f2d12e7e`, `5a2df12f` | G3-197 |
| `2f69cdb0`, `8c2c152b`, `9f410862` | G3-207 |
| `6afc72e1`, `d7b4cb19`, `529c4ff3` | G3-237 |
| `b38dbbe5`, `21ae1b2c`, `71f93d34` | G3-256 |
| `159e7607`, `3b7a735d`, `27c7bc9a` | G3-81 |
| `d7b114c4`, `1f4d23ba`, `cc56d94f`, `f31f1d71` | G3-159 |
| `974661a1`, `6ef4b90d`, `9b710b8e`, `cf5520f1` | G3-215 |
| `8378101c`, `b91478f6`, `64cfc5d6`, `4bd65c20` | G3-225 |
| `68c71c53`, `f2d12e7e`, `e37fbf48`, `605c6e5a`, `6d60482f` | G3-171 |
| `f1f49dbf`, `b442100d`, `2bb45d8d`, `9147d498`, `4589aac6`, `12b5fc8e` | G3-156 |
| `1357166d` | G3-20 |
| `e7227da4` | G3-87 |
| `95ab6f40`, `69d87189` | G3-123 |
| `83826564`, `529c4ff3`, `e7ddade5` | G3-241 |
| `a462578d` | G3-89 |

**Forwarded (8):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| G3-118 | `TestWalkersMatchTheReference` | S1.1c-15; owner, 2026-12-07 | `8cb97b51`, `f03f0c1b` |
| G3-119 | ten case names of `internal/event/order_test.go` | S1.1c-15; owner, 2026-12-07 | `6201c045` |
| G3-127 | `call`, `indexByte` and the variables built through them | S1.1c-15; owner, 2026-12-09 | `aaf99737`, `cdf97d1f`, `cecfee06`, `37cb3f2d` |
| G3-150 | `TestValidCorpus` | S1.1c-15; owner, 2026-12-07 | `d7eba940`, `794df05f` |
| G3-153 | the rename of `fragment_research_test.go` | S1.1c-15; owner, 2026-12-07 | — |
| G3-192 | `frFar` | S1.1c-15; owner, 2026-12-07 | `0cebca64` |
| G3-204 | `frGated` | S1.1c-15; owner, 2026-12-07 | `a43e418c`, `efdfe169` |
| G3-219 | `cgState`, `cgPass` | S1.1c-15; owner, 2026-12-07 | `4bd65c20`, `4ad0f5bd` |

**Rejected (1):**

| Finding | Reason | Done |
| --- | --- | --- |
| G3-141 | the rest (`epPos`) needs more than 30 plants (owner, 2026-12-04) | `d7eba940`, `794df05f` |

**On the S4.x list (2):** [the list](#still-to-do-the-list-the-s4x-sprints-pick-from) has them.

## G4 — other weak names in tests

**Fixed (202):**

| Commits | Findings |
| --- | --- |
| `78a85fc8` | G4-2, G4-3, G4-4 |
| `449f118c` | G4-228 |
| `2dc06f5a` | G4-227 |
| `794c1972` | G4-191 |
| `c9cabc47` | G4-189 |
| `b91478f6` | G4-205 |
| `64cfc5d6` | G4-214 |
| `4bd65c20` | G4-199, G4-201 |
| `6ef4b90d` | G4-190, G4-195, G4-197 |
| `4aef1e71` | G4-188, G4-202, G4-203, G4-207, G4-208 |
| `73f1f5d8` | G4-198 |
| `4ad0f5bd` | G4-193, G4-194 |
| `ce1586c1` | G4-182 |
| `fdaf0602` | G4-181 |
| `9f074f9f` | G4-186 |
| `391ea7c0` | G4-152 |
| `112cbfa8` | G4-151, G4-159, G4-173, G4-174, G4-178, G4-180 |
| `9a16c20a` | G4-157, G4-171, G4-179 |
| `7c1e2111` | G4-167, G4-185 |
| `0cdabfea` | G4-163, G4-164, G4-169, G4-184 |
| `4896af14` | G4-168 |
| `9ad0ab76` | G4-162 |
| `230ff5cb` | G4-102 |
| `cecfee06` | G4-116 |
| `9147d498` | G4-142 |
| `a32427e2` | G4-148 |
| `cfea275f` | G4-147 |
| `f31f1d71` | G4-144, G4-149, G4-150 |
| `ddf483ba` | G4-215 |
| `a39d8715` | G4-217, G4-218 |
| `9d373680` | G4-222, G4-223 |
| `bd805a2d` | G4-219, G4-220, G4-226 |
| `f51bc350` | G4-221 |
| `9a35397c` | G4-5 |
| `10a0ca1f` | G4-113, G4-114 |
| `3117ffae` | G4-107 |
| `f03f0c1b` | G4-104, G4-105, G4-108, G4-109, G4-110, G4-111, G4-115 |
| `a6192ed6` | G4-128, G4-129 |
| `720c891f` | G4-130, G4-131, G4-132 |
| `794df05f` | G4-127, G4-136, G4-137, G4-138, G4-139 |
| `1f4c99e3` | G4-125 |
| `db119e82` | G4-229 |
| `be546e4f` | G4-233 |
| `95ab6f40` | G4-103 |
| `f7d45ade` | G4-78, G4-80 |
| `cecf0926` | G4-42, G4-67 |
| `d07f90ea` | G4-47, G4-73, G4-86 |
| `06e2d721` | G4-90 |
| `f788e52c` | G4-53 |
| `4b8bb03b` | G4-88 |
| `a5b09c4d` | G4-39, G4-40, G4-41, G4-45, G4-46, G4-63, G4-70, G4-74, G4-76, G4-77, G4-93 |
| `e4e277dc` | G4-49, G4-68 |
| `83c3d0e0` | G4-43, G4-50, G4-75, G4-91 |
| `0febfcaf` | G4-64 |
| `741676f4` | G4-37, G4-38 |
| `655aa185` | G4-8 |
| `25a0ed35` | G4-27, G4-29, G4-32, G4-34 |
| `9cf41cfb` | G4-36 |
| `dfc4ca2d` | G4-33 |
| `3b7a735d` | G4-96, G4-98 |
| `87a537a2` | G4-11 |
| `03a33cfa` | G4-15, G4-17 |
| `dec9f43f` | G4-21, G4-22 |
| `14976e17` | G4-20 |
| `1114cd4e` | G4-59 |
| `51921a14` | G4-61 |
| `24e7e9de` | G4-58 |
| `40b5718c` | G4-155 |
| `f96feabe` | G4-44 |
| `5d3b54f1` | G4-48 |
| `c788d3bf`, `4ad0f5bd` | G4-210 |
| `0a9cfe7c`, `73f1f5d8` | G4-213 |
| `b64a62a3`, `9827cffd` | G4-211 |
| `b91478f6`, `4bd65c20` | G4-209 |
| `b91478f6`, `6ef4b90d` | G4-212 |
| `22e5f281`, `7c1e2111` | G4-166 |
| `f2d12e7e`, `4fd39fef` | G4-176, G4-187 |
| `112cbfa8`, `9a16c20a` | G4-183 |
| `0cdabfea`, `e0429970` | G4-165 |
| `dbe7da8a`, `230ff5cb` | G4-100 |
| `230ff5cb`, `98d804cb` | G4-101 |
| `9147d498`, `ad389771` | G4-141 |
| `363378aa`, `17db1796` | G4-146 |
| `10a0ca1f`, `3117ffae` | G4-106 |
| `10a0ca1f`, `da3c1788` | G4-112 |
| `720c891f`, `5b567af9` | G4-133 |
| `6a355597`, `794df05f` | G4-126 |
| `6a355597`, `f247a7ef` | G4-134 |
| `794df05f`, `4a4c19ef` | G4-135 |
| `d5e38cdd`, `be546e4f` | G4-231 |
| `4bd65c20`, `73f1f5d8`, `c59257de` | G4-200 |
| `720a2834`, `112cbfa8`, `2482991f` | G4-158 |
| `2f69cdb0`, `0eaf6c4f`, `db5065eb` | G4-170 |
| `cecfee06`, `5bd7409b`, `964f1e21` | G4-117 |
| `b442100d`, `9147d498`, `ad389771` | G4-143 |
| `d3f817b0`, `9e50acc1` | G4-23 |
| `d3f817b0`, `e5aa70a9`, `9ec89aac`, `22b013fa`, `19eb51a4`, `2b39fcc8` | G4-24 |
| `cecfee06`, `2d67ab1c` | G4-118 |
| `3a524434`, `d7c35909` | G4-121 |
| `3a524434`, `ee9c4598` | G4-122 |
| `98d804cb`, `191876e7` | G4-216 |
| `db119e82`, `0846352f`, `7e65945a` | G4-230 |
| `d5e38cdd`, `dea5761a` | G4-232 |
| `aaf99737`, `84616f1b` | G4-119 |
| `715a78ae` | G4-12 |
| `19758d9b` | G4-13 |
| `4bf64787` | G4-14 |
| `c9209327` | G4-16 |
| `03a33cfa`, `1f8b95b1` | G4-18 |
| `112cbfa8`, `916a6d6e` | G4-172 |
| `0790c17a`, `0b1e3acb` | G4-145 |
| `dab2bde1` | G4-224 |
| `9d4ccd2c` | G4-225 |
| `236f895b` | G4-25 |
| `4d45a787` | G4-26 |
| `95016517` | G4-35 |
| `27ef9725`, `84f1f617` | G4-120 |
| `06e2d721`, `3a39264e` | G4-52 |
| `f788e52c`, `b8fb6eb2` | G4-54 |
| `e0f8ecfa` | G4-55 |
| `43b66f87` | G4-56 |
| `42317ea1` | G4-57 |
| `84572298` | G4-60 |
| `2ded788c` | G4-71 |
| `f7d45ade`, `984fdc9f` | G4-82 |
| `3a78ef38` | G4-84 |
| `1a8bb09d`, `b1f9b83c` | G4-85 |
| `a5b09c4d`, `976541b3` | G4-83 |
| `7deb9521` | G4-28 |
| `ea24f151` | G4-31 |
| `ff77c294` | G4-19 |
| `3b7a735d`, `5e8e3949` | G4-94 |
| `0034a460` | G4-95 |
| `3b7a735d`, `978f9c3e` | G4-97 |
| `3b7a735d`, `e4021f18` | G4-99 |

**Forwarded (16):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| G4-1 | `fcAB` | S1.1c-15; owner, 2026-12-07 | `f4ca9fbb`, `9335eb71`, `3e369b7d` |
| G4-6 | `corpus` (conformance) | S1.1c-15; owner, 2026-12-06 | `9a35397c`, `c1b19e87` |
| G4-123 | the merge of `incidentRe` into `arrowBeforeAbsencePattern` | S1.1c-15; the names backlog | `6a355597`, `794df05f`, `f247a7ef`, `734f7344` |
| G4-124 | `peoOperandRows` | S1.1c-15; owner, 2026-12-07 | `f4213d8f`, `6a355597`, `794df05f` |
| G4-140 | the `vsc-f…` program names in `internal/parser/lexer_test.go` | S1.1c-15; owner, 2026-12-07 | `1f4c99e3` |
| G4-153 | `ldWorld`, `ldBody` | S1.1c-15; owner, 2026-12-07 | `f2d12e7e`, `720a2834` |
| G4-154 | `hpLastLine` | S1.1c-15; owner, 2026-12-07 | `112cbfa8` |
| G4-156 | `lvLog`, `lvBody` | S1.1c-15; owner, 2026-12-07 | `391ea7c0` |
| G4-160 | `hpRepeat` | S1.1c-15; owner, 2026-12-07 | `112cbfa8` |
| G4-161 | `bdStuck` | S1.1c-15; owner, 2026-12-07 | `9ad0ab76` |
| G4-175 | `TestBaseline` | S1.1c-15; owner, 2026-12-07 | `112cbfa8` |
| G4-177 | `ldEntry.K`, `ldEntry.Kind` | S1.1c-15; owner, 2026-12-07 | — |
| G4-192 | `inflightGate.cgRead` | S1.1c-15; owner, 2026-12-07 | — |
| G4-196 | `TestDrainBarrier` | S1.1c-15; owner, 2026-12-07 | `73f1f5d8`, `58bcaf9a` |
| G4-204 | the local `expired` | S1.1c-15; owner, 2026-12-07 | — |
| G4-206 | `rgCount`, `rgState` | S1.1c-15; owner, 2026-12-07 and 2026-12-17 | `ec18db58` |

**On the S4.x list (16):** [the list](#still-to-do-the-list-the-s4x-sprints-pick-from) has them.

## G7 — comments in test files

**Fixed (169):**

| Commits | Findings |
| --- | --- |
| `4eeb34f1` | G7-1, G7-3, G7-4 |
| `69009e7b` | G7-8 |
| `86047490` | G7-11, G7-12 |
| `379c3a5c` | G7-16 |
| `da14a2d7` | G7-21, G7-22, G7-23, G7-24, G7-25, G7-26 |
| `ce3d0d23` | G7-34, G7-35, G7-36, G7-37, G7-38, G7-39, G7-40, G7-41, G7-42, G7-43, G7-44, G7-45, G7-46, G7-47, G7-48, G7-49, G7-50, G7-51, G7-52, G7-53, G7-58, G7-59, G7-60, G7-61, G7-62 |
| `ca7ac610` | G7-64, G7-65, G7-66, G7-67, G7-68, G7-70, G7-71 |
| `4b7909a7` | G7-73, G7-74, G7-75 |
| `7eb95f2f` | G7-76, G7-77, G7-78, G7-79, G7-80, G7-81, G7-82, G7-83, G7-84, G7-85, G7-86 |
| `69a2d89f` | G7-91, G7-92 |
| `d7eba940` | G7-94, G7-95, G7-96, G7-98, G7-99, G7-100, G7-101, G7-102, G7-103, G7-104, G7-106, G7-107, G7-108, G7-109, G7-110, G7-113, G7-114 |
| `f1f49dbf` | G7-115, G7-116, G7-117, G7-119, G7-120 |
| `d7b114c4` | G7-121 |
| `a43e418c` | G7-122, G7-123, G7-124, G7-126, G7-127, G7-128, G7-129, G7-130, G7-131, G7-132, G7-133, G7-134, G7-135, G7-136, G7-137, G7-140, G7-141, G7-142, G7-143, G7-144, G7-145, G7-146, G7-147, G7-148, G7-150, G7-151, G7-152, G7-153, G7-154, G7-155, G7-156, G7-157, G7-158, G7-159 |
| `2bc67b04` | G7-162, G7-163, G7-166, G7-167, G7-168, G7-169, G7-170, G7-171, G7-172, G7-174, G7-177, G7-178, G7-180, G7-183, G7-184, G7-185, G7-186, G7-187, G7-188, G7-189, G7-190, G7-194 |
| `def47a4c` | G7-197 |
| `83826564` | G7-199 |
| `4ed00f4b` | G7-201 |
| `36f06295` | G7-207, G7-208 |
| `cbb5579d` | G7-211, G7-212, G7-213, G7-215, G7-216 |
| `0cebca64` | G7-125 |
| `6f2f5529` | G7-165 |
| `4eeb34f1`, `4ed00f4b` | G7-202 |
| `69009e7b`, `87cd44fb` | G7-9 |
| `ce3d0d23`, `7c5a865f` | G7-57 |
| `7eb95f2f`, `d9d54951` | G7-88 |
| `d7b114c4`, `83826564` | G7-198 |
| `2bc67b04`, `6b14c11f` | G7-175 |
| `2bc67b04`, `6f2f5529` | G7-176 |
| `5870401c`, `5626bafe` | G7-218 |
| `0780b6f3`, `8110f7ee`, `ca7ac610` | G7-18 |
| `4b7909a7`, `7eb95f2f`, `2a82b8a1` | G7-206 |
| `4b7909a7`, `f1f49dbf`, `a43e418c`, `6a55cb2e`, `c727c6d0` | G7-6 |
| `86047490`, `5c6b20a5`, `4dae6f50`, `e525d730`, `32c9f8d6`, `cf0baa29` | G7-13 |
| S4.1b, "playback: the live-against-replay test compares every counter, and a panic is a difference" | G7-149 |
| `2657c753` | G7-5 |
| `86047490`, `0387f492` | G7-14 |
| `3c18fb3b`, `4ab30150`, `28c27204` | G7-55 |
| `ca7ac610`, `b7ef1306` | G7-72 |

**Forwarded (1):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| G7-105 | the messages' `ParseFile` (`internal/parser/corpus_test.go`) | S1.1c-15; owner, 2026-12-07 | — |

## G7 — history ids in production comments

**Fixed (12):**

| Commits | Findings |
| --- | --- |
| `322c94a6` | G7-173, G7-182, G7-192, G7-193 |
| `abdcfb73` | G7-160 |
| `d9d54951` | G7-87 |
| `ff572b2c` | G7-112 |
| `ca7823cf` | G7-196 |
| `cf0baa29` | G7-20 |
| `229289ed` | G7-15 |
| `1664f2e5`, `ff819f83` | G7-205 |
| `f987d5d2`, `0e6bb494` | G7-210 |

**On the S4.x list (1):** [the list](#still-to-do-the-list-the-s4x-sprints-pick-from) has it.

## G8 — duplication and misplaced code in tests

**Fixed (95):**

| Commits | Findings |
| --- | --- |
| `3860c2c7` | G8-4 |
| `51e3bb6d` | G8-169 |
| `cea76035` | G8-149 |
| `22e5f281` | G8-158 |
| `0cb6714f` | G8-143 |
| `a821d603` | G8-150 |
| `9f074f9f` | G8-159 |
| `720a2834` | G8-148 |
| `4fd39fef` | G8-153 |
| `2482991f` | G8-156 |
| `0da11892` | G8-101 |
| `cdf97d1f` | G8-112 |
| `2245785b` | G8-113 |
| `b442100d` | G8-129 |
| `6e2685e1` | G8-130 |
| `0051e197` | G8-174 |
| `1935ba05` | G8-177 |
| `9a35397c` | G8-8 |
| `72eafd51` | G8-105 |
| `f5cefdb4` | G8-119 |
| `7c7f26df` | G8-120 |
| `ddbbadca` | G8-121 |
| `f66c7ee6` | G8-125 |
| `ac660538` | G8-117 |
| `720c891f` | G8-128 |
| `b2f32d81` | G8-124 |
| `db119e82` | G8-178 |
| `2b280c87` | G8-180 |
| `ddbe6f13` | G8-72 |
| `a5b09c4d` | G8-69 |
| `678a9e8f` | G8-73 |
| `c18bc2de` | G8-70 |
| `26a26200` | G8-74 |
| `a0c7edfe` | G8-77 |
| `bc462950` | G8-46 |
| `2bffe268` | G8-84 |
| `9daabc6b` | G8-68 |
| `4c6f7ad8` | G8-82 |
| `9f972891` | G8-61 |
| `da7963c8` | G8-89 |
| `a48bee13` | G8-21 |
| `75dc13e9` | G8-91 |
| `9a5b7a9f` | G8-92 |
| `04ef8189` | G8-22 |
| `54102e76` | G8-44 |
| `c2afba81`, `3e369b7d` | G8-1 |
| `1d74dd88`, `7d9d2edf` | G8-160 |
| `2acabb0f`, `4ad0f5bd` | G8-167 |
| `73f1f5d8`, `a2ef387d` | G8-162 |
| `391ea7c0`, `bab09d6c` | G8-142 |
| `2482991f`, `117303e5` | G8-135, G8-157 |
| `dbe7da8a`, `230ff5cb` | G8-100 |
| `a7a0daea`, `052e2a6b` | G8-138 |
| `effecaa7`, `95ab6f40` | G8-110 |
| `08c78726`, `ba381fde` | G8-114 |
| `d5e38cdd`, `be546e4f` | G8-182 |
| `d5027499`, `c3f30c2a` | G8-80 |
| `310715c4`, `4cdceab3` | G8-67 |
| `6241e740`, `678a9e8f` | G8-78 |
| `25a57bb0`, `678a9e8f` | G8-76 |
| `d659b7f0`, `1114cd4e` | G8-85 |
| `fedb11d3`, `a811eb5f` | G8-40 |
| `20f95d1a`, `72c4192a` | G8-18 |
| `b728e4b5`, `1114cd4e` | G8-43 |
| `b0444ba3`, `292e913f` | G8-42 |
| `78a85fc8`, `3025c31e`, `5f90039e` | G8-6 |
| `0cdabfea`, `d0856b25`, `517a24b8` | G8-140 |
| `08c78726`, `d376bf72`, `ba381fde` | G8-126 |
| `916bd1eb`, `4a4c19ef`, `5b567af9` | G8-127 |
| `da7ca65d`, `c3c7d53a`, `87e1bca7` | G8-94 |
| `0cdabfea`, `e0429970`, `9ad0ab76`, `d0856b25` | G8-139 |
| `f2d12e7e`, `7c1e2111`, `dbe706a8`, `70effdc3`, `dd5a7fdf` | G8-137 |
| `6ed9246a`, `fc6b01c4`, `d659b7f0`, `1114cd4e`, `4efa052f` | G8-45 |
| `678a9e8f`, `05115a23`, `d659b7f0`, `fedb11d3`, `1114cd4e` | G8-41 |
| `5e26bdd3`, `aeabd746`, `616c8804`, `8e7b81d1`, `0d994c92` | G8-25 |
| `4cdceab3`, `f251341a`, `2e300851`, `7ad8831e`, `b4d2d7ec` | G8-39 |
| `fe1b5920` | G8-108 |
| `3986797a`, `58eebd9b` | G8-103 |
| `8747f265` | G8-181 |
| `21184639`, `06e9ce18`, `5a75ddb4` | G8-15 |
| `f01e168b` | G8-14 |
| `0cebca64`, `ae6cf856`, `c3b90b96` | G8-144 |
| `b61216e5` | G8-168 |
| `0bcd7a18` | G8-27 |
| `7b657a8b` | G8-93 |
| `6602ab2b` | G8-90 |
| `c10510a2` | G8-75 |
| `bdc5db4e` | G8-63 |
| `0ddbfefc` | G8-66 |
| `3648cbfc`, `90291df7`, `409fbafd` | G8-79 |
| `68c71c53`, `f2d12e7e`, `e37fbf48`, `8213a3ef` | G8-141 |
| `b85b16d0` | G8-65 |
| `da3c1788`, `69f61fe9` | G8-107 |
| `f81cb9de`, `7dfd2863` | G8-97 |

**Forwarded (2):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| G8-145 | `eqState` | S1.1c-15; owner, 2026-12-07 | `0cebca64` |
| G8-161 | the fold of `cvKey` (now `scalarKeyText`) into `rtKey` | S1.1c-15; the names backlog | `a3720dbf`, `6ef4b90d` |

**Rejected (9):**

| Finding | Reason | Done |
| --- | --- | --- |
| G8-17 | the rest, the two install tests: one uses an archive whose link leaves its directory, which no test beside them does (owner, 2026-12-17, answer 5) | `2e9ce0a6`, `0294d2e0` |
| G8-26 | more than 30 plants (owner, 2026-12-04) | — |
| G8-38 | more than 30 plants (owner, 2026-12-04) | — |
| G8-60 | more than 30 plants (owner, 2026-12-04) | — |
| G8-95 | more than 30 plants (owner, 2026-12-04) | — |
| G8-116 | the rest, a package of its own: a document check that needs an internal package stays in it (owner, 2026-12-04, the plan check's answer 3, and again on 2026-12-17) | `720c891f`, `c1adf9e1`, `669ee7e5`, `0900a721` |
| G8-118 | a document check that needs an internal package stays in it (owner, 2026-12-04, the plan check's answer 3) | — |
| G8-131 | the rest: more than 30 plants (owner, 2026-12-04) | `2bb45d8d`, `9147d498` |
| G8-163 | the doubles stay, since the runtime treats them differently; each says what keeps it apart (owner, 2026-12-17, answer 5) | `b91478f6`, `4bd65c20`, `73f1f5d8`, `6901a646` |

**On the S4.x list (16):** [the list](#still-to-do-the-list-the-s4x-sprints-pick-from) has them.

## The renames S1.1c-7 carried

**Fixed (30):**

| Commits | Findings |
| --- | --- |
| `449f118c` | G2-141, G2-142 |
| `4aef1e71` | G2-119, G2-121 |
| `73f1f5d8` | G2-112 |
| `fdaf0602` | G2-110 |
| `9a16c20a` | G2-101 |
| `6d60482f` | G2-91 |
| `dbe7da8a` | G2-65 |
| `ad389771` | G2-82 |
| `ddf483ba` | G2-133 |
| `98300e64` | G2-135 |
| `1a126856` | G2-90 |
| `803dadec` | G2-148, G2-152 |
| `f7d45ade` | G2-46 |
| `d07f90ea` | G2-21, G2-27 |
| `4b8bb03b` | G2-49 |
| `e4e277dc` | G2-36 |
| `83c3d0e0` | G2-51 |
| `3b7a735d` | G2-55, G2-57, G2-58 |
| `03a33cfa` | G2-11 |
| `ceccfd27` | G2-62 |
| `a32427e2`, `cfea275f` | G2-87 |
| `da908a9c`, `73f1f5d8`, `47b04cdf` | G2-111 |
| `c0a91cca` | G2-52 |
| `a5b09c4d`, `077df16d` | G2-39 |

## The test names S1.1c-12 left here

**Fixed (25):**

| Commits | Findings |
| --- | --- |
| `480105ac` | G6-1 |
| `4ad0f5bd` | G6-22 |
| `98d804cb` | G6-34 |
| `a39d8715` | G6-35 |
| `bd805a2d` | G5-160 |
| `3117ffae` | G6-9 |
| `f03f0c1b` | G6-13 |
| `be546e4f` | G5-179 |
| `f7d45ade` | G5-56, G5-65 |
| `d07f90ea` | G5-63 |
| `f788e52c` | G5-45 |
| `87a537a2` | G5-29 |
| `03a33cfa` | G5-36 |
| `dec9f43f` | G5-42, G5-44 |
| `9335eb71`, `f31f1d71` | G6-23 |
| `0cebca64`, `112cbfa8` | G5-126 |
| `605c6e5a`, `112cbfa8` | G6-26 |
| `720c891f`, `794df05f` | G5-117 |
| `be546e4f`, `71f93d34` | G5-180 |
| `cecf0926`, `19c3a46e` | G5-86 |
| `159e7607`, `3b7a735d`, `39d5d0c4` | G5-88 |
| `eedcee76` | G5-18 |
| `3b7a735d`, `18e3b0bd` | G5-94 |

**Forwarded (23):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| G5-10 | `test_a_failed_fresh_run_is_refused`, `test_tier1_red_is_refused_before_the_fresh_run` | S1.1c-15; with its production name | — |
| G5-11 | `test_gorun.py` | S1.1c-15; with its production name | — |
| G5-16 | `test_stable_bytes_are_still_compared_exactly` | S1.1c-15; with its production name | — |
| G5-27 | `Batch`, `Repeat` | S1.1c-15; with its production name | — |
| G5-28 | `test_sort.py`, `Sort` | S1.1c-15; with its production name | — |
| G5-33 | `Unmeasured` and its two tests | S1.1c-15; with its production name | — |
| G5-38 | `gate/coverage/tests/test_main.py` | S1.1c-15; with its production name | — |
| G5-41 | `Servers`, `Restart`, `test_a_successful_reindex_restarts_the_servers` | S1.1c-15; with its production name | — |
| G5-46 | `test_anchors_number_a_repeat_skip_fences_and_read_html_ids` | S1.1c-15; with its production name | — |
| G5-48 | `test_a_sentence_final_id_is_named_by_names` | S1.1c-15; with its production name | — |
| G5-49 | `test_parts.py`, `test_the_aging_row_calls_forwards_with_its_tier_and_base` | S1.1c-15; with its production name | `06e2d721` |
| G5-50 | `test_an_exit_outside_ok_raises_failed_naming_the_first_stderr_line` | S1.1c-15; with its production name | — |
| G5-60 | `test_covered_counts_tools_json_once_whatever_it_declares` | S1.1c-15; with its production name | — |
| G5-71 | `test_covered_is_printed_after_liveness_and_before_the_block` | S1.1c-15; with its production name | — |
| G5-93 | `test_path_dirs_skip_packages_and_python_paths_list_them`, `test_path_dirs_keep_tools_json_order_and_normalise_a_dot` | S1.1c-15; with its production name | — |
| G5-102 | `scannerReference`'s `syntax`, `ws`, `top` | S1.1c-15; with its production name | — |
| G5-119 | `TestPendingExcludesTTL` | S1.1c-15; with its production name | — |
| G5-123 | `TestValueEveryKindAndType` | S1.1c-15; with its production name | — |
| G6-16 | `kindPosElem` | S1.1c-15; with its production name | — |
| G6-21 | `TestTimerFreeRefusesATimer` | S1.1c-15; with its production name | `6e2685e1` |
| G6-24 | `TestStateWalksItsAnchor` | S1.1c-15; with its production name | — |
| G6-30 | the `TestSync…` names | S1.1c-15; with its production name | — |
| G6-36 | the `TestIngestFlags…` names | S1.1c-15; with its production name | `643bacdb`, `a39d8715` |

**Rejected (2):**

| Finding | Reason | Done |
| --- | --- | --- |
| G5-40 | the name states the behaviour, as S1.1c-12's table marks it, and fits the new production name | — |
| G6-31 | `runtime.NewIngest` stays exported: runtime's own code calls it (owner, 2026-12-04, the plan check's answer 10) | — |

**On the S4.x list (1):** [the list](#still-to-do-the-list-the-s4x-sprints-pick-from) has it.

"With its production name" is S1.1c-12's forward of the production row; the test waits for it because [each test is named once, after the production names](decisions.md#owner-decisions-2026-11-27--the-names-before-the-pattern-engine) (7).

## AR — the Python proof tools' architecture review

[The blind architecture review](../reviews/s1-1c-13-python-proof-architecture.md) of `main` @ 3bccc08e, 2026-12-18: one blocker, four should-fix, five later. Their ends are the owner's answers of that afternoon ([decisions](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The Python proof tools after the architecture review": (1) the clock is accepted at load; (2) the tools stay live and guarded), that night's answer ("testlist's cost after AR-4": the complete reader rule, made fast) and the answer of 2026-12-19, in the evening ("The proof tools' tag": one annotated tag, `s1-1c-13-proof-tools`, at `76391438`). The fixes merged on 2026-12-18, in #116 and #115, and AR-6's on 2026-12-19, in #119.

**Fixed (7):**

| Finding | Severity | What it was | Commits |
| --- | --- | --- | --- |
| AR-1 | blocker | the load-time rule accepted the unbound `pathlib.Path` reads, such as `pathlib.Path.read_text(…)` and `pathlib.Path.exists(…)` | `1a33987a` (#116): a path's method that reads the file system is refused at load however it is called |
| AR-2 | should-fix | the clock at load: `datetime.now` and `date.today` passed, `time.time` and `timeit.default_timer` were refused | `3654bff4` (#116): every clock spelling is accepted at load, `uuid4` and `random` stay refused (answer 1); `6eb3a428` (#116): the clock's formatting reads too |
| AR-3 | should-fix | the 2026-12-18 rulings that the code enforces were not in `main`'s decisions.md | #114, this close-out, brings them to `main` |
| AR-4 | should-fix | `testlist` did not re-run the tests that read a changed data file, such as `gate/registry.json`, or a test file read as text | `439410c7` (#115): `testlist` also runs the tests that may read a data file the commit changes; `68be9023` (#115): a side's Python modules run several at once, proof drivers within their share of the workers (that night's answer) |
| AR-5 | should-fix | a side with no `gate/registry.json` skipped the row and floor checks and still printed success | `78cc51f3` (#115): refused, with a message that names the side |
| AR-6 | later | the past-site table, `PAST_SITES` and `PAST_TEXTS` in `gate/bench/rename_reach.py`, tied a live tool to history | `a9fb0318` (#119): the table and every path that read it go, after the final re-proof proved every refactor commit; re-proving the sprint's history uses the tools at the tag `s1-1c-13-proof-tools`, `76391438` (answer 2) |
| AR-9 | later | no gate row or workflow ran `renamecheck` or `testlist`; the `testreach` row's floor was 1 | `9219d692` (#115): a planted driver ran each tool on a good and a bad commit; `a3b26e10` (#115): those checks sit beside each tool's own tests instead (`test_renamecheck_cli.py`, the new `test_testlist_commits.py`, astequal's Go tests), and the driver goes, since the gate's teeth and naming rules refuse a planted driver for a tool that is no gate row; `3261268c` (#115): the `testreach` floor, 1 → 350 |

**Forwarded (3):**

| Finding | What is left | To, and who decided | Done |
| --- | --- | --- | --- |
| AR-7 | the rename group judges a name's readers by guessing rules, not by the reach rule (`rename_reach.Ground`) the other groups run | S1.1c-15; owner, 2026-12-18, answer 2 | — |
| AR-8 | eight modules over 1,000 lines, a positional 6-tuple, callbacks passed in, dead "not built" paths | S1.1c-15; owner, 2026-12-18, answer 2 | — |
| AR-10 | one `git show` per file and side, which `git cat-file --batch` would bring to one process | S1.1c-15 | the message cut inside a name (`read_()`): `1a33987a` |

## Still to do: the list the S4.x sprints pick from

Every S4.x sprint picks findings from this list and fixes them, until the list is empty: those of the directories it touches first, then others if there is room ([owner, 2026-12-17](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), "The last merges, the open survey findings and the file names", 2, and "The rules for test names before they go on", 6). A finding leaves the list when a commit does what is left or the owner rejects it: its row goes from here to its group's Fixed or Rejected table, with the commit or the reason, and the counts are corrected.

The 36 findings stand by directory, so a sprint that touches a package finds its findings together. The lines are those of `main` @ 9d299dbb. A new name is the survey's proposal; a new file name must also pass the file-name rule, which is on since #105. **S** is a name, a comment or a few lines; **M** is a helper, a file name or many names; **L** drops a test or changes what production code does, so the checks are proven again.

| Finding | File and line | What is left | Size | Done |
| --- | --- | --- | --- | --- |
| **`Makefile` (1)** | | | | |
| G7-204 | `Makefile:1`, `:30`, `:31`, `:35` | comments without the sprint ids and the owner's date | S | — |
| **the root package (1)** | | | | |
| G8-2 | `lifecycle_test.go:478`, `:564` | one helper for the held-app set-up that both tests write out | M | `5f664914`, `9335eb71` |
| **`internal/parser` (1)** | | | | |
| G8-122 | `parse.go:46`, `:54`; `literal.go:18`; `fragment_parse_helpers_test.go:89` | production: one `parserOptions` for the parsers that each write out the same lexer and lookahead, and for the tests' copy, `fragmentOptions` | L | — |
| **`internal/partition` (2)** | | | | |
| G8-132 | `walk_frequency_test.go:170`, `:305` | keep one of the two tests that the callbacks are the same however often the rule is walked | L | `9147d498` |
| G8-133 | `ttl_test.go:105`, `:107`; `onarrival_test.go:19`; `panic_test.go:28` | one inert body and one state without timers for `quiet`, `quietState` and `oaState`; `pnState` holds timers now | M | `b442100d`, `12b5fc8e` |
| **`internal/playback` (2)** | | | | |
| G8-146 | `hotpath_allocs_internal_test.go:57`, `encode_test.go:340`, `encode_roundtrip_test.go:136` | three tests pin `AppendEvent` at no allocation: keep the first | L | `ce3d00ba` |
| G8-147 | `live_per_key_order_test.go:205` to `:220` | the merge and compare of two sides' outputs per key goes through one shared helper | M | — |
| **`internal/validate` (1)** | | | | |
| G8-176 | `check_test.go:307`, `validate.go:53` | production: one `newChecker` for `check` and for the test that builds a `checker` by hand | L | — |
| **`tools/apipartition` (1)** | | | | |
| G8-179 | `golden_test.go:16`, `main.go:120` | one rule for a golden's entry: `splitGoldenEntries` takes a line that starts with `)` into the entry, `parseGolden` does not | M | `db119e82` |
| **`tools/astequal` (1)** | | | | |
| G4-234 | `astequal_test.go:16` | rename `src` to `files`; 24 test files call it | M | `5fe12273` |
| **`gate/baseline/tests` (1)** | | | | |
| G4-7 | `test_regen.py` | rename `K1` to `K3`, `out`, `files`, `line` and `text` for what they hold or build; the three outputs have their names | M | `c2105d01`, `e9f1d812`, `ffbccf1d` |
| **`gate/bench/tests` (2)** | | | | |
| G4-9 | `test_load.py:160`, `:290` | rename `Fake` to `FakeGoRuns` and `Real` to `RealGoRuns` | S | `655aa185` |
| G4-10 | `support.py:499` | rename `Base` to `MutateToolTest` | M | `655aa185` |
| **`gate/coverage/tests` (1)** | | | | |
| G3-21 | `test_classify.py:11`, `:15`; `support.py:26`; `test_main.py:69` | rename `P` to `INTERNAL` and the fixture package `c29` to `truncated` | M | `9b623bda`, `10e6c65f` |
| **`gate/proofs/drivers` (2)** | | | | |
| G4-30 | `test_differential_swap.py` | a file name that covers the grouped-key plant too: `test_differential_planted.py`; `gate/law.json` names the file | M | — |
| G8-28 | `test_proofs_vacuity.py:10`, `:11`, `:24`; `test_pytests_vacuity.py:10`, `:11`, `:31` | the planted modules `GOOD` and `SKIPPED` and the check `assertNamesOnly` are in `support` once | M | — |
| **`gate/runner/tests` (17)** | | | | |
| G4-51 | `support.py:377` | rename `GateTest.good` to `passing_row` | S | — |
| G4-62 | `test_deps_rows.py` | a file name for one row's two checks, not for several rows | M | — |
| G4-65 | `test_vulns_row.py:310` | rename `_Row` to `VulnsRowWorld` | S | — |
| G4-66 | `test_golangci.py:52`, `:100` | `fifth_rule` and its case add the sixth rule: the pinned document has five | S | — |
| G4-69 | `test_interrupts.py:102` | rename `Points` to `InterruptAtEachSchedulerPoint` | S | `bc07dafb` |
| G4-72 | `test_law_markers.py:62` | rename `Documents` to `MarkersInTheLawDocuments` | S | `bc07dafb` |
| G4-79 | `test_rows_go.py:153`, `:467`; `test_rows_race.py:43` | rename `test_passing_packages` to `test_passing_packages_are_each_counted` | S | `f7d45ade` |
| G4-81 | `test_scope.py:9`, `support_rows_smells.py:100` | rename `Base` to `ScopeTest` and `World` to `SmellsRowWorld` | S | `f10eec14` |
| G4-87 | `test_summarize.py:46`, `:299` | rename `law` to `write_registry`; `test_a_registry_without_the_row_says_not_run` names the row, lawdelta | S | `19c3a46e` |
| G4-89 | `test_suppressions.py:291` | rename `test_duplicate_key` to `test_a_duplicate_key_is_a_fault` | S | `4b8bb03b` |
| G4-92 | `test_vulndb.py:42` | rename `real` to `real_entry`; `both_pseudo` is `stdlib_and_toolchain_entry` | S | `83c3d0e0`, `50f788f4` |
| G5-81 | `test_rows_smells.py:140` | name the class `Staged` after the staged tier, as its production name `STAGED_TIER` is | S | — |
| G8-62 | `support_rows_smells.py:15`, `test_aging.py:36`, `test_golangci.py:20`, `test_instruments_pin.py:171`, `test_parts.py:18`, `test_sprintid.py:13`, `test_sprints_pin.py:14` | `REPO` comes from `support` | M | — |
| G8-64 | `test_aging.py:210`, `:215` | the two tests of `knownissues.names` move to the known issues' tests | S | — |
| G8-71 | `test_vulns_row.py:381`, `:449` | one builder of a padded database zip for `_bulky` and `bomb` | M | — |
| G8-81 | `test_rows_ruff.py:300`; `test_suppressions.py:470`, `:884` | the three classes that test `ruff_pin` are in `test_suppressions.py`, with one reader of `ruff.toml` | M | `24e7e9de` |
| G8-83 | `test_apidiff.py:21`, `test_deps_rows.py:67`, `test_lawdelta_exemptions.py:21`, `test_main.py:234`, `test_parts.py:17`, `test_suppressions.py:546`, `test_t0.py:5` | `IDENTITY` comes from `support`, with `commit.gpgsign=false` | M | `55f28218` |
| **`gate/toolchain/tests` (3)** | | | | |
| G3-88 | `test_vulndb_fetch.py:24`, `:56`, `:122`; `test_vulndb_fetch_refusals.py:111` | rename the parameter `sink_url_check` to `asked` and `main` to `run_main`; one `assert_refused` for the two `assertRefused` | M | — |
| G8-88 | `test_archive_pins.py:57` and `:149`, `:103` and `:159` | one test for each of the two near-identical pairs. The owner keeps both tests of G8-17 and left this finding on the list on purpose (2026-12-17, ["The rules for test names before they go on"](decisions.md#owner-decisions-2026-12-06--s11c-13-scoped-down-the-tools-frozen-the-refactor-with-what-is-built), 5) | S | `2e9ce0a6` |
| G8-96 | `test_parity_handoff.py:40`, `test_tree_digest.py:58` | one recording spawn fake for `Children` and `Spawner` | M | — |
## The commits

| Commit | Subject | Where |
| --- | --- | --- |
| `d3ad5077` | chore(gate): S1.1c-7's marker and the re-cut into four parts (G0) - gate/current-sprint -> S1.1c-7; gate/sprints.json and docs/sprints/sprint-plan.md §3 print S1.1c-8 (the test names), S1.1c-9 (the size limits and the exclusion … | `main`, before the sprint |
| `f3b4071c` | fix(gate): two suppressions faults lose their sprint and decision tags, G3-72 (S1.1c-7) | `main`, before the sprint |
| `4eeb34f1` | test(.): comments say what the tests do, without history ids | `main` |
| `69009e7b` | test(conformance): comments say what the tests do, without history ids | `main` |
| `86047490` | test(gate/bench/tests): comments say what the tests do, without history ids | `main` |
| `379c3a5c` | test(gate/canary/tests): comments say what the tests do, without history ids | `main` |
| `0780b6f3` | test(gate/ci/tests): comments say what the tests do, without history ids | `main` |
| `5c6b20a5` | test(gate/coverage/tests): comments say what the tests do, without history ids | `main` |
| `4dae6f50` | test(gate/differential/tests): comments say what the tests do, without history ids | `main` |
| `8110f7ee` | test(gate/hooks/tests): comments say what the tests do, without history ids | `main` |
| `da14a2d7` | test(gate/proofs/drivers): comments say what the tests do, without history ids | `main` |
| `ce3d0d23` | test(gate/runner/tests): comments say what the tests do, without history ids | `main` |
| `ca7ac610` | test(gate/toolchain/tests): comments say what the tests do, without history ids | `main` |
| `4b7909a7` | test(internal/clock): comments say what the tests do, without history ids | `main` |
| `7eb95f2f` | test(internal/event): comments say what the tests do, without history ids | `main` |
| `2a82b8a1` | test(internal/expr): comments say what the tests do, without history ids | `main` |
| `69a2d89f` | test(internal/model): comments say what the tests do, without history ids | `main` |
| `d7eba940` | test(internal/parser): comments say what the tests do, without history ids | `main` |
| `f1f49dbf` | test(internal/partition): comments say what the tests do, without history ids | `main` |
| `d7b114c4` | test(internal/plan): comments say what the tests do, without history ids | `main` |
| `a43e418c` | test(internal/playback): comments say what the tests do, without history ids | `main` |
| `2bc67b04` | test(internal/runtime): comments say what the tests do, without history ids | `main` |
| `def47a4c` | test(internal/text): comments say what the tests do, without history ids | `main` |
| `83826564` | test(internal/validate): comments say what the tests do, without history ids | `main` |
| `4ed00f4b` | test(io/inmemory): comments say what the tests do, without history ids | `main` |
| `36f06295` | test(tools/apipartition): comments say what the tests do, without history ids | `main` |
| `cbb5579d` | test(tools/archcheck): comments say what the tests do, without history ids | `main` |
| `5fe12273` | test(tools/astequal): comments say what the tests do, without history ids | `main` |
| `5870401c` | test(tools/shape): comments say what the tests do, without history ids | `main` |
| `3c18fb3b` | docs(gate/runner): comments say what the code does, without history ids | `main` |
| `322c94a6` | docs(internal/runtime): comments say what the code does, without history ids | `main` |
| `abdcfb73` | docs(internal/playback): comments say what the code does, without history ids | `main` |
| `d9d54951` | docs(internal/event): comments say what the code does, without history ids | `main` |
| `ff572b2c` | docs(internal/parser): comments say what the code does, without history ids | `main` |
| `1664f2e5` | docs(internal/clock): comments say what the code does, without history ids | `main` |
| `ff819f83` | docs(internal/expr): comments say what the code does, without history ids | `main` |
| `ca7823cf` | docs(internal/text): comments say what the code does, without history ids | `main` |
| `f987d5d2` | docs(tools/apipartition): comments say what the code does, without history ids | `main` |
| `0e6bb494` | docs(tools/archcheck): comments say what the code does, without history ids | `main` |
| `4ab30150` | docs(gate/runner/rows): comments say what the code does, without history ids | `main` |
| `e525d730` | docs(gate/bench): comments say what the code does, without history ids | `main` |
| `32c9f8d6` | docs(gate/baseline): comments say what the code does, without history ids | `main` |
| `cf0baa29` | docs(gate/coverage): comments say what the code does, without history ids | `main` |
| `229289ed` | docs(gate/canary): comments say what the code does, without history ids | `main` |
| `87cd44fb` | docs(conformance): comments say what the code does, without history ids | `main` |
| `7c5a865f` | test(gate/runner/tests): comments say what the tests do, without history ids | `main` |
| `6a55cb2e` | test(internal/playback): comments say what the tests do, without history ids | `main` |
| `6b14c11f` | test(internal/runtime): comments say what the tests do, without history ids | `main` |
| `3860c2c7` | test(cep): TestDeployAfterCloseIsErrClosed is removed; the closed-runtime Deploy test and the stuck-sink Close test hold its checks | `main` |
| `480105ac` | test(cep): TestCvBuildInfoAndErrors splits into ReadBuildInfo's test in cep_test.go and DeployError's text test in diagnostic_test.go | `main` |
| `c2afba81` | test(cep): the recording and allocation tests build their plan through the shared parse-validate-build helper | `main` |
| `f4ca9fbb` | test(cep): the agent-event rows helper is named fcAgentEvents | `main` |
| `5f664914` | test(cep): the binding and table helpers move beside their tests under plain names, the failing recording writer beside its test; the expect sandbox test and Close's deploy refusal move to expect_test.go and lifecycle_test.go | `main` |
| `9335eb71` | test(cep): the closed-runtime deploy tests join lifecycle_test.go and the factory-free expect-stage tests expect_test.go; boundary_test.go is row_test.go; the table-row, app-in-state and unbuilt-feature names say what they are | `main` |
| `78a85fc8` | test(cep): the hostile-input and coverage tests join the files of what they test under names that say what each asserts | `main` |
| `3e369b7d` | test(cep): the plan, type-program, inmemory-factory and expect-free-example helpers join helpers_test.go and the expect-stage factory helpers expect_helpers_test.go; the agent-event row helper is fcAgentEvent | `main` |
| `af45ad6b` | test(inmemory): the Source's parked-Push Close and second-Open tests open source_test.go | `main` |
| `449f118c` | test(inmemory): the Source's tests join source_test.go and the Sink's sink_test.go under names that say what each asserts; the shared helpers are helpers_test.go | `main` |
| `2dc06f5a` | test(io): the constants test is named for what it asserts: the Mode and Type constants match the spec | `main` |
| `da908a9c` | test(runtime): TestActivateRacingRemoveOfAnInactiveApp is removed; TestBreakitActivateRacesRemove holds each of its checks | `main` |
| `1ce8a389` | test(runtime): TestStartRefusesSchemaNameMismatch is removed; TestValidateAppRefusesEachMalformedRule's schema-stream case holds its check | `main` |
| `794c1972` | test(runtime): TestBkSendAdmitsNullInRequiredAttribute is removed; TestSendRefusesANullRequiredAttribute's required case holds its check | `main` |
| `974661a1` | test(runtime): the emit-on-an-unknown-stream test checks its child ran it, so a -test.run pattern that selects nothing fails | `main` |
| `8378101c` | test(runtime): the race rounds, the two-call race and the pass-through Add are named for what they do; the two helpers join the new helpers_internal_test.go | `main` |
| `c9cabc47` | test(runtime): TestBkFailedRedrainReopensSend is removed; the failed-redrain test in redrain_test.go holds each of its checks | `main` |
| `c788d3bf` | test(runtime): the malformed-rule table's schema-stream case carries its own edit; the loop's name match is gone | `main` |
| `0a9cfe7c` | test(runtime): the second Close's already-past deadline is the Unix epoch, not the event-time fixture read as a wall clock | `main` |
| `1d74dd88` | test(runtime): the closed-runtime table checks Tick, TableWrite, Drain and Stats too; the three after-Close copies in the Close, ticker and traffic tests are dropped | `main` |
| `a3720dbf` | test(runtime): the every-key-type test takes the per-type table on 1 and 4 shards; TestCvKeyTypesIndependentOfShards merges into it | `main` |
| `51e3bb6d` | test(runtime): the Activate-by-state table drops its drained row, which the drained-app Activate test holds; the admission table takes the not-on-arrival row | `main` |
| `b64a62a3` | test(runtime): the emitting test app and the attribute helper are named for what they make; the app joins helpers_test.go | `main` |
| `b91478f6` | test(runtime): the shared recorder, router and route-stop helpers and the starting rows join helpers_internal_test.go, the hot path's bench world hotpath_helpers_internal_test.go; the moved helpers that had prefixes are named for what … | `main` |
| `2acabb0f` | test(runtime): the history-named Drain, boundary, sync and lifecycle tests join the files of what they test; the boundary checks are boundary_internal_test.go, routeKey's tests keys_internal_test.go and the Close-deadline test … | `main` |
| `64cfc5d6` | test(runtime): the history-named admission, goroutine-helper and recorder files and the package-runtime bench file take names for what they hold; the recording replay test joins sync_test.go | `main` |
| `945f8f8a` | test(runtime): the hand-off allocation test and the package-runtime table-write bench take file names for what they hold | `main` |
| `9827cffd` | test(runtime): the keyed echo app, the expired context, the goroutine wait and the lifecycle world join helpers_test.go; the helpers that had prefixes are named for what they make or do | `main` |
| `4bd65c20` | test(runtime): the close-gate, deadline and router-intake worlds join helpers_internal_test.go and the bench's events and key cases hotpath_helpers_internal_test.go, the prefixed helpers named for what they make or do | `main` |
| `6ef4b90d` | test(runtime): the break-it and coverage tests join the files of what they test under names that say what each asserts; the allocation pins and the hot-path router are named for what they pin and build | `main` |
| `4aef1e71` | test(runtime): the facade tests join runtime_test.go and the lifecycle and router-intake tests are named for what they assert | `main` |
| `73f1f5d8` | test(runtime): the history-named recorder, lifecycle-race, close-gate and sync tests join the files of what they test under names that say what each asserts; the key and deadline tests are named for what they assert | `main` |
| `4ad0f5bd` | test(runtime): the redrain, Start-panic, boundary, route-key and close-gate tests join the files of what they test under names that say what each asserts; the build tests are build_internal_test.go | `main` |
| `58bcaf9a` | test(runtime): the history-named tripwire tests are stats_test.go; the outbox-high, saturation and timer-table tests and the burst app are named for what they assert and make | `main` |
| `45f4e414` | test(runtime): the failure messages say why instead of citing design sections, owner answers and review ids; the close-deadline test's planted fault loses its file prefix | `main` |
| `cea76035` | test(playback): TestReaderRefusesAnEventWithAnEmptyBatch is removed; TestReaderChecksAnEventsKeys' present-but-empty-batch case holds its check | `main` |
| `22e5f281` | test(playback): TestIngestFlagDeclaredStream is removed with its declared-only program; TestIngestFlagUndeclaredStream's SD run holds its checks | `main` |
| `ce3d00ba` | test(playback): the object-value refusal leaves the AppendEvent allocation test for TestAppendValueRefusesAnObjectThatIsNotText | `main` |
| `0cb6714f` | test(playback): the live-equals-replay tests read their recordings through the built plan's app, not a hand copy | `main` |
| `95676653` | test(playback): the internal reader tests' helpers are named for what they hold and do, not with a review prefix | `main` |
| `ce1586c1` | test(playback): the reader fault cases and the payload-fault message drop their review and decision ids | `main` |
| `a821d603` | test(playback): the invalid-app test keeps only its NewDriver half, as TestNewDriverRefusesAnInvalidApp; NewReader's refusals are TestNewReaderRefusesAnAppItCannotRead's | `main` |
| `fdaf0602` | test(playback): the reader tests' fixtures are named for the lines they hold, and the replay-stop test's second driver for what it does | `main` |
| `9f074f9f` | test(playback): the two overflow tests check each run through one shared checkOverflowRun instead of two copied closures | `main` |
| `68c71c53` | test(playback): the schema and string-value helper copies merge into ldSchema and ldStr | `main` |
| `f2d12e7e` | test(playback): the shared playback test helpers are named for what they are and do, not with a file or review prefix | `main` |
| `0cebca64` | test(playback): the divergence-text tests join verdict_test.go, the divergence-choice tests expect_verdict_internal_test.go and the on-arrival purge tests' program onarrival_purge_test.go, under names that say what they are | `main` |
| `391ea7c0` | test(playback): the shared helper files are named for their topics, the internal and reader helpers have files of their own, and the live-equals-replay program and ingest log entries are named for what they hold | `main` |
| `e37fbf48` | test(playback): the reader helper that reads a log to its first error is readAll | `main` |
| `605c6e5a` | test(playback): the reader, replay and round-trip edge cases leave breakit2_test.go for reader_edges, replay_edges and encode_roundtrip under names that say what each asserts; the d1 tests join onarrival_purge and driver_outputs | `main` |
| `720a2834` | test(playback): the replay harness helpers and the program-replay helpers are named for what they are, and the program-replay helpers get program_helpers_test.go | `main` |
| `4fd39fef` | test(playback): the encoder fixtures' instants are named by their offset from enT0, and the internal value and table-app helpers for what they build | `main` |
| `112cbfa8` | test(playback): the driver-output, trace-determinism, encoder, allocation and benchmark tests are named for what each asserts or measures, in files named for their topics | `main` |
| `9a16c20a` | test(playback): the oracle, trace and record-aliasing tests and their helpers are named for what they assert and hold, and the internal recorder test file is recorder_internal_test.go | `main` |
| `6d60482f` | test(playback): the reader's line and envelope edge cases join reader_edges_test.go as TestReaderReadsOrRefusesEachLineAndEnvelopeEdge, the envelope schema test is TestEnvelopeSchemasAreValid, and the reader helpers are named for what … | `main` |
| `c727c6d0` | test(playback): the playback tests' failure messages, program comments and a program file name drop their design, review, owner and sprint ids | `main` |
| `a90034c3` | test(cep): the two-app drain test is named for what it asserts: an app runs while another drains on a held sink | `main` |
| `aba32caf` | test(runtime): the recorder's intake, error and full-queue tests join recorder_test.go, and the recorder double and its app join helpers_test.go | `main` |
| `47b04cdf` | test(runtime): the Activate-racing-Remove test is named for what it asserts: Activate either wins or is ErrRemoved | `main` |
| `2482991f` | test(playback): the tests that move to the runtime package and the program, sync, table, time and row helpers they share are named for what they assert and make | `main` |
| `d272535b` | test(playback): the live-run helpers are named for what they run, start, replay and compare, not with a review prefix | `main` |
| `2f69cdb0` | test(playback): the recording-limit and recorder tests are named for what they assert, in recording_limits_test.go and recorder_test.go, and their programs and recorder doubles for what they are | `main` |
| `7c1e2111` | test(playback): the live error-semantics and invisibles-flag tests are named for what they assert, in live_error_semantics_test.go; the zero-width-space and attribute helpers join live_helpers_test.go | `main` |
| `0cdabfea` | test(playback): the tripwire test is named for what it asserts and joins tripwire_test.go, the determinism-golden test joins determinism_test.go, and the multi-part key tests' helpers are named for what they build and check, in … | `main` |
| `4896af14` | test(playback): the multi-part key tests' sort helper is sortedStrings, not a name local variables shadow | `main` |
| `e0429970` | test(playback): the seeded corpus's helpers are named for what they hold, generate and run | `main` |
| `41ff833e` | test(playback): the seeded corpus's file is rule_corpus_helpers_test.go, and the determinism proofs plant its anchor there | `main` |
| `9ad0ab76` | test(playback): the recording-stamp and recording-backpressure tests join recording_stamps_test.go and recording_backpressure_test.go; the stamp clock is nowFromStamps | `main` |
| `efdfe169` | test(playback): the overflowing-recording test joins recording_backpressure_test.go, and the duration and timestamp overflow test, named for what it asserts, is rule_expression_overflow_test.go | `main` |
| `dbe706a8` | test(playback): the integer overflow test joins rule_expression_overflow_test.go, its program, events and key helper named for what they are | `main` |
| `ae6cf856` | test(playback): the divergence-text tests join verdict_test.go, verdict.go's internal tests are verdict_internal_test.go, and the sandbox-fault chain tests expect_internal_test.go | `main` |
| `117303e5` | test(runtime): the Sync path's allocation and rate-limit tests and the concurrent on-arrival test move from playback to runtime, which they test; the program helpers they use are copied | `main` |
| `7d9d2edf` | test(runtime): the Close-during-traffic test checks every entry point of either app is ErrClosed after the race, through the helper the closed-runtime table now calls | `main` |
| `dcbb34a4` | test(cep): the writer-from-a-panicking-fill test joins its twin in row_test.go | `main` |
| `3025c31e` | test(inmemory): the Sink's every-output Canonical and Values test moves to io/inmemory with the facade helpers it calls copied | `main` |
| `17f52950` | test(playback): the tests build their programs under names without a review prefix; the lagging-stream and duration-overflow programs are named for what they hold | `main` |
| `5f90039e` | test(inmemory): the every-output Canonical and Values test is TestSinkKeepsEveryOutputsCanonicalAndValues, named like its Sink siblings | `main` |
| `96844739` | test(runtime): the live error-semantics and invisibles-flag tests move from playback to runtime, which they test; the live-run helpers they use are copied | `main` |
| `8a6f2da0` | test(inmemory): the Source tests push the one forwarding program's rows and park on one context type; a row helper for a removed program and an os keep-alive are gone | `main` |
| `0da11892` | test(clock): the virtual-floor test compares the floors it moved with maps.Equal; the hand-written mapsEqual is gone | `main` |
| `3986797a` | test(clock): the view tests use the package's ev and negInf; their v-prefixed copies are gone | `main` |
| `dbe7da8a` | test(clock): breakit_test.go splits into walk_property_test.go and registry_model_test.go under names that say what each test asserts; the firing test joins timers_test.go; the item helpers are released, fired and discarded | `main` |
| `230ff5cb` | test(clock): the rule-clock, stream-registry, quiet-floor and timer-contract tests are named for what they assert; keyOf is evKeyOf | `main` |
| `aaf99737` | test(expr): the break-it, arithmetic and timestamp-difference tests, the expression builders and the overflow and membership helpers are named for what they are | `main` |
| `cdf97d1f` | test(expr): the break-it tests join nodes_test.go and member_test.go and the registry tests registry_test.go; the shared builders and the overflow operands are helpers_test.go; the s3_2c files are named for what they test | `main` |
| `cecfee06` | test(expr): the runtime-error, allocation and runnable tests are named for what they assert; must is mustEval; dur, ts, text and mustEval join helpers_test.go | `main` |
| `27ef9725` | test(metrics): the counter test is named for what it asserts: Sum adds each counter across shards in declaration order | `main` |
| `2245785b` | test(model): the partition-key test is named for what it asserts and moves to model_test.go, out of the canonical-encoding file | `main` |
| `3a524434` | test(model): the canonical-encoding tests are named for what each asserts; object is rawMembers | `main` |
| `b442100d` | test(partition): the two resident-key allocation tests merge into one table test, a string key on one input and a -0.0 float key on two, each also checking its timers and that the key stays resident | `main` |
| `2bb45d8d` | test(partition): the break-it and panic tests use the package's str and second; their bkStr, pnKey and pnSec copies are gone | `main` |
| `6e2685e1` | test(partition): the object-key, on-arrival and timer-free tests join rule_test.go, onarrival_test.go and panic_test.go; their one-test files are gone | `main` |
| `9147d498` | test(partition): the walk-frequency, batching and end-of-input tests are named for what they assert, and so are the walk-log, arrival and record helpers | `main` |
| `4589aac6` | test(partition): breakit2_test.go is walk_frequency_test.go and takes the batching test; the arrival body and its check join helpers_test.go | `main` |
| `ad389771` | test(partition): the step-contract, key, refusal, timer-check and hundred-key tests are named for what they assert; the record helpers N, Ev and Tm are bornRec, releasedRec and firedRec | `main` |
| `0790c17a` | test(plan): the then-off-target test checks only an unknown stream; another stream's name is the first-fault test's row | `main` |
| `1f4d23ba` | test(plan): the expect-block helpers are named for what they do: buildRuleWithBlock and blockRefusal | `main` |
| `363378aa` | test(plan): the expects test reads the given time as pqTs(pqT0); the at closure, only ever called with 0, is gone | `main` |
| `a32427e2` | test(plan): the expect-block coverage tests join expect_test.go and the unknown-key-attribute test joins the unchecked-partition file; their one-topic files are gone | `main` |
| `cc56d94f` | test(plan): the shared build, value and run helpers and the expect-block declarations are named for what they are | `main` |
| `cfea275f` | test(plan): internal_test.go splits into body_internal_test.go and plan_internal_test.go, the body's event and null helpers join body_helpers_test.go, and literalvalue_test.go is expect_value_internal_test.go | `main` |
| `f31f1d71` | test(plan): the rate-limit, example and build tests and the shared helpers are named for what they assert or do | `main` |
| `17db1796` | test(plan): the expects test's subtests are named for the example blocks they check, the build and body tests' failure messages drop owner and design citations, and their sources are named body.cep, rate.cep and build.cep | `main` |
| `e1699f15` | test(table): the break-it tests join set_test.go and table_test.go, beside the tests of what they check | `main` |
| `ddf483ba` | test(table): the break-it tests are named for what they assert, the two-column helpers twoColumnTable and twoColumnRow, and the race test's size generationSize | `main` |
| `98d804cb` | test(table): the snapshot and check-value allocation tests are named for what they assert; the value helpers i, f and b are intv, floatv and boolv, and ok is mustOK | `main` |
| `8398de6f` | test(text): the edge-case test joins text_test.go; breakit_test.go is gone | `main` |
| `643bacdb` | test(text): the edge-case test is named for what it asserts: IngestFlags flags the edge classes and reads malformed UTF-8 as U+FFFD | `main` |
| `a39d8715` | test(text): the Unicode-version, reference-example, class, malformed-UTF-8 and oracle tests are named for what they assert | `main` |
| `98300e64` | test(validate): the negative-override break-it test becomes the rate-limit case of the negative-bound test; s3_2c_breakit_test.go is gone | `main` |
| `4a8ad85d` | test(validate): the fix-round test splits into the stream-keyed-twice test and the own-key-is-never-nullable test in partition_keys_test.go, sharing checkCodes | `main` |
| `0051e197` | test(validate): the two-steps-one-producer cycle case leaves the operand test and joins TestCycle's table | `main` |
| `9d373680` | test(validate): the operand cases' pieces are idleTimeClause, givenTs and patternTail, the finding-position type findingAt, and the two pattern builders patternWithFilter and patternKeyedBy | `main` |
| `1935ba05` | test(validate): the ttl-0, second-producer and bare-capture-name rows leave the one-finding and findings tables; the operand test's richer twins keep their checks | `main` |
| `bd805a2d` | test(validate): the corpus, eval-program, findings, harness, cycle, Go-built-model and duration-text tests are named for what they assert, and so are the plain-rule, codes, ttl-pattern and negative-codes helpers | `main` |
| `3572cde3` | test(validate): units_test.go is check_test.go, the corpus tests open corpus_test.go, the shared helpers join helpers_test.go, and the s3_2b_2 and s3_2c_negative files are named for what they test | `main` |
| `f51bc350` | test(validate): the four-rule case of the cycle test is named for what it shows: the cycle starts at its earliest rule | `main` |
| `2b1419b4` | test(validate): the counter-program test is named for what it asserts: each counter program raises its one finding | `main` |
| `6afc72e1` | test(validate): the hiding cases, grouped-key messages and harness program names drop their survey ids and design citations | `main` |
| `5bd7409b` | test(expr): the Appendix F drift test is named for what it asserts: each planted drift is named | `main` |
| `1a126856` | test(playback): the partition-key test is named for what it asserts: validate.Check refuses a stream keyed twice in one partition clause; its program is streamKeyedTwiceProgram | `main` |
| `a7a0daea` | test(playback): the rate-limit purge test is named for what it asserts: a purge clears the rate-limit anchor; its program is keyedRateLimitProgram | `main` |
| `5a79b232` | test(validate): the stream-keyed-twice partition test and its program move from the playback package to validate's bounds_test.go, beside the check they pin | `main` |
| `052e2a6b` | test(plan): the rate-limit purge test builds its program through plan's own buildChecked; the copied playback build helper is gone | `main` |
| `90a884da` | test(validate): the stream-keyed-twice test of bounds_test.go is removed with its program; TestCheckRefusesAStreamKeyedTwice holds its checks | `main` |
| `9a35397c` | test(conformance): the notbuilt.json loader joins notbuilt_test.go, its tests named for what they assert; the refusal formatter says what it does | `main` |
| `8cb97b51` | test(event): the walker compare's string and int panic catchers are one generic walkerTry | `main` |
| `72eafd51` | test(event): BenchmarkScannerValue runs one sub-benchmark per input through benchScannerValue, which checks each is accepted whole | `main` |
| `effecaa7` | test(event): TestNewSchemaNamesTheFirstFault's two inputs become rows of TestNewSchemaFirstBrokenRuleWins, which now pins a row's whole message | `main` |
| `10a0ca1f` | test(event): the decode, generator and oracle helpers open decode_helpers_test.go, generator_helpers_test.go and oracle_helpers_test.go under names that say what they are; the shared leaf inputs open helpers_test.go | `main` |
| `3117ffae` | test(event): the break-it, round-2 and extra tests join decode_test.go, object_test.go, schema_test.go and order_test.go, the generator's test generator_test.go and its methods generator_helpers_test.go; the allocation and oracle … | `main` |
| `da3c1788` | test(event): the encoding/json oracle, a helper library with no test, joins oracle_helpers_test.go; the decode-case builders ok and bad are accepts and rejects | `main` |
| `f03f0c1b` | test(event): the event package's operand, reference, allocation and schema tests are named for what they assert; the leaf and shape inputs join helpers_test.go | `main` |
| `6201c045` | test(event): the event tests' failure messages and case names say what they check instead of citing design sections, review ids and case numbers | `main` |
| `166e3f4e` | test(parser): the whitespace-only notations join TestFirstExpectedReadsEachNotation's table; their one-case test file goes | `main` |
| `08c78726` | test(parser): TestValidCorpus reads the one corpus list, corpusFiles, so the generated torture files its comment names are parsed too | `main` |
| `f5cefdb4` | test(parser): the fragment rule and fix tests hold their faults through one helper, assertFaults | `main` |
| `7c7f26df` | test(parser): the fragment fault anchors format their line with strconv.Itoa; the hand-written itoa goes | `main` |
| `ddbbadca` | test(parser): the leftover-placeholder check matches with the detector's own anglePattern instead of a copy of it | `main` |
| `f4213d8f` | test(parser): the parse-error tests' base programs and their editor are patternProgram, windowProgram and editProgram | `main` |
| `f66c7ee6` | test(parser): the 25 operand rows that repeat a contract row exactly go; each contract twin names the operand it also covers | `main` |
| `d376bf72` | test(parser): the corpus floor is a named constant, minCorpusFiles, saying what a short count means | `main` |
| `916bd1eb` | test(parser): vscTokens takes the code tokens, as jpShape does, and its two tests pass it the result's tokens | `main` |
| `a6192ed6` | test(parser): the slash-decimal and pragma tests open lexer_test.go under names that say what they assert | `main` |
| `ac660538` | test(parser): the grammar-quantifier break-it test strips quoted tokens with the shared pecQuoted instead of its own copy of the pattern | `main` |
| `720c891f` | test(parser): the break-it, known-issue, fix-rule and first-expected tests move to the files of what they test (fragment_markdown, fragment_register, fragment_parse, fragment_placeholders, lexer, grammar_lark, fixtext, bareduration, … | `main` |
| `6a355597` | test(parser): the smallest-int tests join smallest_int_test.go, and the parse-error helpers are named for what they hold | `main` |
| `794df05f` | test(parser): the parser's corpus, lowering, rule-word, join-pragma and parse-error tests and their row helpers are named for what they assert | `main` |
| `1f4c99e3` | test(parser): the parser tests' failure messages and case names say what they check instead of citing review ids, case numbers, line numbers and history file names | `main` |
| `b2f32d81` | test(parser): the bracket-placement and verbatim-token tests check code, place and message start through one helper, checkParseErrorPrefix, instead of their own copies | `main` |
| `4a4c19ef` | test(parser): the join-pragma tests' token renderer opens helpers_test.go as tokenShapes | `main` |
| `5b567af9` | test(parser): the lexer tests render tokens through the shared tokenShapes; their copy, vscTokens, goes | `main` |
| `db119e82` | test(apipartition): the declaration-printing and method-entry tests join main_test.go under names that say what each asserts; the goldens' method check is golden_test.go | `main` |
| `0846352f` | test(apipartition): the delta test is named for what it asserts: a different golden prints the API delta | `main` |
| `b38dbbe5` | test(archcheck): the build-constrained-file and unused-testhygiene break-it tests are removed; TestFixCasesBuildConstraints and TestFixUnusedTargets hold their checks | `main` |
| `21ae1b2c` | test(archcheck): the dead-verdict break-it test's two inputs join TestFixCasesLiveVerdicts' dead table, where each is checked exactly; the break-it test is removed | `main` |
| `2b280c87` | test(archcheck): the cli tables of TestCLI and TestFixUnusedTargets share one case type and one runner, which keeps the one-line rule for an internal error | `main` |
| `d5e38cdd` | test(archcheck): the second-import-name, dot-import and Lit-prefix tests join the purity, fence and clock tests under names that say what each asserts; the check helpers and the module prefix are named for what they hold | `main` |
| `be546e4f` | test(archcheck): archcheck's tests are main_test.go, each named for what it asserts, and the helpers for what they hold | `main` |
| `803dadec` | test(archcheck): two subtests are named for what they check: an operator package may not import time, and -cases on a missing file | `main` |
| `5626bafe` | test(shape): the corpus floor is a named constant and its failure says the floor, not a history count | `main` |
| `a2a835b3` | test(conformance): the expect-block tests join conformance/expect_test.go and the UTF-8 source test conformance/lexical_test.go, with their helpers in expect_helpers_test.go | `main` |
| `9abb2d07` | test: the root's remaining expect helpers join expect_helpers_test.go; expect_s3_3_2_test.go goes | `main` |
| `c1b19e87` | test(conformance): the corpus count is wantCorpusFiles, named for what it counts | `main` |
| `f247a7ef` | test(parser): the fragment check's arrow-before-absence pattern, finder and check, and its keyword test, are named for what they hold | `main` |
| `734f7344` | test(parser): the rules table's test joins the Markdown reader's tests as TestCheckMarkdownReportsEachRulesFault, and the research test's arrow-before-absence predicate is isArrowBeforeAbsence | `main` |
| `71f93d34` | test(archcheck): the generated-header test joins main_test.go as TestIsGeneratedIgnoresAMarkerAfterThePackageClause; breakit_s11c2_test.go goes | `main` |
| `bab09d6c` | test(event): the empty-attribute-list refusal of NewSchema moves from playback to the event package's schema tests | `main` |
| `95ab6f40` | test(event): the rule-sentinel helpers join schema_test.go, beside the tests that read them; event_extra_test.go goes | `main` |
| `c1adf9e1` | test(parser): the fragment check's machinery opens five fragment_&lt;topic>_helpers_test.go files, one per part it serves; fragment_test.go keeps the real documents' check | `main` |
| `ba381fde` | test(parser): corpusFiles fails when a corpus pattern matches no file, and its floor is the corpus's 45 files | `main` |
| `37cb3f2d` | test(expr): the builder of an attribute reference with a qualifier is qualifiedAttrRef, beside attrRef | `main` |
| `12b5fc8e` | test(partition): the walk-frequency bodies are textLogBody, which logs each callback as text, and allocFreeBody; the per-key state is pendingTimers | `main` |
| `5a2df12f` | test(playback): the reader tests' inputs are endlessReader, a line with no end, and failingReader, which fails after its text | `main` |
| `24a10c40` | test(runtime): the body that is a plan.Counted with fixed stats is countedBody | `main` |
| `7eb88ae0` | test(cep): the recording writer whose every write fails with disk full is fullDiskWriter | `main` |
| `9b710b8e` | test(runtime): the unknown-stream Emit test is named for what it asserts: the process stays running | `main` |
| `cf5520f1` | test(runtime): the environment variable that marks the unknown-stream test's child process is RUNTIME_TEST_CHILD | `main` |
| `6ed9246a` | test(runner): the vulns row tests import the clock, build lists and database builders from support_vulns | `main` |
| `f7d45ade` | test(runner): the row tests whose names said too little are named for what they assert, and their constants for what they hold | `main` |
| `d5027499` | test(runner): the SIGCHLD reset test leaves the wrapper tests for a Start class, named for rows.start | `main` |
| `cecf0926` | test(gate): the runner's break-it and fix-round test classes are named for what they assert | `main` |
| `d07f90ea` | test(gate): the runner's break-it and fix-round tests are named for what they assert | `main` |
| `310715c4` | test(gate): the staged-rename dirty count is its own Dirty test class, apart from the law-path liveness test | `main` |
| `bc07dafb` | test(gate): the ruff-ban and stopped-pytests break-it modules are named for what they test, and the interrupt, law-marker and not-built tests for what they assert | `main` |
| `6241e740` | test(gate): the ruff-ban, stopped-pytests and row-scope break-it classes and tests, and the support-world and witness classes, are named for what they assert | `main` |
| `06e2d721` | test(gate): the row-scope module is named for what it tests, and the aging, anchors and teeth classes, tables and tests for what they assert | `main` |
| `ddbe6f13` | test(gate): gomods.run_status's test joins GomodsRun, named for what it asserts | `main` |
| `f788e52c` | test(gate): the allowlist field, fault, check and size-clean classes and helpers are named for what they assert | `main` |
| `4b8bb03b` | test(gate): the suppressions and step tests, the verdict-precedence class and the printed-part context helper are named for what they assert | `main` |
| `a5b09c4d` | test(gate): the real-clock module is named for what it tests, and the runner's scope, clock, deps, law and worker tests for what they assert | `main` |
| `e4e277dc` | test(gate): the go-test row module is named for what it tests, and the footer and build-info tests for what they assert | `main` |
| `83c3d0e0` | test(gate): the pyshim refusal tests and their helper, and the vulndb copy-check and pseudo-version tests, are named for what they assert | `main` |
| `19c3a46e` | test(gate): the summary-building class and its offset-clocks footer test are named for what they assert | `main` |
| `0febfcaf` | test(gate): the docsync row-process test class is named for what it runs | `main` |
| `741676f4` | test(gate): the runner support's rowfix command and runner thread are named for what they are | `main` |
| `25a57bb0` | test(gate): main's real-part tests are their own RealParts class; SupportWorld keeps the support-world git test | `main` |
| `678a9e8f` | test(gate): support.py's world and witness tests move to test_support.py, and the deps built-mark tests to test_deps.py | `main` |
| `c18bc2de` | test(gate): the replace-approval tests call deps.compare through Compare's own helper | `main` |
| `26a26200` | test(gate): the real-tree teeth pin reads each Python proof file once and the module's REPO | `main` |
| `a0c7edfe` | test(gate): the pin tests copy the pinned document with copy.deepcopy | `main` |
| `bc462950` | test(gate): the plan-rows test that repeats the sprints pin is removed; test_sprints_pin holds its check | `main` |
| `2bffe268` | test(gate): the vulns row's Scan world holds no test, so Exempt and UnreadableCopyFile no longer re-run its two; they are VulnsScan's | `main` |
| `9daabc6b` | test(gate): the commented-heading ref test is removed; test_anchors' heading-beside-a-comment test holds its check | `main` |
| `4c6f7ad8` | test(gate): the nolint variant spellings are GOLANGCI rows and GoDirectives checks, EXACTLY is WRITE, and the duplicate not-enabled test is Check's | `main` |
| `9f972891` | test(gate): the aging and known-issues real-tree tests read the tracked Markdown through support.tracked_markdown_reader | `main` |
| `a3004a97` | test(gate): the baseline break-it test classes are named for the code they test: Format, Main and RunTier1 | `main` |
| `655aa185` | test(gate): the bench tool tests and their classes are named for what they assert and run, not for review steps or waves | `main` |
| `21184639` | test(gate): the gorun tests' 60 s ceiling base is named TimeLimitedTest | `main` |
| `25a0ed35` | test(gate): the proof drivers' tests and constants are named for what they check and hold, not for sprint ids, review steps or corpus numbers | `main` |
| `9cf41cfb` | test(gate): the smells driver's config helper is named for what it edits: edit_golangci_config | `main` |
| `5e26bdd3` | test(gate): the api driver runs the pinned go through support.tool_executable instead of its own pinned_go | `main` |
| `dfc4ca2d` | test(gate): the parity hand-off test plants its one-byte flip with flip_one_byte, its mode kept; rewrite_same_size is gone | `main` |
| `06e9ce18` | test(gate): the gorun tests check a process is gone through support.alive | `main` |
| `159e7607` | test(gate/toolchain/tests): the FIFO tests' classes and methods say what they assert, without the review id | `main` |
| `3b7a735d` | test(gate/toolchain/tests): the toolchain tests and their helpers are named for what they assert and do, and the FIFO tests' module for what it tests | `main` |
| `87a537a2` | test(gate/canary/tests): the canary tests are named for what they assert, and the pin tests' module for what it tests | `main` |
| `03a33cfa` | test(gate/ci/tests): the CI generator's tests, constants and helper are named for what they assert and hold | `main` |
| `dec9f43f` | test(gate/hooks/tests): the hooks' tests and their helper are named for what they assert and do | `main` |
| `14976e17` | test(gate/coverage/tests): the coverage tests' driver-count test and fix line are named for what they assert and hold | `main` |
| `da7963c8` | test(gate/toolchain/tests): the two temp-directory tests of archive_pins record mkdtemp through one helper | `main` |
| `ceccfd27` | test(gate/toolchain/tests): the hand-off reader's realpath, repin and failed-details cases are tests of their own instead of subtests run by name | `main` |
| `f81cb9de` | test(gate/toolchain/tests): the toolchain-line tests read tools.json's go through one module helper, go_pin | `main` |
| `a48bee13` | test(gate/ci/tests): the apidiff history test is removed; the merge-base rows test checks the same render for apidiff, and the nightly aging test the same fetch-depth lines | `main` |
| `75dc13e9` | test(gate/toolchain/tests): the one-byte flips of the parity and exec-gate tests go through one support helper, flip_byte | `main` |
| `bed5a06e` | test(gate/canary/tests): the left-running-processes break test is removed with its module; the reason tests check the same record shape exactly | `main` |
| `f10eec14` | test(runner): the pytests rows' world, its passing module and its wrapper command are named for what they hold | `main` |
| `05115a23` | test(runner): the row tests import the pytests rows' world, its passing module, wrapper command, registry row and soundness lines, and the pinned smells config, from support_rows | `main` |
| `55f28218` | test(runner): the law delta, git and break-it tests take the test commits' git identity from the support module | `main` |
| `4cdceab3` | test(runner): the law, law delta, git and deps-row break-it tests join the modules of what they test | `main` |
| `fc6b01c4` | test(runner): the vulndb tests take the synthetic OSV entry builder from support_vulndb | `main` |
| `d659b7f0` | test(runner): the vulns and deps tests take the copy check's fixtures, the fixed clock and the deps register's builders from their support modules | `main` |
| `fedb11d3` | test(runner): the apidiff row's package-removal and module-rename tests join the apidiff row's tests | `main` |
| `d1156278` | test(gate/toolchain/tests): the stamp-write failure test's module is named for the vulndb fetch refusals it checks | `main` |
| `9b623bda` | test(gate/coverage/tests): the hand-derived classification lines are copied to the coverage tests' support module | `main` |
| `10e6c65f` | test(gate/coverage/tests): the classify and main tests read the classification lines from the support module, so test_main imports no test module | `main` |
| `da7ca65d` | test(gate/toolchain/tests): the vulndb fetch tests read their fixtures from support_vulndb_fetch, so no fetch test module imports another | `main` |
| `c3c7d53a` | test(gate/toolchain/tests): the parity, FIFO, hand-off and tree-digest tests take the parity harness from support_parity, so none imports test_parity | `main` |
| `39d5d0c4` | test(gate/toolchain/tests): exec_gate's tests are ExecGate, and Exec keeps the pinned interpreter and the recording execv they run on | `main` |
| `9a5b7a9f` | test(gate/toolchain/tests): the truncated-archive tests take the block size from tarfile and the tool's home from manifest.tool_home | `main` |
| `87e1bca7` | test(gate/toolchain/tests): the toolchain-line tests' own test under a Go move lives beside them, so canary's tests import no toolchain test module | `main` |
| `aeabd746` | test(gate): the expect driver runs go list through support.tool_executable("go"); its copy, go(), is gone | `main` |
| `c3be5b53` | test(gate/baseline/tests): the regen parse, main and Tier-1 edge cases join test_regen as Parse, MainRefusals and RunTier1 | `main` |
| `3648cbfc` | test(runner): the unit row's tests are UnitWrapper, and Unit keeps the sources and the row run that the race and cpu tests read too | `main` |
| `90291df7` | test(runner): the Go rows' and the race row's tests take their worlds from support_go_rows, so no race test module imports test_rows_go | `main` |
| `cb680048` | test(gate): the not-built driver's test of a marker past the listed sprint is named for that, not for a sprint | `main` |
| `57aecef4` | test(gate/toolchain/tests): the truncated-archive tests join test_install with their tar helper | `main` |
| `b184fb6c` | test(gate/toolchain/tests): the tree-child failure and reaped-group tests join test_tree_digest | `main` |
| `2e9ce0a6` | test(gate/toolchain/tests): the canary's archive-pins tests join the toolchain's test_archive_pins, beside the function they check | `main` |
| `20f95d1a` | test(gate/canary/tests): the summary's break tests join test_commands as SummaryBreaks, with the subtest block they read | `main` |
| `72c4192a` | test(gate/canary/tests): the sort's reason and Go-candidate tests join test_sort, the failure-block and job-row tests test_commands | `main` |
| `21ace130` | test(gate/canary/tests): the Python floor's no-newer-line test joins test_candidate | `main` |
| `2c449cbe` | test(gate/canary/tests): the downloader's tests join test_feeds, and build's naming of its errors test_candidate | `main` |
| `7d1c906f` | test(gate/canary/tests): the summary's job-rule tests join test_summary | `main` |
| `04ef8189` | test(gate/proofs/tests): the proofs row's wrapper tests and the drivers' world tests live with gate/proofs, as test_row and test_world | `main` |
| `fe052b41` | test(gate/toolchain/tests): the vulndb fetch's other refusal tests join test_vulndb_fetch_refusals, with the database they build | `main` |
| `c2105d01` | test(gate/baseline/tests): the regen tests' second corpus file and its rule are named for what they are, not numbered | `main` |
| `b728e4b5` | test(runner): the vulns row's world, its clean database and the entry it holds are copied into support_vulns | `main` |
| `1114cd4e` | test(runner): the vulns row's tests take its world from support_vulns, so no test module imports test_vulns_row | `main` |
| `4efa052f` | test(runner): the vulndb, vulns row and tidy exit-code tests of test_fix_s11c4 join the modules of what they test | `main` |
| `71455e20` | test(runner): the vulns row's hostile-copy and decompression-bomb tests join the vulns row's tests | `main` |
| `60646adb` | test(runner): the waiver, teeth, docsync, known-issue and shim tests of test_breakit_s11c2 join the modules of what they test | `main` |
| `51921a14` | test(runner): the deps register's sprint and ref tests name their context, entry and faults apart from test_deps' own | `main` |
| `0d90bdc3` | test(runner): the deps register's sprint and ref tests join test_deps | `main` |
| `c3f30c2a` | test(runner): the rows package's start test moves to test_rows | `main` |
| `a42a4fd2` | test(runner): the test of a found cell with a longer part number is named for what it asserts | `main` |
| `5638deb2` | test(runner): the not-built test of a marker past the first listed row is named for that, not for a sprint | `main` |
| `24e7e9de` | test(runner): the ruff waiver tests read the committed ruff.toml through pinned_ruff_toml; its second copy in the module goes | `main` |
| `f251341a` | test(runner): the tests of a doc line's headings, fences and marker hunks are named for it: test_law_doc_line.py | `main` |
| `e9f1d812` | test(gate/baseline/tests): the regen tests' first corpus file and its rule are named for what they are, GROUPED_KEYS and ADMIN_SCOPE_GRANT | `main` |
| `a2ef387d` | test(runtime): the last four lifecycle tests stand under headers that say what each tests, an Activate before Close, a Remove another took first, an Activate once Close has begun and a repeated Drain; no section is called Install | `main` |
| `6f2f5529` | test(runtime): two failure messages say what their tests build, a NewBody that returns no body and a removed app's tombstone in the failed add's slot | `main` |
| `8c2c152b` | test(playback): the in-memory recording's and the recorder double's planted errors name the fault, not the helper that gives it | `main` |
| `c59257de` | test(runtime): the frames isParkedInSelect's goroutine must not be under are its parameter excluded | `main` |
| `40b5718c` | test(playback): the live run's order per key is tested in live_per_key_order_test.go; ingest_test.go keeps the ingest step against the driver | `main` |
| `ec18db58` | test(runtime): the router's hand-off, lifecycle, broadcast and stats tests and the shard's message tests stand beside the files they test; router_intake_internal_test.go keeps the intake's | `main` |
| `0eaf6c4f` | test(playback): a recorder that failed is never called again, tested on its own in TestAFailedRecorderIsNeverCalledAgain | `main` |
| `db5065eb` | test(playback): TestRecorderCallOrder holds one scenario, the order of the calls; the failed recorder's is TestAFailedRecorderIsNeverCalledAgain alone | `main` |
| `70effdc3` | test(playback): an output line's attribute is read by decoding the line, in attrJSON; the three hand-written scanners, attrOf's own, keyOfOutput's and outputKey, are gone | `main` |
| `d0856b25` | test(playback): every live run of a log reads one clock of the log's stamps and one feeding loop; the two multi-part key runners, which differed only in the clock, are runLive | `main` |
| `6901a646` | test(runtime): each recorder double's comment says what keeps it apart from the others: no Flush, held records, a held Flush, or no state to measure | `main` |
| `9f410862` | test(playback): the recording kept in memory is memoryRecording, and the recorder that logs its calls is recorderSpy, each call a recorderCall | `main` |
| `5bc4dad3` | test(validate): the two-stream grouped-key program's comment names its own parameters, aAttrs and bAttrs | `main` |
| `d7b4cb19` | test(validate): the comment on the windows of a model built in Go drops a design row's id | `main` |
| `529c4ff3` | test(validate): the stream-graph cases are named by their time clause and producers, with no design row's id | `main` |
| `cd880099` | test(event): the decoder benchmarks' inputs are benchPayload, benchObjects, benchEscapedBodies, benchJSONValues and benchSyntaxFaults; scanSpans scans a payload for its spans | `main` |
| `964f1e21` | test(expr): the Appendix F test is named for what it asserts: expr.Builtins holds the functions SPEC Appendix F lists | `main` |
| `669ee7e5` | test(parser): the register's validator entries are re-run in package parser, beside the register reader they come from | `main` |
| `0900a721` | test(parser): the register's validator-stage entries are read by validatorEntries, each a validatorEntry, unexported | `main` |
| `517a24b8` | fix(playback): the multi-part live run drains once, so a first Drain that returns before its outputs are delivered is seen again | `main` |
| `dd5a7fdf` | test(playback): an output line that writes a member twice is no event's JSON to attrJSON, where the last of the two counted | `main` |
| `9944aa50` | test(proofs): the coverage-inclusion row's two drivers are named for the row: test_coverage_inclusion_below_floor.py and test_coverage_inclusion_no_tests.py | `main` |
| `b0444ba3` | test(runner): the test of a module patching the shim's runner starts the shim with the row's own SHIM_FLAGS, not a copy of them | `main` |
| `f96feabe` | test(runner): the smells row's fixtures are named for what they build: size_exclusion the allowlist entry, golangci_run one run of the linter | `main` |
| `4a3ec44f` | test(runner): the summary tests' locals named old say which records they hold: the replaced one, an earlier attempt's, the current attempt's | `main` |
| `0119bfee` | test(runner): the suppression tests' other two contexts are fixture_ctx with the fields that differ; ctx is repo_resolving_ctx, named for what differs | `main` |
| `db39f7b9` | test(gate/toolchain/tests): the failed stamp write's world is a vulndb- temporary directory, named for what it holds | `main` |
| `27c7bc9a` | test(gate/toolchain/tests): the FIFO tests' hashing thread is hash-call, named for what it does | `main` |
| `616c8804` | test(gate): the vulns driver's tool path is tool_executable, as support's is, and the regen driver's go directory pinned_go_bin_dir | `main` |
| `8e7b81d1` | test(gate): the pinned go's directory is copied into the drivers' support module, beside the other pinned tools' paths | `main` |
| `0d994c92` | test(gate): the vulns and regen drivers find the pinned tools through support; their own copies go | `main` |
| `2e300851` | test(runner): the doc line's tests at a section's boundary join DocLine, and read its flag | `main` |
| `7ad8831e` | test(runner): test_law_doc_line's class is DocLineHeadingsAndMarkers, apart from test_law's DocLine | `main` |
| `b4d2d7ec` | test(runner): test_law's DocLine joins test_law_doc_line, so one module holds the doc line's tests | `main` |
| `0294d2e0` | test(gate/toolchain/tests): the installer's stamp test joins ArchivePinsTest, on the archive its other tests read | `main` |
| `d3f817b0` | test(gate): the conformance row's proofs are ConformancePlanted and the tripwire row's TripwirePlanted, named for the rows they prove | `main` |
| `e5aa70a9` | test(gate): the determinism row's planted failure is DeterminismPlanted, apart from the tripwire row's | `main` |
| `a811eb5f` | test(runner): the apidiff tests on a removed package and a renamed module build on Apidiff's base, commit and output | `main` |
| `5d3b54f1` | test(runner): the summary tests' put_record puts one record in an artifact; set, its old name, hid the builtin | `main` |
| `54102e76` | test(runner): the hostile copies' tests are HostileCopyRow, in _Row's world; the second copy of its set-up goes | `main` |
| `016e309b` | test(runner): the synthetic vulnerability record of the vulndb tests is built by db_entry, named for what it makes | `main` |
| `292e913f` | test(gate): the shim's tests start it with the rows' own flags, so a run that lost -W error turns them red | `main` |
| `9e50acc1` | test(gate): the conformance row's proof driver is test_conformance_planted.py, named for the row it proves; expect, its old name, is no row | `main` |
| `9ec89aac` | test(gate): the determinism row's planted failure has a driver of its own, test_determinism_planted.py; the proofs row's floor counts it, 20 | `main` |
| `22b013fa` | test(gate): the tripwire driver holds the tripwire row's proofs alone; the determinism row's, now in test_determinism_planted.py, goes from it | `main` |
| `19eb51a4` | refactor(gate): the two determinism drivers build and plant their world through one helper, support.plant_nondeterminism | `main` |
| `2b39fcc8` | refactor(gate): the tripwire and determinism drivers build their world through support.copy_playback_world and name the playback package through support.PLAYBACK | `main` |
| `1a33987a` | fix(gate/runner): a path's method that reads the file system is refused at module load however it is called, and the refusal names the call | `main` |
| `3654bff4` | fix(gate/runner): a test module may read the clock as it loads, in every spelling; uuid and random stay refused | `main` |
| `6eb3a428` | fix(gate/runner): the clock's formatting reads, asctime, ctime, gmtime, localtime and strftime, read the moment like the rest of the clock and pass at module load | `main` |
| `78cc51f3` | fix(gate/bench): renamecheck refuses a side without gate/registry.json instead of skipping the row checks | `main` |
| `9219d692` | test(gate): a planted proof runs the move proofs and testlist on a good and a bad commit, in the proofs-5 row | `main` |
| `3261268c` | chore(gate): the testreach row's floor counts the files it covers | `main` |
| `439410c7` | fix(gate/bench): testlist also runs the Python tests that may read a data file the commit changes | `main` |
| `a3b26e10` | test(gate/bench): the move proofs' good-and-bad-commit checks sit beside each tool's tests, and the planted driver that no gate row proves goes | `main` |
| `68be9023` | perf(gate/bench): testlist runs a side's Python test modules several at once, proof drivers within their share of the workers, with the same verdicts as one at a time | `main` |
| `76391438` | fix(gate/bench): testlist lets a Python subtest keyed by a test the map removes go with that test | `main` |
| `a9fb0318` | refactor(gate/bench): the reach rule's past-site table goes; every load-time read and hidden reader is refused, the sprint's history being re-proven only by its tagged tools | `main` |
| `2d67ab1c` | clock: two numbered names in the tests say what they hold | `main` |
| `d7c35909` | text: the tests' helpers say what they build and what they read | `main` |
| `ee9c4598` | model: the test on source positions states what it asserts | `main` |
| `191876e7` | table: the tests' string builder is `strv`, beside `intv`, `floatv` and `boolv` | `main` |
| `2657c753` | tests: the comment on fcRow says that f and o are always null | `main` |
| `fe1b5920` | event: BenchmarkParseRFC3339 stands beside the decoder's other leaf benchmarks | `main` |
| `7e65945a` | tools/apipartition tests: the embedded fixture's directory is embeddedDir, not embed | `main` |
| `dea5761a` | tools/archcheck tests: the sleep fence's advice text is sleepFenceAdvice, not fence | `main` |
| `84616f1b` | internal/expr tests: the overflow and membership helpers are named for what they build | `main` |
| `58eebd9b` | internal/clock tests: the view tests use the package's shared recorder and event keys | `main` |
| `8747f265` | tools/archcheck tests: table.New in expr's production code is refused in one test, beside the allowed table.Version | `main` |
| `5a75ddb4` | gate/bench tests: test_gorun defines REPO above the tests that use it | `main` |
| `eedcee76` | gate/bench tests: the class of declared_param_names' tests is named DeclaredParamNames | `main` |
| `0387f492` | gate/bench tests: compare() runs compare.py through tool(), the one runner of a gate/bench tool | `main` |
| `f01e168b` | gate/bench tests: test_escapes runs git and escapes.py through the shared helpers | `main` |
| `715a78ae` | canary tests: the support module reads as canary_support, not as fs | `main` |
| `19758d9b` | canary tests: the local that holds the registry is called registry, not law | `main` |
| `4bf64787` | canary tests: the summary helpers needs_of and records_of leave needs and records to the parameters | `main` |
| `1357166d` | canary and toolchain tests: the temporary directories are called canary-, not fx-c- | `main` |
| `c9209327` | ci generator tests: the canary's own rows are CANARY_ROWS and no longer hide the module's ROWS | `main` |
| `1f8b95b1` | ci generator tests: the helper that renders the lint job with the vulns row says so | `main` |
| `916a6d6e` | partition: two test names say what the tests assert - the registry's order and its panic on a duplicate name, an event behind the clock that is never construct-late | `main` |
| `0b1e3acb` | plan: the test of a then that names a stream other than the rule's target says so, and its loop of one case is gone | `main` |
| `c3b90b96` | playback: the verdict tests build their outputs and then-records with one pair of builders | `main` |
| `b61216e5` | runtime: the test log's dump, which nothing calls, is gone | `main` |
| `dab2bde1` | validate: the output attributes' test names its rule - an output's ts is a timestamp, and only an optional attribute may be null | `main` |
| `9d4ccd2c` | validate: three cases of the semantics harness's static checks are named for what they check, not by a section or an id | `main` |
| `236f895b` | gate proofs: create_purity_target_dirs, named for the empty directories it creates | `main` |
| `4d45a787` | gate proofs: entry_id and advisory_id for the planted ids - no driver hides the builtin id | `main` |
| `95016517` | gate proofs: write_go_file and plant_go_comment say what the two planting helpers write | `main` |
| `0bcd7a18` | gate proofs: row_stdout reads the row's stdout through row_file | `main` |
| `28c27204` | gate runner: git.git's docstring says what it returns | `main` |
| `84f1f617` | metrics: Shard.Increase, which adds n to a counter - Add already declares one on the registry | `main` |
| `3a39264e` | gate/runner tests: the base class of the aging rule's tests is AgingCase, not Case | `main` |
| `b8fb6eb2` | gate/runner tests: temp_entry builds a TEMP exemption entry, where temp read as a temporary thing | `main` |
| `e0f8ecfa` | gate/runner tests: decompression_bomb_zip, named for the zip it returns, not bomb | `main` |
| `43b66f87` | gate/runner tests: GO_LIST_M_WITH_REPLACE, named for the go list -m output it holds, not LIST_M | `main` |
| `42317ea1` | gate/runner tests: the suppressions tests call the suppressions row's module suppressions_row, not row | `main` |
| `84572298` | gate/runner tests: the deps tests build with allowlist_entry and build_module, not E and M | `main` |
| `2ded788c` | runner tests: the go.mod tests' helper d is named gomod_delta | `main` |
| `984fdc9f` | runner tests: the ruff pin's helper that reads any file is named file_text, not committed | `main` |
| `3a78ef38` | runner tests: the test of an ignored SIGCHLD is in the class SigchldIgnoredAtEntry, not FalseGreen | `main` |
| `1a8bb09d` | stress tests: the hash plant's pass count is named hash_passes, not seed | `main` |
| `e7227da4` | toolchain tests: the tree child's temporary directories are named tree-child-, not for a review | `main` |
| `b1f9b83c` | stress tests: the module of the plants is written once, as PLANTS | `main` |
| `7b657a8b` | vulndb fetch tests: one helper fails the stamp's write, in place of three copies of the fake | `main` |
| `6602ab2b` | toolchain tests: one builder pins the stand-in interpreter, for the exec tests and the bootstrap's | `main` |
| `c0a91cca` | vulndb tests: the agreement table's row count has a test of its own | `main` |
| `077df16d` | clock tests: the real timer's test is named for what it checks, that it fires after its delay | `main` |
| `50f788f4` | vulndb tests: the helper both_pseudo is named stdlib_and_toolchain_entry, after the two modules its entry affects | `main` |
| `c10510a2` | runner tests: one reader of testdata/teeth, for the instrument pin's tests and the teeth rule's | `main` |
| `bdc5db4e` | runner tests: the stand-in toolchain's count of tools is written once, as TOOL_COUNT | `main` |
| `0ddbfefc` | runner tests: the witness's wait for its processes to be gone takes a cap and a message, and the stop tests use it | `main` |
| `976541b3` | runner tests: the packages of every shape go vet counts are written once, for the vet row's test and the scope's | `main` |
| `409fbafd` | runner tests: the Go rows' package helper is written once, in GoRows, with its passing and its failing test file | `main` |
| `18e3b0bd` | toolchain tests: the test of an unreadable file says that the tree differs, which is what it asserts | `main` |
| `8213a3ef` | playback tests: one schema builder, ldSchema, and one reader of a whole log, ldRecords | `main` |
| `b85b16d0` | runner tests: the allowlist tests share one assertRefused | `main` |
| `69f61fe9` | event tests: the decoder's shared harness moves out of the oracle's file | `main` |
| `69d87189` | event tests: the schema's rejection cases are named for the rule each breaks, not for its number | `main` |
| `e7ddade5` | validate tests: the condition-operand cases are named by short sentences that say their input | `main` |
| `7deb9521` | proof drivers: the file names of the coverage-inclusion row's two drivers end in _planted, as the other drivers' do | `main` |
| `ea24f151` | proof drivers: the doclinks and semantics drivers' file and class names end in _planted and Planted, as the other drivers' do | `main` |
| `ff77c294` | ci tests: the test that no workflow and no make target passes --parity-handoff has a file name that says so | `main` |
| `ffbccf1d` | baseline tests: the regen tests' three outputs are named ALICE, BOB and CAROL, for the user each is about | `main` |
| `7dfd2863` | toolchain line tests: the repository's root comes from the tests' support module, not from a second copy of its rule | `debt/batch-14`, before its merge |
| `5e8e3949` | toolchain tests: two helpers say what they do, restore_write_permission and copy_bootstrap_and_installer | `debt/batch-14`, before its merge |
| `0034a460` | install tests: the classes Skip and Main are PresentTool and CommandLine, for what each is about | `debt/batch-14`, before its merge |
| `978f9c3e` | parity hand-off tests: the helpers say what they do, retarget_symlink, tools_in_fresh_cache and assert_fault | `debt/batch-14`, before its merge |
| `a462578d` | vulndb fetch tests: the copy a fetch finds is called the earlier copy, EARLIER_ZIP and EARLIER_STAMP, not the old one | `debt/batch-14`, before its merge |
| `b7ef1306` | toolchain line tests: assert_agrees' parameter for the text before the stale lines is named label, not what | `debt/batch-14`, before its merge |
| `e4021f18` | tree digest tests: the helper that writes a planted child's file and returns its argv is named planted_child_argv | `debt/batch-14`, before its merge |
