package main

import "github.com/TheLazyLemur/gozer"

// NotePad is a client component: the browser owns its textarea (static/notepad.js),
// the server sends props and receives Save events and Search calls.
type NotePad struct {
	gozer.Island[NotePadProps]
	Save   gozer.Emit[NoteDraft]
	Search gozer.Call[NoteQuery, []string]
}

type NotePadProps struct {
	Text  string `json:"text"`
	Saves int    `json:"saves"`
}

type NoteDraft struct {
	Text string `json:"text"`
}

type NoteQuery struct {
	Word string `json:"word"`
}
