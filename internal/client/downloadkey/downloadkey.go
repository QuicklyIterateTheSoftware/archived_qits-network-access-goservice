// Package downloadkey reads a download key (qits-5197) for qits-node-tunnel: whether a key has the
// format's shape, and the key inside an onboarding token. The entry checks the rest.
//
// The format belongs to qits-integrations-golib/downloadkey. This is a copy of its reading half,
// not an import: Go writes the version of every module a binary uses into the binary, so with the
// import each release of that library made a "new" qits-node-tunnel, and every node restarted its
// tunnel for it (qits-5593). The test compares the two.
package downloadkey

import (
	"encoding/base64"
	"strings"
)

const prefix = "qk1."

// The lengths of a key's parts, in characters.
const (
	kidLen     = 11
	payloadLen = 32
	sigLen     = 86
)

var b64 = base64.RawURLEncoding.Strict()

// WellFormed reports whether key has a download key's shape: three parts of canonical unpadded
// base64url, each of its length, and an expiry that fits an int64. It checks no signature and no
// expiry against the clock.
func WellFormed(key string) bool {
	rest, found := strings.CutPrefix(key, prefix)
	if !found {
		return false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 || len(parts[0]) != kidLen || len(parts[1]) != payloadLen || len(parts[2]) != sigLen {
		return false
	}
	for _, part := range parts {
		// The decoder alone would skip a newline.
		if strings.ContainsAny(part, "\r\n") {
			return false
		}
		if _, err := b64.DecodeString(part); err != nil {
			return false
		}
	}
	// The payload is the key id (16 bytes), then the expiry (uint64, big endian).
	payload, _ := b64.DecodeString(parts[1])
	return payload[16] < 0x80
}

// FromToken reads the key out of a token <prefix><key>~<secret>. ok is false when the token does
// not start with prefix, has no '~', has an empty secret, or holds no well-formed key.
func FromToken(token, prefix string) (key string, ok bool) {
	rest, found := strings.CutPrefix(token, prefix)
	if !found {
		return "", false
	}
	key, secret, found := strings.Cut(rest, "~")
	if !found || secret == "" || !WellFormed(key) {
		return "", false
	}
	return key, true
}
