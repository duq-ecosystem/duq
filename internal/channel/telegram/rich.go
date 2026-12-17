package telegram

import (
	"cmp"
	"fmt"
	"slices"
	"unicode/utf16"

	"github.com/mymmrac/telego"
)

// rich returns the blocks of a rich message that show f, the text and entities of a message, as the message shows
// them: a pre entity is a pre-formatted block, a blockquote entity a quotation block, and the text between them
// paragraphs, without the line ends at their edges, in which every other entity is the rich text of its kind. An
// entity without a rich form, or one that crosses another, is an error.
func rich(f formatted) ([]telego.InputRichBlock, error) {
	units := utf16.Encode([]rune(f.Text))
	entities := slices.Clone(f.Entities)
	slices.SortStableFunc(entities, func(a, b telego.MessageEntity) int {
		return cmp.Or(cmp.Compare(a.Offset, b.Offset), cmp.Compare(b.Length, a.Length))
	})
	var blocks []telego.InputRichBlock
	var inline []telego.MessageEntity
	from := 0
	for len(entities) > 0 {
		e, inner, rest, err := outermost(entities)
		if err != nil {
			return nil, err
		}
		entities = rest
		if e.Type != telego.EntityTypePre && e.Type != telego.EntityTypeBlockquote {
			inline = append(append(inline, e), inner...)
			continue
		}
		p, err := paragraph(units, from, e.Offset, inline)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, p...)
		block, err := blockOf(units, e, inner)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block...)
		inline, from = nil, e.Offset+e.Length
	}
	p, err := paragraph(units, from, len(units), inline)
	if err != nil {
		return nil, err
	}
	return append(blocks, p...), nil
}

// outermost splits entities, sorted by offset and outer first, into the first, the entities it contains and the rest.
func outermost(entities []telego.MessageEntity) (e telego.MessageEntity, inner, rest []telego.MessageEntity, err error) {
	e = entities[0]
	end := e.Offset + e.Length
	i := 1
	for ; i < len(entities) && entities[i].Offset < end; i++ {
		if entities[i].Offset+entities[i].Length > end {
			return e, nil, nil, fmt.Errorf("the %s entity at %d crosses the %s entity at %d",
				entities[i].Type, entities[i].Offset, e.Type, e.Offset)
		}
	}
	return e, entities[1:i], entities[i:], nil
}

// blockOf returns the block of a pre or blockquote entity e and the entities inner it contains.
func blockOf(units []uint16, e telego.MessageEntity, inner []telego.MessageEntity) ([]telego.InputRichBlock, error) {
	end := e.Offset + e.Length
	if e.Type == telego.EntityTypeBlockquote {
		p, err := paragraph(units, e.Offset, end, inner)
		if err != nil || p == nil {
			return nil, err
		}
		return []telego.InputRichBlock{&telego.InputRichBlockBlockQuotation{Type: telego.BlockTypeBlockQuotation, Blocks: p}}, nil
	}
	if len(inner) > 0 {
		return nil, fmt.Errorf("the pre entity at %d contains the %s entity at %d", e.Offset, inner[0].Type, inner[0].Offset)
	}
	return []telego.InputRichBlock{&telego.InputRichBlockPreformatted{
		Type: telego.BlockTypePreformatted, Text: plain(units[e.Offset:end]), Language: e.Language,
	}}, nil
}

// paragraph returns the paragraph of the units from from to to, without the line ends at its edges, with the entities
// over them; none when nothing is left.
func paragraph(units []uint16, from, to int, entities []telego.MessageEntity) ([]telego.InputRichBlock, error) {
	for from < to && units[from] == '\n' {
		from++
	}
	for to > from && units[to-1] == '\n' {
		to--
	}
	if from == to {
		return nil, nil
	}
	var within []telego.MessageEntity
	for _, e := range entities {
		start, end := max(e.Offset, from), min(e.Offset+e.Length, to)
		if start < end {
			e.Offset, e.Length = start, end-start
			within = append(within, e)
		}
	}
	text, err := richText(units, from, to, within)
	if err != nil {
		return nil, err
	}
	return []telego.InputRichBlock{&telego.InputRichBlockParagraph{Type: telego.BlockTypeParagraph, Text: text}}, nil
}

// richText returns the rich text of the units from from to to, not empty, with the entities over them, sorted by
// offset and outer first.
func richText(units []uint16, from, to int, entities []telego.MessageEntity) (telego.RichText, error) {
	var list telego.RichTextList
	at := from
	for len(entities) > 0 {
		e, inner, rest, err := outermost(entities)
		if err != nil {
			return nil, err
		}
		entities = rest
		if e.Offset > at {
			list = append(list, plain(units[at:e.Offset]))
		}
		at = e.Offset + e.Length
		content, err := richText(units, e.Offset, at, inner)
		if err != nil {
			return nil, err
		}
		marked, err := richMark(e, content)
		if err != nil {
			return nil, err
		}
		list = append(list, marked)
	}
	if at < to {
		list = append(list, plain(units[at:to]))
	}
	if len(list) == 1 {
		return list[0], nil
	}
	return &list, nil
}

// richMark returns the rich text of an inline entity e over its content.
func richMark(e telego.MessageEntity, content telego.RichText) (telego.RichText, error) {
	switch e.Type {
	case telego.EntityTypeBold:
		return &telego.RichTextBold{Type: telego.TextTypeBold, Text: content}, nil
	case telego.EntityTypeItalic:
		return &telego.RichTextItalic{Type: telego.TextTypeItalic, Text: content}, nil
	case telego.EntityTypeStrikethrough:
		return &telego.RichTextStrikethrough{Type: telego.TextTypeStrikethrough, Text: content}, nil
	case telego.EntityTypeCode:
		return &telego.RichTextCode{Type: telego.TextTypeCode, Text: content}, nil
	case telego.EntityTypeTextLink:
		return &telego.RichTextURL{Type: telego.TextTypeURL, Text: content, URL: e.URL}, nil
	}
	return nil, fmt.Errorf("the %s entity at %d has no rich form inside a paragraph", e.Type, e.Offset)
}

// plain returns the units as plain rich text.
func plain(units []uint16) *telego.RichTextPlain {
	text := telego.RichTextPlain(string(utf16.Decode(units)))
	return &text
}
