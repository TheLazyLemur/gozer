# Client components (islands)

## Problem Statement

In gozer every interaction makes a round trip to the server: an event goes up and a diff batch comes down. That works for most UI, but not for the parts where latency is visible: typing in an editor, measuring and animating a jump-and-flash, or moving through a list with the arrow keys. Today the only way out is ad-hoc JS through `JSRuntime.Invoke` and `JS.Expose`. That has several problems:
- There is no contract between the JS and the server.
- There are no types.
- Nothing stops the differ from overwriting what the JS changed.
- There is no story for reconnects.

WebAssembly would remove the round trip, but it is a large project in its own right and some way off. App authors need a supported way to run some parts in the browser now without giving up the server-rendered model everywhere else.

## Solution

gozer stays server-rendered by default. An app can mark parts of the page as **client components**: custom elements whose subtree the browser owns, and which gozer never diffs inside.
- The server passes typed **props** down to the island.
- The island sends typed **events** (fire-and-forget) and **calls** (which await a reply) back up to the component on the circuit.
- All of this runs over the circuit's existing WebSocket.
- gozer's generator writes TypeScript types for each island from the Go declaration, so both sides are checked at compile time.

The contract does not depend on any framework. An island can be written in plain JS or in Solid, Svelte, Lit or Preact through a few-line adapter. The contract does not depend on the transport either, so moving component execution into the browser with WebAssembly later changes the far end of the transport and none of the island code.

The model is Phoenix LiveView with hooks and LiveSvelte, not a Wails-style frontend over Go bindings.

## User Stories

1. As an app author, I want to declare a client component in Go with its props, events and calls, so that the server side of the contract lives with the rest of my component code.
2. As an app author, I want to use a client component in a `.gozer` template like any other element, so that it fits the page markup without special plumbing.
3. As an app author, I want a wrong prop name or type in a template to fail `go build`, so that I find the mistake before running the app.
4. As an app author, I want gozer to generate a TypeScript module for each client component, so that the browser side is type-checked against the same Go types.
5. As an app author, I want renaming a Go field to break every stale use of it in TypeScript once I regenerate, so that the two sides can't drift apart quietly.
6. As an app author, I want the generated types to follow `encoding/json` exactly (tags, `omitempty`, pointers, `time.Time`, `[]byte`, maps), so that the types describe what really goes over the wire.
7. As an app author, I want a warning for `int64`/`uint64` fields that can exceed 2⁵³, so that I don't lose precision in the browser without noticing.
8. As an app author, I want `any` and interface fields to become `unknown`, so that the generated types never claim more than they know.
9. As an app author, I want gozer's differ never to touch the inside of a client component, so that the browser-owned DOM isn't overwritten by a render.
10. As an app author, I want props to be re-sent automatically when the state they come from changes and the component re-renders, so that I don't have to push them by hand.
11. As an app author, I want each props update to carry a version number, so that the island can tell stale props from fresh ones.
12. As an island author, I want to read the current props and subscribe to changes, so that I can render from them in any framework or in plain JS.
13. As an island author, I want to emit a typed event to the server without waiting, so that saves and notifications don't block the UI.
14. As an island author, I want to make a typed call to the server and await a typed result, so that I can ask for things like search results.
15. As an app author, I want event and call handlers to run on the circuit goroutine like any other gozer handler, so that the threading model stays the same.
16. As an app author, I want an island call never to block the circuit while it waits, so that the rest of the page stays responsive.
17. As an app author, I want client payloads decoded strictly (unknown fields rejected), so that malformed or hostile input fails loudly at the boundary.
18. As an app author, I want to validate island payloads in my handler as I would a form post, so that the TypeScript types are never treated as a security guarantee.
19. As an island author, I want my local state, such as an unsaved draft or the caret position, to survive a dropped connection, so that the user loses nothing when the network blips.
20. As an island author, I want gozer to re-send props when the circuit resumes, so that the island catches up with server state after a reconnect.
21. As an island author, I want events and calls the server never acknowledged to be re-sent on resume, so that a save made just before a disconnect isn't lost.
22. As a user with a tab left open across a deploy, I want the page to reload when the client's schema doesn't match the server's, so that old JS never talks to new Go with the wrong shapes.
23. As an island author, I want to keep my local draft when props arrive with an older base than my edits, so that the caret doesn't jump and keystrokes aren't lost.
24. As an island author, I want to write an island in plain JS with no build step, so that small islands stay small.
25. As an island author, I want a tiny optional adapter for Solid (and others) that turns the props into a signal or store, so that I can use a framework when an island gets complicated.
26. As an app author, I want gozer's core to have no dependency on any JS framework or JS build tool, so that it stays a Go library.
27. As an app author, I want to build my island bundle myself and embed it with `go:embed`, so that I keep control of my own JS toolchain.
28. As an app author, I want one-off commands such as "flash these lines" to keep working through `JSRuntime.InvokeVoid`, so that I don't need a prop for something that happens once.
29. As an app author, I want large payloads such as exports to be able to go over plain HTTP, so that the socket isn't clogged, while all state changes stay on the circuit.
30. As an app author, I want the island contract to stay the same when gozer gains WebAssembly, so that islands I write now don't need rewriting later.
31. As a gozer maintainer, I want island behaviour covered by the same circuit tests as the rest of the wire protocol, so that regressions show up without a browser.
32. As a gozer maintainer, I want the generator's TypeScript output covered by golden tests and checked with `tsc`, so that broken type output can't ship.
33. As a gozer maintainer, I want a demo with a vanilla-JS island checked in a real browser, so that the client half of the protocol is exercised end to end.
34. As the notesapi author, I want the first island to be the editor band and jump code, ported from the existing vanilla JS, so that the port proves the feature on real code. *(Separate task: part of the notesapi gozer UI work in notes-gozer-ui.md, not this spec. The gozer demo island covers story 33.)*

## Implementation Decisions

- **The island is a custom element.** The contract is a custom element plus a generated host object, not a framework component. gozer's core knows nothing about Solid or any other framework.
- **The browser owns the subtree.** The differ never reconciles children inside a client component. This generalises the "unmanaged subtree" item (notesapi gozer UI spec §12.2).
- **The declaration is in Go.** Go is the source of truth. The shape, taken from the design discussion and trimmed to the decision:

  ```go
  type NoteEditor struct {
      gozer.Island[NoteEditorProps]
      Save   gozer.Emit[SaveDraft]           // island → server, no reply
      Search gozer.Call[SearchQuery, []Hit]  // island → server, awaits a reply
  }
  ```

- **Templates use islands as elements.** A client component appears as an element with props as attributes and events bound to handlers. Templates compile to Go, so props become a struct literal of the props type and `go build` checks them.
- **The host contract is framework-neutral.** The generated host is:

  ```ts
  interface Host<P, E, C> {
    props(): P;                                  // current value
    onProps(fn: (p: P) => void): () => void;     // subscribe; returns unsubscribe
    emit<K extends keyof E>(name: K, p: E[K]): void;
    call<K extends keyof C>(name: K, arg: Parameters<C[K]>[0]): ReturnType<C[K]>;
  }
  ```

  An earlier sketch had `props: Accessor<P>`, a Solid type. That was rejected because it leaks Solid into the contract.
- **Framework adapters are separate.** They are optional and live outside the core: a few lines each (for example a Solid `useProps` that wraps `onProps` in a signal). Plain JS needs none.
- **Generated TypeScript.** The generator emits one TS module per client component:
  - the props, event and call payload interfaces;
  - a typed `define<Name>(mount)` registration function;
  - a `SCHEMA` hash of the Go types.

  Generated files are committed, like `.gozer.go`.
- **The type mapping follows `encoding/json`:**
  - `omitempty` becomes optional, and a pointer becomes `| null`;
  - `time.Time` becomes `string`, and `[]byte` becomes a base64 `string`;
  - `map[string]T` becomes `Record<string, T>`;
  - `int64`/`uint64` become `number`, with a warning, unless tagged `,string`;
  - `any` and interfaces become `unknown`;
  - fields tagged `-` are left out.
- **Types come from static analysis, not reflection,** so the generator runs at build time and sees the struct tags.
- **Transport:**
  - everything goes over the circuit's existing WebSocket;
  - props go down with a version number;
  - events and calls go up carrying the island id, a name, a sequence number and a payload;
  - calls get a correlated reply;
  - handlers run on the circuit goroutine.
- **Reusing the protocol.** gozer already has async JS-to-Go calls with correlation ids (`gozer.invoke`, which uses the `c` and `r` messages), so island calls build on that mechanism rather than adding a parallel one.
- **Ownership of state.** The island owns transient state (drafts, caret, measurement). The server owns committed state. The editor sends changes debounced or on blur, not on every keystroke.
- **Version conflicts.** When props arrive with an older base than the island's local edits, the island keeps its draft and treats the props as the base.
- **Reconnect:**
  - the island keeps its local state across a dropped circuit;
  - on resume, gozer re-sends the current props;
  - the island re-sends events and calls that were never acknowledged.
- **Version skew.** The client sends `SCHEMA` on connect. On a mismatch the page reloads.
- **Trust boundary.** Island payloads are untrusted. They are decoded strictly (`DisallowUnknownFields`) and validated in handlers.
- **One-off commands** stay on `JSRuntime.InvokeVoid`.
- **Bulk data** may use plain HTTP. State changes stay on the circuit.
- **Build tooling.** Apps build and embed their own island bundles. gozer does not wrap esbuild or any other bundler unless a second app needs it.
- **WebAssembly.** The contract does not depend on the transport, so WebAssembly later swaps the transport's far end for a local call and leaves island code unchanged.

## Testing Decisions

- Tests check behaviour that is visible on the wire and in the DOM, not internal data structures.
- **Main seam: gozer's existing end-to-end circuit test,** which uses a real WebSocket with the `fakeDOM`/`wsClient` harness. Extend the fake DOM so it knows about islands. Cover:
  - props sent on mount and re-sent on change, with increasing versions;
  - the differ leaving an island's children alone across re-renders;
  - events reaching the handler on the circuit;
  - calls returning correlated replies without blocking other events;
  - strict decoding rejecting unknown fields;
  - unacknowledged events being re-sent, and props being re-sent, after a reconnect;
  - a schema mismatch causing a reload.
- **Generator seam: the existing generator tests.** Add golden output for the generated `.gozer.ts`, covering the full `encoding/json` mapping table and the `int64` warning. Also run `tsc` on a fixture that uses the generated module, including a deliberate type error that must fail. A template with a wrong prop must fail `go build`.
- **Client seam (new): a browser check of the demo app** with a vanilla-JS island. It covers mounting, props updates, emit, call, and survival across a reconnect. It exists because the client JS has no tests today.
- **Prior art:**
  - the end-to-end test and the `fakeDOM` harness, which mirrors the client and checks that emitted ops rebuild the server's tree;
  - the generator tests' golden style;
  - the demo's existing interop page for the browser check.

## Decisions on the former open questions

Decided during implementation (2026-11-20) and accepted:

- **Props ride in render batches.** They are a `data-gz-props` attribute on the island element, holding `{"v": version, "a": last handled island seq, "p": props}`. That gives props the batches' ordering, acks and replay on reconnect without a new op or message. The version goes up only when the props JSON changes.
- **Stale props versus local edits.** Every island message carries a per-island seq. Props carry the highest seq the server has handled. `host.synced()` is true when that covers every message the island sent. While it is false, the island keeps its draft and treats the props as the base. `onProps` fires when the version changes or when `synced()` becomes true.
- **Mapping events to handlers.** Islands use a dedicated dispatch over the existing `c`/`r` messages (with `g` for the island element and `q` for the seq), not `On(name, …)` with a `CustomEvent`. After a handler runs, the component that rendered the island re-renders. An event re-sent after a reconnect is skipped if it was already handled. A call runs again, so calls should have no side effects.
- **Naming.** `gozer.Event` is already the DOM event struct, so island events are `gozer.Emit[T]`.
- **Static analysis scope.** The generator uses `go/parser` over the package's `.go` files: no `go/types`, no `go/packages`. The LSP runs the same scan. Islands are declared in `.go` files. Prop attributes and generated TypeScript only work for islands in the template's own package.
- **`tygo`.** Not borrowed. gozer owns a small converter (`cmd/gozer/islands.go`). Types from other packages become `unknown`, with a warning, except `time.Time`, `time.Duration` and `encoding/json`'s `RawMessage` and `Number`.
- **Registering and loading.** The generator writes `islands_gozer.go` (tag `gz-<kebab-name>` and schema hash) and `Name.gozer.ts`. Apps load their own bundles after `gozer.js` (`<script defer>` or `type="module"`). Plain JS without a build step calls `gozer.defineIsland(tag, null, mount)` and gets no schema check.
- **Keyboard handling.** Left to the notesapi gozer UI work (notes-gozer-ui.md §9). Islands do not decide it.

## Out of Scope

- WebAssembly execution of components. This spec only keeps the contract independent of the transport so that it can come later.
- A Wails-style mode where a JS framework owns the whole UI and Go is just bound methods.
- gozer wrapping a JS bundler or shipping a JS build pipeline.
- Framework adapters beyond a minimal Solid one, used as the worked example.
- The other notesapi gozer UI §12 items: base path, the dispose hook on retention expiry, an exported component test harness, diff granularity, and the `InvokeVoid` behaviour check except as islands use it.

## Further Notes

- **Conflict with notesapi gozer UI spec §13.1.** That spec decides on server-side preview rendering on every keystroke, as a latency baseline for WebAssembly. Making the editor an island that sends debounced changes changes what reaches the server per keystroke. Either the preview stays server-rendered and fed by the island's debounced or every-keystroke sends, or §13.1 is revisited. This is unresolved.
- **notesapi gozer UI spec §13.6** ("browser JS never touches what the server renders") still holds. An island is a subtree the server explicitly does not render.
- **notesapi gozer UI spec §12.2** ("unmanaged subtree") becomes this feature. When this spec is adopted, update that item to point here.
- Existing code that this spec builds on:
  - async JS-to-Go calls with correlation ids;
  - batch sequence numbers, acks and replay on reconnect;
  - reload on a protocol-level close code.

  Existing code it does not yet cover:
  - CustomEvent `detail` in event data;
  - any notion of a client-owned subtree;
  - package-level type information in the generator.
