package journal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestSpecLinks checks references on Go declarations. Behavioral tests own the assertions.
func TestSpecLinks(t *testing.T) {
	index, err := os.ReadFile("SPEC.md")
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string]*coverage{}
	linked := map[string]bool{}
	links := regexp.MustCompile(`\]\((internal/domain/[^)]+/SPEC\.md)\)`)
	for _, link := range links.FindAllStringSubmatch(string(index), -1) {
		path := link[1]
		linked[path] = true
		readRules(t, path, rules)
	}
	if len(rules) == 0 {
		t.Fatal("SPEC.md links to no domain rules")
	}

	err = fs.WalkDir(os.DirFS("."), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor" || d.Name() == "testdata") {
				return fs.SkipDir
			}
			return nil
		}
		if d.Name() == "SPEC.md" && strings.HasPrefix(path, "internal/domain/") && !linked[path] {
			t.Errorf("%s: missing link from root SPEC.md", path)
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		checkReferences(t, path, rules)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for id, c := range rules {
		if !c.enforced {
			t.Errorf("%s: %s missing Enforces reference", c.source, id)
		}
		if !c.verified {
			t.Errorf("%s: %s missing Verifies reference", c.source, id)
		}
	}
}

type coverage struct {
	source             string
	enforced, verified bool
}

var rule = regexp.MustCompile(`^- \*\*([A-Z]{3}-[0-9]{3})\*\* \S`)

func readRules(t *testing.T, path string, rules map[string]*coverage) {
	spec, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	before := len(rules)
	for i, line := range strings.Split(string(spec), "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		match := rule.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("%s:%d: expected - **ABC-001** followed by a rule", path, i+1)
			continue
		}
		id := match[1]
		if prev := rules[id]; prev != nil {
			t.Errorf("%s:%d: duplicate %s already defined in %s", path, i+1, id, prev.source)
			continue
		}
		rules[id] = &coverage{source: path}
	}
	if len(rules) == before {
		t.Errorf("%s: no unique rules", path)
	}
}

var testName = regexp.MustCompile(`^(Test|Fuzz)[A-Z_]`)

func checkReferences(t *testing.T, path string, rules map[string]*coverage) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	functions := map[*ast.CommentGroup]*ast.FuncDecl{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Doc != nil {
			functions[fn.Doc] = fn
		}
	}
	tests := strings.HasSuffix(path, "_test.go")
	for _, group := range file.Comments {
		for _, comment := range group.List {
			role, ids, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(comment.Text, "//")), ":")
			if !ok || (role != "Enforces" && role != "Verifies" && role != "Assumes") {
				continue
			}
			pos := files.Position(comment.Pos())
			fn := functions[group]
			if fn == nil {
				t.Errorf("%s: attach %s to a function", pos, role)
				continue
			}
			if role == "Enforces" && tests {
				t.Errorf("%s: enforcement belongs in production code", pos)
			}
			if role == "Verifies" && (!tests || fn.Recv != nil || !testName.MatchString(fn.Name.Name)) {
				t.Errorf("%s: verification requires a Test or Fuzz function", pos)
			}
			for ref := range strings.SplitSeq(ids, ",") {
				id := strings.TrimSpace(ref)
				c := rules[id]
				if c == nil {
					t.Errorf("%s: unknown rule %q", pos, id)
					continue
				}
				switch role {
				case "Enforces":
					c.enforced = true
				case "Verifies":
					c.verified = true
				}
			}
		}
	}
}
