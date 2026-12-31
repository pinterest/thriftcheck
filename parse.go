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
	"os"
	"path/filepath"
	"sync"

	"go.uber.org/thriftrw/ast"
	"go.uber.org/thriftrw/idl"
)

// Parse parses Thrift document content.
func Parse(r io.Reader) (*ast.Program, *idl.Info, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}

	cfg := idl.Config{Info: &idl.Info{}}
	prog, err := cfg.Parse(b)
	return prog, cfg.Info, err
}

type parsedFile struct {
	prog *ast.Program
	info *idl.Info
}

// FileParser caches parsed Thrift files to avoid re-parsing included files.
// It is safe for concurrent use by multiple goroutines.
type FileParser struct {
	mu    sync.RWMutex
	cache map[string]parsedFile
	paths map[*ast.Program]string
	dirs  []string
}

// NewParser returns a new Parser with a list of directories that will be
// searched for files.
func NewFileParser(dirs []string) *FileParser {
	return &FileParser{
		cache: make(map[string]parsedFile),
		paths: make(map[*ast.Program]string),
		dirs:  dirs,
	}
}

// Parse parses Thrift document content with the given filename.
func (p *FileParser) Parse(r io.Reader, filename string) (*ast.Program, *idl.Info, error) {
	filename, err := filepath.Abs(filename)
	if err != nil {
		return nil, nil, err
	}

	prog, info, err := Parse(r)

	p.mu.Lock()
	delete(p.paths, p.cache[filename].prog)
	delete(p.cache, filename)
	if err == nil {
		p.cache[filename] = parsedFile{prog: prog, info: info}
		p.paths[prog] = filename
	}
	p.mu.Unlock()

	return prog, info, err
}

// parseFile is like Parse but always returns a cached result when available.
func (p *FileParser) parseFile(r io.Reader, filename string) (*ast.Program, *idl.Info, error) {
	filename, err := filepath.Abs(filename)
	if err != nil {
		return nil, nil, err
	}

	p.mu.RLock()
	cached, ok := p.cache[filename]
	p.mu.RUnlock()

	if ok {
		return cached.prog, cached.info, nil
	}
	return p.Parse(r, filename)
}

// ParseFile parses a Thrift file from its filename.
func (p *FileParser) ParseFile(filename string) (*ast.Program, *idl.Info, error) {
	if filepath.IsAbs(filename) {
		if f, err := os.Open(filename); err == nil {
			defer f.Close()
			return p.parseFile(f, filename)
		}
		return nil, nil, fmt.Errorf("%s not found", filename)
	}

	dirs := append([]string{filepath.Dir(filename)}, p.dirs...)
	for _, dir := range dirs {
		if f, err := os.Open(filepath.Join(dir, filename)); err == nil {
			defer f.Close()
			return p.parseFile(f, f.Name())
		}
	}

	return nil, nil, fmt.Errorf("%s not found in %s", filename, p.dirs)
}

// parseInclude parses a file that is included by the given program. The
// directory of the including file is searched first, then the parser's search
// directories.
func (p *FileParser) parseInclude(filename string, program *ast.Program) (*ast.Program, error) {
	p.mu.RLock()
	parent, ok := p.paths[program]
	p.mu.RUnlock()

	if !ok || filepath.IsAbs(filename) {
		prog, _, err := p.ParseFile(filename)
		return prog, err
	}

	dirs := append([]string{filepath.Dir(parent)}, p.dirs...)
	for _, dir := range dirs {
		path, err := filepath.Abs(filepath.Join(dir, filename))
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			prog, _, err := p.ParseFile(path)
			return prog, err
		}
	}

	return nil, fmt.Errorf("%s not found in %s", filename, dirs)
}
