// Package docs embeds the documentation so the website serves exactly what is in the
// repository: edit a Markdown file here and the site follows on the next deploy.
package docs

import "embed"

//go:embed *.md
var FS embed.FS
