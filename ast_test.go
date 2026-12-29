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
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"go.uber.org/thriftrw/ast"
)

func TestDoc(t *testing.T) {
	tests := []struct {
		node ast.Node
		want string
	}{
		{&ast.Struct{}, ""},
		{&ast.Struct{Doc: ""}, ""},
		{&ast.Struct{Doc: "String"}, "String"},
	}

	for _, tt := range tests {
		got := Doc(tt.node)
		if got != tt.want {
			t.Errorf("expected %s but got %s", tt.want, got)
		}
	}
}

func TestResolveConstant(t *testing.T) {
	tests := []struct {
		ref  ast.ConstantReference
		prog *ast.Program
		want reflect.Type
		err  bool
	}{
		{
			ast.ConstantReference{Name: "Constant"},
			&ast.Program{Definitions: []ast.Definition{
				&ast.Constant{Name: "Constant"},
			}},
			reflect.TypeFor[*ast.Constant](),
			false,
		},
		{
			ast.ConstantReference{Name: "Enum.Value"}, &ast.Program{Definitions: []ast.Definition{
				&ast.Enum{
					Name: "Enum",
					Items: []*ast.EnumItem{
						{Name: "Value"},
					},
				},
			}}, reflect.TypeFor[*ast.EnumItem](),
			false,
		},
		{
			ast.ConstantReference{Name: "Unknown"},
			&ast.Program{},
			nil,
			true,
		},
	}

	for _, tt := range tests {
		n, err := ResolveConstant(tt.ref, tt.prog, nil)
		if tt.err {
			if err == nil {
				t.Errorf("expected an error, got %s", n)
			}
		} else if err != nil {
			t.Errorf("unexpected error: %s", err)
		}
		if got := reflect.TypeOf(n); tt.want != nil && got != tt.want {
			t.Errorf("expected %v but got %v", tt.want, got)
		}
	}
}

func TestResolveType(t *testing.T) {
	dir := t.TempDir()
	shared := `
enum Color { RED = 1 }
typedef Color Colour
typedef string UserId
typedef UserId MemberId
`
	if err := os.WriteFile(filepath.Join(dir, "shared.thrift"), []byte(shared), 0644); err != nil {
		t.Fatal(err)
	}

	const color, alias, loop1 = "Color", "Alias", "Loop1"

	prog := &ast.Program{
		Headers: []ast.Header{&ast.Include{Path: "shared.thrift"}},
		Definitions: []ast.Definition{
			&ast.Struct{Name: color, Type: ast.StructType},
			&ast.Typedef{Name: alias, Type: ast.TypeReference{Name: color}},
			&ast.Typedef{Name: "AliasOfAlias", Type: ast.TypeReference{Name: alias}},
			&ast.Typedef{Name: "SharedAlias", Type: ast.TypeReference{Name: "shared.MemberId"}},
			&ast.Typedef{Name: loop1, Type: ast.TypeReference{Name: "Loop2"}},
			&ast.Typedef{Name: "Loop2", Type: ast.TypeReference{Name: loop1}},
			&ast.Typedef{Name: "Dangling", Type: ast.TypeReference{Name: "Unknown"}},
		},
	}

	tests := []struct {
		name string
		want reflect.Type
	}{
		{color, reflect.TypeFor[*ast.Struct]()},
		{alias, reflect.TypeFor[*ast.Struct]()},
		{"AliasOfAlias", reflect.TypeFor[*ast.Struct]()},
		{"SharedAlias", reflect.TypeFor[ast.BaseType]()},
		{"shared.MemberId", reflect.TypeFor[ast.BaseType]()},
		// "Color" is an enum in shared.thrift but a struct in this program.
		{"shared.Colour", reflect.TypeFor[*ast.Enum]()},
		{loop1, nil},
		{"Dangling", nil},
	}

	for _, tt := range tests {
		n, err := ResolveType(ast.TypeReference{Name: tt.name}, prog, NewFileParser([]string{dir}))
		if (err != nil) != (tt.want == nil) {
			t.Errorf("%s: unexpected error: %v", tt.name, err)
		}
		if got := reflect.TypeOf(n); got != tt.want {
			t.Errorf("%s: expected %v but got %v", tt.name, tt.want, got)
		}
	}
}
