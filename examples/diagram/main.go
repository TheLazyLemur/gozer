// Command diagram is a single-file diagram editor whose canvas is a Solid island
// loaded from a CDN (no build step). The server owns boxes and links; the island
// drags locally and sends only the result. go run . then open http://localhost:8080
package main

import (
	_ "embed"
	"fmt"
	"log"
	"slices"

	"github.com/TheLazyLemur/gozer"
)

// Canvas and box size, shared with the island's JS below.
const width, height, boxW, boxH = 600, 360, 100, 40

// Diagram is the island: the whole diagram goes down as props, edits come up as events.
type Diagram struct {
	gozer.Island[DiagramProps]
	Add    gozer.Emit[AddBox]
	Move   gozer.Emit[MoveBox]
	Link   gozer.Emit[LinkBoxes]
	Remove gozer.Emit[BoxID]
}

type DiagramProps struct {
	Boxes []Box  `json:"boxes"`
	Links []Link `json:"links"`
}

type Box struct {
	ID    int     `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label"`
}

type Link struct {
	ID   int `json:"id"`
	From int `json:"from"`
	To   int `json:"to"`
}

type AddBox struct{}

type MoveBox struct {
	ID int     `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

type LinkBoxes struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type BoxID struct {
	ID int `json:"id"`
}

// Normally go generate writes this (islands_gozer.go and Diagram.gozer.ts);
// it is inlined to keep the example to one file. Empty schema: no version check.
func init() { gozer.RegisterIsland[Diagram]("gz-diagram", "") }

// Page owns the diagram. Handlers validate: payloads come from the browser.
type Page struct {
	gozer.Base
	boxes  []Box
	links  []Link
	nextID int
}

func (p *Page) box(id int) int {
	return slices.IndexFunc(p.boxes, func(b Box) bool { return b.ID == id })
}

func (p *Page) add(AddBox) {
	if len(p.boxes) >= 50 {
		return
	}
	p.nextID++
	n := len(p.boxes)
	p.boxes = append(p.boxes, Box{ID: p.nextID, X: float64(20 + n%4*140), Y: float64(20 + n/4%6*60), Label: fmt.Sprint("Box ", p.nextID)})
}

func (p *Page) move(m MoveBox) {
	if i := p.box(m.ID); i >= 0 {
		p.boxes[i].X = min(max(m.X, 0), width-boxW)
		p.boxes[i].Y = min(max(m.Y, 0), height-boxH)
	}
}

func (p *Page) link(l LinkBoxes) {
	dup := slices.ContainsFunc(p.links, func(x Link) bool {
		return (x.From == l.From && x.To == l.To) || (x.From == l.To && x.To == l.From)
	})
	if l.From == l.To || dup || p.box(l.From) < 0 || p.box(l.To) < 0 {
		return
	}
	p.nextID++
	p.links = append(p.links, Link{ID: p.nextID, From: l.From, To: l.To})
}

func (p *Page) remove(b BoxID) {
	p.boxes = slices.DeleteFunc(p.boxes, func(x Box) bool { return x.ID == b.ID })
	p.links = slices.DeleteFunc(p.links, func(x Link) bool { return x.From == b.ID || x.To == b.ID })
}

// clear is an ordinary gozer event: a server-side change the island picks up as props.
func (p *Page) clear() { p.boxes, p.links = nil, nil }

func (p *Page) Render() gozer.Node {
	var rows []gozer.Node
	for _, b := range p.boxes {
		rows = append(rows, gozer.Keyed(b.ID, gozer.El("li", gozer.Text(fmt.Sprintf("%s at (%.0f, %.0f)", b.Label, b.X, b.Y)))))
	}
	return gozer.Frag(
		gozer.El("h1", gozer.Text("Diagram")),
		gozer.El("p", gozer.Text("Add boxes, drag them, shift-click a second box to link it to the selected one, Delete removes the selected box.")),
		gozer.C(func(d *Diagram) {
			d.Props = DiagramProps{Boxes: p.boxes, Links: p.links}
			d.Add, d.Move, d.Link, d.Remove = p.add, p.move, p.link, p.remove
		}),
		gozer.El("h2", gozer.Text(fmt.Sprintf("Server: %d boxes, %d links ", len(p.boxes), len(p.links))),
			gozer.El("button", gozer.On("click", p.clear), gozer.Text("Clear"))),
		gozer.El("ul", gozer.Frag(rows...)),
	)
}

// islandJS is the browser side (island.js). main.go prepends the sizes so both sides agree.
//
//go:embed island.js
var islandJS string

var island = fmt.Sprintf("<script type=\"module\">\nconst W = %d, H = %d, BW = %d, BH = %d;\n%s</script>",
	width, height, boxW, boxH, islandJS)

func main() {
	app := gozer.New()
	app.Title = "Diagram"
	app.Head = island
	app.Root = gozer.Factory[Page]()
	log.Fatal(app.ListenAndServe(":8081"))
}
