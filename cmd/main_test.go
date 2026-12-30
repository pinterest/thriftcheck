// Copyright 2026 Pinterest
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

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/kkyr/fig"
	"github.com/pinterest/thriftcheck"
	"rsc.io/getopt"
)

func TestLoadConfigPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "sub", "config.toml")
	if err := os.WriteFile(path, []byte(`includes = ["shared"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	original := configFile
	t.Cleanup(func() { configFile = original })

	for _, p := range []string{path, filepath.Join("sub", "config.toml")} {
		configFile = ConfigFile{path: p, given: true}
		var cfg Config
		if err := loadConfig(&cfg); err != nil {
			t.Fatalf("%s: unexpected error: %v", p, err)
		}
		if got := fmt.Sprint(cfg.Includes); got != "[shared]" {
			t.Errorf("%s: unexpected includes: %s", p, got)
		}
	}
}

func TestLoadConfigUnreadablePath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	original := configFile
	t.Cleanup(func() { configFile = original })

	for _, p := range []string{dir, filepath.Join(file, "config.toml")} {
		configFile = ConfigFile{path: p, given: true}
		var cfg Config
		if err := loadConfig(&cfg); err == nil || errors.Is(err, fig.ErrFileNotFound) {
			t.Errorf("%s: unexpected error: %v", p, err)
		}
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	t.Chdir(t.TempDir())

	original := configFile
	t.Cleanup(func() { configFile = original })

	// Defaults apply when the default configuration file doesn't exist.
	var cfg Config
	if err := loadConfig(&cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := fmt.Sprint(cfg.Checks.Map.Key.AllowedTypes); got != "[base enum]" {
		t.Errorf("unexpected default map key types: %s", got)
	}
	if got := fmt.Sprint(cfg.Checks.Set.AllowedTypes); got != "[base enum]" {
		t.Errorf("unexpected default set value types: %s", got)
	}

	// An explicitly given file must exist, even if it's the default one.
	for _, args := range [][]string{
		{"-c", filepath.Join(t.TempDir(), "missing.toml")},
		{"-c", ".thriftcheck.toml"},
		{"--config", ".thriftcheck.toml"},
		{"--config=./.thriftcheck.toml"},
	} {
		configFile = original
		if err := getopt.CommandLine.Parse(args); err != nil {
			t.Fatal(err)
		}
		if err := loadConfig(&cfg); !errors.Is(err, fig.ErrFileNotFound) {
			t.Errorf("%v: expected ErrFileNotFound, got: %v", args, err)
		}
	}
}

func TestExpandPathsSymlinkedDir(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("real", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("real", "a.thrift"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", "link"); err != nil {
		t.Skipf("symlinks are not supported: %v", err)
	}

	for _, dir := range []string{"link", "link/", "real"} {
		got, err := expandPaths([]string{dir})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{filepath.Join(dir, "a.thrift")}
		if !slices.Equal(got, want) {
			t.Errorf("%s: expected %v, got %v", dir, want, got)
		}
	}
}

func TestCheckNames(t *testing.T) {
	checks := thriftcheck.Checks{{Name: "enum.size"}, {Name: "field.id.zero"}}

	if err := checkNames(checks, []string{"enum", "field.id", "field.id.zero"}); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	for _, name := range []string{"enums", "field.i", "enum.size.max", ""} {
		if err := checkNames(checks, []string{name}); err == nil {
			t.Errorf("%q: expected an error", name)
		}
	}
}
