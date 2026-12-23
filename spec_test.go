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
	spec, err := os.ReadFile("SPEC.md")
	if err != nil {
		t.Fatal(err)
	}
	rules := map[string]*coverage{}
	rule := regexp.MustCompile(`^- \*\*([A-Z]{3}-[0-9]{3})\*\* \S`)
	for i, line := range strings.Split(string(spec), "\n") {
		if !strings.HasPrefix(line, "- ") {
			continue
		}
		match := rule.FindStringSubmatch(line)
		if match == nil {
			t.Errorf("SPEC.md:%d: expected - **ABC-001** followed by a rule", i+1)
			continue
		}
		id := match[1]
		if rules[id] != nil {
			t.Errorf("SPEC.md:%d: duplicate %s", i+1, id)
		}
		rules[id] = &coverage{}
	}
	if len(rules) == 0 {
		t.Fatal("SPEC.md contains no rules")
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
			t.Errorf("%s: missing Enforces reference", id)
		}
		if !c.verified {
			t.Errorf("%s: missing Verifies reference", id)
		}
	}
}

type coverage struct{ enforced, verified bool }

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
