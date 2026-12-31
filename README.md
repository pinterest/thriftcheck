# ThriftCheck

ThriftCheck is a linter for [Thrift IDL](https://thrift.apache.org/docs/idl)
files. It provides a general Thrift linting framework, a set of checks, and a
command line tool (`thriftcheck`).

You can download the [latest prebuilt release][latest] or build the project
yourself using the Go compiler toolchain (e.g. `go install`).

[latest]: https://github.com/pinterest/thriftcheck/releases/latest

## `thriftcheck`

`thriftcheck` is a configuration-driven tool for linting Thrift IDL files from
the command line:

```
usage: thriftcheck [options] [path ...]
  -I, --include value
    	include path (can be specified multiple times)
  -c, --config path
    	configuration file path (default .thriftcheck.toml)
  --errors-only
    	only report errors (not warnings)
  -h, --help
    	show command help
  -l, --list
    	list all available checks with their status and exit
  --stdin-filename string
    	filename used when piping from stdin (default "stdin")
  -v, --verbose
    	enable verbose (debugging) output
  --version
    	print the version and exit
```

You can pass a list of filenames or directory paths. Directories will be
expanded recursively to include all nested `.thrift` files.

You also can lint from standard input by passing `-` as the sole filename.
Use `--stdin-filename` to customize the filename used in output messages.

```sh
$ thriftcheck --stdin-filename filename.thrift - < filename.thrift
```

Include paths specified via `-I` or in the configuration file are normalized
using lexical path cleaning, which removes trailing slashes, resolves `.` and
`..` elements, and eliminates redundant separators. This means `includes/`,
`includes`, and `./includes/` are treated identically.

Messages are reported to standard output using a familiar parseable format:

```
file.thrift:1:1: error: "py" namespace must match "^idl\\." (namespace.patterns)
file.thrift:3:1: error: unable to find include file "bar.thrift" (include.path)
```

If you only want errors (and not warnings) to be reported, you can use the
`--errors-only` command line option.

`thriftcheck`'s exit code indicates whether it reported any warnings (**1**)
or errors (**2**), and **3** if it reported both. Otherwise, exit code **0** is returned.

## Configuration

Many checks are configurable via the configuration file. This file is named
`.thriftcheck.toml` and is loaded from the current directory by default, but
you can use the `--config` command line option to use a different file. If you
prefer, you can use a JSON- or YAML-formatted file instead by using a `.json`
or `.yaml` file extension, respectively. The examples shown below use the
default [TOML](https://toml.io/) syntax.

[`example.toml`](cmd/example.toml) is an example configuration file that you
can use as a starting point.

## Checks

The full list of available checks can be printed using the `--list` command line
option. By default, all checks are enabled.

You can enable or disable checks using the `enabled` and `disabled` lists in
the configuration file's `[checks]` table. The list of `disabled` checks is subtracted
from the full list first, and then the resulting list is filtered by the list
of `enabled` checks. Either list can be empty (the default).

### `constant.ref`

This check reports an error if a referenced constant or enum value cannot be
found in either the current scope or in an included file (using dot notation).

### `enum.size`

This check warns or errors if an enumeration's element size grows beyond a
limit.

```toml
[checks.enum.size]
warning = 500
error = 1000
```

### `field.doc.missing`

This check warns if a field is missing a documentation comment.

### `field.id.missing`

This check reports an error if a field's ID is missing (using the legacy
implicit/auto-assigning syntax).

### `field.id.negative`

This check reports an error if a field's ID is explicitly negative.

### `field.id.zero`

This check reports an error if a field's ID is explicitly zero, which is
generally unsupported by the Apache Thrift compiler. This is distinct from
the `field.id.negative` check given the existence of the `--allow-neg-keys`
Apache Thrift compiler option.

### `field.optional`

This check warns if a field isn't declared as "optional", which is considered
a best practice.

### `field.requiredness`

This check warns if a field isn't explicitly declared as "required" or
"optional".

### `include.path`

This check ensures that each `include`'d file can be located in the set of
given include paths.

`include`'d files are searched for in the including file's directory first, and
then in the include paths. Other checks that follow references into included
files use the same order. Relative include paths are resolved relative to the
current working directory. The list of `includes` specified in the configuration
file is used by default, but if any paths are specified on the command line
using the `-I` option, they will be used instead.

```toml
includes = [
    'shared',
]
```

### `include.restricted`

This check restricts some files from being imported by other files using a
map of patterns: the key is a file name pattern that matches the *including*
filename and the value is a regular expression that matches the *included*
filename. When both match, the `include` is flagged as "restricted" and an
error is reported.

```toml
[checks.include]
[[checks.include.restricted]]
"*" = "(huge|massive).thrift"
```

### `int.64bit`

This check warns when an integer constant exceeds the 32-bit number range.
Some languages (e.g. JavaScript) don't support 64-bit integers.

### `map.key.type`

This check restricts the types that can be used as `map<>` keys. It is
configured with lists of [allowed and disallowed types](#type-checks).

```toml
[checks.map.key]
allowedTypes = [
    "string", # Only allow string map keys
]
```

If `allowedTypes` is not explicitly configured, it defaults to `["base", "enum"]`.

### `map.value.type`

This check restricts the types that can be used as `map<>` values. It is
configured with lists of [allowed and disallowed types](#type-checks).

```toml
[checks.map.value]
disallowedTypes = [
    "union",  # Disallow unions as map values
    "map",    # Disallow nested maps
    "i32",    # Disallow i32 as map values
]
```

### `names.reserved`

This check allows you to extend the [default list of reserved keywords][] with
additional disallowed names.

```toml
[checks.names]
reserved = [
    "template",
]
```

[default list of reserved keywords]: https://github.com/thriftrw/thriftrw-go/blob/0cee03e01be6bbbd45303ca94663c951f0573fd0/idl/internal/lex.rl#L110-L218

### `namespace.patterns`

This check ensures that a namespace's name matches a regular expression
pattern. The pattern can be configured on a per-language basis.

```toml
[[checks.namespace.patterns]]
py = "^idl\\."
```

### `set.value.type`

This check restricts the types that can be used as `set<>` values. It is
configured with lists of [allowed and disallowed types](#type-checks).

```toml
[checks.set]
allowedTypes = [
    "string", # Only allow sets of strings
]
```

If `allowedTypes` is not explicitly configured, it defaults to `["base", "enum"]`.

### `types`

This check restricts the types that can be used in all contexts. It is
configured with lists of [allowed and disallowed types](#type-checks).

```toml
[checks.types]
disallowedTypes = [
    "union",
]
```

`disallowedTypes` rejects definitions as well as uses, so e.g. `"union"` also
forbids declaring a union. `allowedTypes` applies only where a type is used,
including inside collections: a `list<string>` field needs both `"list"` and
`"string"`.

## Type Checks

Some checks are used to restrict the set of types that are allowed in various
contexts, with the [`types`](#types) check acting globally. All of these checks
use the same matching and configuration pattern.

If the type is in the `disallowedTypes` list, this check will report an error
and stop. Otherwise, if the `allowedTypes` list is not empty, the check will report
an error if the type is not part of the `allowedTypes` list.

The supported type names are:

- **Base Types**: `base` _(any base type)_, `bool`, `i8`, `i16`, `i32`, `i64`, `double`, `string`, `binary`
- **Collections**: `list`, `map`, `set`
- **Definitions**: `enum`, `union`, `struct`, `exception`

Types are matched semantically, including resolving type definitions, so
`typedef`s and other indirect type references are properly handled.

## Custom Checks

You can also implement your own checks using the `thriftcheck` package's public
interfaces. Checks are functions which receive a `*thriftcheck.C` followed by a
variable number of [`ast.Node`][ast-node]-compliant argument types.

```go
check := thriftcheck.NewCheck("enum.name", func(c *thriftcheck.C, e *ast.Enum, ei *ast.EnumItem) {
	for _, r := range ei.Name {
		if !unicode.IsUpper(r) && unicode.IsLetter(r) {
			c.Errorf(ei, "item name %q (in %q) can only contain uppercase letters", ei.Name, e.Name)
			return
		}
	}
})
```

You can pass any list of checks to `thriftcheck.NewLinter`. You will probably
want to build a custom version of the `thriftcheck` tool that is aware of your
additional checks.

[ast-node]: https://pkg.go.dev/go.uber.org/thriftrw/ast#Node

## `nolint` Directives

You can disable one or more checks on a per-node basis using `nolint`
directives. `nolint` directives apply to the current node and all of its
descendants. The directive's value can be empty, in which case linting is
entirely disabled, or it can be set to a comma-separated list of checks to
disable.

`nolint` directives can be written as Thrift annotations:

```thrift
enum State {
	STOPPED = 1
	RUNNING = 2
	PASSED = 3
	FAILED = 4
} (nolint = "enum.size")
```

... and as `@nolint` lines in documentation blocks:

```thrift
/**
 * States
 *
 * @nolint(enum.size)
 */
enum State {
	STOPPED = 1
	RUNNING = 2
	PASSED = 3
	FAILED = 4
}
```

The annotation syntax is preferred, but the documentation block syntax is
useful for those few cases where the target node doesn't support Thrift
annotations (such as `const` declarations).

## Editor Support

* Vim, using [ALE](https://github.com/dense-analysis/ale)

## pre-commit

[pre-commit](https://pre-commit.com/) support is provided. Simply add the
following to your `.pre-commit-config.yaml` configuration file:

```yaml
- repo: https://github.com/pinterest/thriftcheck
  rev: v1.4.0 # git revision or tag
  hooks:
    - id: thriftcheck
      name: thriftcheck
```

## Development

For information on development and making code contributions, see
[`CONTRIBUTING.md`](CONTRIBUTING.md).

## License

This software is released under the terms of the [Apache 2.0 License](LICENSE).
