//go:build darwin

package darwin

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A key that types nothing is the input method's first, and comes to the
// content once, after what the input method commits. The answers are those
// macOS 26's 2-Set Korean, Pinyin and press and hold give.
func TestKeysTheInputMethodHasFirst(t *testing.T) {
	none := nsRange{Location: nsNotFound}
	const ctrl, option, command = 1 << 18, 1 << 19, 1 << 20
	pass := func(s *surface) { send(s.view, "doCommandBySelector:", uintptr(sel("noop:"))) }
	for _, c := range []struct {
		name, marked string
		code         uint16
		chars        string
		flags        uint
		answer       func(*surface) bool
		want         string
		keys         []platform.Key
	}{
		{"Korean: Command+Left commits the syllable and is passed on", "녕", 123, "\uf702", command, func(s *surface) bool {
			s.insertText("녕", none)
			pass(s)
			return true
		}, "ab녕", []platform.Key{platform.KeyLeft}},
		{"Korean: a key AppKit has no command for", "녕", 36, "\r", command | option, func(s *surface) bool {
			s.insertText("녕", none)
			return false
		}, "ab녕", []platform.Key{platform.KeyEnter}},
		{"Korean: a chord AppKit types as a control character", "녕", 40, "\x0b", ctrl | option, func(s *surface) bool {
			s.insertText("녕", none)
			s.insertText("\x0b", none)
			return true
		}, "ab녕", []platform.Key{platform.KeyK}},
		{"Pinyin: Command+Left moves in the composition", "ni", 123, "\uf702", command, func(s *surface) bool {
			s.setMarkedText("ni", nsRange{}, none)
			return true
		}, "ab", nil},
		{"Pinyin: Command and a letter is a shortcut", "ni", 40, "k", command, func(*surface) bool {
			t.Error("the input method got the key")
			return true
		}, "ab", []platform.Key{platform.KeyK}},
		{"press and hold: Escape closes the accents without an answer", "", 53, "\x1b", 0, func(*surface) bool { return true }, "ab", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, _ := newIMEField(t, "ab")
			if c.marked != "" {
				f.s.setMarkedText(c.marked, nsRange{Location: uint(len([]rune(c.marked)))}, none)
			}
			interpretKeys = func(id, id) bool { return c.answer(f.s) }
			withPool(func() {
				chars, plain := nsString(c.chars), nsString(c.chars)
				if c.flags&ctrl != 0 {
					plain = nsString("k")
				}
				send(f.s.view, "keyDown:", uintptr(msgKeyEvent(class("NSEvent"), sel("keyEventWithType:location:modifierFlags:timestamp:windowNumber:context:characters:charactersIgnoringModifiers:isARepeat:keyCode:"),
					10, NSPoint{}, c.flags, 0, 0, 0, chars, plain, false, c.code)))
			})
			if got := string(f.text); got != c.want || !slices.Equal(f.keys, c.keys) {
				t.Fatalf("the key left %q and sent %v, want %q and %v", got, f.keys, c.want, c.keys)
			}
		})
	}
}

// The input method gives up a composition that the content ended.
func TestContentEndsComposition(t *testing.T) {
	f, _ := newIMEField(t, "ab")
	f.s.setMarkedText("녕", nsRange{Location: 1}, nsRange{Location: nsNotFound})
	if !f.s.hasMarkedText() {
		t.Fatal("nothing is composed")
	}
	f.s.SetTextInput(platform.TextInputState{Active: true, Text: "ab녕", Start: 0, End: 3})
	if f.s.hasMarkedText() {
		t.Fatal("the input method still composes what the content has as text")
	}
}

// imeText is a client of text without a composition.
type imeText struct {
	platform.TextInputClient
	text []rune
}

func (c *imeText) MarkedRange() (platform.TextRange, bool) { return platform.TextRange{}, false }
func (c *imeText) TextForRange(r platform.TextRange) (string, platform.TextRange) {
	return string(c.text[r.Start:r.End]), r
}
func (c *imeText) ReplaceText(r *platform.TextRange, s string) {
	c.text = slices.Replace(c.text, r.Start, r.End, []rune(s)...)
}

// The 2-Set Korean input method commits the syllable it typed before it
// passes a chord on, over the character before the caret: 안녕 became 녕녕
// once the caret was before 녕.
func TestSyllableCommittedAfterTheCaretMoved(t *testing.T) {
	f, _ := newIMEField(t, "")
	c := &imeText{text: []rune("안녀")}
	f.s.input.Client = c
	f.s.insertText("녕", nsRange{Location: 1, Length: 1})
	f.s.insertText("녕", nsRange{Location: 0, Length: 1})
	if got := string(c.text); got != "안녕" {
		t.Fatalf("left %q", got)
	}
}
