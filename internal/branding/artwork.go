package branding

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"hash/crc32"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
)

// Match Pocket ID's application asset limit. The dashboard submits three
// base64 images in one JSON document, plus text and a revision.
const MaxImage = 10 << 20
const MaxRequest = 3*((MaxImage+2)/3*4) + (64 << 10)

const svg = "image/svg+xml"

// ImageType identifies artwork from its bytes, never a filename or upstream
// Content-Type. The expensive checks run once on import, not per guest.
func ImageType(b []byte) string {
	if len(b) < 8 || len(b) > MaxImage {
		return ""
	}
	switch typ := http.DetectContentType(b); typ {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return typ
	case "image/x-icon":
		if b[2] == 1 {
			return typ
		}
	}
	if string(b[4:8]) == "ftyp" && len(b) >= 16 {
		end := int(binary.BigEndian.Uint32(b))
		if end < 16 || end > len(b) || end%4 != 0 {
			return ""
		}
		for i := 8; i < end; i += 4 {
			if i == 12 {
				continue
			}
			switch string(b[i : i+4]) {
			case "avif", "avis":
				return "image/avif"
			case "heic", "heix", "hevc", "hevx":
				return "image/heic"
			}
		}
	}
	// Only validated XML can reach the asset handler.
	if bytes.HasPrefix(bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))), []byte("<")) {
		return svg
	}
	return ""
}

// Inspect containers without expanding pixels on the server. A compressed
// small file can describe a bitmap much larger than the container's RAM.
func artwork(b []byte) ([]byte, error) {
	switch ImageType(b) {
	case "image/png":
		if _, err := png.DecodeConfig(bytes.NewReader(b)); err == nil {
			return cleanPNG(b)
		}
	case "image/jpeg":
		if _, err := jpeg.DecodeConfig(bytes.NewReader(b)); err == nil {
			return cleanJPEG(b)
		}
	case "image/gif":
		if _, err := gif.DecodeConfig(bytes.NewReader(b)); err == nil && b[len(b)-1] == 0x3b {
			return b, nil
		}
	case "image/webp":
		if len(b) >= 20 && int(binary.LittleEndian.Uint32(b[4:8]))+8 == len(b) {
			switch string(b[12:16]) {
			case "VP8 ", "VP8L", "VP8X":
				return b, nil
			}
		}
	case "image/x-icon":
		if len(b) >= 22 && binary.LittleEndian.Uint16(b[4:]) > 0 {
			n := binary.LittleEndian.Uint32(b[14:])
			off := binary.LittleEndian.Uint32(b[18:])
			if n > 0 && off >= 22 && uint64(n)+uint64(off) <= uint64(len(b)) {
				return b, nil
			}
		}
	case "image/avif", "image/heic":
		if int(binary.BigEndian.Uint32(b)) <= len(b)-8 {
			return b, nil
		}
	case svg:
		if validSVG(b) {
			return b, nil
		}
	}
	return nil, Invalid
}

// XML validation is not a script sanitizer. Serve SVGs only with a sandbox
// policy, including when opened directly as a document.
func validSVG(b []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))))
	root, depth := false, 0
	for {
		tok, err := d.Token()
		if err != nil {
			return err == io.EOF && root && depth == 0
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				if root || v.Name.Local != "svg" || v.Name.Space != "http://www.w3.org/2000/svg" {
					return false
				}
				root = true
			}
			depth++
			if depth > 256 {
				return false
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 {
				return false
			}
		case xml.ProcInst:
			if v.Target != "xml" {
				return false
			}
		}
	}
}

// Drop textual and camera metadata without losing animation or transparency.
// Compact into a new slice only when a chunk must be removed.
func cleanPNG(b []byte) ([]byte, error) {
	var out []byte
	start := 0
	data := false
	for i := 8; i <= len(b)-12; {
		n := int(binary.BigEndian.Uint32(b[i:]))
		if n < 0 || n > len(b)-i-12 {
			return nil, Invalid
		}
		end := i + 12 + n
		if crc32.ChecksumIEEE(b[i+4:end-4]) != binary.BigEndian.Uint32(b[end-4:]) {
			return nil, Invalid
		}
		switch string(b[i+4 : i+8]) {
		case "IDAT":
			data = true
		case "tEXt", "zTXt", "iTXt", "eXIf", "tIME":
			out = append(out, b[start:i]...)
			start = end
		case "IEND":
			if !data || n != 0 {
				return nil, Invalid
			}
			if start == 0 {
				return b[:end], nil
			}
			return append(out, b[start:end]...), nil
		}
		i = end
	}
	return nil, Invalid
}

// Read only the orientation SHORT from the primary TIFF directory. Ignore
// malformed metadata and never follow thumbnail, GPS or other subdirectories.
func jpegOrientation(payload []byte) byte {
	if len(payload) < 6+8 || string(payload[:6]) != "Exif\x00\x00" {
		return 0
	}
	tiff := payload[6:]
	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 0
	}
	offset := int(order.Uint32(tiff[4:]))
	if offset < 8 || offset > len(tiff)-2 {
		return 0
	}
	count := int(order.Uint16(tiff[offset:]))
	entries := tiff[offset+2:]
	// Each entry occupies 12 bytes, followed by one 4-byte next-IFD pointer.
	if 12*count+4 > len(entries) {
		return 0
	}
	for i := 0; i < 12*count; i += 12 {
		entry := entries[i : i+12]
		if order.Uint16(entry) == 0x0112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			if n := order.Uint16(entry[8:]); n >= 1 && n <= 8 {
				return byte(n)
			}
		}
	}
	return 0
}

// Keep the compressed scans and color profile. Replace EXIF with at most
// one orientation tag and discard XMP, IPTC, comments and trailing data.
func cleanJPEG(b []byte) ([]byte, error) {
	var out []byte
	var orientation byte
	start := 0
	scan := false
	for i := 2; i < len(b)-1; {
		if b[i] != 0xff {
			if !scan {
				return nil, Invalid
			}
			i++
			continue
		}
		marker := b[i+1]
		switch {
		case marker == 0xff:
			i++
			continue
		case marker == 0 || marker >= 0xd0 && marker <= 0xd7 || marker == 1:
			i += 2
			continue
		case marker == 0xd9:
			if !scan {
				return nil, Invalid
			}
			if start == 0 {
				return b[:i+2], nil
			}
			return append(out, b[start:i+2]...), nil
		}
		if i+4 > len(b) {
			return nil, Invalid
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		end := i + 2 + n
		if n < 2 || end > len(b) {
			return nil, Invalid
		}
		switch marker {
		case 0xda:
			scan = true
		case 0xe1, 0xed, 0xfe:
			out = append(out, b[start:i]...)
			if marker == 0xe1 && !scan && orientation == 0 {
				orientation = jpegOrientation(b[i+4 : end])
				if orientation > 1 {
					// Rebuild the minimum APP1 segment from constants. This is
					// never larger than the original correctly sized directory.
					out = append(out,
						0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0,
						'M', 'M', 0, 42, 0, 0, 0, 8,
						0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, orientation, 0, 0,
						0, 0, 0, 0)
				}
			}
			start = end
		}
		i = end
	}
	return nil, Invalid
}
