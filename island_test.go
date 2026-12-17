package gozer

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

type noteProps struct {
	Text string `json:"text"`
}

type saveDraft struct {
	Text string `json:"text"`
}

type searchQuery struct {
	Q string `json:"q"`
}

type noteIsland struct {
	Island[noteProps]
	Save   Emit[saveDraft]
	Search Call[searchQuery, []string]
}

func init() { RegisterIsland[noteIsland]("gz-note", "schema-1") }

type notePage struct {
	Base
	text   string
	saves  int
	clicks int
}

func (p *notePage) Render() Node {
	return Frag(
		C(func(n *noteIsland) { n.Props = noteProps{Text: p.text}; n.Save = p.save; n.Search = p.search }),
		El("button", On("click", func() { p.clicks++ }), Text(fmt.Sprintf("saves %d clicks %d", p.saves, p.clicks))),
	)
}

func (p *notePage) save(d saveDraft) { p.text = d.Text; p.saves++ }

func (p *notePage) search(q searchQuery) ([]string, error) {
	return []string{q.Q + "-1", q.Q + "-2"}, nil
}

// openNotePage serves a notePage, fetches the prerendered page and connects to its circuit.
func openNotePage(t *testing.T) (*httptest.Server, string, *wsClient) {
	t.Helper()
	app := New()
	app.Root = func() Component { return &notePage{} }
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	res, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	id := string(regexp.MustCompile(`data-circuit="([0-9a-f]+)"`).FindSubmatch(page)[1])
	w := dialCircuit(t, srv, id, 0, newFakeDOM())
	w.until("saves 0")
	return srv, id, w
}

type islandWire struct {
	V int       `json:"v"`
	A int       `json:"a"`
	P noteProps `json:"p"`
}

func islandOf(t *testing.T, d *fakeDOM) (*fnode, islandWire) {
	t.Helper()
	n := d.root.kids[0]
	var w islandWire
	if err := json.Unmarshal([]byte(n.attrs[islandAttr]), &w); n.tag != "gz-note" || err != nil {
		t.Fatalf("first node is not the island: <%s> %v", n.tag, err)
	}
	return n, w
}

func islandMsg(id, el, seq int, name string, payload any) map[string]any {
	return map[string]any{"t": "c", "i": id, "g": el, "q": seq, "f": name, "v": payload}
}

func TestIslandEventReachesHandlerAndResendsVersionedProps(t *testing.T) {
	// given
	// ... a mounted island whose browser code added a child of its own
	_, _, w := openNotePage(t)
	el, before := islandOf(t, w.dom)
	el.kids = append(el.kids, &fnode{tag: "textarea", owned: true})

	// when
	// ... the island emits Save, then an unrelated button re-renders the page
	w.send(islandMsg(1, el.id, 1, "Save", saveDraft{Text: "hello"}))
	saved := w.reply(1)
	w.until("saves 1")
	_, afterSave := islandOf(t, w.dom)
	w.send(map[string]any{"t": "e", "i": w.dom.root.kids[1].id, "n": "click", "d": map[string]any{}})
	w.until("clicks 1")
	_, afterClick := islandOf(t, w.dom)

	// then
	// ... the handler ran, props went down with a higher version and the handled seq,
	// ... an unchanged render kept the version, and the island's own child is untouched
	if saved.E != "" {
		t.Fatalf("save failed: %s", saved.E)
	}
	if before != (islandWire{1, 0, noteProps{""}}) || afterSave != (islandWire{2, 1, noteProps{"hello"}}) || afterClick != afterSave {
		t.Fatalf("props: mount %+v, after save %+v, after click %+v", before, afterSave, afterClick)
	}
	if len(el.kids) != 1 || !el.kids[0].owned {
		t.Fatalf("island children changed: %+v", el.kids)
	}
}

func TestIslandCallsReplyByIDWhileOtherEventsRun(t *testing.T) {
	// given
	// ... a mounted island
	_, _, w := openNotePage(t)
	el, _ := islandOf(t, w.dom)

	// when
	// ... two calls are sent around a DOM click, without waiting in between
	w.send(islandMsg(7, el.id, 1, "Search", searchQuery{Q: "a"}))
	w.send(map[string]any{"t": "e", "i": w.dom.root.kids[1].id, "n": "click", "d": map[string]any{}})
	w.send(islandMsg(8, el.id, 2, "Search", searchQuery{Q: "b"}))
	second, first := w.reply(8), w.reply(7)
	w.until("clicks 1")

	// then
	// ... each reply carries its own call's result and the click was handled
	if string(first.V) != `["a-1","a-2"]` || string(second.V) != `["b-1","b-2"]` {
		t.Fatalf("replies: %+v %+v", first, second)
	}
}

func TestIslandPayloadWithUnknownFieldIsRejected(t *testing.T) {
	// given
	// ... a mounted island
	_, _, w := openNotePage(t)
	el, _ := islandOf(t, w.dom)

	// when
	// ... Save arrives with a field SaveDraft does not have, then a valid click
	w.send(islandMsg(1, el.id, 1, "Save", map[string]any{"text": "x", "admin": true}))
	r := w.reply(1)
	w.send(map[string]any{"t": "e", "i": w.dom.root.kids[1].id, "n": "click", "d": map[string]any{}})
	w.until("clicks 1")

	// then
	// ... the call fails at the boundary and the handler never ran
	if !strings.Contains(r.E, `unknown field "admin"`) || !strings.Contains(textF(w.dom.root), "saves 0") {
		t.Fatalf("reply %+v, page %q", r, textF(w.dom.root))
	}
}

func TestIslandReconnectReplaysPropsAndHandlesResentEventOnce(t *testing.T) {
	// given
	// ... an island whose Save was handled, but whose connection died
	// ... before the reply and the new props reached the browser
	srv, id, w1 := openNotePage(t)
	el, _ := islandOf(t, w1.dom)
	w1.noAck = true
	w1.send(islandMsg(1, el.id, 1, "Save", saveDraft{Text: "draft"}))
	w1.reply(1)
	w1.conn.CloseNow()

	// when
	// ... the browser reconnects and re-sends the unacknowledged Save
	w2 := dialCircuit(t, srv, id, w1.applied, w1.dom)
	w2.send(islandMsg(1, el.id, 1, "Save", saveDraft{Text: "draft"}))
	r := w2.reply(1)
	w2.send(map[string]any{"t": "e", "i": w2.dom.root.kids[1].id, "n": "click", "d": map[string]any{}})
	w2.until("clicks 1") // messages are handled in order, so a second Save would show by now

	// then
	// ... the duplicate is acknowledged without running again and the props are replayed
	_, props := islandOf(t, w2.dom)
	if r.E != "" || props != (islandWire{2, 1, noteProps{"draft"}}) {
		t.Fatalf("reply %+v, props %+v", r, props)
	}
	if !strings.Contains(textF(w2.dom.root), "saves 1 clicks 1") {
		t.Fatalf("handler ran twice: %q", textF(w2.dom.root))
	}
}

func TestIslandSchemaMismatchClosesForReload(t *testing.T) {
	// given
	// ... a connected page
	_, _, w := openNotePage(t)

	// when
	// ... the browser reports island code built from a different schema
	w.send(map[string]any{"t": "s", "m": map[string]string{"gz-note": "schema-0"}})
	_, _, err := w.conn.Read(t.Context())

	// then
	// ... the server closes with the schema code, which makes the client reload
	if websocket.CloseStatus(err) != closeSchema {
		t.Fatalf("want close %d, got %v", closeSchema, err)
	}
}
