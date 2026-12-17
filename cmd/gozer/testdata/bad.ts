import { defineNoteEditor } from "./NoteEditor.gozer";

defineNoteEditor((_el, host) => {
  host.emit("Save", { id: "n1", text: "renamed field" });
});
