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

package checks

import (
	"github.com/pinterest/thriftcheck"
	"go.uber.org/thriftrw/ast"
)

// CheckTypes reports an error if a type is not allowed.
func CheckTypes(allowedTypes, disallowedTypes []thriftcheck.ThriftType) thriftcheck.Check {
	return thriftcheck.NewCheck("types", func(c *thriftcheck.C, n ast.Node) {
		if t, ok := n.(ast.Type); ok {
			if ok, name := c.IsTypeAllowed(t, allowedTypes, disallowedTypes); !ok {
				c.Errorf(n, "type %q is not allowed", name)
			}
			return
		}

		// Definitions aren't types, but they can still be disallowed.
		for _, matcher := range disallowedTypes {
			if matcher.Matches(c, n) {
				c.Errorf(n, "type %q is not allowed", matcher)
				return
			}
		}
	})
}
