package evaluator

import (
	"github.com/tang30000/gophp/pkg/object"
)

func registerImageBuiltins(builtins map[string]*object.Builtin) {
	// All image_* / gd functions are stubs since we don't have GD library
	imageStubs := []string{
		"gd_info", "getimagesize", "getimagesizefromstring",
		"image2wbmp", "image_type_to_extension", "image_type_to_mime_type",
		"imageaffine", "imageaffinematrixconcat", "imageaffinematrixget",
		"imagealphablending", "imageantialias", "imagearc",
		"imagechar", "imagecharup", "imagecolorallocate", "imagecolorallocatealpha",
		"imagecolorat", "imagecolorclosest", "imagecolorclosestalpha",
		"imagecolorclosesthwb", "imagecolordeallocate", "imagecolorexact",
		"imagecolorexactalpha", "imagecolormatch", "imagecolorresolve",
		"imagecolorresolvealpha", "imagecolorset", "imagecolorsforindex",
		"imagecolorstotal", "imagecolortransparent", "imageconvolution",
		"imagecopy", "imagecopymerge", "imagecopymergegray",
		"imagecopyresampled", "imagecopyresized", "imagecreate",
		"imagecreatefromgd", "imagecreatefromgd2", "imagecreatefromgd2part",
		"imagecreatefromgif", "imagecreatefromjpeg", "imagecreatefrompng",
		"imagecreatefromstring", "imagecreatefromwbmp", "imagecreatefromwebp",
		"imagecreatefromxbm", "imagecreatefromxpm", "imagecreatetruecolor",
		"imagecrop", "imagecropauto", "imagedashedline", "imagedestroy",
		"imageellipse", "imagefill", "imagefilledarc", "imagefilledellipse",
		"imagefilledpolygon", "imagefilledrectangle", "imagefilltoborder",
		"imagefilter", "imageflip", "imagefontheight", "imagefontwidth",
		"imageftbbox", "imagefttext", "imagegammacorrect", "imagegd",
		"imagegd2", "imagegif", "imagegrabscreen", "imagegrabwindow",
		"imageinterlace", "imageistruecolor", "imagejpeg", "imagelayereffect",
		"imageline", "imageloadfont", "imagepalettecopy", "imagepalettetotruecolor",
		"imagepng", "imagepolygon", "imagerectangle", "imagerotate",
		"imagesavealpha", "imagescale", "imagesetbrush", "imagesetinterpolation",
		"imagesetpixel", "imagesetstyle", "imagesetthickness", "imagesettile",
		"imagestring", "imagestringup", "imagesx", "imagesy",
		"imagetruecolortopalette", "imagettfbbox", "imagettftext",
		"imagetypes", "imagewbmp", "imagewebp", "imagexbm",
		"jpeg2wbmp", "png2wbmp",
		"exif_imagetype", "exif_read_data", "exif_tagname", "exif_thumbnail",
		"read_exif_data",
		"iptcembed", "iptcparse",
	}
	for _, name := range imageStubs {
		builtins[name] = &object.Builtin{
			Fn: func(params object.BuiltinParams) object.Object {
				return object.FALSE
			},
		}
	}
	builtins["imagetypes"] = &object.Builtin{
		Fn: func(params object.BuiltinParams) object.Object {
			return &object.Integer{Value: 0}
		},
	}
}
