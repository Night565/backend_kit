package domain

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

type BlockType string

const (
	BlockTypeHeading   BlockType = "heading"
	BlockTypeParagraph BlockType = "paragraph"
	BlockTypeImage     BlockType = "image"
	BlockTypeGallery   BlockType = "gallery"
	BlockTypeQuote     BlockType = "quote"
	BlockTypeList      BlockType = "list"
	BlockTypeCTA       BlockType = "cta"
)

func ParseBlockType(raw string) (BlockType, error) {
	value := BlockType(strings.ToLower(strings.TrimSpace(raw)))
	switch value {
	case BlockTypeHeading, BlockTypeParagraph, BlockTypeImage, BlockTypeGallery,
		BlockTypeQuote, BlockTypeList, BlockTypeCTA:
		return value, nil
	default:
		return "", &FieldError{Field: "type", Code: "oneof"}
	}
}

func (t BlockType) String() string {
	return string(t)
}

type Image struct {
	AssetID uuid.UUID `json:"asset_id"`
	Alt     string    `json:"alt,omitempty"`
	Caption string    `json:"caption,omitempty"`
}

type Block struct {
	Type        BlockType  `json:"type"`
	Text        string     `json:"text,omitempty"`
	Level       int        `json:"level,omitempty"`
	AssetID     *uuid.UUID `json:"asset_id,omitempty"`
	Alt         string     `json:"alt,omitempty"`
	Caption     string     `json:"caption,omitempty"`
	LinkURL     string     `json:"link_url,omitempty"`
	Images      []Image    `json:"images,omitempty"`
	Ordered     bool       `json:"ordered,omitempty"`
	Items       []string   `json:"items,omitempty"`
	Attribution string     `json:"attribution,omitempty"`
	Title       string     `json:"title,omitempty"`
	Label       string     `json:"label,omitempty"`
	URL         string     `json:"url,omitempty"`
}

func NormalizeBlocks(raw []Block, maxBytes int) ([]Block, error) {
	if maxBytes <= 0 {
		maxBytes = MaxBlockBytes
	}
	if len(raw) > MaxBlocks {
		return nil, &FieldError{Field: "blocks", Code: "max"}
	}

	blocks := make([]Block, 0, len(raw))
	for index, block := range raw {
		normalized, err := normalizeBlock(block, index)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, normalized)
	}

	encoded, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxBytes {
		return nil, &FieldError{Field: "blocks", Code: "max"}
	}
	return blocks, nil
}

func normalizeBlock(block Block, index int) (Block, error) {
	blockType, err := ParseBlockType(string(block.Type))
	if err != nil {
		return Block{}, &FieldError{Field: blockField(index, "type"), Code: "oneof"}
	}

	switch blockType {
	case BlockTypeHeading:
		text, err := normalizeSingleLine(block.Text, blockField(index, "text"), MaxHeadingLength)
		if err != nil {
			return Block{}, err
		}
		if text == "" {
			return Block{}, &FieldError{Field: blockField(index, "text"), Code: "required"}
		}
		level := block.Level
		if level == 0 {
			level = 2
		}
		if level < 2 || level > 6 {
			return Block{}, &FieldError{Field: blockField(index, "level"), Code: "oneof"}
		}
		return Block{Type: BlockTypeHeading, Text: text, Level: level}, nil

	case BlockTypeParagraph:
		text, err := normalizeText(block.Text, blockField(index, "text"), MaxParagraphLength)
		if err != nil {
			return Block{}, err
		}
		if text == "" {
			return Block{}, &FieldError{Field: blockField(index, "text"), Code: "required"}
		}
		return Block{Type: BlockTypeParagraph, Text: text}, nil

	case BlockTypeImage:
		if block.AssetID == nil || *block.AssetID == uuid.Nil {
			return Block{}, &FieldError{Field: blockField(index, "asset_id"), Code: "required"}
		}
		alt, err := normalizeSingleLine(block.Alt, blockField(index, "alt"), MaxImageAltLength)
		if err != nil {
			return Block{}, err
		}
		caption, err := normalizeText(block.Caption, blockField(index, "caption"), MaxImageCaptionLength)
		if err != nil {
			return Block{}, err
		}
		linkURL, err := normalizeLinkURL(block.LinkURL, blockField(index, "link_url"))
		if err != nil {
			return Block{}, err
		}
		return Block{
			Type:    BlockTypeImage,
			AssetID: block.AssetID,
			Alt:     alt,
			Caption: caption,
			LinkURL: linkURL,
		}, nil

	case BlockTypeGallery:
		if len(block.Images) == 0 {
			return Block{}, &FieldError{Field: blockField(index, "images"), Code: "required"}
		}
		if len(block.Images) > MaxGalleryImages {
			return Block{}, &FieldError{Field: blockField(index, "images"), Code: "max"}
		}
		images := make([]Image, 0, len(block.Images))
		for imageIndex, image := range block.Images {
			if image.AssetID == uuid.Nil {
				return Block{}, &FieldError{Field: blockField(index, "images."+strconv.Itoa(imageIndex)+".asset_id"), Code: "required"}
			}
			alt, err := normalizeSingleLine(image.Alt, blockField(index, "images."+strconv.Itoa(imageIndex)+".alt"), MaxImageAltLength)
			if err != nil {
				return Block{}, err
			}
			caption, err := normalizeText(image.Caption, blockField(index, "images."+strconv.Itoa(imageIndex)+".caption"), MaxImageCaptionLength)
			if err != nil {
				return Block{}, err
			}
			images = append(images, Image{AssetID: image.AssetID, Alt: alt, Caption: caption})
		}
		return Block{Type: BlockTypeGallery, Images: images}, nil

	case BlockTypeQuote:
		text, err := normalizeText(block.Text, blockField(index, "text"), MaxQuoteLength)
		if err != nil {
			return Block{}, err
		}
		if text == "" {
			return Block{}, &FieldError{Field: blockField(index, "text"), Code: "required"}
		}
		attribution, err := normalizeSingleLine(block.Attribution, blockField(index, "attribution"), MaxAttributionLength)
		if err != nil {
			return Block{}, err
		}
		return Block{Type: BlockTypeQuote, Text: text, Attribution: attribution}, nil

	case BlockTypeList:
		if len(block.Items) == 0 {
			return Block{}, &FieldError{Field: blockField(index, "items"), Code: "required"}
		}
		if len(block.Items) > MaxListItems {
			return Block{}, &FieldError{Field: blockField(index, "items"), Code: "max"}
		}
		items := make([]string, 0, len(block.Items))
		for itemIndex, item := range block.Items {
			value, err := normalizeSingleLine(item, blockField(index, "items."+strconv.Itoa(itemIndex)), MaxListItemLength)
			if err != nil {
				return Block{}, err
			}
			if value == "" {
				return Block{}, &FieldError{Field: blockField(index, "items."+strconv.Itoa(itemIndex)), Code: "required"}
			}
			items = append(items, value)
		}
		return Block{Type: BlockTypeList, Ordered: block.Ordered, Items: items}, nil

	case BlockTypeCTA:
		title, err := normalizeSingleLine(block.Title, blockField(index, "title"), MaxCTATitleLength)
		if err != nil {
			return Block{}, err
		}
		text, err := normalizeText(block.Text, blockField(index, "text"), MaxCTATextLength)
		if err != nil {
			return Block{}, err
		}
		label, err := normalizeSingleLine(block.Label, blockField(index, "label"), MaxCTALabelLength)
		if err != nil {
			return Block{}, err
		}
		if label == "" {
			return Block{}, &FieldError{Field: blockField(index, "label"), Code: "required"}
		}
		link, err := normalizeLinkURL(block.URL, blockField(index, "url"))
		if err != nil {
			return Block{}, err
		}
		if link == "" {
			return Block{}, &FieldError{Field: blockField(index, "url"), Code: "required"}
		}
		return Block{Type: BlockTypeCTA, Title: title, Text: text, Label: label, URL: link}, nil
	}

	return Block{}, &FieldError{Field: blockField(index, "type"), Code: "oneof"}
}

func blockField(index int, name string) string {
	return "blocks." + strconv.Itoa(index) + "." + name
}
