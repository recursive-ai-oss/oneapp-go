package canvas

// The keywords of the 2D context, in the order of the Go constants.
var (
	ruleNames      = []string{"nonzero", "evenodd"}
	compositeNames = []string{"source-over", "source-in", "source-out", "source-atop", "destination-over", "destination-in", "destination-out", "destination-atop", "lighter", "copy", "xor", "multiply", "screen", "overlay", "darken", "lighten", "color-dodge", "color-burn", "hard-light", "soft-light", "difference", "exclusion", "hue", "saturation", "color", "luminosity"}
	capNames       = []string{"butt", "round", "square"}
	joinNames      = []string{"miter", "round", "bevel"}
	alignNames     = []string{"start", "end", "left", "right", "center"}
	baselineNames  = []string{"alphabetic", "top", "hanging", "middle", "ideographic", "bottom"}
	directionNames = []string{"inherit", "ltr", "rtl"}
	repeatNames    = []string{"repeat", "repeat-x", "repeat-y", "no-repeat"}
	qualityNames   = []string{"low", "medium", "high"}
	spaceNames     = []string{"srgb", "display-p3"}
	gradientNames  = []string{"linear", "radial", "conic"}
)

func keyword(names []string, i uint8) string {
	if int(i) < len(names) {
		return names[i]
	}
	return ""
}

// String returns the rule's CSS keyword, "" for an undefined value; the same
// holds for the other String methods of this package.
func (v FillRule) String() string { return keyword(ruleNames, uint8(v)) }

// String returns the globalCompositeOperation keyword.
func (v CompositeOp) String() string { return keyword(compositeNames, uint8(v)) }

// String returns the lineCap keyword.
func (v LineCap) String() string { return keyword(capNames, uint8(v)) }

// String returns the lineJoin keyword.
func (v LineJoin) String() string { return keyword(joinNames, uint8(v)) }

// String returns the textAlign keyword.
func (v TextAlign) String() string { return keyword(alignNames, uint8(v)) }

// String returns the textBaseline keyword.
func (v TextBaseline) String() string { return keyword(baselineNames, uint8(v)) }

// String returns the direction keyword.
func (v Direction) String() string { return keyword(directionNames, uint8(v)) }

// String returns the repetition keyword.
func (v Repetition) String() string { return keyword(repeatNames, uint8(v)) }

// String returns the imageSmoothingQuality keyword.
func (v SmoothingQuality) String() string { return keyword(qualityNames, uint8(v)) }

// String returns the colorSpace keyword.
func (v ColorSpace) String() string { return keyword(spaceNames, uint8(v)) }

// String returns "linear", "radial" or "conic".
func (v GradientKind) String() string { return keyword(gradientNames, uint8(v)) }
