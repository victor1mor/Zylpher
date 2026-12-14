package engine

import "encoding/binary"

const MaxStickerBytes = 100 << 10
const MaxAnimatedStickerBytes = 500 << 10

// StickerFormat checks the canvas and WebP framing without decoding pixels.
func StickerFormat(data []byte) (animated, valid bool) {
	if len(data) < 20 || string(data[:4]) != "RIFF" ||
		binary.LittleEndian.Uint32(data[4:8]) != uint32(len(data)-8) || string(data[8:12]) != "WEBP" {
		return false, false
	}
	animated = len(data) >= 30 && string(data[12:16]) == "VP8X" && data[20]&2 != 0
	found, animationHeader := false, false
	for chunks := data[12:]; len(chunks) > 0; {
		tag, body, rest := webPChunk(chunks)
		switch tag {
		case "":
			return animated, false
		case "VP8X":
			if len(body) != 10 || string(body[4:10]) != "\xff\x01\x00\xff\x01\x00" ||
				(body[0]&2 != 0 && len(chunks) != len(data)-12) {
				return animated, false
			}
		case "ANIM":
			if !animated || animationHeader || len(body) != 6 {
				return animated, false
			}
			animationHeader = true
		case "ANMF":
			if !animationHeader || !validStickerFrame(body) {
				return animated, false
			}
			found = true
		case "VP8 ", "VP8L":
			if animated || found || !validWebPBitstream(tag, body, 512, 512) {
				return animated, false
			}
			found = true
		}
		chunks = rest
	}
	return animated, found
}

func webPChunk(chunks []byte) (tag string, body, rest []byte) {
	if len(chunks) < 8 {
		return "", nil, nil
	}
	size := uint64(binary.LittleEndian.Uint32(chunks[4:8]))
	padded := size + (size & 1)
	if padded > uint64(len(chunks)-8) {
		return "", nil, nil
	}
	return string(chunks[:4]), chunks[8 : 8+size], chunks[8+padded:]
}

func validStickerFrame(body []byte) bool {
	if len(body) < 16 {
		return false
	}
	x := binary.LittleEndian.Uint32(body[0:4]) & 0xffffff
	y := binary.LittleEndian.Uint32(body[3:7]) & 0xffffff
	width := (binary.LittleEndian.Uint32(body[6:10]) & 0xffffff) + 1
	height := (binary.LittleEndian.Uint32(body[9:13]) & 0xffffff) + 1
	if 2*x+width > 512 || 2*y+height > 512 {
		return false
	}
	// ponytail: check frame boundaries and headers. WhatsApp decodes the compressed pixels.
	found := false
	for chunks := body[16:]; len(chunks) > 0; {
		tag, payload, rest := webPChunk(chunks)
		if tag == "" {
			return false
		}
		if tag == "VP8 " || tag == "VP8L" {
			if found || !validWebPBitstream(tag, payload, width, height) {
				return false
			}
			found = true
		}
		chunks = rest
	}
	return found
}

func validWebPBitstream(tag string, body []byte, width, height uint32) bool {
	if tag == "VP8 " {
		return len(body) >= 10 && body[0]&1 == 0 && string(body[3:6]) == "\x9d\x01\x2a" &&
			uint32(binary.LittleEndian.Uint16(body[6:8])&0x3fff) == width &&
			uint32(binary.LittleEndian.Uint16(body[8:10])&0x3fff) == height
	}
	if len(body) < 5 || body[0] != 0x2f {
		return false
	}
	header := binary.LittleEndian.Uint32(body[1:5])
	return (header&0x3fff)+1 == width && (header>>14&0x3fff)+1 == height && header>>29 == 0
}
