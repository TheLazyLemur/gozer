// Command todo-island is a single-file todo list whose UI is a vanilla-JS island.
// The server owns the items; the island renders them and sends Add, Toggle and
// Remove. go run . then open http://localhost:8080
package main

import (
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/TheLazyLemur/gozer"
)

// Todos is the island: props down, three events up.
type Todos struct {
	gozer.Island[TodosProps]
	Add    gozer.Emit[AddTodo]
	Toggle gozer.Emit[TodoID]
	Remove gozer.Emit[TodoID]
}

type TodosProps struct {
	Items []Item `json:"items"`
}

type Item struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

type AddTodo struct {
	Text string `json:"text"`
}

type TodoID struct {
	ID int `json:"id"`
}

// Normally go generate writes this (islands_gozer.go and Todos.gozer.ts);
// it is inlined to keep the example to one file. Empty schema: no version check.
func init() { gozer.RegisterIsland[Todos]("gz-todos", "") }

// Page owns the list. Handlers validate: payloads come from the browser.
type Page struct {
	gozer.Base
	items  []Item
	nextID int
}

func (p *Page) add(a AddTodo) {
	text := strings.TrimSpace(a.Text)
	if text == "" || len(text) > 200 {
		return
	}
	p.nextID++
	p.items = append(p.items, Item{ID: p.nextID, Text: text})
}

func (p *Page) toggle(t TodoID) {
	if i := p.find(t.ID); i >= 0 {
		p.items[i].Done = !p.items[i].Done
	}
}

func (p *Page) remove(t TodoID) {
	if i := p.find(t.ID); i >= 0 {
		p.items = slices.Delete(p.items, i, i+1)
	}
}

func (p *Page) find(id int) int {
	return slices.IndexFunc(p.items, func(it Item) bool { return it.ID == id })
}

// clearDone is a normal gozer event: a server-side change the island picks up as props.
func (p *Page) clearDone() {
	p.items = slices.DeleteFunc(p.items, func(it Item) bool { return it.Done })
}

func (p *Page) Render() gozer.Node {
	done := 0
	for _, it := range p.items {
		if it.Done {
			done++
		}
	}
	return gozer.Frag(
		gozer.El("h1", gozer.Text("Todos")),
		gozer.C(func(t *Todos) {
			t.Props = TodosProps{Items: p.items}
			t.Add, t.Toggle, t.Remove = p.add, p.toggle, p.remove
		}),
		gozer.El("p", gozer.Text(fmt.Sprintf("Server: %d of %d done ", done, len(p.items))),
			gozer.El("button", gozer.On("click", p.clearDone), gozer.Text("Clear done"))),
	)
}

// island is the browser side. The input is created once and rows are reused by
// item id, so drafts, focus and per-row state survive props updates. textContent,
// not innerHTML, keeps item text from being parsed as HTML.
const island = `<script type="module">
gozer.defineIsland('gz-todos', null, (el, host) => {
  const form = document.createElement('form');
  const input = document.createElement('input');
  input.placeholder = 'What needs doing? Enter to add';
  form.append(input);
  const list = document.createElement('ul');
  el.append(form, list);

  form.addEventListener('submit', (e) => {
    e.preventDefault();
    if (input.value.trim()) host.emit('Add', { text: input.value });
    input.value = '';
  });

  const rows = new Map(); // item id -> its <li> parts, reused across props updates

  const row = (id) => {
    const li = document.createElement('li');
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.addEventListener('change', () => host.emit('Toggle', { id }));
    const text = document.createElement('span');
    const del = document.createElement('button');
    del.textContent = '×';
    del.addEventListener('click', () => host.emit('Remove', { id }));
    li.append(box, text, del);
    return { li, box, text };
  };

  const draw = ({ items }) => {
    items = items || [];
    const live = new Set(items.map((it) => it.id));
    for (const [id, r] of rows) if (!live.has(id)) { r.li.remove(); rows.delete(id); }
    items.forEach((it, i) => {
      let r = rows.get(it.id);
      if (!r) rows.set(it.id, r = row(it.id));
      r.box.checked = it.done;
      const t = ' ' + it.text + ' ';
      if (r.text.textContent !== t) r.text.textContent = t; // rewriting the text node would drop a selection in it
      r.text.style.textDecoration = it.done ? 'line-through' : '';
      // move only rows out of place: moving a focused element blurs it
      if (list.children[i] !== r.li) list.insertBefore(r.li, list.children[i] ?? null);
    });
  };
  draw(host.props());
  return host.onProps(draw);
});
</script>`

func main() {
	app := gozer.New()
	app.Title = "Todos"
	app.Head = island
	app.Root = gozer.Factory[Page]()
	log.Fatal(app.ListenAndServe(":8080"))
}
