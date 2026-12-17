// A client component in plain JS with no build step. gozer never touches the
// element's children; it sends props and carries Save and Search to the server.
// With a bundler, import defineNotePad from NotePad.gozer.ts instead to get types
// and the schema check.
gozer.defineIsland('gz-note-pad', null, (el, host) => {
  el.innerHTML = '<textarea rows="5" cols="60"></textarea>' +
    '<p><input placeholder="Find lines containing…"> <span class="hits"></span></p>';
  const text = el.querySelector('textarea');
  const find = el.querySelector('input');
  const hits = el.querySelector('.hits');
  text.value = host.props().text;
  let timer = null; // a draft not yet sent
  text.addEventListener('input', () => {
    clearTimeout(timer);
    timer = setTimeout(() => { timer = null; host.emit('Save', { text: text.value }); }, 300);
  });
  find.addEventListener('input', async () => {
    try {
      hits.textContent = ((await host.call('Search', { word: find.value })) || []).join(' | ');
    } catch (err) {
      hits.textContent = err.message;
    }
  });
  // keep the local draft while edits are unsent or the props predate them
  return host.onProps((p) => {
    if (timer === null && host.synced() && text.value !== p.text) text.value = p.text;
  });
});
