package evaluator

import (
	"encoding/binary"
	"fmt"
	"github.com/tang30000/gophp/pkg/object"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// ============================================================================
// exif_imagetype() - Determine the type of an image by reading magic bytes
// PHP returns IMAGETYPE_* constant or false
// ============================================================================

// Image type constants matching PHP
const (
	IMAGETYPE_GIF     = 1
	IMAGETYPE_JPEG    = 2
	IMAGETYPE_PNG     = 3
	IMAGETYPE_SWF     = 4
	IMAGETYPE_PSD     = 5
	IMAGETYPE_BMP     = 6
	IMAGETYPE_TIFF_II = 7 // Intel byte order
	IMAGETYPE_TIFF_MM = 8 // Motorola byte order
	IMAGETYPE_JPC     = 9
	IMAGETYPE_JP2     = 10
	IMAGETYPE_JPX     = 11
	IMAGETYPE_JB2     = 12
	IMAGETYPE_SWC     = 13
	IMAGETYPE_IFF     = 14
	IMAGETYPE_WBMP    = 15
	IMAGETYPE_XBM     = 16
	IMAGETYPE_ICO     = 17
	IMAGETYPE_WEBP    = 18
)

func exifImageType(filename string) int {
	f, err := os.Open(filename)
	if err != nil {
		return 0
	}
	defer f.Close()

	buf := make([]byte, 12)
	n, err := f.Read(buf)
	if err != nil || n < 4 {
		return 0
	}

	// JPEG: FF D8 FF
	if buf[0] == 0xFF && buf[1] == 0xD8 && buf[2] == 0xFF {
		return IMAGETYPE_JPEG
	}
	// PNG: 89 50 4E 47 0D 0A 1A 0A
	if buf[0] == 0x89 && buf[1] == 0x50 && buf[2] == 0x4E && buf[3] == 0x47 {
		return IMAGETYPE_PNG
	}
	// GIF: GIF87a or GIF89a
	if buf[0] == 'G' && buf[1] == 'I' && buf[2] == 'F' && buf[3] == '8' {
		return IMAGETYPE_GIF
	}
	// BMP: BM
	if buf[0] == 'B' && buf[1] == 'M' {
		return IMAGETYPE_BMP
	}
	// TIFF: II (Intel) or MM (Motorola)
	if buf[0] == 'I' && buf[1] == 'I' && buf[2] == 0x2A && buf[3] == 0x00 {
		return IMAGETYPE_TIFF_II
	}
	if buf[0] == 'M' && buf[1] == 'M' && buf[2] == 0x00 && buf[3] == 0x2A {
		return IMAGETYPE_TIFF_MM
	}
	// WebP: RIFF....WEBP
	if n >= 12 && buf[0] == 'R' && buf[1] == 'I' && buf[2] == 'F' && buf[3] == 'F' &&
		buf[8] == 'W' && buf[9] == 'E' && buf[10] == 'B' && buf[11] == 'P' {
		return IMAGETYPE_WEBP
	}
	// PSD: 8BPS
	if buf[0] == '8' && buf[1] == 'B' && buf[2] == 'P' && buf[3] == 'S' {
		return IMAGETYPE_PSD
	}
	// ICO: 00 00 01 00
	if buf[0] == 0x00 && buf[1] == 0x00 && buf[2] == 0x01 && buf[3] == 0x00 {
		return IMAGETYPE_ICO
	}
	return 0
}

// ============================================================================
// exif_tagname() - Get the header name for an EXIF tag index
// ============================================================================

var exifTagNames = map[int]string{
	// IFD0 / IFD1 tags
	0x010E: "ImageDescription",
	0x010F: "Make",
	0x0110: "Model",
	0x0112: "Orientation",
	0x011A: "XResolution",
	0x011B: "YResolution",
	0x0128: "ResolutionUnit",
	0x0131: "Software",
	0x0132: "DateTime",
	0x013B: "Artist",
	0x013E: "WhitePoint",
	0x013F: "PrimaryChromaticities",
	0x0211: "YCbCrCoefficients",
	0x0213: "YCbCrPositioning",
	0x0214: "ReferenceBlackWhite",
	0x8298: "Copyright",
	0x8769: "ExifIFDPointer",
	0x8825: "GPSInfoIFDPointer",

	// EXIF IFD tags
	0x829A: "ExposureTime",
	0x829D: "FNumber",
	0x8822: "ExposureProgram",
	0x8824: "SpectralSensitivity",
	0x8827: "ISOSpeedRatings",
	0x8828: "OECF",
	0x9000: "ExifVersion",
	0x9003: "DateTimeOriginal",
	0x9004: "DateTimeDigitized",
	0x9101: "ComponentsConfiguration",
	0x9102: "CompressedBitsPerPixel",
	0x9201: "ShutterSpeedValue",
	0x9202: "ApertureValue",
	0x9203: "BrightnessValue",
	0x9204: "ExposureBiasValue",
	0x9205: "MaxApertureValue",
	0x9206: "SubjectDistance",
	0x9207: "MeteringMode",
	0x9208: "LightSource",
	0x9209: "Flash",
	0x920A: "FocalLength",
	0x927C: "MakerNote",
	0x9286: "UserComment",
	0x9290: "SubSecTime",
	0x9291: "SubSecTimeOriginal",
	0x9292: "SubSecTimeDigitized",
	0xA000: "FlashpixVersion",
	0xA001: "ColorSpace",
	0xA002: "ExifImageWidth",
	0xA003: "ExifImageLength",
	0xA004: "RelatedSoundFile",
	0xA005: "InteroperabilityIFDPointer",
	0xA20B: "FlashEnergy",
	0xA20C: "SpatialFrequencyResponse",
	0xA20E: "FocalPlaneXResolution",
	0xA20F: "FocalPlaneYResolution",
	0xA210: "FocalPlaneResolutionUnit",
	0xA214: "SubjectLocation",
	0xA215: "ExposureIndex",
	0xA217: "SensingMethod",
	0xA300: "FileSource",
	0xA301: "SceneType",
	0xA302: "CFAPattern",
	0xA401: "CustomRendered",
	0xA402: "ExposureMode",
	0xA403: "WhiteBalance",
	0xA404: "DigitalZoomRatio",
	0xA405: "FocalLengthIn35mmFilm",
	0xA406: "SceneCaptureType",
	0xA407: "GainControl",
	0xA408: "Contrast",
	0xA409: "Saturation",
	0xA40A: "Sharpness",
	0xA40B: "DeviceSettingDescription",
	0xA40C: "SubjectDistanceRange",
	0xA420: "ImageUniqueID",
	0xA431: "BodySerialNumber",
	0xA432: "LensSpecification",
	0xA433: "LensMake",
	0xA434: "LensModel",
	0xA435: "LensSerialNumber",

	// GPS tags
	0x0000: "GPSVersionID",
	0x0001: "GPSLatitudeRef",
	0x0002: "GPSLatitude",
	0x0003: "GPSLongitudeRef",
	0x0004: "GPSLongitude",
	0x0005: "GPSAltitudeRef",
	0x0006: "GPSAltitude",
	0x0007: "GPSTimeStamp",
	0x0008: "GPSSatellites",
	0x0009: "GPSStatus",
	0x000A: "GPSMeasureMode",
	0x000B: "GPSDOP",
	0x000C: "GPSSpeedRef",
	0x000D: "GPSSpeed",
	0x000E: "GPSTrackRef",
	0x000F: "GPSTrack",
	0x0010: "GPSImgDirectionRef",
	0x0011: "GPSImgDirection",
	0x0012: "GPSMapDatum",
	0x0013: "GPSDestLatitudeRef",
	0x0014: "GPSDestLatitude",
	0x0015: "GPSDestLongitudeRef",
	0x0016: "GPSDestLongitude",
	0x0017: "GPSDestBearingRef",
	0x0018: "GPSDestBearing",
	0x0019: "GPSDestDistanceRef",
	0x001A: "GPSDestDistance",
	0x001B: "GPSProcessingMethod",
	0x001C: "GPSAreaInformation",
	0x001D: "GPSDateStamp",
	0x001E: "GPSDifferential",

	// Thumbnail tags
	0x0100: "ImageWidth",
	0x0101: "ImageLength",
	0x0102: "BitsPerSample",
	0x0103: "Compression",
	0x0106: "PhotometricInterpretation",
	0x0111: "StripOffsets",
	0x0115: "SamplesPerPixel",
	0x0116: "RowsPerStrip",
	0x0117: "StripByteCounts",
	0x0201: "JPEGInterchangeFormat",
	0x0202: "JPEGInterchangeFormatLength",
}

// ============================================================================
// EXIF parser - reads EXIF data from JPEG files
// ============================================================================

type exifParser struct {
	data      []byte
	byteOrder binary.ByteOrder
	tiffBase  int // offset of TIFF header within data
}

func newExifParser(data []byte) *exifParser {
	return &exifParser{data: data}
}

func (p *exifParser) parse() map[string]interface{} {
	result := make(map[string]interface{})

	if len(p.data) < 14 {
		return result
	}

	// Check EXIF header: Exif\0\0
	if string(p.data[0:4]) != "Exif" || p.data[4] != 0 || p.data[5] != 0 {
		return result
	}

	p.tiffBase = 6

	// Determine byte order
	if p.data[6] == 'I' && p.data[7] == 'I' {
		p.byteOrder = binary.LittleEndian
		result["COMPUTED.ByteOrderMotorola"] = 0
	} else if p.data[6] == 'M' && p.data[7] == 'M' {
		p.byteOrder = binary.BigEndian
		result["COMPUTED.ByteOrderMotorola"] = 1
	} else {
		return result
	}

	// Check TIFF magic number
	magic := p.readUint16(8)
	if magic != 0x002A {
		return result
	}

	// Read IFD0 offset
	ifd0Offset := int(p.readUint32(10))
	if ifd0Offset == 0 {
		return result
	}

	// Parse IFD0
	sections := []string{}
	exifIFDOffset := 0
	gpsIFDOffset := 0

	ifd0Tags := p.parseIFD(p.tiffBase + ifd0Offset)
	if len(ifd0Tags) > 0 {
		sections = append(sections, "IFD0")
		for tag, val := range ifd0Tags {
			name, ok := exifTagNames[tag]
			if !ok {
				name = fmt.Sprintf("UndefinedTag:0x%04X", tag)
			}
			if tag == 0x8769 { // ExifIFDPointer
				if offset, ok := val.(uint32); ok {
					exifIFDOffset = int(offset)
				}
			} else if tag == 0x8825 { // GPSInfoIFDPointer
				if offset, ok := val.(uint32); ok {
					gpsIFDOffset = int(offset)
				}
			} else {
				result[name] = val
			}
		}
	}

	// Parse EXIF IFD
	if exifIFDOffset > 0 {
		exifTags := p.parseIFD(p.tiffBase + exifIFDOffset)
		if len(exifTags) > 0 {
			sections = append(sections, "EXIF")
			for tag, val := range exifTags {
				name, ok := exifTagNames[tag]
				if !ok {
					name = fmt.Sprintf("UndefinedTag:0x%04X", tag)
				}
				result[name] = val
			}
		}
	}

	// Parse GPS IFD
	if gpsIFDOffset > 0 {
		gpsTags := p.parseIFD(p.tiffBase + gpsIFDOffset)
		if len(gpsTags) > 0 {
			sections = append(sections, "GPS")
			for tag, val := range gpsTags {
				// GPS tags use different name mapping
				gpsName := ""
				switch tag {
				case 0x0000:
					gpsName = "GPSVersionID"
				case 0x0001:
					gpsName = "GPSLatitudeRef"
				case 0x0002:
					gpsName = "GPSLatitude"
				case 0x0003:
					gpsName = "GPSLongitudeRef"
				case 0x0004:
					gpsName = "GPSLongitude"
				case 0x0005:
					gpsName = "GPSAltitudeRef"
				case 0x0006:
					gpsName = "GPSAltitude"
				case 0x0007:
					gpsName = "GPSTimeStamp"
				case 0x001D:
					gpsName = "GPSDateStamp"
				default:
					gpsName = fmt.Sprintf("GPSTag:0x%04X", tag)
				}
				result[gpsName] = val
			}
		}
	}

	// Parse IFD1 (thumbnail)
	if ifd0Offset > 0 {
		numEntries := int(p.readUint16(p.tiffBase + ifd0Offset))
		nextIFDOffset := p.tiffBase + ifd0Offset + 2 + numEntries*12
		if nextIFDOffset+4 <= len(p.data) {
			ifd1Off := int(p.readUint32(nextIFDOffset))
			if ifd1Off > 0 && p.tiffBase+ifd1Off < len(p.data) {
				ifd1Tags := p.parseIFD(p.tiffBase + ifd1Off)
				if len(ifd1Tags) > 0 {
					sections = append(sections, "THUMBNAIL")
					thumbOffset := 0
					thumbLength := 0
					for tag, val := range ifd1Tags {
						if tag == 0x0201 { // JPEGInterchangeFormat
							if v, ok := val.(uint32); ok {
								thumbOffset = int(v)
							}
						} else if tag == 0x0202 { // JPEGInterchangeFormatLength
							if v, ok := val.(uint32); ok {
								thumbLength = int(v)
							}
						}
					}
					if thumbOffset > 0 && thumbLength > 0 {
						result["THUMBNAIL.JPEGInterchangeFormat"] = thumbOffset
						result["THUMBNAIL.JPEGInterchangeFormatLength"] = thumbLength
					}
				}
			}
		}
	}

	result["SectionsFound"] = strings.Join(sections, ", ")
	return result
}

func (p *exifParser) parseIFD(offset int) map[int]interface{} {
	tags := make(map[int]interface{})

	if offset+2 > len(p.data) {
		return tags
	}

	numEntries := int(p.readUint16(offset))
	if numEntries > 200 { // sanity check
		return tags
	}

	for i := 0; i < numEntries; i++ {
		entryOffset := offset + 2 + i*12
		if entryOffset+12 > len(p.data) {
			break
		}

		tag := int(p.readUint16(entryOffset))
		dataType := p.readUint16(entryOffset + 2)
		count := int(p.readUint32(entryOffset + 4))
		valueOffset := entryOffset + 8

		// Calculate total data size
		typeSize := exifTypeSize(dataType)
		totalSize := count * typeSize

		// If data doesn't fit in 4 bytes, it's an offset
		if totalSize > 4 {
			off := int(p.readUint32(valueOffset))
			valueOffset = p.tiffBase + off
		}

		if valueOffset < 0 || valueOffset >= len(p.data) {
			continue
		}

		val := p.readTagValue(dataType, count, valueOffset)
		if val != nil {
			tags[tag] = val
		}
	}

	return tags
}

func (p *exifParser) readTagValue(dataType uint16, count int, offset int) interface{} {
	switch dataType {
	case 1: // BYTE
		if count == 1 {
			if offset < len(p.data) {
				return int(p.data[offset])
			}
		} else {
			if offset+count <= len(p.data) {
				result := make([]int, count)
				for i := 0; i < count; i++ {
					result[i] = int(p.data[offset+i])
				}
				return result
			}
		}
	case 2: // ASCII
		end := offset + count
		if end > len(p.data) {
			end = len(p.data)
		}
		s := string(p.data[offset:end])
		// Trim null terminator
		if len(s) > 0 && s[len(s)-1] == 0 {
			s = s[:len(s)-1]
		}
		return strings.TrimSpace(s)
	case 3: // SHORT
		if count == 1 {
			return int(p.readUint16(offset))
		}
		result := make([]int, count)
		for i := 0; i < count; i++ {
			if offset+i*2+2 <= len(p.data) {
				result[i] = int(p.readUint16(offset + i*2))
			}
		}
		return result
	case 4: // LONG
		if count == 1 {
			return p.readUint32(offset)
		}
		result := make([]uint32, count)
		for i := 0; i < count; i++ {
			if offset+i*4+4 <= len(p.data) {
				result[i] = p.readUint32(offset + i*4)
			}
		}
		return result
	case 5: // RATIONAL (two LONGs: numerator/denominator)
		if count == 1 {
			if offset+8 <= len(p.data) {
				num := p.readUint32(offset)
				den := p.readUint32(offset + 4)
				return fmt.Sprintf("%d/%d", num, den)
			}
		}
		result := make([]string, count)
		for i := 0; i < count; i++ {
			off := offset + i*8
			if off+8 <= len(p.data) {
				num := p.readUint32(off)
				den := p.readUint32(off + 4)
				result[i] = fmt.Sprintf("%d/%d", num, den)
			}
		}
		return result
	case 7: // UNDEFINED
		end := offset + count
		if end > len(p.data) {
			end = len(p.data)
		}
		if count <= 8 {
			// Short undefined data: return as string
			return string(p.data[offset:end])
		}
		return string(p.data[offset:end])
	case 9: // SLONG
		if count == 1 {
			return int32(p.readUint32(offset))
		}
	case 10: // SRATIONAL (two SLONGs)
		if count == 1 {
			if offset+8 <= len(p.data) {
				num := int32(p.readUint32(offset))
				den := int32(p.readUint32(offset + 4))
				return fmt.Sprintf("%d/%d", num, den)
			}
		}
		result := make([]string, count)
		for i := 0; i < count; i++ {
			off := offset + i*8
			if off+8 <= len(p.data) {
				num := int32(p.readUint32(off))
				den := int32(p.readUint32(off + 4))
				result[i] = fmt.Sprintf("%d/%d", num, den)
			}
		}
		return result
	}
	return nil
}

func exifTypeSize(dataType uint16) int {
	switch dataType {
	case 1, 2, 7: // BYTE, ASCII, UNDEFINED
		return 1
	case 3: // SHORT
		return 2
	case 4, 9: // LONG, SLONG
		return 4
	case 5, 10: // RATIONAL, SRATIONAL
		return 8
	case 11: // FLOAT
		return 4
	case 12: // DOUBLE
		return 8
	}
	return 1
}

func (p *exifParser) readUint16(offset int) uint16 {
	if offset+2 > len(p.data) {
		return 0
	}
	return p.byteOrder.Uint16(p.data[offset : offset+2])
}

func (p *exifParser) readUint32(offset int) uint32 {
	if offset+4 > len(p.data) {
		return 0
	}
	return p.byteOrder.Uint32(p.data[offset : offset+4])
}

// ============================================================================
// readExifFromJPEG reads EXIF data from a JPEG file
// ============================================================================

func readExifFromJPEG(filename string) (map[string]interface{}, []byte, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	// Read start of JPEG
	header := make([]byte, 2)
	if _, err := io.ReadFull(f, header); err != nil {
		return nil, nil, fmt.Errorf("not a JPEG")
	}
	if header[0] != 0xFF || header[1] != 0xD8 {
		return nil, nil, fmt.Errorf("not a JPEG")
	}

	// Scan markers
	for {
		marker := make([]byte, 2)
		if _, err := io.ReadFull(f, marker); err != nil {
			break
		}
		if marker[0] != 0xFF {
			break
		}

		// Skip padding FF bytes
		for marker[1] == 0xFF {
			b := make([]byte, 1)
			if _, err := io.ReadFull(f, b); err != nil {
				return nil, nil, err
			}
			marker[1] = b[0]
		}

		// SOS marker or beyond - stop scanning
		if marker[1] == 0xDA || marker[1] == 0xD9 {
			break
		}

		// Read segment length
		lenBuf := make([]byte, 2)
		if _, err := io.ReadFull(f, lenBuf); err != nil {
			break
		}
		segLen := int(binary.BigEndian.Uint16(lenBuf)) - 2
		if segLen < 0 {
			break
		}

		// Read segment data
		segData := make([]byte, segLen)
		if _, err := io.ReadFull(f, segData); err != nil {
			break
		}

		// APP1 marker (0xE1) - EXIF data
		if marker[1] == 0xE1 && segLen >= 6 && string(segData[0:4]) == "Exif" {
			parser := newExifParser(segData)
			result := parser.parse()

			// Extract thumbnail if present
			var thumbnail []byte
			if thumbOff, ok := result["THUMBNAIL.JPEGInterchangeFormat"]; ok {
				if thumbLen, ok2 := result["THUMBNAIL.JPEGInterchangeFormatLength"]; ok2 {
					off := 6 + thumbOff.(int) // 6 = Exif\0\0 header size
					length := thumbLen.(int)
					if off >= 0 && off+length <= len(segData) {
						thumbnail = make([]byte, length)
						copy(thumbnail, segData[off:off+length])
					}
					delete(result, "THUMBNAIL.JPEGInterchangeFormat")
					delete(result, "THUMBNAIL.JPEGInterchangeFormatLength")
				}
			}

			return result, thumbnail, nil
		}
	}

	return nil, nil, fmt.Errorf("no EXIF data found")
}

// ============================================================================
// getimagesize implementation - reads image dimensions
// ============================================================================

func getImageSize(filename string) (width, height int, imgType int, err error) {
	f, err := os.Open(filename)
	if err != nil {
		return 0, 0, 0, err
	}
	defer f.Close()

	header := make([]byte, 30)
	n, _ := f.Read(header)
	if n < 8 {
		return 0, 0, 0, fmt.Errorf("file too small")
	}

	// JPEG
	if header[0] == 0xFF && header[1] == 0xD8 && header[2] == 0xFF {
		f.Seek(2, 0) // skip SOI
		w, h := readJPEGDimensions(f)
		return w, h, IMAGETYPE_JPEG, nil
	}

	// PNG
	if header[0] == 0x89 && header[1] == 'P' && header[2] == 'N' && header[3] == 'G' {
		if n >= 24 {
			w := int(binary.BigEndian.Uint32(header[16:20]))
			h := int(binary.BigEndian.Uint32(header[20:24]))
			return w, h, IMAGETYPE_PNG, nil
		}
	}

	// GIF
	if header[0] == 'G' && header[1] == 'I' && header[2] == 'F' {
		if n >= 10 {
			w := int(binary.LittleEndian.Uint16(header[6:8]))
			h := int(binary.LittleEndian.Uint16(header[8:10]))
			return w, h, IMAGETYPE_GIF, nil
		}
	}

	// BMP
	if header[0] == 'B' && header[1] == 'M' {
		if n >= 26 {
			w := int(binary.LittleEndian.Uint32(header[18:22]))
			h := int(binary.LittleEndian.Uint32(header[22:26]))
			if h < 0 {
				h = -h
			}
			return w, h, IMAGETYPE_BMP, nil
		}
	}

	// WebP
	if n >= 30 && header[0] == 'R' && header[1] == 'I' && header[2] == 'F' && header[3] == 'F' &&
		header[8] == 'W' && header[9] == 'E' && header[10] == 'B' && header[11] == 'P' {
		// VP8 lossy
		if header[12] == 'V' && header[13] == 'P' && header[14] == '8' && header[15] == ' ' {
			if n >= 30 {
				w := int(binary.LittleEndian.Uint16(header[26:28])) & 0x3FFF
				h := int(binary.LittleEndian.Uint16(header[28:30])) & 0x3FFF
				return w, h, IMAGETYPE_WEBP, nil
			}
		}
		// VP8L lossless
		if header[12] == 'V' && header[13] == 'P' && header[14] == '8' && header[15] == 'L' {
			if n >= 25 {
				bits := binary.LittleEndian.Uint32(header[21:25])
				w := int(bits&0x3FFF) + 1
				h := int((bits>>14)&0x3FFF) + 1
				return w, h, IMAGETYPE_WEBP, nil
			}
		}
	}

	return 0, 0, 0, fmt.Errorf("unsupported format")
}

func readJPEGDimensions(f *os.File) (int, int) {
	for {
		marker := make([]byte, 2)
		if _, err := io.ReadFull(f, marker); err != nil {
			return 0, 0
		}
		if marker[0] != 0xFF {
			return 0, 0
		}
		// Skip padding
		for marker[1] == 0xFF {
			b := make([]byte, 1)
			if _, err := io.ReadFull(f, b); err != nil {
				return 0, 0
			}
			marker[1] = b[0]
		}
		// SOF markers (0xC0-0xCF except 0xC4 DHT and 0xCC DAC)
		if marker[1] >= 0xC0 && marker[1] <= 0xCF && marker[1] != 0xC4 && marker[1] != 0xC8 && marker[1] != 0xCC {
			sof := make([]byte, 7) // length(2) + precision(1) + height(2) + width(2)
			if _, err := io.ReadFull(f, sof); err != nil {
				return 0, 0
			}
			h := int(binary.BigEndian.Uint16(sof[3:5]))
			w := int(binary.BigEndian.Uint16(sof[5:7]))
			return w, h
		}
		// Skip other markers
		lb := make([]byte, 2)
		if _, err := io.ReadFull(f, lb); err != nil {
			return 0, 0
		}
		skip := int(binary.BigEndian.Uint16(lb)) - 2
		if skip > 0 {
			f.Seek(int64(skip), 1)
		}
	}
}

// ============================================================================
// Register EXIF and image builtins (real implementations replacing stubs)
// ============================================================================

func registerExifBuiltins(builtins map[string]*object.Builtin) {
	// exif_imagetype($filename) : int|false
	builtins["exif_imagetype"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			filename, _, safe := eval.CheckSafePath(filename)
			if !safe {
				return object.FALSE
			}
			imgType := exifImageType(filename)
			if imgType == 0 {
				return object.FALSE
			}
			return &object.Integer{Value: int64(imgType)}
		},
	}

	// exif_tagname($index) : string|false
	builtins["exif_tagname"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			idx := int(toInt64(params.Args[0]))
			name, ok := exifTagNames[idx]
			if !ok {
				return object.FALSE
			}
			return &object.String{Value: name}
		},
	}

	// exif_read_data($file, $sections, $arrays, $thumbnail) : array|false
	builtins["exif_read_data"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			filename, _, safe := eval.CheckSafePath(filename)
			if !safe {
				return object.FALSE
			}

			// Check file type
			imgType := exifImageType(filename)
			if imgType != IMAGETYPE_JPEG && imgType != IMAGETYPE_TIFF_II && imgType != IMAGETYPE_TIFF_MM {
				return object.FALSE
			}

			// Get file info
			fi, err := os.Stat(filename)
			if err != nil {
				return object.FALSE
			}

			exifData, _, err := readExifFromJPEG(filename)
			if err != nil {
				return object.FALSE
			}

			// Build result hash
			result := object.NewHash()

			// File section (always present in PHP)
			hashSetKV(result, "FileName", &object.String{Value: filepath.Base(filename)})
			hashSetKV(result, "FileDateTime", &object.Integer{Value: fi.ModTime().Unix()})
			hashSetKV(result, "FileSize", &object.Integer{Value: fi.Size()})
			hashSetKV(result, "FileType", &object.Integer{Value: int64(imgType)})

			mimeType := "image/jpeg"
			if imgType == IMAGETYPE_TIFF_II || imgType == IMAGETYPE_TIFF_MM {
				mimeType = "image/tiff"
			}
			hashSetKV(result, "MimeType", &object.String{Value: mimeType})

			// Add SectionsFound
			if sf, ok := exifData["SectionsFound"]; ok {
				hashSetKV(result, "SectionsFound", &object.String{Value: sf.(string)})
				delete(exifData, "SectionsFound")
			}

			// COMPUTED section
			computed := object.NewHash()
			isColor := 1
			hashSetKV(computed, "IsColor", &object.Integer{Value: int64(isColor)})

			if motorola, ok := exifData["COMPUTED.ByteOrderMotorola"]; ok {
				hashSetKV(computed, "ByteOrderMotorola", &object.Integer{Value: int64(motorola.(int))})
				delete(exifData, "COMPUTED.ByteOrderMotorola")
			}

			// Try to get dimensions
			w, h, _, _ := getImageSize(filename)
			if w > 0 && h > 0 {
				hashSetKV(computed, "Width", &object.Integer{Value: int64(w)})
				hashSetKV(computed, "Height", &object.Integer{Value: int64(h)})
				hashSetKV(computed, "html", &object.String{Value: fmt.Sprintf("width=\"%d\" height=\"%d\"", w, h)})
			}

			// Add ApertureFNumber if FNumber exists
			if fn, ok := exifData["FNumber"]; ok {
				if fnStr, ok := fn.(string); ok {
					parts := strings.SplitN(fnStr, "/", 2)
					if len(parts) == 2 {
						var num, den float64
						fmt.Sscanf(parts[0], "%f", &num)
						fmt.Sscanf(parts[1], "%f", &den)
						if den != 0 {
							fval := num / den
							hashSetKV(computed, "ApertureFNumber", &object.String{Value: fmt.Sprintf("f/%.1f", fval)})
						}
					}
				}
			}

			hashSetKV(result, "COMPUTED", computed)

			// Add all other EXIF tags
			for name, val := range exifData {
				obj := exifValueToObject(val)
				if obj != nil {
					hashSetKV(result, name, obj)
				}
			}

			return result
		},
	}

	// exif_thumbnail($file, &$width, &$height, &$type) : string|false
	builtins["exif_thumbnail"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			filename, _, safe := eval.CheckSafePath(filename)
			if !safe {
				return object.FALSE
			}

			_, thumbnail, err := readExifFromJPEG(filename)
			if err != nil || thumbnail == nil || len(thumbnail) == 0 {
				return object.FALSE
			}

			return &object.String{Value: string(thumbnail)}
		},
	}

	// getimagesize($filename) : array|false
	builtins["getimagesize"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			eval := params.Context.(*Evaluator)
			filename := eval.objectToString(params.Args[0], params.Env, params.Writer)
			filename, _, safe := eval.CheckSafePath(filename)
			if !safe {
				return object.FALSE
			}

			w, h, imgType, err := getImageSize(filename)
			if err != nil {
				return object.FALSE
			}

			mimeTypes := map[int]string{
				IMAGETYPE_GIF:  "image/gif",
				IMAGETYPE_JPEG: "image/jpeg",
				IMAGETYPE_PNG:  "image/png",
				IMAGETYPE_BMP:  "image/bmp",
				IMAGETYPE_WEBP: "image/webp",
				IMAGETYPE_ICO:  "image/x-icon",
			}
			mime := mimeTypes[imgType]
			if mime == "" {
				mime = "application/octet-stream"
			}

			// PHP returns: [0=>width, 1=>height, 2=>type, 3=>attr, 'bits'=>8, 'channels'=>3, 'mime'=>...]
			imgResult := object.NewHash()
			// Integer keys 0-3
			for i, v := range []object.Object{
				&object.Integer{Value: int64(w)},
				&object.Integer{Value: int64(h)},
				&object.Integer{Value: int64(imgType)},
				&object.String{Value: fmt.Sprintf(`width="%d" height="%d"`, w, h)},
			} {
				k := &object.Integer{Value: int64(i)}
				hk := k.HashKey()
				imgResult.Data.Keys = append(imgResult.Data.Keys, hk)
				imgResult.Data.Pairs[hk] = object.HashPair{Key: k, Value: v}
			}
			// String keys
			hashSetKV(imgResult, "bits", &object.Integer{Value: 8})
			hashSetKV(imgResult, "channels", &object.Integer{Value: 3})
			hashSetKV(imgResult, "mime", &object.String{Value: mime})
			return imgResult
		},
	}

	// image_type_to_mime_type($type) : string
	builtins["image_type_to_mime_type"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return &object.String{Value: "application/octet-stream"}
			}
			t := int(toInt64(params.Args[0]))
			mimeMap := map[int]string{
				IMAGETYPE_GIF:     "image/gif",
				IMAGETYPE_JPEG:    "image/jpeg",
				IMAGETYPE_PNG:     "image/png",
				IMAGETYPE_SWF:     "application/x-shockwave-flash",
				IMAGETYPE_PSD:     "image/psd",
				IMAGETYPE_BMP:     "image/bmp",
				IMAGETYPE_TIFF_II: "image/tiff",
				IMAGETYPE_TIFF_MM: "image/tiff",
				IMAGETYPE_JPC:     "application/octet-stream",
				IMAGETYPE_JP2:     "image/jp2",
				IMAGETYPE_ICO:     "image/vnd.microsoft.icon",
				IMAGETYPE_WEBP:    "image/webp",
			}
			if m, ok := mimeMap[t]; ok {
				return &object.String{Value: m}
			}
			return &object.String{Value: "application/octet-stream"}
		},
	}

	// image_type_to_extension($type, $dot) : string|false
	builtins["image_type_to_extension"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			if len(params.Args) < 1 {
				return object.FALSE
			}
			t := int(toInt64(params.Args[0]))
			dot := true
			if len(params.Args) >= 2 {
				dot = isTruthy(params.Args[1])
			}
			extMap := map[int]string{
				IMAGETYPE_GIF:     "gif",
				IMAGETYPE_JPEG:    "jpeg",
				IMAGETYPE_PNG:     "png",
				IMAGETYPE_SWF:     "swf",
				IMAGETYPE_PSD:     "psd",
				IMAGETYPE_BMP:     "bmp",
				IMAGETYPE_TIFF_II: "tiff",
				IMAGETYPE_TIFF_MM: "tiff",
				IMAGETYPE_ICO:     "ico",
				IMAGETYPE_WEBP:    "webp",
			}
			ext, ok := extMap[t]
			if !ok {
				return object.FALSE
			}
			if dot {
				return &object.String{Value: "." + ext}
			}
			return &object.String{Value: ext}
		},
	}
}

// exifValueToObject converts a Go EXIF value to a PHP object
func exifValueToObject(val interface{}) object.Object {
	switch v := val.(type) {
	case string:
		return &object.String{Value: v}
	case int:
		return &object.Integer{Value: int64(v)}
	case int32:
		return &object.Integer{Value: int64(v)}
	case uint32:
		return &object.Integer{Value: int64(v)}
	case float64:
		if v == math.Trunc(v) {
			return &object.Integer{Value: int64(v)}
		}
		return &object.Float{Value: v}
	case []string:
		arr := object.NewArray(nil)
		for _, s := range v {
			arr.Data.Elements = append(arr.Data.Elements, &object.String{Value: s})
		}
		return arr
	case []int:
		arr := object.NewArray(nil)
		for _, i := range v {
			arr.Data.Elements = append(arr.Data.Elements, &object.Integer{Value: int64(i)})
		}
		return arr
	case []uint32:
		arr := object.NewArray(nil)
		for _, i := range v {
			arr.Data.Elements = append(arr.Data.Elements, &object.Integer{Value: int64(i)})
		}
		return arr
	default:
		return &object.String{Value: fmt.Sprintf("%v", v)}
	}
}
