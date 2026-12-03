package svga

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Preflight bounds allocations BEFORE Unmarshal. Unknown fields (including
// audio, vector shapes, masks and clip paths), groups and duplicate singular
// fields are unsupported, even if their payload would decode to a default.
type wireBudget struct {
	messages, fields, frames int
	imageKeys                map[string]bool
}

func (b *wireBudget) check(data []byte, desc protoreflect.MessageDescriptor, depth int) error {
	b.messages++
	if depth > 6 || b.messages > 12000 {
		return ErrInvalid
	}
	if desc.Name() == "Frame" {
		b.frames++
		if b.frames > 4096 {
			return ErrInvalid
		}
	}
	counts := map[protoreflect.FieldNumber]int{}
	mapKey := ""
	for len(data) > 0 {
		b.fields++
		if b.fields > 64000 {
			return ErrInvalid
		}
		number, wire, n := protowire.ConsumeTag(data)
		if n < 0 {
			return ErrInvalid
		}
		data = data[n:]
		f := desc.Fields().ByNumber(protoreflect.FieldNumber(number))
		if f == nil {
			return ErrInvalid
		}
		counts[f.Number()]++
		limit := 1
		if f.IsList() || f.IsMap() {
			limit = 300
		}
		if f.Name() == "images" {
			limit = 32
		}
		if f.Name() == "sprites" {
			limit = 16
		}
		if counts[f.Number()] > limit {
			return ErrInvalid
		}
		switch f.Kind() {
		case protoreflect.FloatKind:
			if wire != protowire.Fixed32Type {
				return ErrInvalid
			}
			_, n = protowire.ConsumeFixed32(data)
		case protoreflect.Int32Kind:
			if wire != protowire.VarintType {
				return ErrInvalid
			}
			var integer uint64
			integer, n = protowire.ConsumeVarint(data)
			if integer > 2147483647 {
				return ErrInvalid
			}
		case protoreflect.StringKind, protoreflect.BytesKind, protoreflect.MessageKind:
			if wire != protowire.BytesType {
				return ErrInvalid
			}
			var value []byte
			value, n = protowire.ConsumeBytes(data)
			if n < 0 {
				return ErrInvalid
			}
			if f.Kind() == protoreflect.StringKind && len(value) > 96 {
				return ErrInvalid
			}
			if desc.Name() == "ImagesEntry" && f.Number() == 1 {
				mapKey = string(value)
			}
			if f.Kind() == protoreflect.BytesKind && len(value) > MaxCompressed {
				return ErrInvalid
			}
			if f.Kind() == protoreflect.MessageKind {
				if e := b.check(value, f.Message(), depth+1); e != nil {
					return e
				}
			}
		default:
			return ErrInvalid
		}
		if n < 0 {
			return ErrInvalid
		}
		data = data[n:]
	}
	if desc.Name() == "ImagesEntry" {
		if counts[1] != 1 || counts[2] != 1 || mapKey == "" {
			return ErrInvalid
		}
		if b.imageKeys == nil {
			b.imageKeys = map[string]bool{}
		}
		if b.imageKeys[mapKey] {
			return ErrInvalid
		}
		b.imageKeys[mapKey] = true
	}
	return nil
}
