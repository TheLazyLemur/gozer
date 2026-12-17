// The diagram island in Solid, loaded from esm.sh with no build step. All
// solid-js imports use one version so only one copy of Solid loads. reconcile
// keys props by id, so Solid keeps each box's DOM across updates.
// W, H, BW and BH are defined by main.go before this module.
import { createSignal, onCleanup, For } from 'https://esm.sh/solid-js@1.9.3';
import { createStore, reconcile } from 'https://esm.sh/solid-js@1.9.3/store';
import { render } from 'https://esm.sh/solid-js@1.9.3/web';
import html from 'https://esm.sh/solid-js@1.9.3/html';

const norm = (p) => ({ boxes: p.boxes || [], links: p.links || [] }); // Go sends nil slices as null

gozer.defineIsland('gz-diagram', null, (el, host) => render(() => {
  const [doc, setDoc] = createStore(norm(host.props()));
  const [drag, setDrag] = createSignal(null); // { id, dx, dy, x, y } while a box is held
  const [sel, setSel] = createSignal(null);
  let svg;

  // take server props unless the island has edits in flight or a drag in progress
  onCleanup(host.onProps((p) => { if (host.synced() && !drag()) setDoc(reconcile(norm(p), { key: 'id' })); }));

  const pos = (b) => (drag() && drag().id === b.id ? drag() : b);
  const center = (id) => { const b = doc.boxes.find((x) => x.id === id); const p = b ? pos(b) : { x: 0, y: 0 }; return { x: p.x + BW / 2, y: p.y + BH / 2 }; };
  const pt = (e) => { const r = svg.getBoundingClientRect(); return { x: e.clientX - r.left, y: e.clientY - r.top }; };

  const down = (e, b) => {
    e.stopPropagation();
    if (e.shiftKey && sel() !== null && sel() !== b.id) { host.emit('Link', { from: sel(), to: b.id }); return; }
    setSel(b.id);
    const p = pt(e);
    setDrag({ id: b.id, dx: p.x - b.x, dy: p.y - b.y, x: b.x, y: b.y });
    svg.setPointerCapture(e.pointerId);
  };
  const move = (e) => {
    const d = drag();
    if (!d) return;
    const p = pt(e);
    setDrag({ ...d, x: Math.min(Math.max(p.x - d.dx, 0), W - BW), y: Math.min(Math.max(p.y - d.dy, 0), H - BH) });
  };
  const up = () => {
    const d = drag();
    if (!d) return;
    setDrag(null);
    const b = doc.boxes.find((x) => x.id === d.id);
    if (!b || (b.x === d.x && b.y === d.y)) return;
    const x = Math.round(d.x), y = Math.round(d.y);
    setDoc('boxes', (x2) => x2.id === d.id, { x, y }); // keep the drop position until the server confirms it
    host.emit('Move', { id: d.id, x, y });
  };
  const key = (e) => {
    if ((e.key === 'Delete' || e.key === 'Backspace') && sel() !== null && !(e.target instanceof HTMLInputElement)) {
      host.emit('Remove', { id: sel() });
      setSel(null);
    }
  };
  window.addEventListener('keydown', key);
  onCleanup(() => window.removeEventListener('keydown', key));

  // each For item is wrapped in its own <svg>: solid-js/html parses a template as
  // HTML, so a bare <g> or <line> would be created outside the SVG namespace
  return html`
    <p><button onClick=${() => host.emit('Add', {})}>Add box</button></p>
    <svg ref=${(e) => (svg = e)} width=${W} height=${H} style="border:1px solid #ccc;touch-action:none;user-select:none"
         onPointerMove=${move} onPointerUp=${up} onPointerDown=${() => setSel(null)}>
      <${For} each=${() => doc.links}>${(l) => html`<svg overflow="visible">
        <line stroke="#888" stroke-width="2"
              x1=${() => center(l.from).x} y1=${() => center(l.from).y}
              x2=${() => center(l.to).x} y2=${() => center(l.to).y} /></svg>`}<//>
      <${For} each=${() => doc.boxes}>${(b) => html`<svg overflow="visible">
        <g transform=${() => 'translate(' + pos(b).x + ',' + pos(b).y + ')'} style="cursor:move"
           onPointerDown=${(e) => down(e, b)}>
          <rect width=${BW} height=${BH} rx="6" fill="#fff" stroke-width="2"
                stroke=${() => (sel() === b.id ? '#e60' : '#333')} />
          <text x=${BW / 2} y=${BH / 2 + 5} text-anchor="middle" font-family="system-ui">${() => b.label}</text>
        </g></svg>`}<//>
    </svg>`;
}, el));
