// Preact without a build step: ES modules from a CDN, htm instead of JSX.
import { h, render } from 'https://esm.sh/preact@10.24.3';
import { useEffect, useState } from 'https://esm.sh/preact@10.24.3/hooks';
import htm from 'https://esm.sh/htm@3.1.1';

const html = htm.bind(h);

function Tags({ host }) {
  const [props, setProps] = useState(host.props());
  const [draft, setDraft] = useState('');
  const [hints, setHints] = useState([]);
  useEffect(() => host.onProps(setProps), []); // onProps returns the unsubscribe

  const type = async (value) => {
    setDraft(value);
    setHints((await host.call('Suggest', { prefix: value })) || []);
  };

  const submit = (e) => {
    e.preventDefault();
    host.emit('Add', { name: draft });
    setDraft('');
    setHints([]);
  };
  return html`
    <form onSubmit=${submit}>
      ${(props.tags || []).map((t) => html`<span style="margin-right:.4em">#${t}</span>`)}
      <input value=${draft} onInput=${(e) => type(e.target.value)} placeholder="Add a tag, press Enter" />
      ${hints.map((t) => html` <button type="button" onClick=${() => { host.emit('Add', { name: t }); setDraft(''); setHints([]); }}>${t}</button>`)}
    </form>`;
}

// null schema: plain JS has no generated module; with a bundler, use defineTagInput from TagInput.gozer.ts
gozer.defineIsland('gz-tag-input', null, (el, host) => {
  render(html`<${Tags} host=${host} />`, el);
  return () => render(null, el);
});
