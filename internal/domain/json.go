package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"
)

type JSONProtection struct{ Once, Temporary bool }

// encoding/json normally merges duplicate keys. Reject ambiguity before
// checking phone ownership, protected content or media download origins.
func (p *JSONProtection) scan(d *json.Decoder, depth int) bool {
	token, err := d.Token()
	if err != nil || depth > 64 {
		return false
	}
	if token != json.Delim('{') && token != json.Delim('[') {
		return true
	}
	var seen map[string]bool
	if token == json.Delim('{') {
		seen = make(map[string]bool)
	}
	for d.More() {
		if seen != nil {
			key, err := d.Token()
			name, ok := key.(string)
			name = strings.ToLower(name)
			if err != nil || !ok || seen[name] {
				return false
			}
			seen[name] = true
			switch strings.ReplaceAll(name, "_", "") {
			case "viewonce", "isviewonce", "viewoncev2", "protected", "isprotected":
				p.Once = true
			case "ephemeral", "isephemeral", "ephemeralexpiration", "disappearing", "isdisappearing", "expiration", "expiresat", "ttl":
				p.Temporary = true
			}
		}
		if !p.scan(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func InspectJSON(raw []byte) (JSONProtection, bool) {
	var p JSONProtection
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	ok := utf8.Valid(raw) && p.scan(d, 0)
	if _, err := d.Token(); err != io.EOF {
		ok = false
	}
	return p, ok
}
