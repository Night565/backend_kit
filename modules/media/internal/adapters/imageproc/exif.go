package imageproc

import (
	"encoding/binary"
	"image"
	"image/color"
)

func applyOrientation(img image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return img
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	var outputWidth, outputHeight int
	switch orientation {
	case 5, 6, 7, 8:
		outputWidth, outputHeight = height, width
	default:
		outputWidth, outputHeight = width, height
	}

	dst := image.NewNRGBA(image.Rect(0, 0, outputWidth, outputHeight))
	for y := 0; y < outputHeight; y++ {
		for x := 0; x < outputWidth; x++ {
			sourceX, sourceY := orientedSource(orientation, x, y, width, height)
			dst.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(bounds.Min.X+sourceX, bounds.Min.Y+sourceY)).(color.NRGBA))
		}
	}
	return dst
}

func orientedSource(orientation, x, y, width, height int) (int, int) {
	switch orientation {
	case 2:
		return width - 1 - x, y
	case 3:
		return width - 1 - x, height - 1 - y
	case 4:
		return x, height - 1 - y
	case 5:
		return y, x
	case 6:
		return y, height - 1 - x
	case 7:
		return width - 1 - y, height - 1 - x
	case 8:
		return width - 1 - y, x
	default:
		return x, y
	}
}

func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}

	offset := 2
	for offset+4 <= len(data) {
		if data[offset] != 0xff {
			offset++
			continue
		}
		marker := data[offset+1]
		offset += 2
		switch marker {
		case 0x00, 0x01, 0xd8, 0xff:
			continue
		case 0xd9, 0xda:
			return 1
		}
		if marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if offset+2 > len(data) {
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[offset : offset+2]))
		if size < 2 || offset+size > len(data) {
			return 1
		}
		segment := data[offset+2 : offset+size]
		if marker == 0xe1 && len(segment) >= 6 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		offset += size
	}
	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}

	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}

	offset := int(order.Uint32(data[4:8]))
	if offset < 8 || offset+2 > len(data) {
		return 1
	}
	count := int(order.Uint16(data[offset : offset+2]))
	position := offset + 2
	for index := 0; index < count; index++ {
		if position+12 > len(data) {
			return 1
		}
		tag := order.Uint16(data[position : position+2])
		if tag == 0x0112 {
			fieldType := order.Uint16(data[position+2 : position+4])
			fieldCount := order.Uint32(data[position+4 : position+8])
			if fieldType != 3 || fieldCount != 1 {
				return 1
			}
			value := order.Uint16(data[position+8 : position+10])
			if value >= 1 && value <= 8 {
				return int(value)
			}
			return 1
		}
		position += 12
	}
	return 1
}
