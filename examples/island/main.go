// Command island is a minimal client component: a Preact tag input in the
// browser, the tag list on the server. go generate && go run . then open :8080.
package main

//go:generate go run github.com/TheLazyLemur/gozer/cmd/gozer

import (
	"embed"
	"io/fs"
	"log"

	"github.com/TheLazyLemur/gozer"
)

//go:embed static
var static embed.FS

func main() {
	app := gozer.New()
	app.Title = "Preact island"
	// a module script is deferred, so it runs after gozer.js has defined window.gozer
	app.Head = `<script type="module" src="/static/tags.js"></script>`
	app.Root = gozer.Factory[Page]()
	sub, err := fs.Sub(static, "static")
	if err != nil {
		log.Fatal(err)
	}
	app.Static("/static/", sub)
	log.Fatal(app.ListenAndServe(":8080"))
}
