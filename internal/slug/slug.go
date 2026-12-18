package slug

import (
	"crypto/rand"
	"embed"
	"encoding/binary"
	"encoding/json"
	"strings"
)

//go:embed slug_dict.json
var dictFS embed.FS

var dict struct {
	Adjectives []string `json:"adjectives"`
	Nouns      []string `json:"nouns"`
	Concepts   []string `json:"concepts"`
}

func init() {
	b, err := dictFS.ReadFile("slug_dict.json")
	if err != nil {
		panic("slug: embedded dictionary missing: " + err.Error())
	}
	if err := json.Unmarshal(b, &dict); err != nil {
		panic("slug: bad dictionary: " + err.Error())
	}
}

func pick(words []string) string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	n := binary.LittleEndian.Uint64(buf[:])
	return words[n%uint64(len(words))]
}

// Generate returns an organic three-word slug like "amber-cove-whisper".
func Generate() string {
	return strings.Join([]string{
		pick(dict.Adjectives),
		pick(dict.Nouns),
		pick(dict.Concepts),
	}, "-")
}

// GenerateN returns n unique candidate slugs for collision retry.
func GenerateN(n int) []string {
	seen := make(map[string]struct{}, n)
	out := make([]string, 0, n)
	for len(out) < n {
		s := Generate()
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// GenerateShort returns a 6-character alphanumeric slug like "a7Bx3Q".
func GenerateShort() string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	var buf [6]byte
	var entropy [6]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	for i := range buf {
		buf[i] = charset[entropy[i]%byte(len(charset))]
	}
	return string(buf[:])
}

// GenerateShortN returns n unique short alphanumeric slugs.
func GenerateShortN(n int) []string {
	seen := make(map[string]struct{}, n)
	out := make([]string, 0, n)
	for len(out) < n {
		s := GenerateShort()
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// GenerateNano returns an 8-character URL-safe slug like "V1StGXR8".
func GenerateNano() string {
	const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"
	var buf [8]byte
	var entropy [8]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		panic("crypto/rand unavailable: " + err.Error())
	}
	for i := range buf {
		buf[i] = charset[entropy[i]%byte(len(charset))]
	}
	return string(buf[:])
}

// GenerateNanoN returns n unique nanoid-style slugs.
func GenerateNanoN(n int) []string {
	seen := make(map[string]struct{}, n)
	out := make([]string, 0, n)
	for len(out) < n {
		s := GenerateNano()
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// Space returns the total number of possible slugs.
func Space() int {
	return len(dict.Adjectives) * len(dict.Nouns) * len(dict.Concepts)
}
