// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package reviewcomments preserves only the provider-neutral, redacted values
// needed to prepare review defect records.
package reviewcomments

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Comment retains the display identity, redacted message and ordering data.
type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"createdAt"`
}

// Profile is a transient provider author record. Never include it in a
// selection result or persisted record.
type Profile struct{ DisplayName, Email string }

var emailPattern = regexp.MustCompile(`(?i)[\p{L}\p{M}\p{N}._%+!#$&'*\/=?^` + "`" + `{|}~-]+@[\p{L}\p{M}\p{N}.-]+\.[\p{L}\p{M}\p{N}-]+`)

const emailPrefixPunctuation = "._*'`~"

// emailDelimiters may be part of an address, but far more often end what
// comes before one: an assignment, a URL query or path, a Markdown table.
const emailDelimiters = "=&?/#|{}!$^*'`"

// percentEscape is a URL-encoded delimiter before an address, such as %3D.
var percentEscape = regexp.MustCompile(`(?i)^%[0-9a-f]{2}$`)

var tagPattern = regexp.MustCompile(`^#[A-Za-z0-9_-]{1,64}$`)

// Redactor holds known author email suffixes only while reading a response.
type Redactor struct {
	emails  map[string]int // leading punctuation, by lowercase address without it
	lengths map[int]bool   // of the keys of emails
}

// NewRedactor indexes known addresses so provider author emails do not enter
// message text. Unrelated addresses that were part of the original discussion
// are retained.
func NewRedactor(profiles []Profile) Redactor {
	return Redactor{}.With(profiles)
}

// With is a Redactor that also knows the addresses of more profiles.
func (r Redactor) With(profiles []Profile) Redactor {
	r = Redactor{emails: maps.Clone(r.emails), lengths: maps.Clone(r.lengths)}
	if r.emails == nil {
		r = Redactor{emails: make(map[string]int), lengths: make(map[int]bool)}
	}
	for _, profile := range profiles {
		if email := strings.TrimSpace(profile.Email); email != "" {
			r.remember(email)
		}
		for _, email := range emailPattern.FindAllString(profile.DisplayName, -1) {
			r.remember(email)
		}
	}
	return r
}

// Leading emphasis and quotation delimiters may be absorbed from Markdown.
// Keep the shortest actual known suffix, preserving unrelated addresses.
func (r Redactor) remember(email string) {
	lower := strings.ToLower(email)
	key := strings.TrimLeft(lower, emailPrefixPunctuation)
	leading := len(lower) - len(key)
	if shortest, exists := r.emails[key]; !exists || leading < shortest {
		r.emails[key] = leading
		r.lengths[len(key)] = true
	}
}

// Name returns the provider's display name without email addresses, or the
// supplied provider-specific fallback when the name has no display text.
func (r Redactor) Name(displayName, fallback string) string {
	name := strings.Join(strings.Fields(emailPattern.ReplaceAllString(displayName, "")), " ")
	if name == "" {
		return fallback
	}
	return name
}

// Text redacts known author email addresses from a discussion message.
func (r Redactor) Text(message string) string {
	return emailPattern.ReplaceAllStringFunc(message, func(email string) string {
		if start := r.knownStart(email); start >= 0 {
			return email[:start] + "[email removed]"
		}
		return email
	})
}

// knownStart is the offset in a match where the known address it ends with
// starts, or -1. The longest suffix an address may start at wins, so one that
// really holds a delimiter is known by its full spelling.
//
// It walks the match once from its end, because a comment may hold a very long
// run of delimiters. A suffix is looked up only when a known address has its
// length, so the lookups cost no more than the known addresses do.
func (r Redactor) knownStart(email string) int {
	lower := strings.ToLower(email)
	at := strings.LastIndexByte(email, '@')
	known := -1
	// key and lowerKey are where the suffix starts without its leading
	// punctuation, in email and in lower. A character and its lower case can
	// differ in bytes, so neither offset stands for the other.
	key, position, lowerKey := len(email), len(lower), len(lower)
	for start := len(email); start > 0; {
		char, size := utf8.DecodeLastRuneInString(email[:start])
		start -= size
		position -= utf8.RuneLen(unicode.ToLower(char))
		if !strings.ContainsRune(emailPrefixPunctuation, char) {
			key, lowerKey = start, position
		}
		if start > at || !startsAddress(email, start) || !r.lengths[len(lower)-lowerKey] {
			continue
		}
		// The punctuation before the key is ASCII, one byte each.
		if leading, exists := r.emails[lower[lowerKey:]]; exists && key-leading >= start {
			known = key - leading
		}
	}
	return known
}

// startsAddress reports whether the address itself may start at an offset of
// a match: at the match's own start, or after a delimiter in the local part.
func startsAddress(email string, start int) bool {
	return start == 0 || strings.IndexByte(emailDelimiters, email[start-1]) >= 0 ||
		start >= 3 && percentEscape.MatchString(email[start-3:start])
}

// Tag compiles a literal, case-insensitive whole-tag selector. An empty tag
// selects #gantry. Prefixes and occurrences embedded in other words do not match.
func Tag(value string) (*regexp.Regexp, error) {
	if value == "" {
		value = "#gantry"
	}
	if !tagPattern.MatchString(value) {
		return nil, fmt.Errorf("invalid comment tag; choose a single #tag and retry")
	}
	return regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}_-])` + regexp.QuoteMeta(value) + `($|[^\p{L}\p{N}_-])`), nil
}

// Title returns the trimmed first nonblank line of a redacted comment.
func Title(text string) string {
	return strings.TrimSpace(strings.SplitN(strings.TrimSpace(text), "\n", 2)[0])
}

// Compare orders comments by creation instant and stable provider ID.
func Compare(left, right Comment) int {
	if order := left.CreatedAt.Compare(right.CreatedAt); order != 0 {
		return order
	}
	return strings.Compare(left.ID, right.ID)
}
