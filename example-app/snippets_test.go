package main

// The Go snippets of the README and of the docs pages come from this module, so that they
// compile and cannot drift:
//
//   - a docs page imports a source file with "?raw" and shows one of its functions with
//     goFunc(source, 'name') (docs/src/go-snippet.js);
//   - the README cannot import, so each of its Go fences copies a file or a function named by
//     the comment above it: <!-- embed: example-app/file.go name -->.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	goFenceOpening = regexp.MustCompile("(?m)^[ \\t]*(?:`{3,}|~{3,})[ \\t]*(?:go|golang)\\b")
	markedGoFence  = regexp.MustCompile("(?m)^<!-- embed: (example-app/\\S+\\.go)(?: (\\w+))? -->\n```go\n((?:.*\n)*?)```$")
	rawImport      = regexp.MustCompile(`(?m)^import (\w+) from '((?:\.\./)+example-app/[^']+\.go)\?raw';$`)
	embeddedFunc   = regexp.MustCompile(`goFunc\((\w+), '(\w+)'\)`)
)

// goSource returns the source of the top-level function name of the Go file at path, or the
// whole file when name is empty.
func goSource(path, name string) (string, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if name == "" {
		return string(source), nil
	}
	found := regexp.MustCompile(`(?ms)^func ` + name + `\(.*?^}\n`).Find(source)
	if found == nil {
		return "", fmt.Errorf("no func %s in %s", name, path)
	}
	return string(found), nil
}

// snippetProblems returns how many snippets the page at path takes from this module, and what
// is wrong with its Go code.
func snippetProblems(path, text string) (embedded int, problems []string) {
	fences := markedGoFence.FindAllStringSubmatch(text, -1)
	if unmarked := len(goFenceOpening.FindAllString(text, -1)) - len(fences); unmarked != 0 {
		problems = append(problems, fmt.Sprintf("%d Go fences with no embed comment", unmarked))
	}
	for _, fence := range fences {
		// The README is at the repository root, one level above this module.
		want, err := goSource(filepath.Join("..", fence[1]), fence[2])
		switch {
		case err != nil:
			problems = append(problems, err.Error())
		case fence[3] != want:
			problems = append(problems, fmt.Sprintf("the fence differs from %s %s", fence[1], fence[2]))
		}
	}

	imports := map[string]string{}
	for _, match := range rawImport.FindAllStringSubmatch(text, -1) {
		imports[match[1]] = filepath.Join(filepath.Dir(path), match[2])
	}
	calls := embeddedFunc.FindAllStringSubmatch(text, -1)
	for _, call := range calls {
		source, imported := imports[call[1]]
		if !imported {
			problems = append(problems, call[1]+" is not a ?raw import of an example-app file")
			continue
		}
		if _, err := goSource(source, call[2]); err != nil {
			problems = append(problems, err.Error())
		}
	}
	return len(fences) + len(calls), problems
}

func TestSnippets_ComeFromTheExampleApp(t *testing.T) {
	const concepts = "../docs/src/content/docs/concepts/"
	for _, page := range []string{
		"../README.md",
		concepts + "client-access.mdx",
		concepts + "configuration.mdx",
		concepts + "middleware.mdx",
		concepts + "responses.mdx",
		concepts + "streaming.mdx",
	} {
		t.Run(filepath.Base(page), func(t *testing.T) {
			text, err := os.ReadFile(page)
			require.NoError(t, err)

			embedded, problems := snippetProblems(page, string(text))

			assert.Empty(t, problems)
			assert.Positive(t, embedded)
		})
	}
}

func TestSnippets_ProblemsAreReported(t *testing.T) {
	const page = "../docs/src/content/docs/concepts/page.mdx"
	const imported = "import app from '../../../../../example-app/main.go?raw';\n"

	for name, tc := range map[string]struct {
		text string
		want string // empty when the page has no problem
	}{
		"a plain fence before go":     {"```\ngo test ./...\n```\ngo on reading\n", ""},
		"an inline fence":             {"```go\nx := 1\n```\n", "1 Go fences with no embed comment"},
		"an indented inline fence":    {"  ~~~golang\n  x := 1\n  ~~~\n", "1 Go fences with no embed comment"},
		"a drifted copy":              {"<!-- embed: example-app/main.go main -->\n```go\nfunc main() {}\n```\n", "the fence differs from example-app/main.go main"},
		"a copy of a missing func":    {"<!-- embed: example-app/main.go gone -->\n```go\n```\n", "no func gone in ../example-app/main.go"},
		"an embed of a missing func":  {imported + "goFunc(app, 'gone')", "no func gone in ../example-app/main.go"},
		"an embed of no import":       {"goFunc(app, 'main')", "app is not a ?raw import of an example-app file"},
		"an import with a wrong path": {"import app from '../example-app/main.go?raw';\ngoFunc(app, 'main')", "open ../docs/src/content/docs/example-app/main.go: no such file or directory"},
	} {
		t.Run(name, func(t *testing.T) {
			_, problems := snippetProblems(page, tc.text)

			assert.Equal(t, tc.want, strings.Join(problems, "\n"))
		})
	}
}
