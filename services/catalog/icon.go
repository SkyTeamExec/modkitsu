package main

import (
	"encoding/xml"
	"io"
	"regexp"
	"slices"
	"strings"
)

const maxIcon = 32 << 10 // bytes

var (
	iconShapes = []string{"g", "path", "rect", "circle", "ellipse", "line", "polyline", "polygon"}
	iconLook   = []string{"fill", "fill-rule", "clip-rule", "fill-opacity", "stroke", "stroke-width", "stroke-linecap",
		"stroke-linejoin", "stroke-miterlimit", "stroke-opacity", "opacity", "transform"}
	iconGeometry = []string{"d", "points", "x", "y", "width", "height", "rx", "ry", "cx", "cy", "r", "x1", "y1", "x2", "y2"}
	// Numbers, colours, path data and transforms; no quotes, no colons, so no addresses.
	iconValue = regexp.MustCompile(`^[A-Za-z0-9#%.,()+\-\s]*$`)
	iconBox   = regexp.MustCompile(`^\s*-?[\d.]+(\s*[\s,]\s*-?[\d.]+){3}\s*$`)
	iconSide  = regexp.MustCompile(`^[\d.]+(px)?$`)
)

// cleanIcon rebuilds an SVG from plain shapes only. Everything else, such as
// scripts, styles, links and foreign elements, is left out together with what it
// contains, so the result can stand in a page. ok is false if nothing is left.
func cleanIcon(source string) (icon string, ok bool) {
	if len(source) > maxIcon {
		return "", false
	}
	var out strings.Builder
	attributes := func(e xml.StartElement, allowed ...[]string) (filled bool) {
		for _, a := range e.Attr {
			name := a.Name.Local
			if a.Name.Space != "" || !slices.Contains(slices.Concat(allowed...), name) || !iconValue.MatchString(a.Value) ||
				strings.Contains(strings.ToLower(a.Value), "url") {
				continue
			}
			filled = filled || name == "fill"
			out.WriteString(` ` + name + `="` + a.Value + `"`)
		}
		return filled
	}
	d := xml.NewDecoder(strings.NewReader(source))
	depth, shapes, closed := 0, 0, false
	for {
		token, err := d.Token()
		if err == io.EOF {
			return out.String(), closed && shapes > 0
		} else if err != nil {
			return "", false
		}
		switch e := token.(type) {
		case xml.StartElement:
			name := e.Name.Local
			switch {
			case depth == 0:
				var box, width, height string
				for _, a := range e.Attr {
					switch a.Name.Local {
					case "viewBox":
						box = a.Value
					case "width":
						width = a.Value
					case "height":
						height = a.Value
					}
				}
				if box == "" && iconSide.MatchString(width) && iconSide.MatchString(height) {
					box = "0 0 " + strings.TrimSuffix(width, "px") + " " + strings.TrimSuffix(height, "px")
				}
				if name != "svg" || closed || !iconBox.MatchString(box) {
					return "", false
				}
				out.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="` + strings.Join(strings.Fields(box), " ") + `"`)
				// Without a colour of its own it takes that of the text around it.
				if !attributes(e, iconLook) {
					out.WriteString(` fill="currentColor"`)
				}
				out.WriteString(">")
				depth++
			case slices.Contains(iconShapes, name):
				out.WriteString("<" + name)
				attributes(e, iconLook, iconGeometry)
				out.WriteString(">")
				depth++
				if name != "g" {
					shapes++
				}
			default:
				if err := d.Skip(); err != nil {
					return "", false
				}
			}
		case xml.EndElement:
			depth--
			closed = depth == 0
			out.WriteString("</" + e.Name.Local + ">")
		}
	}
}
