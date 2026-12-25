package manager

import (
	"fmt"
	"strings"

	"github.com/duq-ecosystem/duq/internal/nodes"
)

func cyrillicTranslit(r rune) (string, bool) {
	cyrillic := map[rune]string{
		'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d",
		'е': "e", 'ё': "e", 'э': "e", 'ж': "zh", 'з': "z",
		'и': "i", 'й': "y", 'ы': "y", 'к': "k", 'л': "l",
		'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r",
		'с': "s", 'т': "t", 'у': "u", 'ф': "f", 'х': "kh",
		'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
		'ъ': "", 'ь': "", 'ю': "yu", 'я': "ya",
	}
	rep, ok := cyrillic[r]
	return rep, ok
}

func slugFromTitle(title string) string {
	var b strings.Builder
	prevDash := true
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		if rep, ok := cyrillicTranslit(r); ok {
			b.WriteString(rep)
			prevDash = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 48 {
		slug = strings.Trim(slug[:48], "-")
	}
	if slug == "" {
		return "node"
	}
	return slug
}

func deriveUniqueSlug(title string, used map[string]bool) (nodes.Name, error) {
	base := slugFromTitle(title)
	if !used[base] {
		return nodes.ParseName(base)
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !used[candidate] {
			return nodes.ParseName(candidate)
		}
	}
}
