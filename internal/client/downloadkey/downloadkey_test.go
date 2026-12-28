package downloadkey

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	golib "qits.wohlben.eu/qits-integrations-golib/downloadkey"
)

// vectorKey is the test vector of qits-5197, the literal qits-integrations-golib asserts too.
const vectorKey = "qk1.Vkdap1RjR0w.EBESExQVFhcYGRobHB0eHwAAAAD0hlcA.rQxUIeKSfWHnV5EdOndl3tPK56c-JHTjosP6_OrKCJaWSN26bNCamJEr9E_nBGXgIj3Lhb7uLhW1Yzzpe8Z2Bw"

func withExpiry(first byte) string {
	payload := make([]byte, 24)
	payload[16] = first
	return vectorKey[:16] + base64.RawURLEncoding.EncodeToString(payload) + vectorKey[48:]
}

func keys() map[string]struct {
	key  string
	good bool
} {
	_, priv, _ := ed25519.GenerateKey(nil)
	type c = struct {
		key  string
		good bool
	}
	return map[string]c{
		"vector":                  {vectorKey, true},
		"issued":                  {golib.Issue(priv, golib.NewID(), time.Now().Add(time.Hour)), true},
		"expired":                 {golib.Issue(priv, golib.NewID(), time.Unix(0, 0)), true},
		"largest expiry":          {withExpiry(0x7f), true},
		"expiry past int64":       {withExpiry(0x80), false},
		"empty":                   {"", false},
		"prefix only":             {"qk1.", false},
		"short":                   {vectorKey[:134], false},
		"long":                    {vectorKey + "A", false},
		"other version":           {"qk2" + vectorKey[3:], false},
		"padding":                 {vectorKey[:134] + "=", false},
		"newline":                 {vectorKey[:20] + "\n" + vectorKey[21:], false},
		"carriage return":         {vectorKey[:20] + "\r" + vectorKey[21:], false},
		"four newlines":           {vectorKey[:20] + "\n\n\n\n" + vectorKey[24:], false},
		"plus":                    {vectorKey[:20] + "+" + vectorKey[21:], false},
		"slash":                   {vectorKey[:20] + "/" + vectorKey[21:], false},
		"not ASCII":               {vectorKey[:20] + "é" + vectorKey[22:], false},
		"dot moved":               {vectorKey[:14] + "." + vectorKey[14:15] + vectorKey[16:], false},
		"no dots":                 {strings.ReplaceAll(vectorKey, ".", "A"), false},
		"one dot more":            {vectorKey[:60] + "." + vectorKey[61:], false},
		"signature not canonical": {vectorKey[:134] + "x", false},
		"kid not canonical":       {vectorKey[:14] + "x" + vectorKey[15:], false},
	}
}

func TestWellFormedAgreesWithTheLibrary(t *testing.T) {
	for name, c := range keys() {
		_, err := golib.Parse(c.key)
		if got := WellFormed(c.key); got != c.good || got != (err == nil) {
			t.Errorf("%s: well-formed %v, want %v; the library says %v", name, got, c.good, err)
		}
	}
}

// Every byte value at one place of each part, and at the dots.
func TestWellFormedAgreesWithTheLibraryOnEveryByte(t *testing.T) {
	for _, at := range []int{0, 3, 4, 14, 15, 16, 37, 38, 47, 48, 49, 100, 134} {
		for b := range 256 {
			key := vectorKey[:at] + string([]byte{byte(b)}) + vectorKey[at+1:]
			_, err := golib.Parse(key)
			if got := WellFormed(key); got != (err == nil) {
				t.Errorf("byte %#x at %d: well-formed %v; the library says %v", b, at, got, err)
			}
		}
	}
}

func TestFromTokenAgreesWithTheLibrary(t *testing.T) {
	const prefix = "qits_onb_t_"
	tokens := map[string]struct {
		token string
		good  bool
	}{
		"key and secret":  {prefix + vectorKey + "~s3cr3t", true},
		"second tilde":    {prefix + vectorKey + "~s~t", true},
		"empty secret":    {prefix + vectorKey + "~", false},
		"no secret":       {prefix + vectorKey, false},
		"other prefix":    {"qits_onb_u_" + vectorKey + "~s", false},
		"no prefix":       {vectorKey + "~s", false},
		"prefix only":     {prefix, false},
		"no key":          {prefix + "~s", false},
		"old shape":       {prefix + strings.Repeat("A", 43), false},
		"something first": {prefix + "x" + vectorKey + "~s", false},
		"empty":           {"", false},
	}
	for name, c := range keys() {
		tokens["key: "+name] = struct {
			token string
			good  bool
		}{prefix + c.key + "~s", c.good}
	}
	for name, c := range tokens {
		key, ok := FromToken(c.token, prefix)
		wantKey, wantOK := golib.FromToken(c.token, prefix)
		if ok != c.good || ok != wantOK || key != wantKey {
			t.Errorf("%s: %q %v, want %v; the library says %q %v", name, key, ok, c.good, wantKey, wantOK)
		}
	}
}
