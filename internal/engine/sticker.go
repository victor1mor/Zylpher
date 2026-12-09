package engine

import "encoding/binary"

const MaxStickerBytes = 100 << 10

// ValidStaticSticker checks the WebP framing and dimensions without decoding pixels.
func ValidStaticSticker(data []byte) bool {
	if len(data) < 20 || len(data) > MaxStickerBytes || string(data[:4]) != "RIFF" ||
		binary.LittleEndian.Uint32(data[4:8]) != uint32(len(data)-8) || string(data[8:12]) != "WEBP" {
		return false
	}
	found := false
	for chunks := data[12:]; len(chunks) > 0; {
		if len(chunks) < 8 {
			return false
		}
		size := binary.LittleEndian.Uint32(chunks[4:8])
		if uint64(size)+uint64(size&1) > uint64(len(chunks)-8) {
			return false
		}
		body := chunks[8 : 8+size]
		switch string(chunks[:4]) {
		case "ANIM", "ANMF":
			return false
		case "VP8X":
			if len(body) != 10 || body[0]&2 != 0 || string(body[4:10]) != "\xff\x01\x00\xff\x01\x00" {
				return false
			}
		case "VP8 ":
			if found || len(body) < 10 || body[0]&1 != 0 || string(body[3:6]) != "\x9d\x01\x2a" ||
				binary.LittleEndian.Uint16(body[6:8])&0x3fff != 512 || binary.LittleEndian.Uint16(body[8:10])&0x3fff != 512 {
				return false
			}
			found = true
		case "VP8L":
			if found || len(body) < 5 || body[0] != 0x2f {
				return false
			}
			header := binary.LittleEndian.Uint32(body[1:5])
			if header&0x3fff != 511 || header>>14&0x3fff != 511 || header>>29 != 0 {
				return false
			}
			found = true
		}
		chunks = chunks[8+size+(size&1):]
	}
	return found
}
