// Package svga validates the explicitly supported bitmap-only SVGA2 profile.
// Wire field numbers/types follow the official SVGA-Format at
// a2e311655c6b6698cad1922bec466cb43369ac4d. The descriptor below is our minimal
// interoperability declaration, not a vendored player or an executable schema.
package svga

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
)

// Immutable after initialization; messages and decoded resources are per call.
var movieSchema = bitmapSchema()

func bitmapSchema() protoreflect.MessageDescriptor {
	const prefix = ".biho.svga."
	field := func(name string, n int32, k descriptorpb.FieldDescriptorProto_Type, typ string, list bool) *descriptorpb.FieldDescriptorProto {
		label := descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL
		if list {
			label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED
		}
		f := &descriptorpb.FieldDescriptorProto{Name: proto.String(name), Number: proto.Int32(n), Type: &k, Label: &label}
		if typ != "" {
			f.TypeName = proto.String(prefix + typ)
		}
		return f
	}
	flt, str, integer, msg, blob := descriptorpb.FieldDescriptorProto_TYPE_FLOAT, descriptorpb.FieldDescriptorProto_TYPE_STRING, descriptorpb.FieldDescriptorProto_TYPE_INT32, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, descriptorpb.FieldDescriptorProto_TYPE_BYTES
	message := func(name string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: fields}
	}
	params := message("Params", field("width", 1, flt, "", false), field("height", 2, flt, "", false), field("fps", 3, integer, "", false), field("frames", 4, integer, "", false))
	layout := message("Layout", field("x", 1, flt, "", false), field("y", 2, flt, "", false), field("width", 3, flt, "", false), field("height", 4, flt, "", false))
	transform := message("Transform")
	for i, name := range []string{"a", "b", "c", "d", "tx", "ty"} {
		transform.Field = append(transform.Field, field(name, int32(i+1), flt, "", false))
	}
	frame := message("Frame", field("alpha", 1, flt, "", false), field("layout", 2, msg, "Layout", false), field("transform", 3, msg, "Transform", false))
	sprite := message("Sprite", field("image_key", 1, str, "", false), field("frames", 2, msg, "Frame", true))
	image := message("ImagesEntry", field("key", 1, str, "", false), field("value", 2, blob, "", false))
	image.Options = &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)}
	movie := message("Movie", field("version", 1, str, "", false), field("params", 2, msg, "Params", false), field("images", 3, msg, "Movie.ImagesEntry", true), field("sprites", 4, msg, "Sprite", true))
	movie.NestedType = []*descriptorpb.DescriptorProto{image}
	file, e := protodesc.NewFile(&descriptorpb.FileDescriptorProto{Name: proto.String("biho_svga_bitmap_profile.proto"), Package: proto.String("biho.svga"), Syntax: proto.String("proto3"), MessageType: []*descriptorpb.DescriptorProto{params, layout, transform, frame, sprite, movie}}, nil)
	if e != nil {
		panic("invalid static SVGA compatibility descriptor")
	}
	return file.Messages().ByName("Movie")
}
