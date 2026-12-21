package telegram

import (
	"encoding/json"
	"testing"
	"unicode/utf16"
)

func TestFormat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		markdown string
		want     string
	}{
		{
			name:     "The greeting's bold item shows no asterisks",
			markdown: "- **Talk to me in Telegram**: write in plain text and I answer.",
			want: `[{"type":"paragraph","text":["• ",{"type":"bold","text":"Talk to me in Telegram"},` +
				`": write in plain text and I answer."]}]`,
		},
		{
			name:     "Lines of plain text keep their line breaks",
			markdown: "first\nsecond",
			want:     `[{"type":"paragraph","text":"first\nsecond"}]`,
		},
		{
			name:     "Hard line breaks are line breaks",
			markdown: "first\\\nsecond  \nthird",
			want:     `[{"type":"paragraph","text":"first\nsecond\nthird"}]`,
		},
		{
			name:     "An email address in angle brackets is its text",
			markdown: "<duq@example.com>",
			want:     `[{"type":"paragraph","text":"duq@example.com"}]`,
		},
		{
			name:     "An item of two paragraphs keeps them on consecutive lines",
			markdown: "1. first\n\n   more\n2. second",
			want:     `[{"type":"paragraph","text":"1. first\nmore\n2. second"}]`,
		},
		{
			name:     "An escaped mark is shown as its character",
			markdown: `2 \* 3 &amp; 4`,
			want:     `[{"type":"paragraph","text":"2 * 3 \u0026 4"}]`,
		},
		{
			name:     "Bold, italic and strikethrough are shown as such",
			markdown: "**bold** *italic* _also italic_ ***both*** ~~gone~~ __under__",
			want: `[{"type":"paragraph","text":[{"type":"bold","text":"bold"}," ",{"type":"italic","text":"italic"}," ",` +
				`{"type":"italic","text":"also italic"}," ",{"type":"italic","text":{"type":"bold","text":"both"}}," ",` +
				`{"type":"strikethrough","text":"gone"}," ",{"type":"bold","text":"under"}]}]`,
		},
		{
			name:     "Marks next to each other are marks of their own",
			markdown: "**a**\n**b**",
			want:     `[{"type":"paragraph","text":[{"type":"bold","text":"a"},"\n",{"type":"bold","text":"b"}]}]`,
		},
		{
			name:     "Inline code is monospace and keeps its asterisks",
			markdown: "Run `go test` and `**not bold**`.",
			want: `[{"type":"paragraph","text":["Run ",{"type":"code","text":"go test"}," and ",` +
				`{"type":"code","text":"**not bold**"},"."]}]`,
		},
		{
			name:     "A fenced code block is a code block of its language",
			markdown: "```go\nfmt.Println(\"hi\")\n```",
			want:     `[{"type":"pre","text":"fmt.Println(\"hi\")","language":"go"}]`,
		},
		{
			name:     "An empty code block shows nothing",
			markdown: "x\n\n```\n```\n\ny",
			want:     `[{"type":"paragraph","text":"x\n\n\n\ny"}]`,
		},
		{
			name:     "An indented code block is a code block",
			markdown: "Code:\n\n    a := 1\n    b := 2\n",
			want:     `[{"type":"paragraph","text":"Code:"},{"type":"pre","text":"a := 1\nb := 2"}]`,
		},
		{
			name:     "Bold around inline code",
			markdown: "**see `x` now**",
			want: `[{"type":"paragraph","text":[{"type":"bold","text":"see "},{"type":"code","text":"x"},` +
				`{"type":"bold","text":" now"}]}]`,
		},
		{
			name:     "A link is its label opening its address",
			markdown: "See [the **docs**](https://example.com/docs).",
			want: `[{"type":"paragraph","text":["See ",{"type":"url","text":["the ",{"type":"bold","text":"docs"}],` +
				`"url":"https://example.com/docs"},"."]}]`,
		},
		{
			name:     "A link inside a link is a link of its own",
			markdown: "[a ![b](https://x.com/i) c](https://y.com)",
			want: `[{"type":"paragraph","text":[{"type":"url","text":"a ","url":"https://y.com"},` +
				`{"type":"url","text":"b","url":"https://x.com/i"},{"type":"url","text":" c","url":"https://y.com"}]}]`,
		},
		{
			name:     "A link without a web address keeps its address in text",
			markdown: "Open [the notes](notes/today.md).",
			want:     `[{"type":"paragraph","text":"Open the notes (notes/today.md)."}]`,
		},
		{
			name:     "An image is its alternative text opening its address",
			markdown: "![a duck](https://example.com/duck.png)",
			want:     `[{"type":"paragraph","text":{"type":"url","text":"a duck","url":"https://example.com/duck.png"}}]`,
		},
		{
			name:     "A bare address opens",
			markdown: "Look at https://example.com now",
			want: `[{"type":"paragraph","text":["Look at ",` +
				`{"type":"url","text":"https://example.com","url":"https://example.com"}," now"]}]`,
		},
		{
			name:     "A www address opens over http",
			markdown: "Look at www.example.com",
			want:     `[{"type":"paragraph","text":["Look at ",{"type":"url","text":"www.example.com","url":"http://www.example.com"}]}]`,
		},
		{
			name:     "An address in angle brackets opens",
			markdown: "<https://example.com>",
			want:     `[{"type":"paragraph","text":{"type":"url","text":"https://example.com","url":"https://example.com"}}]`,
		},
		{
			name:     "A heading is a bold line",
			markdown: "## Plan\nFirst step.",
			want:     `[{"type":"paragraph","text":[{"type":"bold","text":"Plan"},"\n\nFirst step."]}]`,
		},
		{
			name:     "A setext heading is a bold line",
			markdown: "Plan\n====",
			want:     `[{"type":"paragraph","text":{"type":"bold","text":"Plan"}}]`,
		},
		{
			name:     "Bulleted and numbered lists",
			markdown: "- apples\n- pears\n\n3. three\n4. four",
			want:     `[{"type":"paragraph","text":"• apples\n• pears\n\n3. three\n4. four"}]`,
		},
		{
			name:     "A loose list is on consecutive lines",
			markdown: "- apples\n\n- pears",
			want:     `[{"type":"paragraph","text":"• apples\n• pears"}]`,
		},
		{
			name:     "A nested list is indented",
			markdown: "- fruit\n  - apples",
			want:     `[{"type":"paragraph","text":"• fruit\n   • apples"}]`,
		},
		{
			name:     "Tasks show their boxes",
			markdown: "- [ ] write\n- [x] read",
			want:     `[{"type":"paragraph","text":"• ☐ write\n• ☑ read"}]`,
		},
		{
			name:     "A code block inside a list item is a code block between its lines",
			markdown: "- item\n\n  ```\n  code\n  ```\n- next",
			want: `[{"type":"paragraph","text":"• item"},{"type":"pre","text":"code"},` +
				`{"type":"paragraph","text":"• next"}]`,
		},
		{
			name:     "A quotation is a block quotation",
			markdown: "> Done is **better** than perfect.",
			want: `[{"type":"blockquote","blocks":[{"type":"paragraph","text":["Done is ",` +
				`{"type":"bold","text":"better"}," than perfect."]}]}]`,
		},
		{
			name:     "A link inside a quotation cuts the quotation",
			markdown: "> see [docs](https://example.com) now",
			want: `[{"type":"blockquote","blocks":[{"type":"paragraph","text":"see "}]},` +
				`{"type":"paragraph","text":{"type":"url","text":"docs","url":"https://example.com"}},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":" now"}]}]`,
		},
		{
			name:     "Code inside a quotation cuts the quotation",
			markdown: "> a `c` b",
			want: `[{"type":"blockquote","blocks":[{"type":"paragraph","text":"a "}]},` +
				`{"type":"paragraph","text":{"type":"code","text":"c"}},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":" b"}]}]`,
		},
		{
			name:     "A code block inside a quotation cuts the quotation",
			markdown: "> a\n>\n> ```\n> code\n> ```\n>\n> b",
			want: `[{"type":"blockquote","blocks":[{"type":"paragraph","text":"a"}]},{"type":"pre","text":"code"},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":"b"}]}]`,
		},
		{
			name:     "A quotation inside a quotation is a quotation of its own",
			markdown: "> outer\n>\n> > inner\n>\n> after",
			want: `[{"type":"blockquote","blocks":[{"type":"paragraph","text":"outer"}]},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":"inner"}]},` +
				`{"type":"blockquote","blocks":[{"type":"paragraph","text":"after"}]}]`,
		},
		{
			name:     "A table is a code block of aligned columns",
			markdown: "| Name | Age |\n|---|---|\n| **Ann** | 3 |",
			want:     `[{"type":"pre","text":"Name | Age\n-----+----\nAnn  | 3"}]`,
		},
		{
			name:     "A thematic break is a line of dashes",
			markdown: "Before\n\n---\n\nAfter",
			want:     `[{"type":"paragraph","text":"Before\n\n———\n\nAfter"}]`,
		},
		{
			name:     "An HTML tag is shown as written",
			markdown: "Press <kbd>Enter</kbd>.",
			want:     `[{"type":"paragraph","text":"Press \u003ckbd\u003eEnter\u003c/kbd\u003e."}]`,
		},
		{
			name:     "An HTML block is shown as written",
			markdown: "<div>\nhi\n</div>",
			want:     `[{"type":"paragraph","text":"\u003cdiv\u003e\nhi\n\u003c/div\u003e"}]`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := json.Marshal(rich(format(tc.markdown)))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("the blocks of %q are\n%s\nwant\n%s", tc.markdown, got, tc.want)
			}
		})
	}
}

// units is the length of s in UTF-16 code units.
func units(s string) int {
	return len(utf16.Encode([]rune(s)))
}
