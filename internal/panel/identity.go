package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

var identitySpace = regexp.MustCompile(`\s+`)

// StableSourceID is independent of a playlist row ID and stream URL, so a
// refreshed URL updates the same destination channel. TVG IDs take priority;
// otherwise the normalized category/name pair is used.
func StableSourceID(s Stream) (string, error) {
	name := normalizeIdentity(s.Name)
	if name == "" { return "", errors.New("stream name is empty") }
	tvg := normalizeIdentity(s.TVGID)
	key := ""
	if tvg != "" {
		// A single EPG identifier is often shared by SD/HD or regional variants.
		// Include the normalized display name to keep those entries distinct.
		key = "tvg:" + tvg + ":name:" + name
	} else {
		category := normalizeIdentity(s.Category)
		if category == "" { return "", errors.New("stream category and TVG ID are empty") }
		key = "name:" + category + ":" + name
	}
	sum := sha256.Sum256([]byte(key))
	return "xcvo_" + hex.EncodeToString(sum[:16]), nil
}

func normalizeIdentity(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	var b strings.Builder
	for _, r := range v {
		if unicode.IsControl(r) { continue }
		if unicode.IsSpace(r) { b.WriteRune(' '); continue }
		b.WriteRune(r)
	}
	return identitySpace.ReplaceAllString(b.String(), " ")
}

// ValidateStableIDs detects collisions inside a publication batch instead
// of silently allowing two source channels to overwrite each other.
func ValidateStableIDs(streams []Stream) error {
	seen := make(map[string]int, len(streams))
	for i := range streams {
		id, err := StableSourceID(streams[i])
		if err != nil { return fmt.Errorf("stream %d: %w", i+1, err) }
		if previous, ok := seen[id]; ok {
			return fmt.Errorf("stable identity collision between items %d and %d (%s)", previous+1, i+1, id)
		}
		seen[id] = i
		streams[i].SourceID = id
	}
	return nil
}
