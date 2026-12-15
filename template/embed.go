// Package template embeds the default email HTML template into the binary.
package template

import _ "embed"

// EmailHTML is the default HTML email template bundled into the binary.
//
//go:embed email.html
var EmailHTML string
