package main

import "github.com/TheLazyLemur/gozer"

// TagInput is rendered by Preact in static/tags.js.
type TagInput struct {
	gozer.Island[TagInputProps]
	Add     gozer.Emit[NewTag]             // browser → server, no reply
	Suggest gozer.Call[TagQuery, []string] // browser → server, awaits the reply
}

type TagInputProps struct {
	Tags []string `json:"tags"`
}

type NewTag struct {
	Name string `json:"name"`
}

type TagQuery struct {
	Prefix string `json:"prefix"`
}
