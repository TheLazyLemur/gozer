// Package islands is a fixture covering the encoding/json to TypeScript mapping.
package islands

import (
	"encoding/json"
	"time"

	"github.com/TheLazyLemur/gozer"
)

type NoteEditor struct {
	gozer.Island[NoteEditorProps]
	Save     gozer.Emit[SaveDraft]
	Search   gozer.Call[SearchQuery, []Hit]
	internal int
}

type NoteEditorProps struct {
	ID       string          `json:"id"`
	Body     string          `json:"body"`
	Tags     []string        `json:"tags,omitempty"`
	Owner    *User           `json:"owner"`
	Edited   time.Time       `json:"edited"`
	Zero     time.Time       `json:"zero,omitzero"`
	Blob     []byte          `json:"blob"`
	Meta     map[string]int  `json:"meta"`
	Rev      int64           `json:"rev"`
	Big      uint64          `json:"big,string"`
	Extra    any             `json:"extra"`
	Raw      json.RawMessage `json:"raw"`
	Secret   string          `json:"-"`
	Dash     string          `json:"-,"`
	Untagged bool
	Grid     [2][2]float64      `json:"grid"`
	Status   Status             `json:"status"`
	Level    Level              `json:"level"`
	Custom   Custom             `json:"custom"`
	Point    struct{ X, Y int } `json:"point"`
	Ptr      *int               `json:"ptr,omitempty"`
	hidden   string
	Audit
}

// Audit is embedded: its fields are promoted, and Note loses to the outer "body".
type Audit struct {
	CreatedBy string `json:"createdBy"`
	Note      string `json:"body"`
}

type Status string

type Level int

func (l Level) MarshalText() ([]byte, error) { return []byte("level"), nil }

type Custom struct{ v int }

func (c Custom) MarshalJSON() ([]byte, error) { return json.Marshal(c.v) }

type User struct {
	Name    string  `json:"name"`
	Friends []*User `json:"friends"`
}

type SaveDraft struct {
	ID   string `json:"id"`
	Body string `json:"body"`
}

type SearchQuery struct {
	Q     string `json:"q"`
	Limit int    `json:"limit,omitempty"`
}

type Hit struct {
	ID    string  `json:"id"`
	Line  int     `json:"line"`
	Score float64 `json:"score"`
}
