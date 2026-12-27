package main

// The Go snippets of the README and of the docs pages come from this module, so that they
// compile and cannot drift:
//
//   - a docs page imports a source file with "?raw" and shows it whole with code={source}, one
//     of its functions with goFunc(source, 'name'), or one of its declarations without the body
//     with goDecl(source, 'name') (docs/src/go-snippet.js). The files are this module's, the
//     library's own (for the API reference) and the live test of tests/integration;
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
	rawImport      = regexp.MustCompile(`(?m)^import (\w+) from '((?:\.\./)+(?:(?:example-app(?:/quickstart)?|tests/integration)/)?\w+\.go)\?raw';$`)
	embeddedFile   = regexp.MustCompile(`code=\{(\w+)\}`)
	embeddedFunc   = regexp.MustCompile(`goFunc\((\w+), '(\w+)'\)`)
	embeddedDecl   = regexp.MustCompile(`goDecl\((\w+), '(\w+)'\)`)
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

// goDeclared fails when the Go file at path has no top-level declaration called name that
// goDecl can show: a func or method with its signature on one line, a struct, or a one-line
// type, const or var.
func goDeclared(path, name string) error {
	source, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !regexp.MustCompile(`(?m)^(?:func (?:\([^)]*\) )?` + name + `\(.* \{$|type ` + name + ` struct \{$|(?:type|const|var) ` + name + `\b.*[^{(\n]$)`).Match(source) {
		return fmt.Errorf("no declaration %s in %s", name, path)
	}
	return nil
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
	embedded = len(fences)
	// check counts one embed of the import called variable and reports what is wrong with it.
	check := func(variable string, verify func(source string) error) {
		embedded++
		source, imported := imports[variable]
		if !imported {
			problems = append(problems, variable+" is not a ?raw import of a Go source")
			return
		}
		if err := verify(source); err != nil {
			problems = append(problems, err.Error())
		}
	}
	for _, file := range embeddedFile.FindAllStringSubmatch(text, -1) {
		check(file[1], func(source string) error {
			_, err := goSource(source, "")
			return err
		})
	}
	for _, call := range embeddedFunc.FindAllStringSubmatch(text, -1) {
		check(call[1], func(source string) error {
			_, err := goSource(source, call[2])
			return err
		})
	}
	for _, call := range embeddedDecl.FindAllStringSubmatch(text, -1) {
		check(call[1], func(source string) error { return goDeclared(source, call[2]) })
	}
	return embedded, problems
}

// The cases goDecl (docs/src/go-snippet.js) can show, and those it cannot: the docs build,
// which pull requests do not run, would fail on them or show their first line only.
func TestGoDeclared_OnlyWhatGoDeclCanShow(t *testing.T) {
	for name, tc := range map[string]struct {
		source   string
		declared bool
	}{
		"a func":                {"func Name(a int) error {\n}\n", true},
		"a method":              {"func (t *T) Name() {\n}\n", true},
		"a struct":              {"type Name struct {\n\tA int\n}\n", true},
		"a one-line type":       {"type Name string\n", true},
		"a one-line const":      {"const Name = \"name\"\n", true},
		"a one-line var":        {"var Name = errors.New(\"name\")\n", true},
		"a wrapped signature":   {"func Name(\n\ta int,\n) error {\n}\n", false},
		"a wrapped method":      {"func (t *T) Name(a int,\n\tb int) {\n}\n", false},
		"an interface":          {"type Name interface {\n\tA()\n}\n", false},
		"a multi-line var":      {"var Name = []string{\n\t\"a\",\n}\n", false},
		"a multi-line var call": {"var Name = errors.Join(\n\terrA,\n)\n", false},
		"a longer name":         {"type Names string\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source.go")
			require.NoError(t, os.WriteFile(path, []byte(tc.source), 0o600))

			err := goDeclared(path, "Name")

			assert.Equal(t, tc.declared, err == nil, "%v", err)
		})
	}
}

func TestSnippets_ComeFromTheExampleApp(t *testing.T) {
	const docs = "../docs/src/content/docs/"
	for _, page := range []string{
		"../README.md",
		docs + "concepts/client-access.mdx",
		docs + "concepts/configuration.mdx",
		docs + "concepts/middleware.mdx",
		docs + "concepts/responses.mdx",
		docs + "concepts/streaming.mdx",
		docs + "getting-started/install.mdx",
		docs + "getting-started/quick-start.mdx",
		docs + "production/errors.mdx",
		docs + "production/observability.mdx",
		docs + "production/testing.mdx",
		docs + "reference/api.mdx",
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
		"an embed of no import":       {"goFunc(app, 'main')", "app is not a ?raw import of a Go source"},
		"a whole file":                {imported + "<Code code={app} />", ""},
		"a whole file of no import":   {"<Code code={app} />", "app is not a ?raw import of a Go source"},
		"the quickstart's file":       {"import app from '../../../../../example-app/quickstart/main.go?raw';\n<Code code={app} />", ""},
		"a declaration":               {imported + "goDecl(app, 'newRouter')", ""},
		"a missing declaration":       {imported + "goDecl(app, 'gone')", "no declaration gone in ../example-app/main.go"},
		"an import with a wrong path": {"import app from '../example-app/main.go?raw';\ngoFunc(app, 'main')", "open ../docs/src/content/docs/example-app/main.go: no such file or directory"},
	} {
		t.Run(name, func(t *testing.T) {
			_, problems := snippetProblems(page, tc.text)

			assert.Equal(t, tc.want, strings.Join(problems, "\n"))
		})
	}
}
