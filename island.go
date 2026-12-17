package gozer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

// Island makes a component a client component: a custom element whose subtree
// the browser owns. gozer renders only the element and its props; it never
// diffs inside it. Declare one in a .go file and run go generate:
//
//	type NoteEditor struct {
//		gozer.Island[NoteEditorProps]
//		Save   gozer.Emit[SaveDraft]           // island → server, no reply
//		Search gozer.Call[SearchQuery, []Hit]  // island → server, awaits a reply
//	}
//
// The generator registers the custom element tag and writes NoteEditor.gozer.ts
// for the browser side. In a template, attributes that are not Emit or Call
// fields become a NoteEditorProps literal, so go build checks them.
type Island[P any] struct {
	Base
	// Props is sent to the browser on every render in which it changed.
	Props P
	st    islandState
}

type islandState struct {
	ver     int    // bumped whenever the encoded props change
	handled int    // highest island message seq handled; the island's "base"
	last    []byte // props as last sent
}

func (i *Island[P]) gozerIsland() *islandState { return &i.st }

type islander interface{ gozerIsland() *islandState }

// islandAttr carries {"v": version, "a": handled seq, "p": props} to the custom element.
const islandAttr = "data-gz-props"

func (i *Island[P]) Render() Node {
	if i.inst == nil {
		panic("gozer: Island rendered before it was mounted")
	}
	t := reflect.TypeOf(i.inst.c).Elem()
	info, ok := islandsByType[t]
	if !ok {
		panic(fmt.Sprintf("gozer: %s is not a registered island; run go generate", t))
	}
	p, err := json.Marshal(i.Props)
	if err != nil {
		panic(fmt.Sprintf("gozer: cannot encode props of %s: %v", t, err))
	}
	if !bytes.Equal(p, i.st.last) {
		i.st.ver++
		i.st.last = p
	}
	return El(info.tag, Attr(islandAttr, fmt.Sprintf(`{"v":%d,"a":%d,"p":%s}`, i.st.ver, i.st.handled, p)))
}

// Emit is an island event: the browser sends a T and does not wait for a result.
// It runs on the circuit goroutine. The payload is untrusted: validate it.
type Emit[T any] func(T)

// Call is an island call: the browser sends an A and awaits the R (or the error).
// It runs on the circuit goroutine, but the island waiting for the reply never
// blocks the circuit. A call may run again after a reconnect if its reply was
// lost, so keep calls free of side effects; use Emit for changes.
type Call[A, R any] func(A) (R, error)

type islandHandler interface {
	// islandHandle decodes raw strictly and runs the handler; once reports Emit semantics.
	islandHandle(raw json.RawMessage) (reply json.RawMessage, err error)
	once() bool
}

func (f Emit[T]) once() bool    { return true }
func (f Call[A, R]) once() bool { return false }

func (f Emit[T]) islandHandle(raw json.RawMessage) (json.RawMessage, error) {
	var v T
	if err := decodeStrict(raw, &v); err != nil {
		return nil, err
	}
	f(v)
	return nil, nil
}

func (f Call[A, R]) islandHandle(raw json.RawMessage) (json.RawMessage, error) {
	var a A
	if err := decodeStrict(raw, &a); err != nil {
		return nil, err
	}
	r, err := f(a)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("gozer: cannot encode call result: %w", err)
	}
	return out, nil
}

// decodeStrict is the trust boundary for island payloads: unknown fields and
// trailing data are rejected.
func decodeStrict(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		raw = json.RawMessage("null")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("gozer: bad island payload: %w", err)
	}
	if dec.More() {
		return errors.New("gozer: bad island payload: trailing data")
	}
	return nil
}

type islandInfo struct{ tag, schema string }

var (
	islandsByType = map[reflect.Type]islandInfo{}
	islandsByTag  = map[string]islandInfo{}
)

// RegisterIsland binds island type T to its custom element tag and schema hash.
// Generated code calls it from init; do not call it yourself.
func RegisterIsland[T any](tag, schema string) {
	if !strings.Contains(tag, "-") || strings.ToLower(tag) != tag {
		panic(fmt.Sprintf("gozer: island tag %q must be lower case and contain a hyphen", tag))
	}
	info := islandInfo{tag, schema}
	islandsByType[reflect.TypeFor[T]()] = info
	islandsByTag[tag] = info
}

// schemaMismatch reports whether any island the browser defined differs from ours.
func schemaMismatch(client map[string]string) bool {
	for tag, s := range client {
		if info, ok := islandsByTag[tag]; !ok || info.schema != s {
			return true
		}
	}
	return false
}

// islandCall runs an island event or call and replies on the correlation id.
// Circuit goroutine only.
func (c *Circuit) islandCall(id, el, seq int, name string, raw json.RawMessage) {
	reply := map[string]any{"t": "r", "i": id}
	defer func() { c.send(reply) }()
	m := c.nodes[el]
	if m == nil || m.owner == nil || m.owner.disposed {
		reply["e"] = "island is gone"
		return
	}
	inst := m.owner
	isl, ok := inst.c.(islander)
	if !ok {
		reply["e"] = "not an island"
		return
	}
	st := isl.gozerIsland()
	f := reflect.ValueOf(inst.c).Elem().FieldByName(name)
	h, ok := handlerOf(f)
	if !ok {
		reply["e"] = fmt.Sprintf("no handler %q", name)
		return
	}
	if h.once() && seq <= st.handled {
		return // re-sent after a reconnect; already handled
	}
	var out json.RawMessage
	var err error
	if !c.guard(inst, func() { out, err = h.islandHandle(raw) }) {
		reply["e"] = "handler failed"
		return
	}
	st.handled = max(st.handled, seq)
	if inst.parent != nil {
		inst.parent.invalidate() // the handler is the parent's code; its state changed
	}
	inst.invalidate() // re-send props with the new base even if they did not change
	if err != nil {
		reply["e"] = err.Error()
		return
	}
	if out != nil {
		reply["v"] = out
	}
}

func handlerOf(f reflect.Value) (islandHandler, bool) {
	if !f.IsValid() || !f.CanInterface() || f.Kind() != reflect.Func || f.IsNil() {
		return nil, false
	}
	h, ok := f.Interface().(islandHandler)
	return h, ok
}
