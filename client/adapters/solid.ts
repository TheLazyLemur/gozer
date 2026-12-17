// Optional Solid adapter for gozer islands. Copy it into your island bundle;
// gozer itself has no dependency on Solid.
//
//   defineNoteEditor((el, host) => render(() => <Editor host={host} />, el));
//   function Editor(props) { const p = useProps(props.host); return <textarea value={p().body} />; }
import { createSignal, onCleanup, type Accessor } from "solid-js";

export function useProps<P>(host: { props(): P; onProps(fn: (p: P) => void): () => void }): Accessor<P> {
  const [props, setProps] = createSignal<P>(host.props());
  onCleanup(host.onProps((p) => setProps(() => p)));
  return props;
}
