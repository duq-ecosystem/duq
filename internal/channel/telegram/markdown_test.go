package telegram

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/mymmrac/telego"
)

// entity returns an entity of kind over length UTF-16 code units from offset.
func entity(kind string, offset, length int) telego.MessageEntity {
	return telego.MessageEntity{Type: kind, Offset: offset, Length: length}
}

// link returns a text_link entity over length units from offset that opens url.
func link(offset, length int, url string) telego.MessageEntity {
	return telego.MessageEntity{Type: telego.EntityTypeTextLink, Offset: offset, Length: length, URL: url}
}

// pre returns a pre entity of language over length units from offset.
func pre(offset, length int, language string) telego.MessageEntity {
	return telego.MessageEntity{Type: telego.EntityTypePre, Offset: offset, Length: length, Language: language}
}

func TestFormat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		markdown string
		want     formatted
	}{
		{
			name:     "The greeting's bold item shows no asterisks",
			markdown: "- **Talk to me in Telegram**: write in plain text and I answer.",
			want: formatted{
				Text:     "• Talk to me in Telegram: write in plain text and I answer.",
				Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 2, 22)},
			},
		},
		{
			name:     "Lines of plain text keep their line breaks",
			markdown: "first\nsecond",
			want:     formatted{Text: "first\nsecond"},
		},
		{
			name:     "Hard line breaks are line breaks",
			markdown: "first\\\nsecond  \nthird",
			want:     formatted{Text: "first\nsecond\nthird"},
		},
		{
			name:     "An email address in angle brackets is its text",
			markdown: "<duq@example.com>",
			want:     formatted{Text: "duq@example.com"},
		},
		{
			name:     "An item of two paragraphs keeps them on consecutive lines",
			markdown: "1. first\n\n   more\n2. second",
			want:     formatted{Text: "1. first\nmore\n2. second"},
		},
		{
			name:     "An escaped mark is shown as its character",
			markdown: `2 \* 3 &amp; 4`,
			want:     formatted{Text: "2 * 3 & 4"},
		},
		{
			name:     "Bold, italic and strikethrough are shown as such",
			markdown: "**bold** *italic* _also italic_ ***both*** ~~gone~~ __under__",
			want: formatted{
				Text: "bold italic also italic both gone under",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeBold, 0, 4),
					entity(telego.EntityTypeItalic, 5, 6),
					entity(telego.EntityTypeItalic, 12, 11),
					entity(telego.EntityTypeItalic, 24, 4),
					entity(telego.EntityTypeBold, 24, 4),
					entity(telego.EntityTypeStrikethrough, 29, 4),
					entity(telego.EntityTypeBold, 34, 5),
				},
			},
		},
		{
			name:     "Offsets count UTF-16 code units",
			markdown: "😀 **bold**",
			want: formatted{
				Text:     "😀 bold",
				Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 3, 4)},
			},
		},
		{
			name:     "Inline code is monospace and keeps its asterisks",
			markdown: "Run `go test` and `**not bold**`.",
			want: formatted{
				Text: "Run go test and **not bold**.",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeCode, 4, 7),
					entity(telego.EntityTypeCode, 16, 12),
				},
			},
		},
		{
			name:     "A fenced code block is a code block of its language",
			markdown: "```go\nfmt.Println(\"hi\")\n```",
			want: formatted{
				Text:     `fmt.Println("hi")`,
				Entities: []telego.MessageEntity{pre(0, 17, "go")},
			},
		},
		{
			name:     "An indented code block is a code block",
			markdown: "Code:\n\n    a := 1\n    b := 2\n",
			want: formatted{
				Text:     "Code:\n\na := 1\nb := 2",
				Entities: []telego.MessageEntity{pre(7, 13, "")},
			},
		},
		{
			name:     "Bold around inline code",
			markdown: "**see `x` now**",
			want: formatted{
				Text: "see x now",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeBold, 0, 4),
					entity(telego.EntityTypeCode, 4, 1),
					entity(telego.EntityTypeBold, 5, 4),
				},
			},
		},
		{
			name:     "A link is its label opening its address",
			markdown: "See [the **docs**](https://example.com/docs).",
			want: formatted{
				Text: "See the docs.",
				Entities: []telego.MessageEntity{
					link(4, 8, "https://example.com/docs"),
					entity(telego.EntityTypeBold, 8, 4),
				},
			},
		},
		{
			name:     "A link without a web address keeps its address in text",
			markdown: "Open [the notes](notes/today.md).",
			want:     formatted{Text: "Open the notes (notes/today.md)."},
		},
		{
			name:     "An image is its alternative text opening its address",
			markdown: "![a duck](https://example.com/duck.png)",
			want: formatted{
				Text:     "a duck",
				Entities: []telego.MessageEntity{link(0, 6, "https://example.com/duck.png")},
			},
		},
		{
			name:     "A bare address opens",
			markdown: "Look at https://example.com now",
			want: formatted{
				Text:     "Look at https://example.com now",
				Entities: []telego.MessageEntity{link(8, 19, "https://example.com")},
			},
		},
		{
			name:     "A www address opens over http",
			markdown: "Look at www.example.com",
			want: formatted{
				Text:     "Look at www.example.com",
				Entities: []telego.MessageEntity{link(8, 15, "http://www.example.com")},
			},
		},
		{
			name:     "An address in angle brackets opens",
			markdown: "<https://example.com>",
			want: formatted{
				Text:     "https://example.com",
				Entities: []telego.MessageEntity{link(0, 19, "https://example.com")},
			},
		},
		{
			name:     "A heading is a bold line",
			markdown: "## Plan\nFirst step.",
			want: formatted{
				Text:     "Plan\n\nFirst step.",
				Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 0, 4)},
			},
		},
		{
			name:     "A setext heading is a bold line",
			markdown: "Plan\n====",
			want: formatted{
				Text:     "Plan",
				Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 0, 4)},
			},
		},
		{
			name:     "Bulleted and numbered lists",
			markdown: "- apples\n- pears\n\n3. three\n4. four",
			want:     formatted{Text: "• apples\n• pears\n\n3. three\n4. four"},
		},
		{
			name:     "A loose list is on consecutive lines",
			markdown: "- apples\n\n- pears",
			want:     formatted{Text: "• apples\n• pears"},
		},
		{
			name:     "A nested list is indented",
			markdown: "- fruit\n  - apples",
			want:     formatted{Text: "• fruit\n   • apples"},
		},
		{
			name:     "Tasks show their boxes",
			markdown: "- [ ] write\n- [x] read",
			want:     formatted{Text: "• ☐ write\n• ☑ read"},
		},
		{
			name:     "A quotation is a block quotation",
			markdown: "> Done is **better** than perfect.",
			want: formatted{
				Text: "Done is better than perfect.",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeBlockquote, 0, 28),
					entity(telego.EntityTypeBold, 8, 6),
				},
			},
		},
		{
			name:     "A link inside a quotation cuts the quotation",
			markdown: "> see [docs](https://example.com) now",
			want: formatted{
				Text: "see docs now",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeBlockquote, 0, 4),
					link(4, 4, "https://example.com"),
					entity(telego.EntityTypeBlockquote, 8, 4),
				},
			},
		},
		{
			name:     "A quotation inside a quotation is a quotation of its own",
			markdown: "> outer\n>\n> > inner",
			want: formatted{
				Text: "outer\n\ninner",
				Entities: []telego.MessageEntity{
					entity(telego.EntityTypeBlockquote, 0, 5),
					entity(telego.EntityTypeBlockquote, 7, 5),
				},
			},
		},
		{
			name:     "A table is a code block of aligned columns",
			markdown: "| Name | Age |\n|---|---|\n| **Ann** | 3 |",
			want: formatted{
				Text:     "Name | Age\n-----+----\nAnn  | 3",
				Entities: []telego.MessageEntity{pre(0, 30, "")},
			},
		},
		{
			name:     "A thematic break is a line of dashes",
			markdown: "Before\n\n---\n\nAfter",
			want:     formatted{Text: "Before\n\n———\n\nAfter"},
		},
		{
			name:     "An HTML tag is shown as written",
			markdown: "Press <kbd>Enter</kbd>.",
			want:     formatted{Text: "Press <kbd>Enter</kbd>."},
		},
		{
			name:     "An HTML block is shown as written",
			markdown: "<div>\nhi\n</div>",
			want:     formatted{Text: "<div>\nhi\n</div>"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := format(tc.markdown); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("format(%q) =\n%#v\nwant\n%#v", tc.markdown, got, tc.want)
			}
		})
	}
}

// units is the length of s in UTF-16 code units.
func units(s string) int {
	return len(utf16.Encode([]rune(s)))
}

// texts returns the texts of parts.
func texts(parts []formatted) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return out
}

func TestLongAnswerIsSplitAtALineBreak(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("a", 1000)
	answer := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	parts := split(format(answer), richLimit)
	if len(parts) != 2 || strings.Join(texts(parts), "") != answer {
		t.Fatalf("split returned %d parts that do not concatenate to the answer", len(parts))
	}
	if !strings.HasSuffix(parts[0].Text, "\n") || units(parts[0].Text) > richLimit {
		t.Fatalf("the first part has %d units and ends with %q", units(parts[0].Text), parts[0].Text[len(parts[0].Text)-1:])
	}
}

func TestLongLineIsSplitAtTheLimit(t *testing.T) {
	t.Parallel()
	letters := strings.Repeat("a", richLimit-1)
	got := texts(split(format(letters+"😀b"), richLimit))
	if want := []string{letters, "😀b"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("split returned %q, want %q", got, want)
	}
}

func TestACodeBlockCutByASplitIsACodeBlockInBothMessages(t *testing.T) {
	t.Parallel()
	line := strings.Repeat("a", 1000)
	code := strings.TrimSuffix(strings.Repeat(line+"\n", 40), "\n")
	parts := split(format("```\n"+code+"\n```"), richLimit)
	want := []formatted{
		{Text: strings.Repeat(line+"\n", 32), Entities: []telego.MessageEntity{pre(0, 32032, "")}},
		{Text: strings.Repeat(line+"\n", 7) + line, Entities: []telego.MessageEntity{pre(0, 8007, "")}},
	}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("split returned %d parts with entities %v", len(parts), entitiesOf(parts))
	}
}

func TestABoldLineCutByASplitIsBoldInBothMessages(t *testing.T) {
	t.Parallel()
	parts := split(format("**"+strings.Repeat("a", 40000)+"**"), richLimit)
	want := []formatted{
		{Text: strings.Repeat("a", richLimit), Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 0, richLimit)}},
		{Text: strings.Repeat("a", 7232), Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 0, 7232)}},
	}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("split returned %d parts with entities %v", len(parts), entitiesOf(parts))
	}
}

func TestAnEntityInTheSecondPartIsRebasedToIt(t *testing.T) {
	t.Parallel()
	parts := split(formatted{
		Text:     "aaaa\nbb cc",
		Entities: []telego.MessageEntity{entity(telego.EntityTypeItalic, 2, 1), entity(telego.EntityTypeBold, 8, 2)},
	}, 6)
	want := []formatted{
		{Text: "aaaa\n", Entities: []telego.MessageEntity{entity(telego.EntityTypeItalic, 2, 1)}},
		{Text: "bb cc", Entities: []telego.MessageEntity{entity(telego.EntityTypeBold, 3, 2)}},
	}
	if !reflect.DeepEqual(parts, want) {
		t.Fatalf("split returned %#v, want %#v", parts, want)
	}
}

func TestEveryPairOfEntitiesObeysTheNestingRulesOfTheBotAPI(t *testing.T) {
	t.Parallel()
	answer := "# Title with `code` and [a **link**](https://example.com)\n\n" +
		"> **quoted `code` and [link `x`](https://example.com)**\n>\n> > inner *quote*\n\n" +
		"- ***both `code`*** ~~[gone](https://example.com)~~\n\n" +
		"```sh\necho hi\n```\n\n| **a** | `b` |\n|---|---|\n| c | d |"
	entities := format(answer).Entities
	for i, a := range entities {
		for _, b := range entities[i+1:] {
			aEnd, bEnd := a.Offset+a.Length, b.Offset+b.Length
			if a.Offset >= bEnd || b.Offset >= aEnd {
				continue
			}
			if (a.Offset > b.Offset || bEnd > aEnd) && (b.Offset > a.Offset || aEnd > bEnd) {
				t.Errorf("%v and %v overlap without one containing the other", a, b)
			}
			if exclusive(a.Type) && exclusive(b.Type) || code(a.Type) || code(b.Type) {
				t.Errorf("%v and %v share characters", a, b)
			}
		}
	}
}

// code reports whether an entity of kind may share characters with no other entity.
func code(kind string) bool {
	return kind == telego.EntityTypeCode || kind == telego.EntityTypePre
}

// exclusive reports whether an entity of kind may share characters with no other entity of such a kind.
func exclusive(kind string) bool {
	return kind == telego.EntityTypeTextLink || kind == telego.EntityTypeBlockquote
}

// entitiesOf returns the entities of parts.
func entitiesOf(parts []formatted) [][]telego.MessageEntity {
	out := make([][]telego.MessageEntity, 0, len(parts))
	for _, p := range parts {
		out = append(out, p.Entities)
	}
	return out
}
