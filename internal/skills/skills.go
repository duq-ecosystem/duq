// Package skills is the port of declarative procedural skills in the Agent Skills format (SKILL.md + text
// references/, without executable scripts/) and their 4-method persistence boundary (A-3, A-4, A-6, A-17, A-19).
package skills

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Size and count bounds enforced by Prepare on every stored skill.
const (
	MaxNameLen        = 64
	MaxDescriptionLen = 1024
	MaxContentBytes   = 64 << 10
	MaxReferenceBytes = 64 << 10
	MaxTotalRefBytes  = 256 << 10
	MaxReferenceFiles = 32
)

var (
	// ErrNotFound is returned when a skill name does not exist in the store.
	ErrNotFound = errors.New("skill not found")
	// ErrInvalid is returned when a skill violates Agent Skills naming, frontmatter, size, or references/ rules.
	ErrInvalid = errors.New("invalid skill")
)

// Summary is the lightweight metadata entry of a stored skill returned by Store.List and skill_list.
type Summary struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	References  []string  `json:"references,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Skill is one declarative procedural skill in Agent Skills format.
type Skill struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Content     string            `json:"content"`
	References  map[string]string `json:"references,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

// Summary returns the lightweight listing metadata for s with sorted reference paths.
func (s Skill) Summary() Summary {
	var refs []string
	if len(s.References) > 0 {
		refs = make([]string, 0, len(s.References))
		for k := range s.References {
			refs = append(refs, k)
		}
		slices.Sort(refs)
	}
	return Summary{
		Name:        s.Name,
		Description: s.Description,
		References:  refs,
		CreatedAt:   s.CreatedAt,
		UpdatedAt:   s.UpdatedAt,
	}
}

// Store persists procedural skills (at most 5 methods per A-4).
type Store interface {
	Save(ctx context.Context, s Skill) (Skill, error)
	Get(ctx context.Context, name string) (Skill, error)
	List(ctx context.Context) ([]Summary, error)
	Delete(ctx context.Context, name string) (bool, error)
}

// Prepare validates and normalizes s according to Agent Skills rules.
func Prepare(s Skill, now time.Time) (Skill, error) {
	if err := checkText("name", s.Name); err != nil {
		return Skill{}, err
	}
	if err := checkText("description", s.Description); err != nil {
		return Skill{}, err
	}
	content := strings.ReplaceAll(strings.ReplaceAll(s.Content, "\r\n", "\n"), "\r", "\n")
	if err := checkText("content", content); err != nil {
		return Skill{}, err
	}

	fmName, fmDesc, body, err := splitFrontmatter(content)
	if err != nil {
		return Skill{}, err
	}
	name, desc, err := resolveIdentity(s.Name, s.Description, fmName, fmDesc)
	if err != nil {
		return Skill{}, err
	}

	trimmedBody := strings.TrimSpace(body)
	if trimmedBody == "" {
		return Skill{}, fmt.Errorf("%w: skill content body is required", ErrInvalid)
	}
	canonicalContent := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n%s", name, formatYAMLValue(desc), trimmedBody)
	if len(canonicalContent) > MaxContentBytes {
		return Skill{}, fmt.Errorf("%w: content exceeds %d bytes", ErrInvalid, MaxContentBytes)
	}

	refs, err := prepareReferences(s.References)
	if err != nil {
		return Skill{}, err
	}

	nowUTC := now.UTC()
	createdAt := nowUTC
	if !s.CreatedAt.IsZero() {
		createdAt = s.CreatedAt.UTC()
	}
	return Skill{
		Name:        name,
		Description: desc,
		Content:     canonicalContent,
		References:  refs,
		CreatedAt:   createdAt,
		UpdatedAt:   nowUTC,
	}, nil
}

// ResolveReference looks up a reference file inside s by canonical "references/<path>" or shorthand "<path>".
func ResolveReference(s Skill, file string) (path, content string, err error) {
	canon, err := canonicalReferencePath(file)
	if err != nil {
		return "", "", err
	}
	body, ok := s.References[canon]
	if !ok {
		return "", "", fmt.Errorf("%w: reference %q in skill %q", ErrNotFound, canon, s.Name)
	}
	return canon, body, nil
}

func checkText(field, v string) error {
	if !utf8.ValidString(v) {
		return fmt.Errorf("%w: %s must be valid UTF-8", ErrInvalid, field)
	}
	if strings.ContainsRune(v, 0) {
		return fmt.Errorf("%w: %s cannot contain NUL bytes", ErrInvalid, field)
	}
	return nil
}

func hasControlChar(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func splitFrontmatter(content string) (fmName, fmDesc, body string, err error) {
	firstLine, rest, hasNL := strings.Cut(content, "\n")
	if strings.TrimRight(firstLine, " \t") != "---" {
		return "", "", content, nil
	}
	if !hasNL {
		return "", "", "", fmt.Errorf("%w: unclosed YAML frontmatter", ErrInvalid)
	}

	lines := strings.Split(rest, "\n")
	closeIdx := -1
	for i, line := range lines {
		if strings.TrimRight(line, " \t") == "---" {
			closeIdx = i
			break
		}
	}
	if closeIdx < 0 {
		return "", "", "", fmt.Errorf("%w: unclosed YAML frontmatter", ErrInvalid)
	}

	for _, line := range lines[:closeIdx] {
		key, val, ok, err := parseFrontmatterLine(line)
		if err != nil {
			return "", "", "", err
		}
		if !ok {
			continue
		}
		switch key {
		case "name":
			fmName = val
		case "description":
			fmDesc = val
		}
	}
	return fmName, fmDesc, strings.Join(lines[closeIdx+1:], "\n"), nil
}

func parseFrontmatterLine(line string) (key, val string, ok bool, err error) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false, nil
	}
	if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
		return "", "", false, fmt.Errorf("%w: multiline YAML frontmatter values are not supported", ErrInvalid)
	}
	k, v, found := strings.Cut(line, ":")
	if !found {
		return "", "", false, nil
	}
	key = strings.TrimSpace(k)
	if key != "name" && key != "description" {
		return "", "", false, nil
	}
	val, err = parseYAMLScalar(strings.TrimSpace(v))
	if err != nil {
		return "", "", false, fmt.Errorf("%w: invalid %s in frontmatter: %w", ErrInvalid, key, err)
	}
	return key, val, true, nil
}

func parseYAMLScalar(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if v[0] == '|' || v[0] == '>' {
		return "", errors.New("block scalars are not supported")
	}
	if strings.HasPrefix(v, `"`) {
		unquoted, err := strconv.Unquote(v)
		if err != nil {
			return "", err
		}
		if err := checkText("frontmatter value", unquoted); err != nil {
			return "", err
		}
		return unquoted, nil
	}
	if strings.HasPrefix(v, "'") {
		return unquoteYAMLSingle(v)
	}
	return v, nil
}

func unquoteYAMLSingle(v string) (string, error) {
	if len(v) < 2 || !strings.HasSuffix(v, "'") {
		return "", errors.New("unclosed single-quoted scalar")
	}
	inner := v[1 : len(v)-1]
	var b strings.Builder
	for i := 0; i < len(inner); i++ {
		if inner[i] != '\'' {
			b.WriteByte(inner[i])
			continue
		}
		if i+1 >= len(inner) || inner[i+1] != '\'' {
			return "", errors.New("unescaped single quote in scalar")
		}
		b.WriteByte('\'')
		i++
	}
	return b.String(), nil
}

func resolveIdentity(rawName, rawDesc, fmName, fmDesc string) (name, desc string, err error) {
	name = strings.TrimSpace(rawName)
	if name == "" {
		name = fmName
	} else if fmName != "" && name != fmName {
		return "", "", fmt.Errorf("%w: name %q does not match frontmatter name %q", ErrInvalid, name, fmName)
	}
	if !isValidSlug(name) {
		return "", "", fmt.Errorf("%w: name %q must be 1..%d lowercase kebab-case bytes", ErrInvalid, name, MaxNameLen)
	}

	desc = normalizeSingleLine(rawDesc)
	if desc == "" {
		desc = normalizeSingleLine(fmDesc)
	}
	if hasControlChar(desc) {
		return "", "", fmt.Errorf("%w: description cannot contain control characters", ErrInvalid)
	}
	if desc == "" || len(desc) > MaxDescriptionLen {
		return "", "", fmt.Errorf("%w: description must be 1..%d bytes", ErrInvalid, MaxDescriptionLen)
	}
	return name, desc, nil
}

func isValidSlug(name string) bool {
	if name == "" || len(name) > MaxNameLen {
		return false
	}
	prevHyphen := true
	for i := range len(name) {
		b := name[i]
		if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
			prevHyphen = false
			continue
		}
		if b == '-' && !prevHyphen {
			prevHyphen = true
			continue
		}
		return false
	}
	return !prevHyphen
}

func normalizeSingleLine(v string) string {
	return strings.Join(strings.Fields(v), " ")
}

func formatYAMLValue(v string) string {
	if v == "" || strings.ContainsAny(v, ":#\"'\\[]{}&*!|>%@`") || strings.HasPrefix(v, "-") || strings.HasPrefix(v, "?") || strings.HasPrefix(v, ",") {
		return strconv.Quote(v)
	}
	return v
}

func prepareReferences(in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		var empty map[string]string
		return empty, nil
	}
	if len(in) > MaxReferenceFiles {
		return nil, fmt.Errorf("%w: references count %d exceeds %d", ErrInvalid, len(in), MaxReferenceFiles)
	}

	out := make(map[string]string, len(in))
	totalBytes := 0
	for _, rawPath := range slices.Sorted(maps.Keys(in)) {
		body := in[rawPath]
		if err := checkText("reference content", body); err != nil {
			return nil, err
		}
		canon, err := canonicalReferencePath(rawPath)
		if err != nil {
			return nil, err
		}
		if _, dup := out[canon]; dup {
			return nil, fmt.Errorf("%w: duplicate reference path %q", ErrInvalid, canon)
		}
		if len(body) > MaxReferenceBytes {
			return nil, fmt.Errorf("%w: reference %q exceeds %d bytes", ErrInvalid, canon, MaxReferenceBytes)
		}
		totalBytes += len(body)
		if totalBytes > MaxTotalRefBytes {
			return nil, fmt.Errorf("%w: total references size exceeds %d bytes", ErrInvalid, MaxTotalRefBytes)
		}
		out[canon] = body
	}
	return out, nil
}

func canonicalReferencePath(raw string) (string, error) {
	if err := checkText("reference path", raw); err != nil {
		return "", err
	}
	p := strings.TrimSpace(raw)
	if p == "" || hasControlChar(p) || strings.HasPrefix(p, "/") || strings.HasSuffix(p, "/") || strings.Contains(p, "\\") {
		return "", fmt.Errorf("%w: invalid reference path %q", ErrInvalid, raw)
	}
	segments := strings.Split(p, "/")
	if !validRefSegments(segments) {
		return "", fmt.Errorf("%w: invalid reference path %q", ErrInvalid, raw)
	}
	if slices.ContainsFunc(segments, func(seg string) bool { return strings.EqualFold(seg, "scripts") }) {
		return "", fmt.Errorf("%w: executable scripts/ are not supported in skills", ErrInvalid)
	}
	if len(segments) == 1 {
		if segments[0] == "references" {
			return "", fmt.Errorf("%w: invalid reference path %q", ErrInvalid, raw)
		}
		return "references/" + segments[0], nil
	}
	if segments[0] != "references" {
		return "", fmt.Errorf("%w: reference path %q must be under references/", ErrInvalid, raw)
	}
	return strings.Join(segments, "/"), nil
}

func validRefSegments(segments []string) bool {
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}
