package frameservice

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var ErrSVG = errors.New("invalid SVG avatar frame")

// Only fragment references within the same image are needed for gradients,
// masks and symbols. The image response also blocks network loads via CSP.
var localURL = regexp.MustCompile(`(?i)url\(\s*['"]?#[\w.:-]+['"]?\s*\)`)

func safePaint(value string) bool {
	lower := strings.ToLower(value)
	return !strings.Contains(lower, "@import") && !strings.Contains(lower, "\\") &&
		!strings.Contains(localURL.ReplaceAllString(lower, ""), "url(")
}

func squareSVG(root xml.StartElement) bool {
	var width, height, box string
	for _, attr := range root.Attr {
		switch attr.Name.Local {
		case "width":
			width = strings.TrimSuffix(attr.Value, "px")
		case "height":
			height = strings.TrimSuffix(attr.Value, "px")
		case "viewBox":
			box = attr.Value
		}
	}
	// When both formats are present the viewport and viewBox must agree
	// on aspect ratio, even though their units can differ.
	if width != "" && height != "" {
		if !squareDimensions(strings.TrimSuffix(width, "%"), strings.TrimSuffix(height, "%")) ||
			strings.HasSuffix(width, "%") != strings.HasSuffix(height, "%") {
			return false
		}
		if box == "" {
			return true
		}
	}
	parts := strings.Fields(strings.ReplaceAll(box, ",", " "))
	if len(parts) != 4 || !squareDimensions(parts[2], parts[3]) {
		return false
	}
	for _, origin := range parts[:2] {
		n, err := strconv.ParseFloat(origin, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return false
		}
	}
	return true
}

func squareDimensions(width, height string) bool {
	w, e1 := strconv.ParseFloat(width, 64)
	h, e2 := strconv.ParseFloat(height, 64)
	return e1 == nil && e2 == nil && w > 0 && !math.IsInf(w, 0) && w == h
}

func validSVG(src string) bool {
	if len(src) > 256<<10 {
		return false
	}
	d := xml.NewDecoder(strings.NewReader(src))
	depth, nodes := 0, 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nodes > 0 && depth == 0
		}
		if err != nil {
			return false
		}
		switch v := tok.(type) {
		case xml.Directive:
			return false
		case xml.ProcInst:
			if v.Target != "xml" || nodes != 0 {
				return false
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(v)) != 0 || !safePaint(string(v)) {
				return false
			}
		case xml.StartElement:
			if v.Name.Space != "http://www.w3.org/2000/svg" || depth >= 64 || nodes >= 4096 {
				return false
			}
			if depth == 0 && (nodes != 0 || v.Name.Local != "svg" || !squareSVG(v)) {
				return false
			}
			switch v.Name.Local {
			case "svg", "g", "defs", "symbol", "use", "title", "desc", "style", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon", "text", "tspan", "linearGradient", "radialGradient", "stop", "clipPath", "mask", "pattern", "animate", "animateTransform", "animateMotion", "mpath":
			default:
				return false
			}
			for _, a := range v.Attr {
				key := strings.ToLower(a.Name.Local)
				if strings.HasPrefix(key, "on") || key == "base" || !safePaint(a.Value) {
					return false
				}
				if key == "href" && !strings.HasPrefix(a.Value, "#") {
					return false
				}
				if key == "attributename" {
					switch a.Value {
					case "transform", "opacity", "fill", "stroke", "stroke-width", "stroke-dashoffset", "fill-opacity", "stroke-opacity", "stop-color", "stop-opacity", "cx", "cy", "r", "x", "y", "d":
					default:
						return false
					}
				}
			}
			depth++
			nodes++
		case xml.EndElement:
			depth--
		}
	}
}

// Preserve the original namespace prefixes and style rules while suppressing
// SMIL and CSS motion in lists and when reduced motion is requested.
func StillSVG(data []byte) []byte {
	d := xml.NewDecoder(bytes.NewReader(data))
	var out bytes.Buffer
	var last int64
	depth := 0
	for {
		offset := d.InputOffset()
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if strings.HasPrefix(t.Name.Local, "animate") {
				out.Write(data[last:offset])
				if d.Skip() != nil {
					return nil
				}
				last = d.InputOffset()
			} else {
				depth++
			}
		case xml.EndElement:
			depth--
			if depth == 0 && offset < d.InputOffset() {
				out.Write(data[last:offset])
				out.WriteString("<style>*{animation:none!important;transition:none!important}</style>")
				out.Write(data[offset:])
				return out.Bytes()
			}
		}
	}
	return data
}
