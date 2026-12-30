package telegram

import (
	"strings"

	"github.com/mymmrac/telego"
)

func richMessageText(rm *telego.RichMessage) string {
	if rm == nil {
		return ""
	}
	return richBlocksText(rm.Blocks)
}

func richBlocksText(blocks []telego.RichBlock) string {
	parts := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if s := richBlockText(b); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func richBlockText(b telego.RichBlock) string {
	if b == nil {
		return ""
	}
	if s, ok := richLeafBlockText(b); ok {
		return s
	}
	if s, ok := richQuotedBlockText(b); ok {
		return s
	}
	if s, ok := richStructuredBlockText(b); ok {
		return s
	}
	return richMediaBlockText(b)
}

func richLeafBlockText(b telego.RichBlock) (string, bool) {
	switch v := b.(type) {
	case *telego.RichBlockParagraph:
		return richText(v.Text), true
	case *telego.RichBlockSectionHeading:
		return richText(v.Text), true
	case *telego.RichBlockPreformatted:
		return richText(v.Text), true
	case *telego.RichBlockFooter:
		return richText(v.Text), true
	case *telego.RichBlockThinking:
		return richText(v.Text), true
	case *telego.RichBlockMathematicalExpression:
		return v.Expression, true
	default:
		return "", false
	}
}

func richQuotedBlockText(b telego.RichBlock) (string, bool) {
	switch v := b.(type) {
	case *telego.RichBlockBlockQuotation:
		return joinNonEmpty("\n", richBlocksText(v.Blocks), richText(v.Credit)), true
	case *telego.RichBlockExpandableBlockQuotation:
		return joinNonEmpty("\n", richBlocksText(v.Blocks), richText(v.Credit)), true
	case *telego.RichBlockPullQuotation:
		return joinNonEmpty("\n", richText(v.Text), richText(v.Credit)), true
	case *telego.RichBlockDetails:
		return joinNonEmpty("\n", richText(v.Summary), richBlocksText(v.Blocks)), true
	case *telego.RichBlockList:
		return richListBlockText(v.Items), true
	default:
		return "", false
	}
}

func richStructuredBlockText(b telego.RichBlock) (string, bool) {
	switch v := b.(type) {
	case *telego.RichBlockTable:
		return richTableBlockText(v), true
	case *telego.RichBlockCollage:
		return joinNonEmpty("\n", richBlocksText(v.Blocks), richCaptionText(v.Caption)), true
	case *telego.RichBlockSlideshow:
		return joinNonEmpty("\n", richBlocksText(v.Blocks), richCaptionText(v.Caption)), true
	default:
		return "", false
	}
}

func richMediaBlockText(b telego.RichBlock) string {
	switch v := b.(type) {
	case *telego.RichBlockAnimation:
		return richCaptionText(v.Caption)
	case *telego.RichBlockAudio:
		return richCaptionText(v.Caption)
	case *telego.RichBlockDocument:
		return richCaptionText(v.Caption)
	case *telego.RichBlockPhoto:
		return richCaptionText(v.Caption)
	case *telego.RichBlockVideo:
		return richCaptionText(v.Caption)
	case *telego.RichBlockVoiceNote:
		return richCaptionText(v.Caption)
	case *telego.RichBlockMap:
		return richCaptionText(v.Caption)
	default:
		return ""
	}
}

func richListBlockText(items []telego.RichBlockListItem) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		if s := joinNonEmpty(" ", item.Label, richBlocksText(item.Blocks)); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func richTableBlockText(t *telego.RichBlockTable) string {
	rows := make([]string, 0, len(t.Cells))
	for _, row := range t.Cells {
		cells := make([]string, 0, len(row))
		for _, cell := range row {
			if s := richText(cell.Text); s != "" {
				cells = append(cells, s)
			}
		}
		if len(cells) > 0 {
			rows = append(rows, strings.Join(cells, " | "))
		}
	}
	return joinNonEmpty("\n", strings.Join(rows, "\n"), richText(t.Caption))
}

func richCaptionText(c *telego.RichBlockCaption) string {
	if c == nil {
		return ""
	}
	return joinNonEmpty("\n", richText(c.Text), richText(c.Credit))
}

func richTextsText(texts []telego.RichText, sep string) string {
	parts := make([]string, 0, len(texts))
	for _, t := range texts {
		if s := richText(t); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, sep)
}

func richText(rt telego.RichText) string {
	if rt == nil {
		return ""
	}
	if s, ok := richCoreText(rt); ok {
		return s
	}
	if s, ok := richFormatText(rt); ok {
		return s
	}
	if s, ok := richSpanText(rt); ok {
		return s
	}
	if s, ok := richEntityText(rt); ok {
		return s
	}
	return richLinkText(rt)
}

func richCoreText(rt telego.RichText) (string, bool) {
	switch v := rt.(type) {
	case *telego.RichTextPlain:
		if v == nil {
			return "", true
		}
		return string(*v), true
	case *telego.RichTextList:
		if v == nil {
			return "", true
		}
		return richTextsText(*v, ""), true
	case *telego.RichTextCustomEmoji:
		return v.AlternativeText, true
	case *telego.RichTextMathematicalExpression:
		return v.Expression, true
	case *telego.RichTextButton:
		return richText(v.Button.Text), true
	case *telego.RichTextAnchor:
		return "", true
	default:
		return "", false
	}
}

func richFormatText(rt telego.RichText) (string, bool) {
	switch v := rt.(type) {
	case *telego.RichTextBold:
		return richText(v.Text), true
	case *telego.RichTextItalic:
		return richText(v.Text), true
	case *telego.RichTextUnderline:
		return richText(v.Text), true
	case *telego.RichTextStrikethrough:
		return richText(v.Text), true
	case *telego.RichTextSpoiler:
		return richText(v.Text), true
	default:
		return "", false
	}
}

func richSpanText(rt telego.RichText) (string, bool) {
	switch v := rt.(type) {
	case *telego.RichTextSubscript:
		return richText(v.Text), true
	case *telego.RichTextSuperscript:
		return richText(v.Text), true
	case *telego.RichTextMarked:
		return richText(v.Text), true
	case *telego.RichTextCode:
		return richText(v.Text), true
	default:
		return "", false
	}
}

func richEntityText(rt telego.RichText) (string, bool) {
	switch v := rt.(type) {
	case *telego.RichTextDateTime:
		return richText(v.Text), true
	case *telego.RichTextTextMention:
		return richText(v.Text), true
	case *telego.RichTextEmailAddress:
		return richText(v.Text), true
	case *telego.RichTextPhoneNumber:
		return richText(v.Text), true
	case *telego.RichTextBankCardNumber:
		return richText(v.Text), true
	case *telego.RichTextTonAddress:
		return richText(v.Text), true
	case *telego.RichTextMention:
		return richText(v.Text), true
	default:
		return "", false
	}
}

func richLinkText(rt telego.RichText) string {
	switch v := rt.(type) {
	case *telego.RichTextURL:
		return richText(v.Text)
	case *telego.RichTextHashtag:
		return richText(v.Text)
	case *telego.RichTextCashtag:
		return richText(v.Text)
	case *telego.RichTextBotCommand:
		return richText(v.Text)
	case *telego.RichTextAnchorLink:
		return richText(v.Text)
	case *telego.RichTextReference:
		return richText(v.Text)
	case *telego.RichTextReferenceLink:
		return richText(v.Text)
	default:
		return ""
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	nonEmpty := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	return strings.Join(nonEmpty, sep)
}
