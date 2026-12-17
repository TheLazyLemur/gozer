// Command live-counter is a single-file island: the server increments a counter
// every second and the browser-owned island shows each new value.
// go run . then open http://localhost:8080
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/TheLazyLemur/gozer"
)

// Count is the island. Its props are re-sent whenever N changes.
type Count struct {
	gozer.Island[CountProps]
}

type CountProps struct {
	N int `json:"n"`
}

// Normally go generate writes this registration (islands_gozer.go) and Count.gozer.ts;
// it is inlined here to keep the example to one file. Empty schema: no version check.
func init() { gozer.RegisterIsland[Count]("gz-count", "") }

// Page owns the counter. It renders the island like any component.
type Page struct {
	gozer.Base
	n int
}

func (p *Page) OnInit() {
	ctx := p.Circuit().Context() // cancelled when the tab's circuit ends
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				p.InvokeAsync(func() { p.n++ }) // runs on the circuit, then re-renders
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (p *Page) Render() gozer.Node {
	return gozer.Frag(
		gozer.El("h1", gozer.Text("Live counter")),
		gozer.C(func(c *Count) { c.Props = CountProps{N: p.n} }),
		gozer.El("p", gozer.Text(fmt.Sprintf("Server-rendered for comparison: %d", p.n))),
	)
}

// island is the browser side: plain JS that owns <gz-count>'s children.
// A module script is deferred, so it runs after gozer.js.
const island = `<script type="module">
gozer.defineIsland('gz-count', null, (el, host) => {
  el.innerHTML = '<output style="display:block;font:700 4rem system-ui"></output>';
  const out = el.firstChild;
  const show = (p) => {
    out.textContent = p.n;
    out.animate([{ color: '#e60' }, { color: 'inherit' }], { duration: 500 });
  };
  show(host.props());
  return host.onProps(show); // unsubscribe when the island is removed
});
</script>`

func main() {
	app := gozer.New()
	app.Title = "Live counter"
	app.Head = island
	app.Root = gozer.Factory[Page]()
	log.Fatal(app.ListenAndServe(":8080"))
}
