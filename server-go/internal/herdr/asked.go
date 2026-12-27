package herdr

import (
	"github.com/yetone/alma/server-go/internal/herdrtranscript"
	"github.com/yetone/alma/server-go/internal/jsonx"
)

const (
	askedItems = 400
	askedHead  = 256 << 10
)

// AskedOf is what the person asked a chat, oldest first: its first message,
// if that is still at the head of its transcript, and the later ones among
// its last items. known is false for a chat whose transcript can't be read;
// a chat nothing was said in yet is known and has none.
func (r *Runtime) AskedOf(paneID string) (asked []string, known bool) {
	r.Transcripts.Prepare(paneID)
	found := r.Transcripts.For(paneID)
	if found.Code == "transcript_not_found" {
		return nil, true
	}
	t := found.Reader(r.Images)
	if t == nil {
		return nil, false
	}
	tail, err := t.ReadBefore(-1, askedItems)
	if err != nil {
		return nil, false
	}
	if tail.Start > 0 {
		head, err := t.ReadBefore(min(askedHead, tail.Start), askedItems)
		if err != nil {
			return nil, false
		}
		if said := userTexts(head.Items); len(said) > 0 {
			asked = said[:1]
		}
	}
	return append(asked, userTexts(tail.Items)...), true
}

func userTexts(items []*herdrtranscript.Item) []string {
	var out []string
	for _, it := range items {
		v := it.JS()
		if text, _ := ccGet(v, "text").(string); itemKind(v) == "user" && jsonx.TrimJS(text) != "" {
			out = append(out, text)
		}
	}
	return out
}

// ComputerOf is the computer a pane runs on, as this one's herdr-core calls
// it; "" for this one.
func ComputerOf(paneID string) string {
	if !isCoreID(paneID) {
		return ""
	}
	return MachineOf(fromCoreID(paneID))
}
