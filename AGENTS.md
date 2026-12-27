# Afterclose Project

## Project Philosophy

1. Emphasize on code readability, conciseness and logic, rather than abstraction in technical manner.
2. Prefer dependencies already installed, over new dependencies.

### Agent Instructions

1. No clever one-liners.
2. Emphasize on conciseness and clarity, keep variable and function names short.
3. Type hints are required on complex, project scope objects, or contradictory scenarios such as argument or return value being a dict, or argument name says 'date' but the type is actually a string. If the type is obvious from variable/function names, omit it.
4. Prefer simplicity over technically-correct abstraction.
5. Keep functions small generally.
6. Prevent creation of unnecessary functions. Prefer use library/dependencies or what's already available in the project.
7. Reduce over-engineering. Rewrite existing code only when the rewritten version satisfies all aspect of better logic, readability and conciseness.
8. Do not change anything unrelated to the task.
9. Comments to explain mechanism is a must for hard-to-understand logic. But remove or reduce comments for obvious parts. Definitely remove repetitive comments in similar functions.
10. For refactoring work, generally aim to reduce more code than adding.
11. Consider disk-writes as something to reduce or prevent when developing things.
12. Avoid unit tests that takes significant amount of time. Try to simplify.
13. Keep code comments concise.
14. Keep commit message concise, and use bullet points whenever appropriate.
15. Reuse as much existing code and logic as possible.

## Afterclose Specifics

1. This repo is published open source. Nothing under `internal/` is ever
   committed, and no tracked file, comment, doc, or commit message may
   name or link a path inside it — the directory itself is disclosed only
   by `.gitignore`; its contents are discovered locally, never cited
   publicly.
2. Real brokerage statements are never in this repo, and the location of
   real statements is never named in tracked files, comments, or commit
   messages. `testdata/` holds only sanitized fixtures drafted by
   `scripts/sanitize.py`. Before any release or push, run the leak gate
   kept under `internal/` (real account ids, history scan).
3. All statement parsing goes through the statementkit Go binding
   (public module `github.com/grossrisk/statementkit/bindings/go`). No
   statement parsing is done in Go. The afterclose `lab/` engine computes
   trade counterfactuals and metrics in Go from statementkit-extracted
   `trades` records; money arithmetic is exact-decimal (`lab.Dec`, no
   float on a money path), and baseline realized must reconcile to
   statementkit's `realized_pnl.total` (test gate). The backend stores
   and serves report JSON verbatim.
4. Statement report JSON keeps exact decimals: never round-trip report
   numbers through Go/JS floats on a path that reaches a displayed value.
5. Single source database is one SQLite file; reports are a rebuildable
   cache of one statementkit session per import job.
6. All commits are GPG-signed with the repo default credential
   (`user.signingkey`, `commit.gpgsign=true` set repo-local).
7. Frontend: the design-spec mockups live under `internal/` (untracked).
   Match them; do not invent numbers for mockup sections that no
   statementkit target backs.
8. Dev entry is `cd web && npm run dev2` (concurrently: vite HMR on 8171
   + air-hot-reloaded backend on 127.0.0.1:8172, dev DB in `data-dev/`) —
   never plain `npm run dev` or bare `go run`. Ports 8171/8172 are
   afterclose's; 8099 seeker, 8145/8146 herald stay clear.
