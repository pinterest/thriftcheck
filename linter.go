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
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"go.uber.org/thriftrw/ast"
	"go.uber.org/thriftrw/idl"
)

// Linter is a configured Thrift linter.
type Linter struct {
	checks   Checks
	parser   *FileParser
	logger   *log.Logger
	verbose  bool
	includes []string
}

// Option represents a Linter option.
type Option func(*Linter)

// WithLogger is an Option that sets the log.Logger object used by the linter.
func WithLogger(logger *log.Logger) Option {
	return func(l *Linter) {
		l.logger = logger
	}
}

// WithLogger is an Option that sets the linter's 'verbose' field to true.
func WithVerboseFlag() Option {
	return func(l *Linter) {
		l.verbose = true
	}
}

// WithIncludes is an Option that adds Thrift include paths to the linter.
func WithIncludes(includes []string) Option {
	return func(l *Linter) {
		for _, dir := range includes {
			l.includes = append(l.includes, filepath.Clean(dir))
		}
	}
}

// NewLinter creates a new Linter configured with the given checks and options.
func NewLinter(checks Checks, options ...Option) *Linter {
	l := &Linter{
		checks: checks,
		logger: log.New(io.Discard, "", 0),
	}
	for _, option := range options {
		option(l)
	}
	l.parser = NewFileParser(l.includes)
	l.logger.Printf("checks: %s\n", checks)
	l.logger.Printf("includes: %s\n", strings.Join(l.includes, " "))
	return l
}

// Lint lints a single input file.
func (l *Linter) Lint(r io.Reader, filename string) (Messages, error) {
	program, info, err := l.parser.Parse(r, filename)
	if err != nil {
		var parseError *idl.ParseError
		if errors.As(err, &parseError) {
			msgs := make(Messages, len(parseError.Errors))
			for i, err := range parseError.Errors {
				msgs[i] = Message{
					Filename: filename,
					Pos:      err.Pos,
					Check:    "parse",
					Severity: Error,
					Message:  err.Err.Error(),
				}
			}
			return msgs, nil
		}
		return nil, fmt.Errorf("%s: %w", filename, err)
	}
	return l.lint(program, filename, info), nil
}

// LintFiles lints multiple files. Each is opened, parsed, and linted in
// order, and the aggregate result is returned.
func (l *Linter) LintFiles(filenames []string) (Messages, error) {
	msgs := Messages{}

	for _, filename := range filenames {
		f, err := os.Open(filename)
		if err != nil {
			return msgs, fmt.Errorf("%s: %w", filename, err)
		}

		m, err := l.Lint(f, filename)
		f.Close()
		if err != nil {
			return msgs, err
		}

		msgs = append(msgs, m...)
	}

	return msgs, nil
}

func (l *Linter) lint(program *ast.Program, filename string, parseInfo *idl.Info) (messages Messages) {
	l.logger.Printf("linting %s\n", filename)

	ctx := &C{
		Filename:  filename,
		Dirs:      append([]string{filepath.Dir(filename)}, l.includes...),
		Program:   program,
		Verbose:   l.verbose,
		logger:    l.logger,
		parser:    l.parser,
		parseInfo: parseInfo,
	}

	for _, header := range program.Headers {
		include, ok := header.(*ast.Include)
		if !ok {
			continue
		}
		_, err := l.parser.parseInclude(include.Path, program)
		var parseError *idl.ParseError
		if errors.As(err, &parseError) {
			first := parseError.Errors[0]
			ctx.Check = "parse"
			ctx.Errorf(include, "unable to parse %q: line %d: %s", include.Path, first.Pos.Line, first.Err)
		}
	}

	// visit returns a visitor that runs the given checks on each node.
	var visit func(checks Checks) VisitorFunc
	visit = func(checks Checks) VisitorFunc {
		return func(w ast.Walker, n ast.Node) VisitorFunc {
			checks := checks

			// Handle 'nolint' directives, which also apply to the node's descendants.
			if names, found := nolint(n); found {
				if names == nil {
					return nil
				}
				checks = checks.Without(names)
			}

			// Run all of the checks that match this part of the tree.
			nodes := append([]ast.Node{n}, w.Ancestors()...)
			for _, check := range checks {
				check.Call(ctx, nodes...)
			}

			return visit(checks)
		}
	}

	ast.Walk(visit(l.checks), program)
	return ctx.Messages
}
