# Remove Code Comments Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Remove every non-directive comment from the tracked source, with each decision they recorded captured in the specs first, and no behavior change.

**Architecture:** Two small throwaway tools live outside the repo: a Go tool (`gocomments`) and a Node tool (`tscomments`). Each can `dump` comments into a triage ledger, `strip` them using a real parser, and `verify` that only comments changed. The work ships as four pull requests: docs (decisions captured), Go, TypeScript/TSX, then CSS/SQL/HTML/shell.

**Tech Stack:** Go 1.27 (`go/parser`, `go/scanner`, `go/format`), Node with the repo's own `typescript` 6.0.3 and `postcss` 8.5.28, Postgres (existing `tablewise-db-1` container), `git`, `gh`.

**Spec:** `docs/superpowers/specs/2026-10-02-remove-code-comments-design.md`

## Global Constraints

- Allowlisted directives stay: `eslint-disable-next-line`, `@ts-expect-error`, `/// <reference ...>`, and any Go `//go:`, `//line`, `//export`, `//nolint`, `// +build`. Free text after ` -- ` on a kept directive is removed.
- No new comments anywhere, including in the tools in this plan and including TODOs. Follow-ups go in `docs/backlog.md`.
- Markdown documents are prose and are not touched except to add captured decisions. The Inkscape metadata comments inside `frontend/public/*.svg` stay.
- No automated enforcement is added (no CI check, no lint rule).
- Decisions go to `docs/api-contract.md` (API fields, error codes, endpoint behavior), `docs/db-schema.md` (tables, constraints, indexes), or `docs/decisions.md` (everything else), grouped by area. Entries name a feature, never file or line numbers.
- Mechanical strip commits change comments only, are separate from rename/extraction commits, and are listed in `.git-blame-ignore-revs`.
- Shell setup used by every task below (paste it in each new shell, run from a repo worktree root, and use `bash` for Task 15):

```bash
GOC=/home/bash/Dev/tablewise-wt/_comment-tools/gocomments-bin
TSC=/home/bash/Dev/tablewise-wt/_comment-tools/tscomments-bin
L=/home/bash/Dev/tablewise-wt/_comment-tools/ledger
```

- Backend tests run with `-p 1` and a repo-root `.env` (symlink it into each worktree: `ln -s /home/bash/Dev/tablewise/.env <worktree>/.env`); without it DB tests silently skip. They run against the shared dev database.
- Frontend worktrees need `ln -s /home/bash/Dev/tablewise/frontend/node_modules <worktree>/frontend/node_modules`. `frontend/node_modules` is already listed in the shared `.git/info/exclude`; if `git status` ever shows the symlink as untracked, add it there.
- Work happens in worktrees under `/home/bash/Dev/tablewise-wt/`; `/home/bash/Dev/tablewise` stays on clean `main` (deploy scripts build whatever is checked out there).
- Commit messages end with `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>`; PR bodies end with `🤖 Generated with [Claude Code](https://claude.com/claude-code)`.
- Branches and pull requests are created only after the previous one is merged, each from a fresh `origin/main`.

## Review Focus

- Comment markers inside strings and literals (`http://` in a string, a regex like `/\/\//`, `//` inside a template literal or JSX text, SQL string literals) must survive untouched. Pinned by Task 1 and Task 2 tool tests.
- A kept directive must never be removed, and a directive's trailing ` -- reason` must be removed. Pinned by Tasks 1 and 2.
- Stripping must leave no blank-line debris: no doubled blank lines, no blank line right after `{`, `(` or `[` or right before `}`, `)` or `]`. Pinned by Tasks 1 and 2.
- A strip must change comments only. The verifiers fail on any difference in the code tokens, and for TypeScript on any difference in emitted JavaScript. Pinned by Tasks 1 and 2, and run in Tasks 11, 13, 14.
- A decision must not be lost. Every ledger entry needs an outcome other than `pending` before any strip runs. Enforced by the ledger check in Tasks 4 to 9 and re-checked at the start of Tasks 11, 13, 14.

---

## File Structure

Tools (not in the repo, so nothing here is committed):

- `/home/bash/Dev/tablewise-wt/_comment-tools/gocomments/{go.mod,main.go,main_test.go}`: the Go tool.
- `/home/bash/Dev/tablewise-wt/_comment-tools/node/{lib.mjs,tscomments.mjs,lib.test.mjs}`: the Node tool for TypeScript, TSX and CSS.
- `/home/bash/Dev/tablewise-wt/_comment-tools/ledger/<area>.md`: triage ledgers, one per area.

Repo files that change:

- Create `docs/decisions.md`; modify `docs/api-contract.md` and `docs/db-schema.md` as triage finds contract or data rules.
- Create `.git-blame-ignore-revs`.
- Source files across `backend/` and `frontend/`: comments removed, plus the small renames and extractions that triage calls for.

Areas used for triage (every comment belongs to exactly one):

| Area id | Files |
|---|---|
| `go-grocery` | `backend/internal/grocery/*.go` |
| `go-recipes-plans` | `backend/internal/recipes/*.go`, `backend/internal/plans/*.go` |
| `go-judge-identity` | `backend/internal/judge/*.go`, `backend/internal/identity/*.go`, `backend/internal/identity/identitytest/*.go` |
| `go-auth-household-events` | `backend/internal/auth/*.go`, `backend/internal/household/*.go`, `backend/internal/events/*.go` |
| `go-misc` | `backend/internal/httpapi/*.go`, `backend/internal/config/*.go`, `backend/internal/db/*.go`, `backend/cmd/seed/*.go`, `backend/cmd/server/*.go` |
| `ts-lib` | `frontend/src/lib/*.ts`, `frontend/src/lib/*.tsx` |
| `ts-components` | `frontend/src/components/*.ts`, `frontend/src/components/*.tsx` |
| `ts-pages` | `frontend/src/pages/*.ts`, `frontend/src/pages/*.tsx` |
| `ts-rest` | `frontend/src/test/*`, `frontend/src/*.ts`, `frontend/src/*.tsx`, `frontend/vite.config.ts` |
| `css` | `frontend/src/**/*.css` |
| `other` | `backend/migrations/*.sql`, `frontend/index.html`, `scripts/gen-sqls-config.sh` |

---

### Task 1: Build the Go tool

**Files:**
- Create: `/home/bash/Dev/tablewise-wt/_comment-tools/gocomments/go.mod`
- Create: `/home/bash/Dev/tablewise-wt/_comment-tools/gocomments/main.go`
- Test: `/home/bash/Dev/tablewise-wt/_comment-tools/gocomments/main_test.go`

**Interfaces:**
- Produces: CLI `gocomments dump|strip|verify <files...>`, run from the repo root. `dump` prints a ledger in markdown; `strip` rewrites files in place; `verify` compares each file to its `HEAD` version and fails if code tokens or directive count differ. Functions used by tests: `stripSource(name string, src []byte) ([]byte, error)`, `verifySources(name string, before, after []byte) error`, `dumpSource(name string, src []byte) (string, error)`.

- [ ] **Step 1: Create the module**

```bash
mkdir -p /home/bash/Dev/tablewise-wt/_comment-tools/gocomments && cd /home/bash/Dev/tablewise-wt/_comment-tools/gocomments && printf 'module commenttools\n\ngo 1.27.0\n' > go.mod
```

- [ ] **Step 2: Write the failing tests**

Create `main_test.go`:

```go
package main

import (
	"strings"
	"testing"
)

func TestStripSource(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{
			name: "whole-line, doc and trailing comments",
			in: []string{
				"package p", "", "// Doc for F explains why.", "func F() {", "\t// restates", "\tx := 1 // trailing", "\t_ = x", "}", "",
			},
			want: []string{
				"package p", "", "func F() {", "\tx := 1", "\t_ = x", "}", "",
			},
		},
		{
			name: "comment markers inside strings survive",
			in: []string{
				"package p", "", `var URL = "http://example.com" // base`, "", "var Raw = `a // b", "c`", "",
			},
			want: []string{
				"package p", "", `var URL = "http://example.com"`, "", "var Raw = `a // b", "c`", "",
			},
		},
		{
			name: "directive stays, explanation goes",
			in: []string{
				"package p", "", "//go:generate echo hi", "// explains generate", "func G() {}", "",
			},
			want: []string{
				"package p", "", "//go:generate echo hi", "func G() {}", "",
			},
		},
		{
			name: "no blank line left right after an opener",
			in: []string{
				"package p", "", "func H() {", "", "\t// why", "", "\ty := 2", "\t_ = y", "}", "",
			},
			want: []string{
				"package p", "", "func H() {", "\ty := 2", "\t_ = y", "}", "",
			},
		},
		{
			name: "no blank line left right before a closer",
			in: []string{
				"package p", "", "func K() {", "\tz := 3", "\t_ = z", "", "\t// end", "}", "",
			},
			want: []string{
				"package p", "", "func K() {", "\tz := 3", "\t_ = z", "}", "",
			},
		},
		{
			name: "block and inline block comments",
			in: []string{
				"package p", "", "/*", "block", "*/", "var A = 1 /* inline */ + 2", "",
			},
			want: []string{
				"package p", "", "var A = 1 + 2", "",
			},
		},
		{
			name: "comment between statements keeps one blank line",
			in: []string{
				"package p", "", "func a() {}", "func b() {}", "", "func M() {", "\ta()", "", "\t// section", "\tb()", "}", "",
			},
			want: []string{
				"package p", "", "func a() {}", "func b() {}", "", "func M() {", "\ta()", "", "\tb()", "}", "",
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := stripSource("x.go", []byte(strings.Join(c.in, "\n")))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != strings.Join(c.want, "\n") {
				t.Fatalf("got:\n%s\nwant:\n%s", got, strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestVerifySources(t *testing.T) {
	before := []byte("package p\n\n// why\nfunc F() int {\n\treturn 1 // one\n}\n\n//go:generate echo hi\n")
	stripped, err := stripSource("x.go", before)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifySources("x.go", before, stripped); err != nil {
		t.Fatalf("a pure strip must verify: %v", err)
	}
	changed := []byte(strings.Replace(string(stripped), "return 1", "return 2", 1))
	if err := verifySources("x.go", before, changed); err == nil {
		t.Fatal("changed code must fail verification")
	}
	lostDirective := []byte(strings.Replace(string(stripped), "//go:generate echo hi\n", "", 1))
	if err := verifySources("x.go", before, lostDirective); err == nil {
		t.Fatal("a lost directive must fail verification")
	}
}

func TestDumpSource(t *testing.T) {
	src := []byte("package p\n\n//go:generate echo hi\n\n// reason A\n// reason B\nfunc F() {}\n")
	out, err := dumpSource("x.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "go:generate") {
		t.Fatalf("directives must not be listed:\n%s", out)
	}
	for _, want := range []string{"### x.go:5", "// reason A\n// reason B", "- next: `func F() {}`", "- outcome: pending"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
```

- [ ] **Step 3: Run the tests to verify they fail**

Run: `cd /home/bash/Dev/tablewise-wt/_comment-tools/gocomments && go test ./... 2>&1 | head`
Expected: FAIL with `undefined: stripSource` (and the same for `verifySources`, `dumpSource`).

- [ ] **Step 4: Write the implementation**

Create `main.go`:

```go
package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

const marker = "\x01"

var directive = regexp.MustCompile(`^//(go:|line |export |nolint)|^// \+build`)

func isDirective(text string) bool { return directive.MatchString(text) }

func blank(s string) bool { return strings.TrimSpace(s) == "" }

func opener(s string) bool {
	t := strings.TrimRight(s, " \t")
	return strings.HasSuffix(t, "{") || strings.HasSuffix(t, "(") || strings.HasSuffix(t, "[")
}

func closer(s string) bool {
	t := strings.TrimSpace(s)
	return strings.HasPrefix(t, "}") || strings.HasPrefix(t, ")") || strings.HasPrefix(t, "]")
}

func indexOf(lines []string, v string) int {
	for i, l := range lines {
		if l == v {
			return i
		}
	}
	return -1
}

func collapse(lines []string) []string {
	var out []string
	for _, l := range lines {
		if l == marker && len(out) > 0 && out[len(out)-1] == marker {
			continue
		}
		out = append(out, l)
	}
	for {
		i := indexOf(out, marker)
		if i < 0 {
			return out
		}
		lo := i
		for lo > 0 && blank(out[lo-1]) {
			lo--
		}
		hi := i + 1
		for hi < len(out) && blank(out[hi]) {
			hi++
		}
		hadBlank := lo < i || hi > i+1
		atStart := lo == 0 || opener(out[lo-1])
		atEnd := hi == len(out) || closer(out[hi])
		var keep []string
		if hadBlank && !atStart && !atEnd {
			keep = []string{""}
		}
		next := append([]string{}, out[:lo]...)
		next = append(next, keep...)
		out = append(next, out[hi:]...)
	}
}

func stripSource(name string, src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	tf := fset.File(f.Pos())
	lines := strings.Split(string(src), "\n")
	var comments []*ast.Comment
	for _, g := range f.Comments {
		for _, c := range g.List {
			if !isDirective(c.Text) {
				comments = append(comments, c)
			}
		}
	}
	for i := len(comments) - 1; i >= 0; i-- {
		c := comments[i]
		start, end := tf.Position(c.Pos()), tf.Position(c.End())
		first, last := start.Line-1, end.Line-1
		before := lines[first][:start.Column-1]
		after := lines[last][end.Column-1:]
		switch {
		case blank(before) && blank(after):
			for l := first; l <= last; l++ {
				lines[l] = marker
			}
		case first == last:
			lines[first] = strings.TrimRight(before, " \t") + after
		default:
			return nil, fmt.Errorf("%s:%d: multi-line comment shares a line with code", name, start.Line)
		}
	}
	return format.Source([]byte(strings.Join(collapse(lines), "\n")))
}

func tokens(name string, src []byte) []string {
	fset := token.NewFileSet()
	file := fset.AddFile(name, fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, 0)
	var out []string
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			return out
		}
		if tok == token.SEMICOLON {
			lit = ""
		}
		out = append(out, tok.String()+"\x00"+lit)
	}
}

func directiveCount(src []byte) int {
	n := 0
	for _, l := range strings.Split(string(src), "\n") {
		if isDirective(strings.TrimSpace(l)) {
			n++
		}
	}
	return n
}

func verifySources(name string, before, after []byte) error {
	if !slices.Equal(tokens(name, before), tokens(name, after)) {
		return fmt.Errorf("code tokens differ")
	}
	if directiveCount(before) != directiveCount(after) {
		return fmt.Errorf("directive count changed")
	}
	return nil
}

func nextCode(lines []string, from int) string {
	for i := from; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t != "" && !strings.HasPrefix(t, "//") {
			return t
		}
	}
	return ""
}

func dumpSource(name string, src []byte) (string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return "", err
	}
	tf := fset.File(f.Pos())
	lines := strings.Split(string(src), "\n")
	var sb strings.Builder
	for _, g := range f.Comments {
		var texts []string
		for _, c := range g.List {
			if !isDirective(c.Text) {
				texts = append(texts, c.Text)
			}
		}
		if len(texts) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "### %s:%d\n```text\n%s\n```\n- next: `%s`\n- outcome: pending\n\n",
			name, tf.Line(g.Pos()), strings.Join(texts, "\n"), nextCode(lines, tf.Line(g.End())))
	}
	return sb.String(), nil
}

func run(cmd, path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	switch cmd {
	case "dump":
		out, err := dumpSource(path, src)
		fmt.Print(out)
		return err
	case "strip":
		out, err := stripSource(path, src)
		if err != nil {
			return err
		}
		if string(out) == string(src) {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		return os.WriteFile(path, out, info.Mode())
	case "verify":
		before, err := exec.Command("git", "show", "HEAD:"+path).Output()
		if err != nil {
			return fmt.Errorf("reading HEAD version: %w", err)
		}
		return verifySources(path, before, src)
	}
	return fmt.Errorf("unknown command %q", cmd)
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: gocomments dump|strip|verify files...")
		os.Exit(2)
	}
	failed := false
	for _, path := range os.Args[2:] {
		if err := run(os.Args[1], path); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/_comment-tools/gocomments && gofmt -l . && go vet ./... && go test ./...`
Expected: no `gofmt` output, vet clean, `ok  commenttools`. If a case's expected text is off by blank lines, fix the implementation's `collapse`, not the test, since the tests encode the spec's no-debris rule.

- [ ] **Step 6: Build the binary**

Run: `cd /home/bash/Dev/tablewise-wt/_comment-tools/gocomments && go build -o ../gocomments-bin . && ../gocomments-bin 2>&1 | head -2`
Expected: prints `usage: gocomments dump|strip|verify files...`. The binary is `/home/bash/Dev/tablewise-wt/_comment-tools/gocomments-bin`; later tasks call it as `$GOC`.

---

### Task 2: Build the Node tool

**Files:**
- Create: `/home/bash/Dev/tablewise-wt/_comment-tools/node/lib.mjs`
- Create: `/home/bash/Dev/tablewise-wt/_comment-tools/node/tscomments.mjs`
- Test: `/home/bash/Dev/tablewise-wt/_comment-tools/node/lib.test.mjs`

**Interfaces:**
- Produces: CLI `node tscomments.mjs dump|strip|verify <files...>` for `.ts`, `.tsx` and `.css`, run from the repo root. `lib.mjs` exports `collapse(lines)`, `stripTs(text, fileName)`, `stripCss(text)`, `dumpTs(file, text)`, `dumpCss(file, text)`, `verifyTs(before, after, fileName)` and `verifyCss(before, after)`; the verify functions throw on any non-comment difference or a changed directive count.

- [ ] **Step 1: Write the failing tests**

Create `lib.test.mjs`:

```js
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { dumpTs, stripCss, stripTs, verifyCss, verifyTs } from './lib.mjs'

const join = (lines) => lines.join('\n') + '\n'

test('removes whole-line, block and trailing comments and leaves no debris', () => {
  const input = join([
    '// header',
    'const a = 1 // trailing',
    '/* block',
    '   more */',
    'function f() {',
    '',
    '  // why',
    '  return a',
    '}',
  ])
  assert.equal(stripTs(input, 'x.ts'), join(['const a = 1', 'function f() {', '  return a', '}']))
})

test('comment markers inside strings, regexes and template literals survive', () => {
  const input = join([
    "const url = 'http://example.com' // base",
    'const re = /\\/\\//',
    'const t = `a // b',
    'c`',
  ])
  assert.equal(
    stripTs(input, 'x.ts'),
    join(["const url = 'http://example.com'", 'const re = /\\/\\//', 'const t = `a // b', 'c`']),
  )
})

test('slashes inside JSX text are text, not comments', () => {
  const input = join(['export const A = () => (', '  <p>', '    see http://x // not a comment', '  </p>', ')'])
  assert.equal(stripTs(input, 'x.tsx'), input)
})

test('a JSX comment expression is removed whole, braces included', () => {
  const input = join(['export const A = () => (', '  <div>', '    {/* why', '       this */}', '    <p>x</p>', '  </div>', ')'])
  const out = stripTs(input, 'x.tsx')
  assert.equal(out, join(['export const A = () => (', '  <div>', '    <p>x</p>', '  </div>', ')']))
  verifyTs(input, out, 'x.tsx')
})

test('directives stay and their trailing reason is removed', () => {
  const input = join([
    '/// <reference types="vitest/config" />',
    '// @ts-expect-error -- simulating no matchMedia',
    'window.matchMedia = undefined',
    '// eslint-disable-next-line react-hooks/exhaustive-deps -- stable',
    'useEffect(() => {}, [])',
  ])
  assert.equal(
    stripTs(input, 'x.ts'),
    join([
      '/// <reference types="vitest/config" />',
      '// @ts-expect-error',
      'window.matchMedia = undefined',
      '// eslint-disable-next-line react-hooks/exhaustive-deps',
      'useEffect(() => {}, [])',
    ]),
  )
})

test('verifyTs passes for a pure strip and fails for changed code or a lost directive', () => {
  const before = join(['// why', 'const a = 1 // one', '// eslint-disable-next-line no-console', 'console.log(a)'])
  const stripped = stripTs(before, 'x.ts')
  verifyTs(before, stripped, 'x.ts')
  assert.throws(() => verifyTs(before, stripped.replace('= 1', '= 2'), 'x.ts'))
  assert.throws(() => verifyTs(before, stripped.replace('// eslint-disable-next-line no-console\n', ''), 'x.ts'))
})

test('dumpTs lists comment groups with the next line of code and skips pure directives', () => {
  const input = join(['// @ts-expect-error', 'a()', '', '// reason A', '// reason B', 'const b = 2'])
  const out = dumpTs('x.ts', input)
  assert.ok(!out.includes('@ts-expect-error'))
  assert.ok(out.includes('### x.ts:4'))
  assert.ok(out.includes('// reason A\n// reason B'))
  assert.ok(out.includes('- next: `const b = 2`'))
  assert.ok(out.includes('- outcome: pending'))
})

test('stripCss removes comments, keeps urls, and verifyCss agrees', () => {
  const input = join([
    '/* header */',
    '.a {',
    '  color: red; /* trailing */',
    '  /* inner */',
    '  background: url(http://x.test/y.png);',
    '}',
  ])
  const out = stripCss(input)
  assert.equal(out.trimEnd(), ['.a {', '  color: red;', '  background: url(http://x.test/y.png);', '}'].join('\n'))
  verifyCss(input, out)
  assert.throws(() => verifyCss(input, out.replace('red', 'blue')))
})
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `cd /home/bash/Dev/tablewise-wt/_comment-tools/node && node --test 2>&1 | head -8`
Expected: FAIL, `Cannot find module '.../lib.mjs'`.

- [ ] **Step 3: Write the library**

Create `lib.mjs`:

```js
import { createRequire } from 'node:module'

const require = createRequire('/home/bash/Dev/tablewise/frontend/package.json')
const ts = require('typescript')
const postcss = require('postcss')

const MARKER = '\u0001'
const DIRECTIVE = /^(\/\/\/\s*<reference|\/\/\s*(eslint-disable|oxlint-disable|@ts-expect-error|@ts-ignore|@ts-nocheck))/
const REASON = /\s+--\s.*$/

const blank = (s) => s.trim() === ''
const opener = (s) => /[{(\[]\s*$/.test(s)
const closer = (s) => /^\s*[})\]]/.test(s)
const isReference = (text) => text.startsWith('///')
const isDirective = (text) => DIRECTIVE.test(text)
const isPureDirective = (text) => isDirective(text) && !REASON.test(text)

export function collapse(lines) {
  let out = []
  for (const l of lines) {
    if (l === MARKER && out[out.length - 1] === MARKER) continue
    out.push(l)
  }
  for (;;) {
    const i = out.indexOf(MARKER)
    if (i < 0) return out
    let lo = i
    while (lo > 0 && blank(out[lo - 1])) lo--
    let hi = i + 1
    while (hi < out.length && blank(out[hi])) hi++
    const hadBlank = lo < i || hi > i + 1
    const atStart = lo === 0 || opener(out[lo - 1])
    const atEnd = hi === out.length || closer(out[hi])
    const keep = hadBlank && !atStart && !atEnd ? [''] : []
    out = [...out.slice(0, lo), ...keep, ...out.slice(hi)]
  }
}

function tsComments(text, fileName) {
  const kind = fileName.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind)
  const found = new Map()
  const jsxText = []
  const jsxEmpty = []
  const add = (ranges) => {
    for (const r of ranges ?? []) found.set(r.pos, { pos: r.pos, end: r.end, text: text.slice(r.pos, r.end) })
  }
  const visit = (node) => {
    if (node.kind === ts.SyntaxKind.JsxText) {
      jsxText.push([node.pos, node.end])
      return
    }
    if (node.kind === ts.SyntaxKind.JsxExpression && !node.expression) {
      const pos = node.getStart(sf)
      const end = node.getEnd()
      jsxEmpty.push({ pos, end, text: text.slice(pos, end), jsx: true })
      return
    }
    add(ts.getLeadingCommentRanges(text, node.getFullStart()))
    add(ts.getTrailingCommentRanges(text, node.getEnd()))
    for (const child of node.getChildren(sf)) visit(child)
  }
  visit(sf)
  return [...found.values(), ...jsxEmpty]
    .filter((c) => !jsxText.some(([a, b]) => c.pos >= a && c.pos < b))
    .sort((a, b) => a.pos - b.pos)
}

export function stripTs(text, fileName) {
  const comments = tsComments(text, fileName)
  for (let i = comments.length - 1; i >= 0; i--) {
    const { pos, end, text: ctext } = comments[i]
    if (isDirective(ctext)) {
      if (!isReference(ctext) && REASON.test(ctext)) text = text.slice(0, pos) + ctext.replace(REASON, '') + text.slice(end)
      continue
    }
    const lineStart = text.lastIndexOf('\n', pos - 1) + 1
    const nl = text.indexOf('\n', end)
    const lineEnd = nl < 0 ? text.length : nl
    const before = text.slice(lineStart, pos)
    const after = text.slice(end, lineEnd)
    if (blank(before) && blank(after)) {
      text = text.slice(0, lineStart) + MARKER + text.slice(lineEnd)
    } else if (!ctext.includes('\n')) {
      text = text.slice(0, pos).replace(/[ \t]+$/, '') + text.slice(end)
    } else {
      throw new Error(`${fileName}: multi-line comment shares a line with code`)
    }
  }
  const out = collapse(text.split('\n')).join('\n')
  return out.endsWith('\n') ? out : out + '\n'
}

function groups(text, comments) {
  const out = []
  for (const c of comments) {
    const last = out[out.length - 1]
    if (last && /^[ \t]*\n[ \t]*$/.test(text.slice(last.end, c.pos))) {
      last.end = c.end
      last.text += '\n' + c.text
    } else {
      out.push({ ...c })
    }
  }
  return out
}

function entry(file, line, body, next) {
  return `### ${file}:${line}\n\`\`\`text\n${body}\n\`\`\`\n- next: \`${next}\`\n- outcome: pending\n\n`
}

export function dumpTs(file, text) {
  const comments = tsComments(text, file).filter((c) => !isPureDirective(c.text))
  return groups(text, comments)
    .map((g) => {
      const line = text.slice(0, g.pos).split('\n').length
      const next = text
        .slice(g.end)
        .split('\n')
        .map((l) => l.trim())
        .find((l) => l && !l.startsWith('//') && !l.startsWith('/*'))
      return entry(file, line, g.text, next ?? '')
    })
    .join('')
}

export function stripCss(text) {
  const root = postcss.parse(text)
  root.walkComments((c) => {
    const next = c.next()
    if (next && (!c.prev() || /\n/.test(c.raws.before ?? ''))) next.raws.before = c.raws.before ?? ''
    c.remove()
  })
  return root.toString()
}

export function dumpCss(file, text) {
  const out = []
  postcss.parse(text).walkComments((c) => {
    const next = c.next()
    out.push(entry(file, c.source.start.line, c.toString(), next ? String(next).split('\n')[0].trim() : ''))
  })
  return out.join('')
}

function leafTokens(text, fileName) {
  const kind = fileName.endsWith('.tsx') ? ts.ScriptKind.TSX : ts.ScriptKind.TS
  const sf = ts.createSourceFile(fileName, text, ts.ScriptTarget.Latest, true, kind)
  const out = []
  const visit = (node) => {
    if (node.kind >= ts.SyntaxKind.FirstJSDocNode && node.kind <= ts.SyntaxKind.LastJSDocNode) return
    const children = node.getChildren(sf)
    if (children.length > 0) {
      children.forEach(visit)
      return
    }
    const leaf = node.getText(sf)
    if (node.kind === ts.SyntaxKind.JsxText && leaf.trim() === '' && leaf.includes('\n')) return
    out.push(`${node.kind}:${leaf}`)
  }
  visit(sf)
  return out
}

function emitted(text, fileName) {
  return ts.transpileModule(text, {
    fileName,
    compilerOptions: {
      removeComments: true,
      jsx: ts.JsxEmit.React,
      target: ts.ScriptTarget.ESNext,
      module: ts.ModuleKind.ESNext,
    },
  }).outputText
}

const directiveCount = (text, fileName) => tsComments(text, fileName).filter((c) => isDirective(c.text)).length

function withoutEmptyJsx(text, fileName) {
  const ranges = tsComments(text, fileName).filter((c) => c.jsx)
  for (let i = ranges.length - 1; i >= 0; i--) text = text.slice(0, ranges[i].pos) + text.slice(ranges[i].end)
  return text
}

export function verifyTs(before, after, fileName) {
  const expected = withoutEmptyJsx(before, fileName)
  if (leafTokens(expected, fileName).join('\n') !== leafTokens(after, fileName).join('\n')) throw new Error('code tokens differ')
  if (emitted(before, fileName) !== emitted(after, fileName)) throw new Error('emitted JavaScript differs')
  if (directiveCount(before, fileName) !== directiveCount(after, fileName)) throw new Error('directive count changed')
}

function cssShape(text) {
  const root = postcss.parse(text)
  root.walkComments((c) => c.remove())
  const out = []
  root.walk((n) => out.push([n.type, n.selector ?? n.name ?? n.prop ?? '', n.params ?? n.value ?? ''].join('|')))
  return out.join('\n')
}

export function verifyCss(before, after) {
  if (cssShape(before) !== cssShape(after)) throw new Error('css structure differs')
}
```

- [ ] **Step 4: Write the CLI**

Create `tscomments.mjs`:

```js
import { execFileSync } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { dumpCss, dumpTs, stripCss, stripTs, verifyCss, verifyTs } from './lib.mjs'

const [cmd, ...files] = process.argv.slice(2)
let failed = false

for (const file of files) {
  try {
    const text = readFileSync(file, 'utf8')
    const css = file.endsWith('.css')
    if (cmd === 'dump') {
      process.stdout.write(css ? dumpCss(file, text) : dumpTs(file, text))
    } else if (cmd === 'strip') {
      const out = css ? stripCss(text) : stripTs(text, file)
      if (out !== text) writeFileSync(file, out)
    } else if (cmd === 'verify') {
      const before = execFileSync('git', ['show', `HEAD:${file}`], { encoding: 'utf8' })
      if (css) verifyCss(before, text)
      else verifyTs(before, text, file)
    } else {
      throw new Error(`unknown command ${cmd}`)
    }
  } catch (e) {
    console.error(`${file}: ${e.message}`)
    failed = true
  }
}

process.exit(failed ? 1 : 0)
```

- [ ] **Step 5: Run the tests to verify they pass**

Run: `cd /home/bash/Dev/tablewise-wt/_comment-tools/node && node --test 2>&1 | tail -12`
Expected: `# pass 8`, `# fail 0`. If the JSX-text or template-literal case fails, fix `tsComments` (the `jsxText` filter and the `getChildren` walk), not the test.

- [ ] **Step 6: Create the wrapper the other tasks call as `$TSC`**

```bash
printf '#!/usr/bin/env bash\nexec node /home/bash/Dev/tablewise-wt/_comment-tools/node/tscomments.mjs "$@"\n' > /home/bash/Dev/tablewise-wt/_comment-tools/tscomments-bin && chmod +x /home/bash/Dev/tablewise-wt/_comment-tools/tscomments-bin
```

A wrapper script is needed because `xargs $TSC` fails in zsh when `$TSC` holds a command with arguments (zsh does not word-split variables).

- [ ] **Step 7: Smoke-test the CLI against the real repo without writing anything**

Run: `cd /home/bash/Dev/tablewise-wt/comment-removal-spec && node /home/bash/Dev/tablewise-wt/_comment-tools/node/tscomments.mjs dump frontend/src/lib/queryClient.ts | head -12`
Expected: a ledger entry for the `staleTime` comment ending with `- outcome: pending`. Also run `$GOC dump backend/internal/grocery/service.go | head -8` (with `GOC=/home/bash/Dev/tablewise-wt/_comment-tools/gocomments-bin`) and expect a ledger entry starting `### backend/internal/grocery/service.go:`.

---

### Task 3: Generate the ledgers and the decisions skeleton

**Files:**
- Create: `/home/bash/Dev/tablewise-wt/_comment-tools/ledger/<area>.md` for the eleven areas in the File Structure table
- Create: `docs/decisions.md` (in the `comment-removal-spec` worktree)

**Interfaces:**
- Produces: one ledger per area (entries with `- outcome: pending`) and `docs/decisions.md` with the area headings that Tasks 4 to 9 append to.

- [ ] **Step 1: Generate every ledger**

Run from `/home/bash/Dev/tablewise-wt/comment-removal-spec`:

```bash
mkdir -p $L
git ls-files 'backend/internal/grocery/*.go' | xargs $GOC dump > $L/go-grocery.md
git ls-files 'backend/internal/recipes/*.go' 'backend/internal/plans/*.go' | xargs $GOC dump > $L/go-recipes-plans.md
git ls-files 'backend/internal/judge/*.go' 'backend/internal/identity/*.go' | xargs $GOC dump > $L/go-judge-identity.md
git ls-files 'backend/internal/auth/*.go' 'backend/internal/household/*.go' 'backend/internal/events/*.go' | xargs $GOC dump > $L/go-auth-household-events.md
git ls-files 'backend/internal/httpapi/*.go' 'backend/internal/config/*.go' 'backend/internal/db/*.go' 'backend/cmd/seed/*.go' 'backend/cmd/server/*.go' | xargs $GOC dump > $L/go-misc.md
git ls-files 'frontend/src/lib/*.ts' 'frontend/src/lib/*.tsx' | xargs $TSC dump > $L/ts-lib.md
git ls-files 'frontend/src/components/*.ts' 'frontend/src/components/*.tsx' | xargs $TSC dump > $L/ts-components.md
git ls-files 'frontend/src/pages/*.ts' 'frontend/src/pages/*.tsx' | xargs $TSC dump > $L/ts-pages.md
{ git ls-files 'frontend/src/test/*' 'frontend/src/*.ts' 'frontend/src/*.tsx' | grep -E '^frontend/src/(test/[^/]+|[^/]+)$'; echo frontend/vite.config.ts; } | xargs $TSC dump > $L/ts-rest.md
git ls-files 'frontend/src/*.css' | xargs $TSC dump > $L/css.md
```

Expected: no error output. Git pathspec `*` also matches `/`, which is why the `ts-rest` list is filtered to files directly under `frontend/src/` and `frontend/src/test/`, so it does not repeat the `lib`, `components` and `pages` files.

- [ ] **Step 2: Generate the `other` ledger**

```bash
python3 - > $L/other.md <<'PY'
import re, subprocess
rules = [
    ('backend/migrations/*.sql', r'^\s*--|\S\s+--\s'),
    ('frontend/index.html', r'<!--'),
    ('scripts/gen-sqls-config.sh', r'^\s*#(?!!)|\S\s+#\s'),
]
for pathspec, pattern in rules:
    for f in subprocess.check_output(['git', 'ls-files', pathspec], text=True).split():
        for n, line in enumerate(open(f), 1):
            if re.search(pattern, line):
                print(f"### {f}:{n}\n```text\n{line.rstrip()}\n```\n- outcome: pending\n")
PY
```

Expected: the 28 SQL comment lines, the first line of the `index.html` comment block (it continues until `-->`), and the shell script comments. Check with `grep -c 'outcome: pending' $L/other.md`. A `--` inside a SQL string literal is not a comment, so delete that entry from the ledger instead of giving it an outcome.

- [ ] **Step 3: Record the counts as the baseline**

```bash
for f in $L/*.md; do echo "$(grep -c 'outcome: pending' $f) $(basename $f)"; done
```

Expected total about 550 across the eleven files (Go source and tests about 355 blocks, TypeScript about 156, CSS about 38, other about 30). Save this output; Task 17 compares against zero.

- [ ] **Step 4: Create `docs/decisions.md`**

```markdown
# Decisions

The reasons behind how Tablewise works. Contract and data rules are in `api-contract.md` and `db-schema.md`; this log holds everything else. Each entry states the decision, why, and the feature it applies to.

## Auth and accounts

## Recipes

## Planner

## Grocery list

## Live sync

## Ingredient identity

## UI and loading

## Testing
```

- [ ] **Step 5: Commit the skeleton**

```bash
git add docs/decisions.md && git commit -m "docs: add the decisions log skeleton

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

---

### Triage procedure (used by Tasks 4 to 9)

Every triage task follows this procedure for its areas. Each ledger entry shows the comment text, the next line of code and an `outcome:` line. Replace `pending` with exactly one of:

- `outcome: delete` for a comment that only restates the code.
- `outcome: rename -> <new name or small extraction, one line>` when the code should explain itself. The change is made in the strip task for that language, not here.
- `outcome: spec -> <docs/decisions.md | docs/api-contract.md | docs/db-schema.md> "<entry title>"` when the comment records a decision or reason. The entry is written during this task.

When a block mixes outcomes, write the spec part first and the rename after it, separated by `; `, for example `outcome: spec -> docs/decisions.md "Reading a grocery list never generates one"; rename -> extract loadOrGenerate`.

Decision entry format in `docs/decisions.md`, under the right area heading:

```markdown
### Fetched data stays fresh for 30 seconds

Queries use a 30 second stale time instead of refetching on every remount. Mutations still invalidate exactly the queries they change, so freshness after a write does not depend on the timer.

Applies to: all pages that read from the API.
```

and another, to show the grain:

```markdown
### Reading a grocery list never generates one

Loading the list page is a plain read. A missing list (404) triggers an explicit generate, and an existing list flagged for automatic regeneration is regenerated once, so a refetch or cache invalidation can never create a list by accident.

Applies to: the grocery list page.
```

Rules for entries: one decision per entry, merge duplicates found in several files into one entry, name the feature and never a file or line number, one to three sentences of reason. Contract and data rules go into the existing documents using their existing heading style (read the target section first and extend it, do not duplicate).

Reading depth: for a block whose meaning is clear from the text, decide from the ledger alone. When it is not, read the surrounding code with `sed -n '<start>,<end>p' <file>` before deciding.

Completeness check for a ledger (run at the end of each triage task):

```bash
grep -c 'outcome: pending' /home/bash/Dev/tablewise-wt/_comment-tools/ledger/<area>.md
```

Expected: `0`. Also confirm every `spec` outcome names an entry that now exists: for each `spec -> <file> "<title>"`, `grep -c "<title>" <file>` must be at least 1.

---

### Task 4: Triage `go-grocery`

**Files:**
- Modify: `/home/bash/Dev/tablewise-wt/_comment-tools/ledger/go-grocery.md`
- Modify: `docs/decisions.md`, `docs/api-contract.md`, `docs/db-schema.md` as the comments dictate

**Interfaces:**
- Consumes: ledger `go-grocery.md` from Task 3 (about 120 entries including tests; the largest area).
- Produces: every entry has a non-pending outcome and every decision exists in the specs.

- [ ] **Step 1: Read the ledger and set an outcome for every entry**, following the Triage procedure. Grocery comments mostly record the regenerate rules, staleness and fingerprint behavior, merge verdicts, unit-conflict and ambiguity handling and live-sync notification; check `docs/api-contract.md` sections "Grocery list regeneration: merge strategy", "Ambiguity detection", "Automatic merging (verdicts)" and "Grocery list staleness" first, and extend those sections instead of adding a duplicate in `docs/decisions.md`.
- [ ] **Step 2: Write each decision entry** into the document the outcome names.
- [ ] **Step 3: Run the completeness check** for `go-grocery`. Expected `0`, and every `spec` title found.
- [ ] **Step 4: Commit**

```bash
git add docs && git commit -m "docs: capture grocery list decisions from code comments

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>"
```

### Task 5: Triage `go-recipes-plans` and `go-judge-identity`

**Files:**
- Modify: ledgers `go-recipes-plans.md` and `go-judge-identity.md`
- Modify: `docs/decisions.md`, `docs/api-contract.md`, `docs/db-schema.md`

**Interfaces:**
- Consumes: the two ledgers from Task 3 (about 150 entries; recipe import, planner and the ingredient identity judge). Check `docs/api-contract.md` sections "Recipes", "Weekly Planner", "URL import security" and `docs/ingredient-identity.md` before writing entries.
- Produces: no pending outcomes in either ledger; entries under "Recipes", "Planner" and "Ingredient identity".

- [ ] **Step 1: Set an outcome for every entry in both ledgers** following the Triage procedure.
- [ ] **Step 2: Write each decision entry.**
- [ ] **Step 3: Run the completeness check for both areas.** Expected `0` for each, every `spec` title found.
- [ ] **Step 4: Commit** with message `docs: capture recipe, planner and ingredient identity decisions from code comments` plus the trailer.

### Task 6: Triage `go-auth-household-events` and `go-misc`

**Files:**
- Modify: ledgers `go-auth-household-events.md` and `go-misc.md`
- Modify: `docs/decisions.md`, `docs/api-contract.md`, `docs/db-schema.md`

**Interfaces:**
- Consumes: the two ledgers (about 130 entries; accounts, household invites, the event stream, server wiring and the seed command). Check `docs/api-contract.md` sections "Auth" and "Live events (household stream)" first.
- Produces: no pending outcomes; entries under "Auth and accounts", "Live sync" and "Testing" where relevant.

- [ ] **Step 1: Set an outcome for every entry in both ledgers.**
- [ ] **Step 2: Write each decision entry.**
- [ ] **Step 3: Run the completeness check for both areas.** Expected `0`, every `spec` title found.
- [ ] **Step 4: Commit** with message `docs: capture auth, household and live event decisions from code comments` plus the trailer.

### Task 7: Triage `ts-lib` and `ts-rest`

**Files:**
- Modify: ledgers `ts-lib.md` and `ts-rest.md`
- Modify: `docs/decisions.md`

**Interfaces:**
- Consumes: the two ledgers (about 100 entries; the API client, cache configuration, live sync client, formatting helpers and test setup). Entries go under "UI and loading", "Live sync" and "Testing".
- Produces: no pending outcomes; the 30 second stale-time entry from the Triage procedure is written here (its comment lives in `lib/queryClient.ts`).

- [ ] **Step 1: Set an outcome for every entry in both ledgers.**
- [ ] **Step 2: Write each decision entry.**
- [ ] **Step 3: Run the completeness check for both areas.** Expected `0`, every `spec` title found.
- [ ] **Step 4: Commit** with message `docs: capture frontend library and test setup decisions from code comments` plus the trailer.

### Task 8: Triage `ts-components` and `ts-pages`

**Files:**
- Modify: ledgers `ts-components.md` and `ts-pages.md`
- Modify: `docs/decisions.md`

**Interfaces:**
- Consumes: the two ledgers (about 130 entries; recipe form, ingredient rows, planner cells, modals, the grocery list page and settings). The grocery list page entry "Reading a grocery list never generates one" from the Triage procedure is written here.
- Produces: no pending outcomes; entries under "UI and loading", "Planner", "Grocery list" and "Recipes".

- [ ] **Step 1: Set an outcome for every entry in both ledgers.**
- [ ] **Step 2: Write each decision entry.**
- [ ] **Step 3: Run the completeness check for both areas.** Expected `0`, every `spec` title found.
- [ ] **Step 4: Commit** with message `docs: capture component and page decisions from code comments` plus the trailer.

### Task 9: Triage `css` and `other`, then open the docs PR

**Files:**
- Modify: ledgers `css.md` and `other.md`
- Modify: `docs/decisions.md`, `docs/db-schema.md`

**Interfaces:**
- Consumes: `css.md` (38 entries, mostly one line) and `other.md` (SQL, `index.html`, shell). SQL comments belong in `docs/db-schema.md` next to the table or index they describe. CSS comments are mostly layout reasons for "UI and loading". The `index.html` boot-shell comment becomes a "UI and loading" entry about painting the header and oat background before JavaScript so there is never a blank screen.
- Produces: all eleven ledgers at zero pending; `comment-removal-spec` ready as the docs PR.

- [ ] **Step 1: Set an outcome for every entry in both ledgers.**
- [ ] **Step 2: Write each decision entry.**
- [ ] **Step 3: Check every ledger is complete**

```bash
L=/home/bash/Dev/tablewise-wt/_comment-tools/ledger
grep -c 'outcome: pending' $L/*.md
```

Expected: `0` for every file.

- [ ] **Step 4: Check no entry points at a missing title**

```bash
grep -h 'outcome: spec' $L/*.md | sed -E 's/.*outcome: spec -> ([^ ]+) "([^"]*)".*/\1|\2/' | while IFS='|' read -r f t; do grep -q -F "$t" "$f" || echo "MISSING: $f \"$t\""; done
```

Expected: no output.

- [ ] **Step 5: Commit the remaining decisions**, message `docs: capture styling, schema and boot shell decisions from code comments` plus the trailer.
- [ ] **Step 6: Push and open the docs PR** (the branch already holds the design spec, this plan and the decisions)

```bash
git push -u origin comment-removal-spec && gh pr create --base main --head comment-removal-spec --title "docs: capture decisions from code comments before removing them" --body "$(cat <<'EOF'
## What
Records every decision that lives only in a code comment in the specs: contract rules in `docs/api-contract.md`, data rules in `docs/db-schema.md`, everything else in the new `docs/decisions.md`. Also adds the design and the plan for removing the comments.

## Why
Comments are being removed from the codebase and decisions belong in the specs. This PR changes no code, so nothing is lost when the comment-removal PRs follow.

## Next
Separate PRs remove the comments: Go, TypeScript and TSX, then CSS, SQL, HTML and shell.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

Wait for the user to merge it before Task 10.

---

### Task 10: Go renames and extractions

**Files:**
- Modify: Go files that the ledgers marked `rename -> ...` (the list comes from `grep -h 'outcome: .*rename' $L/go-*.md`)

**Interfaces:**
- Consumes: merged docs PR; ledgers with `rename` outcomes for the five `go-*` areas.
- Produces: a branch `strip-go-comments` where every rename is its own commit and the backend tests pass after each.

- [ ] **Step 1: Create the worktree from fresh main**

```bash
cd /home/bash/Dev/tablewise && git fetch -q origin && git worktree add -b strip-go-comments ../tablewise-wt/strip-go-comments origin/main && ln -s /home/bash/Dev/tablewise/.env ../tablewise-wt/strip-go-comments/.env
```

- [ ] **Step 2: List the renames**: `grep -B4 'outcome: .*rename' $L/go-*.md`. If there are none, skip to Task 11.
- [ ] **Step 3: For each rename, one commit**: make the change (rename a function or variable with `gopls rename` or by hand and `go build`, or extract the named helper), run `cd backend && go build ./... && go vet ./... && go test -p 1 ./...`, expect pass, then `git commit -am "refactor(<package>): name <thing> so it needs no comment"` plus the trailer.
- [ ] **Step 4: Confirm the baseline for later comparison**: `cd backend && go test -p 1 ./... 2>&1 | tail -20`. Expected all `ok`; save the output as the pre-strip result.

### Task 11: Strip Go comments

**Files:**
- Modify: every tracked `backend/**/*.go`
- Create: `.git-blame-ignore-revs`

**Interfaces:**
- Consumes: the `strip-go-comments` branch from Task 10 and `gocomments-bin`.
- Produces: zero non-directive comments in Go, verified token-identical to `HEAD`.

- [ ] **Step 1: Re-check the ledgers have no pending entries** (Review Focus): `grep -c 'outcome: pending' $L/go-*.md` expects `0` each.
- [ ] **Step 2: Strip**: `git ls-files 'backend/*.go' | xargs $GOC strip` from the worktree root. Expected: no output. A `multi-line comment shares a line with code` error names the file and line; edit that one comment by hand (it is on a line with code) and rerun.
- [ ] **Step 3: Verify only comments changed**: `git ls-files 'backend/*.go' | xargs $GOC verify`. Expected: no output. Any `code tokens differ` or `directive count changed` is a defect in the strip: investigate that file with `git diff`, fix by hand or the tool, never relax the verifier.
- [ ] **Step 4: Confirm no comment is left**: `git ls-files 'backend/*.go' | xargs $GOC dump`. Expected: no output.
- [ ] **Step 5: Run the full backend checks**

```bash
cd backend && gofmt -l . && go build ./... && go vet ./... && go test -p 1 ./... 2>&1 | tail -20
```

Expected: no `gofmt` output; all packages `ok`, matching the pre-strip run from Task 10. DB tests must run, not skip (`go test -p 1 -v ./internal/auth 2>&1 | grep -c SKIP` expects `0`).

- [ ] **Step 6: Commit the strip on its own**, message `chore(backend): remove code comments` plus the trailer.
- [ ] **Step 7: Record the commit for blame**: `git rev-parse HEAD >> .git-blame-ignore-revs` (the file holds one full commit SHA per line and nothing else, so it carries no comments), then `git add .git-blame-ignore-revs` and commit with `chore: ignore the Go comment removal in blame` plus the trailer. Confirm: `git blame --ignore-revs-file .git-blame-ignore-revs backend/internal/auth/service.go | head -3` shows the commits that last changed the code, not the strip commit. GitHub applies a root-level `.git-blame-ignore-revs` automatically; locally run `git config blame.ignoreRevsFile .git-blame-ignore-revs`.
- [ ] **Step 8: Push, open the PR and wait for the user to merge it**

```bash
git push -u origin strip-go-comments && gh pr create --base main --head strip-go-comments --title "chore(backend): remove code comments" --body "$(cat <<'EOF'
## What
Removes every comment from the Go code (directives excepted). Each decision they recorded is already in the specs (see the docs PR).

## How it was verified
- The strip is a separate commit made with a parser, and a verifier confirmed the code tokens and directive count are identical to the commit before it.
- `go build`, `go vet` and `go test -p 1 ./...` pass, with the database tests running and not skipped.
- The strip commit is listed in `.git-blame-ignore-revs`, so `git blame` skips it.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

### Task 12: Frontend renames and extractions

**Files:**
- Modify: TS and TSX files that ledgers `ts-*` marked `rename -> ...`

**Interfaces:**
- Consumes: merged Go PR; ledgers with `rename` outcomes for `ts-lib`, `ts-components`, `ts-pages`, `ts-rest`.
- Produces: branch `strip-ts-comments` with one commit per rename and the frontend checks passing after each.

- [ ] **Step 1: Create the worktree from fresh main**

```bash
cd /home/bash/Dev/tablewise && git fetch -q origin && git worktree add -b strip-ts-comments ../tablewise-wt/strip-ts-comments origin/main && ln -s /home/bash/Dev/tablewise/frontend/node_modules ../tablewise-wt/strip-ts-comments/frontend/node_modules
```

- [ ] **Step 2: Record the baseline**: `cd frontend && npx vitest run 2>&1 | tail -6 && npx oxlint 2>&1 | tail -3 && npx tsc -b`. Note the test count and the lint warning count (3 at the time of writing); neither may change by the end of Task 13.
- [ ] **Step 3: For each rename, one commit**: make the change, run `npx vitest run && npx tsc -b && npx oxlint`, expect pass and an unchanged warning count, then `git commit -am "refactor(frontend): name <thing> so it needs no comment"` plus the trailer. Also list the empty blocks that only a comment keeps legal: `git ls-files 'frontend/src/*.ts' 'frontend/src/*.tsx' | xargs grep -nE -A1 'catch( \([a-z]+\))? \{$' | grep -E '^\S+-[0-9]+-\s*//'`, and give each one a real statement (for example assign a fallback value) in its own commit. If there are no renames and no such blocks, skip to Task 13.

### Task 13: Strip TypeScript and TSX comments

**Files:**
- Modify: every tracked `frontend/**/*.ts` and `frontend/**/*.tsx` file
- Modify: `.git-blame-ignore-revs`

**Interfaces:**
- Consumes: branch `strip-ts-comments` from Task 12 and the Node tool.
- Produces: only the four allowlisted directives remain in TypeScript; emitted JavaScript identical to `HEAD`.

- [ ] **Step 1: Re-check ledgers**: `grep -c 'outcome: pending' $L/ts-*.md` expects `0` each.
- [ ] **Step 2: Strip**: `git ls-files 'frontend/*.ts' 'frontend/*.tsx' | grep -v node_modules | xargs $TSC strip`. Expected: no output.
- [ ] **Step 3: Verify**: `git ls-files 'frontend/*.ts' 'frontend/*.tsx' | xargs $TSC verify`. Expected: no output; any `code tokens differ`, `emitted JavaScript differs` or `directive count changed` is a defect, never relaxed.
- [ ] **Step 4: Confirm what is left is exactly the allowlist**: `git ls-files 'frontend/*.ts' 'frontend/*.tsx' | xargs grep -nE '^\s*//|/\*|\S\s+//\s'`. Expected: exactly the two `eslint-disable-next-line react-hooks/exhaustive-deps` lines, the `@ts-expect-error` line and the `/// <reference types="vitest/config" />` line (4 lines), with no text after the directives.
- [ ] **Step 5: Run the checks**: `cd frontend && npx vitest run && npx tsc -b && npx oxlint && npx vite build`. Expected: same test count as Task 12 Step 2, same lint warning count, build succeeds. If the warning count grows, the new warnings are most likely empty blocks (an empty `catch {}` such as the non-JSON error body in `lib/api.ts` relied on its comment to be allowed). Do not restore the comment. Undo the strip with `git checkout -- .`, give each such block a real statement in a refactor commit, and redo Steps 2 to 5, so the strip commit stays comment-only.
- [ ] **Step 6: Commit**: `chore(frontend): remove code comments` plus the trailer. Then `git rev-parse HEAD >> .git-blame-ignore-revs`, `git add .git-blame-ignore-revs` and commit `chore: ignore the TypeScript comment removal in blame` plus the trailer.
- [ ] **Step 7: Push, open the PR and wait for the user to merge it**

```bash
git push -u origin strip-ts-comments && gh pr create --base main --head strip-ts-comments --title "chore(frontend): remove code comments" --body "$(cat <<'EOF'
## What
Removes every comment from the TypeScript and TSX code. The `eslint-disable-next-line` lines, the `@ts-expect-error` line and the `vitest/config` reference stay, with any explanation text after them removed. Each decision the comments recorded is already in the specs.

## How it was verified
- The strip is a separate commit made with the TypeScript compiler API. A verifier confirmed the code tokens, the emitted JavaScript and the directive count are identical to the commit before it.
- `vitest`, `tsc -b`, `oxlint` (same warning count) and `vite build` all pass.
- The strip commit is listed in `.git-blame-ignore-revs`.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

### Task 14: Strip CSS comments

**Files:**
- Modify: every tracked `frontend/**/*.css`
- Modify: `.git-blame-ignore-revs`

**Interfaces:**
- Consumes: merged TypeScript PR, a fresh worktree `strip-other-comments` from `origin/main` (same `node_modules` symlink as Task 12) and the Node tool.
- Produces: no comment in any stylesheet; CSS structure identical.

- [ ] **Step 1: Create the worktree**

```bash
cd /home/bash/Dev/tablewise && git fetch -q origin && git worktree add -b strip-other-comments ../tablewise-wt/strip-other-comments origin/main && ln -s /home/bash/Dev/tablewise/frontend/node_modules ../tablewise-wt/strip-other-comments/frontend/node_modules
```

- [ ] **Step 2: Re-check the ledgers**: `grep -c 'outcome: pending' $L/css.md $L/other.md` expects `0` each.
- [ ] **Step 3: Strip and verify**: `git ls-files 'frontend/*.css' | xargs $TSC strip && git ls-files 'frontend/*.css' | xargs $TSC verify`. Expected: no output.
- [ ] **Step 4: Confirm none are left**: `git ls-files 'frontend/*.css' | xargs $TSC dump`. Expected: no output.
- [ ] **Step 5: Check the build and a visual spot-check**: `cd frontend && npx vite build`, expected success; compare the built CSS size before and after (`ls -l dist/assets/*.css`), expected smaller or equal; load two pages in the dev server and confirm they look unchanged.
- [ ] **Step 6: Commit** `chore(frontend): remove CSS comments` plus the trailer, then append its SHA with `git rev-parse HEAD >> .git-blame-ignore-revs` (the file is already in `main` from the Go PR; leave the change uncommitted until Task 16 Step 4).

### Task 15: Strip SQL comments

**Files:**
- Modify: `backend/migrations/*.sql` files with comments

**Interfaces:**
- Consumes: the `strip-other-comments` worktree and the `other.md` ledger (28 SQL lines).
- Produces: no comment in any migration; the schema produced by running every migration is identical.

- [ ] **Step 1: Build the "before" schema in a scratch database**

```bash
cd /home/bash/Dev/tablewise-wt/strip-other-comments && set -a && . /home/bash/Dev/tablewise/.env && set +a
docker exec tablewise-db-1 psql -U "$POSTGRES_USER" -d postgres -c 'DROP DATABASE IF EXISTS cmp_before' -c 'CREATE DATABASE cmp_before'
migrate -database "${DATABASE_URL/\/$POSTGRES_DB/\/cmp_before}" -path backend/migrations up
docker exec tablewise-db-1 pg_dump -U "$POSTGRES_USER" -s cmp_before > /tmp/schema_before.sql
```

Expected: `migrate` reports up to the latest version, and `/tmp/schema_before.sql` is non-empty.

- [ ] **Step 2: Remove the comments by hand** (28 lines; each is a line starting with `--` or a trailing ` -- ...`). Delete the line, or trim the trailing text. SQL string literals that contain `--` are not comments: check each hit in `other.md` before deleting. Re-run the grep to confirm: `grep -nE '^\s*--|\S\s+--\s' backend/migrations/*.sql`. Expected: no output.
- [ ] **Step 3: Build the "after" schema and compare**

```bash
docker exec tablewise-db-1 psql -U "$POSTGRES_USER" -d postgres -c 'DROP DATABASE IF EXISTS cmp_after' -c 'CREATE DATABASE cmp_after'
migrate -database "${DATABASE_URL/\/$POSTGRES_DB/\/cmp_after}" -path backend/migrations up
docker exec tablewise-db-1 pg_dump -U "$POSTGRES_USER" -s cmp_after > /tmp/schema_after.sql
diff <(sed '/^\\\(un\)\?restrict/d' /tmp/schema_before.sql) <(sed '/^\\\(un\)\?restrict/d' /tmp/schema_after.sql) && echo IDENTICAL
```

Expected: `IDENTICAL`. Any difference means a statement changed; fix the migration, never accept the diff. Then drop the scratch databases: `docker exec tablewise-db-1 psql -U "$POSTGRES_USER" -d postgres -c 'DROP DATABASE cmp_before' -c 'DROP DATABASE cmp_after'`.
- [ ] **Step 4: Check the migration tool's bookkeeping assumption**: `migrate -database "$DATABASE_URL" -path backend/migrations version` reports the current version without complaint, and the dev database's `schema_migrations` table holds only a version and a dirty flag (`docker exec tablewise-db-1 psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c '\d schema_migrations'`), so editing applied files cannot invalidate them.
- [ ] **Step 5: Commit** `chore(backend): remove SQL migration comments` plus the trailer, then append its SHA with `git rev-parse HEAD >> .git-blame-ignore-revs`.

### Task 16: Strip the HTML and shell comments, then open the PR

**Files:**
- Modify: `frontend/index.html`, `scripts/gen-sqls-config.sh`
- Modify: `.git-blame-ignore-revs`

**Interfaces:**
- Consumes: the `strip-other-comments` worktree.
- Produces: the last comments removed; PR for CSS, SQL, HTML and shell.

- [ ] **Step 1: Remove the HTML comment** in `frontend/index.html` (the boot shell block comment inside `<head>`). Its content is already in `docs/decisions.md` from Task 9.
- [ ] **Step 2: Remove the shell comments** in `scripts/gen-sqls-config.sh`, keeping the `#!/usr/bin/env bash` line.
- [ ] **Step 3: Check both**: `grep -nE '<!--' frontend/index.html` and `grep -nE '^\s*#' scripts/gen-sqls-config.sh`. Expected: only the shebang line from the second. Run `bash -n scripts/gen-sqls-config.sh` (expects no output) and `cd frontend && npx vite build` (expects success).
- [ ] **Step 4: Commit** `chore: remove HTML and shell comments` plus the trailer, then append its SHA with `git rev-parse HEAD >> .git-blame-ignore-revs` and commit the file as `chore: ignore the remaining comment removal in blame` plus the trailer. Confirm: `wc -l .git-blame-ignore-revs` expects 5 lines (Go, TypeScript, CSS, SQL, HTML and shell).
- [ ] **Step 5: Push, open the PR and wait for the user to merge it**

```bash
git push -u origin strip-other-comments && gh pr create --base main --head strip-other-comments --title "chore: remove CSS, SQL, HTML and shell comments" --body "$(cat <<'EOF'
## What
Removes the remaining comments: stylesheets, SQL migrations, `index.html` and `scripts/gen-sqls-config.sh` (the shebang stays). The SVG files' Inkscape headers are left alone. Each decision is already in the specs.

## How it was verified
- CSS structure is identical before and after (parser comparison) and the production build succeeds.
- Running every migration into a scratch database produces a schema identical to the one from the original migrations.
- The strip commits are listed in `.git-blame-ignore-revs`.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
EOF
)"
```

### Task 17: Final audit and cleanup

**Files:**
- No source changes. Possibly a memory note and removal of worktrees.

**Interfaces:**
- Consumes: all four PRs merged.
- Produces: the success criteria from the spec, verified.

- [ ] **Step 1: Audit a fresh checkout of main**

```bash
cd /home/bash/Dev/tablewise && git fetch -q origin && git worktree add --detach ../tablewise-wt/audit origin/main && cd ../tablewise-wt/audit && ln -s /home/bash/Dev/tablewise/.env .env && ln -s /home/bash/Dev/tablewise/frontend/node_modules frontend/node_modules
git ls-files 'backend/*.go' | xargs $GOC dump
git ls-files 'frontend/*.ts' 'frontend/*.tsx' 'frontend/*.css' | xargs $TSC dump
grep -rnE '^\s*--|\S\s+--\s' backend/migrations; grep -nE '<!--' frontend/index.html; grep -nE '^\s*#' scripts/gen-sqls-config.sh
git ls-files 'frontend/*.ts' 'frontend/*.tsx' | xargs grep -nE '^\s*//|/\*|\S\s+//\s'
```

Expected: the Go and `tscomments` dumps print nothing, the SQL and HTML greps print nothing, the shell grep prints only the shebang, and the last grep prints exactly the four allowlisted directive lines.
- [ ] **Step 2: Run the full checks once more**: `cd backend && go build ./... && go vet ./... && go test -p 1 ./...`, then `cd ../frontend && npx vitest run && npx tsc -b && npx oxlint && npx vite build`. Expected: green, with the test counts and lint warning count from Tasks 10 and 12.
- [ ] **Step 3: Confirm every ledger decision is findable**: spot-check five `spec` outcomes per area by searching `docs/` for the entry title. Expected: found.
- [ ] **Step 4: Remove the worktrees and branches** that are merged (`audit`, `comment-removal-spec`, `strip-go-comments`, `strip-ts-comments`, `strip-other-comments`), and keep `/home/bash/Dev/tablewise-wt/_comment-tools` until the user says it can go.
- [ ] **Step 5: Save one memory note** that code comments are removed and decisions live in `docs/decisions.md`, linked to the existing feedback notes, and add its index line to `MEMORY.md`.
