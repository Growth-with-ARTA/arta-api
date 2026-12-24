// Package knowledge embeds the material that Tanya ARTA searches. It follows
// docs/02-domain-rules.md; change both together.
package knowledge

import "embed"

// FS holds every *.md file in this folder. A file starts with its title as a
// "# " heading, and every "## " heading below it is one piece.
//
//go:embed *.md
var FS embed.FS
