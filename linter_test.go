// Copyright 2025 Pinterest
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package thriftcheck

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/thriftrw/ast"
)

func TestWithLogger(t *testing.T) {
	logger := log.New(io.Discard, "", 0)
	linter := NewLinter(Checks{}, WithLogger(logger))
	if linter.logger != logger {
		t.Errorf("expected logger to be %v, got %v", logger, linter.logger)
	}
}

func TestWithIncludes(t *testing.T) {
	includes := []string{"a", "b/", "../c/..", "/d", "./e", ""}
	expected := []string{"a", "b", "..", "/d", "e", "."}
	linter := NewLinter(Checks{}, WithIncludes(includes))
	if !reflect.DeepEqual(linter.includes, expected) {
		t.Errorf("expected includes to be %v, got %v", expected, linter.includes)
	}
}

func TestLint(t *testing.T) {
	linter := NewLinter(Checks{
		NewCheck("node", func(c *C, n ast.Node) { c.Errorf(n, "node") }),
		NewCheck("field", func(c *C, f *ast.Field) { c.Errorf(f, "field") }),
		NewCheck("enumitem", func(c *C, f *ast.EnumItem) { c.Errorf(f, "enumitem") }),
	})

	s := strings.NewReader(`
		struct TestStruct {
			1: string field1
			2: bool field2
		}

		enum TestEnum {
			ONE = 1
			TWO = 2
		}
	`)

	msgs, err := linter.Lint(s, "t.thrift")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	counts := make(map[string]int)
	for _, m := range msgs {
		counts[m.Check]++
	}

	if counts["node"] != 9 {
		t.Errorf("expected 9 node; got %v", counts)
	}
	if counts["field"] != 2 {
		t.Errorf("expected 2 fields; got %v", counts)
	}
	if counts["enumitem"] != 2 {
		t.Errorf("expected 2 enumitems; got %v", counts)
	}
}

func TestResolvesIncludes(t *testing.T) {
	dir := t.TempDir()
	incDir := t.TempDir()
	cwd := t.TempDir()
	t.Chdir(cwd)
	files := map[string]string{
		filepath.Join(dir, "sub", "deep.thrift"):      `const i32 DEEP = 1`,
		filepath.Join(dir, "shared.thrift"):           `const i32 LOCAL = 1`,
		filepath.Join(incDir, "shared.thrift"):        `const i32 OTHER = 1`,
		filepath.Join(incDir, "common", "inc.thrift"): `const i32 INC = 1`,
		filepath.Join(incDir, "lib.thrift"):           `const i32 LIB = 1`,
		filepath.Join(cwd, "lib.thrift"):              `const i32 CWD = 1`,
		filepath.Join(dir, "main.thrift"): `
			include "shared.thrift"
			include "sub/deep.thrift"
			include "common/inc.thrift"
			include "lib.thrift"
			const i32 A = shared.LOCAL
			const i32 B = deep.DEEP
			const i32 C = inc.INC
			const i32 D = shared.OTHER
			const i32 E = lib.LIB
		`,
	}
	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	var unresolved []string
	linter := NewLinter(Checks{
		NewCheck("ref", func(c *C, ref ast.ConstantReference) {
			if c.ResolveConstant(ref) == nil {
				unresolved = append(unresolved, ref.Name)
			}
		}),
	}, WithIncludes([]string{incDir}))

	if _, err := linter.LintFiles([]string{filepath.Join(dir, "main.thrift")}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The including file's directory takes precedence over the include paths,
	// and the working directory is not searched.
	if want := []string{"shared.OTHER"}; !reflect.DeepEqual(unresolved, want) {
		t.Errorf("expected unresolved references %v, got %v", want, unresolved)
	}
}

func TestUnparsableInclude(t *testing.T) {
	t.Chdir(t.TempDir())
	files := map[string]string{
		"bad.thrift":  `struct Broken {`,
		"good.thrift": `struct Fine {}`,
		"x.thrift": `
			include "good.thrift"
			include "missing.thrift"
			include "bad.thrift"
			typedef bad.Broken T
			typedef bad.Broken U
		`,
		"y.thrift": `include "bad.thrift"`,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	msgs, err := NewLinter(Checks{}).LintFiles([]string{"x.thrift", "y.thrift"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	got := make([]string, len(msgs))
	for i, m := range msgs {
		got[i] = m.String()
	}
	cause := `error: unable to parse "bad.thrift": line 1: syntax error: unexpected $end (parse)`
	want := []string{"x.thrift:4:4: " + cause, "y.thrift:1:1: " + cause}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected %q, got %q", want, got)
	}
}

func TestLintSameFilename(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("inc.thrift", []byte(`const i32 A = 1`), 0o600); err != nil {
		t.Fatal(err)
	}

	linter := NewLinter(Checks{
		NewCheck("ref", func(c *C, ref ast.ConstantReference) {
			if c.ResolveConstant(ref) == nil {
				c.Errorf(ref, "%s", ref.Name)
			}
		}),
	})

	for _, tt := range []struct {
		src  string
		want int
	}{
		{"include \"inc.thrift\"\nconst i32 B = inc.A", 0},
		{"include \"inc.thrift\"\nconst i32 B = inc.MISSING", 1},
		{`struct Broken {`, 1},
		{"include \"inc.thrift\"\nconst i32 B = inc.A", 0},
	} {
		msgs, err := linter.Lint(strings.NewReader(tt.src), "main.thrift")
		if err != nil {
			t.Fatal(err)
		}
		if len(msgs) != tt.want {
			t.Errorf("%q: expected %d messages, got %v", tt.src, tt.want, msgs)
		}
	}

	// Replaced content isn't retained.
	if n := len(linter.parser.paths); n != 2 {
		t.Errorf("expected 2 saved programs, got %d", n)
	}
}

func TestParseError(t *testing.T) {
	tests := []struct {
		s    string
		want []string
	}{
		{
			s: `namespace`,
			want: []string{
				`t.thrift:1:1: error: syntax error: unexpected $end, expecting IDENTIFIER or '*' (parse)`,
			},
		},
		{
			s: `struct S {}}`,
			want: []string{
				`t.thrift:1:12: error: syntax error: unexpected '}' (parse)`,
			},
		},
	}

	linter := NewLinter(Checks{})
	for _, tt := range tests {
		msgs, err := linter.Lint(strings.NewReader(tt.s), "t.thrift")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		strings := make([]string, len(msgs))
		for i, m := range msgs {
			strings[i] = m.String()
		}
		if !reflect.DeepEqual(strings, tt.want) {
			t.Errorf("%s:\n- %v\n+ %v", tt.s, tt.want, strings)
		}
	}
}

func TestNoLint(t *testing.T) {
	linter := NewLinter(Checks{
		NewCheck("check.warn", func(c *C, n ast.Node) { c.Warningf(n, "") }),
		NewCheck("check.error", func(c *C, n ast.Node) { c.Errorf(n, "") }),
	})

	nolint := func(v string) *ast.Annotation {
		return &ast.Annotation{Name: "nolint", Value: v}
	}

	type test struct {
		desc   string
		node   *ast.Program
		checks map[ast.Node][]string
	}

	tests := []test{
		func() (tt test) {
			a := nolint("")
			f := &ast.Field{}
			n := &ast.Struct{Annotations: []*ast.Annotation{a}, Fields: []*ast.Field{f}}

			tt.desc = "struct nolint"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{}
			return
		}(),
		func() (tt test) {
			a := nolint("check")
			f := &ast.Field{}
			n := &ast.Struct{Annotations: []*ast.Annotation{a}, Fields: []*ast.Field{f}}

			tt.desc = "struct nolint:check"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{}
			return
		}(),
		func() (tt test) {
			a := nolint("check.warn")
			f := &ast.Field{}
			n := &ast.Struct{Annotations: []*ast.Annotation{a}, Fields: []*ast.Field{f}}

			tt.desc = "struct nolint:check.warn"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				a: {"check.error"},
				f: {"check.error"},
				n: {"check.error"},
			}
			return
		}(),
		func() (tt test) {
			a := nolint("check.warn, check.error")
			f := &ast.Field{}
			n := &ast.Struct{Annotations: []*ast.Annotation{a}, Fields: []*ast.Field{f}}

			tt.desc = "struct nolint:check.warn,check.error"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{}
			return
		}(),
		func() (tt test) {
			a := nolint("")
			f := &ast.Field{Annotations: []*ast.Annotation{a}}
			n := &ast.Struct{Fields: []*ast.Field{f}}

			tt.desc = "field nolint"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				n: {"check.warn", "check.error"},
			}
			return
		}(),
		func() (tt test) {
			a := nolint("check")
			f := &ast.Field{Annotations: []*ast.Annotation{a}}
			n := &ast.Struct{Fields: []*ast.Field{f}}

			tt.desc = "field nolint:check"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				n: {"check.warn", "check.error"},
			}
			return
		}(),
		func() (tt test) {
			a := nolint("check.warn")
			f := &ast.Field{Annotations: []*ast.Annotation{a}}
			n := &ast.Struct{Fields: []*ast.Field{f}}

			tt.desc = "field nolint:check.warn"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				a: {"check.error"},
				f: {"check.error"},
				n: {"check.warn", "check.error"},
			}
			return
		}(),
		func() (tt test) {
			a := nolint("check.warn, check.error")
			f := &ast.Field{Annotations: []*ast.Annotation{a}}
			n := &ast.Struct{Fields: []*ast.Field{f}}

			tt.desc = "field nolint:check.warn,check.error"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				n: {"check.warn", "check.error"},
			}
			return
		}(),
		func() (tt test) {
			a := nolint("check")
			f := &ast.Field{Annotations: []*ast.Annotation{a}}
			sibling := &ast.Field{Name: "sibling"}
			n := &ast.Struct{Fields: []*ast.Field{f, sibling}}

			tt.desc = "field nolint does not apply to siblings"
			tt.node = &ast.Program{Definitions: []ast.Definition{n}}
			tt.checks = map[ast.Node][]string{
				n:       {"check.warn", "check.error"},
				sibling: {"check.warn", "check.error"},
			}
			return
		}(),
	}

	annotations := []*ast.Annotation{nolint("check")}
	for _, typ := range []ast.Type{
		ast.BaseType{Annotations: annotations},
		ast.ListType{ValueType: ast.BaseType{}, Annotations: annotations},
		ast.SetType{ValueType: ast.BaseType{}, Annotations: annotations},
		ast.MapType{KeyType: ast.BaseType{}, ValueType: ast.BaseType{}, Annotations: annotations},
	} {
		n := &ast.Typedef{Type: typ}
		tests = append(tests, test{
			desc:   fmt.Sprintf("%T nolint", typ),
			node:   &ast.Program{Definitions: []ast.Definition{n}},
			checks: map[ast.Node][]string{n: {"check.warn", "check.error"}},
		})
	}

	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			actual := map[ast.Node][]string{}
			for _, m := range linter.lint(tt.node, "filename.thrift", nil) {
				if _, ok := m.Node.(*ast.Program); !ok {
					actual[m.Node] = append(actual[m.Node], m.Check)
				}
			}
			if !reflect.DeepEqual(actual, tt.checks) {
				t.Errorf("expected %#v, got %#v", tt.checks, actual)
			}
		})
	}
}
