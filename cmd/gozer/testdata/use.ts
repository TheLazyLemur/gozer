import { defineNoteEditor, SCHEMA, type NoteEditorProps } from "./NoteEditor.gozer";

const s: string = SCHEMA;

defineNoteEditor((el, host) => {
  const p: NoteEditorProps = host.props();
  const rev: number = p.rev;
  const big: string = p.big;
  const owner: string | undefined = p.owner?.name;
  const created: string = p.createdBy;
  host.onProps((next) => { el.textContent = next.body + next["-"] + String(next.Untagged); });
  host.emit("Save", { id: p.id, body: "x" });
  host.call("Search", { q: "x" }).then((hits) => hits?.map((h) => h.line + h.score));
  if (host.synced()) el.dataset.rev = String(rev) + big + owner + created + s;
  return () => {};
});
