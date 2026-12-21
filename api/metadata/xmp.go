package metadata

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"time"
)

const (
	nsRDF = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	nsDC  = "http://purl.org/dc/elements/1.1/"
	nsXMP = "http://ns.adobe.com/xap/1.0/"
	nsXML = "http://www.w3.org/XML/1998/namespace"
)

// ParseXMP parses an XMP packet into raw tags, multilingual descriptions and
// xmp:MetadataDate. Descriptions keep their raw xml:lang (including empty) so
// normalization can canonicalize and detect duplicate languages.
func ParseXMP(data []byte, source SourceKind) (SourceSnapshot, error) {
	snapshot := SourceSnapshot{
		Source:       source,
		Present:      true,
		Tags:         []string{},
		Descriptions: []Description{},
	}

	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return snapshot, nil
	}

	decoder := xml.NewDecoder(bytes.NewReader(trimmed))
	var stack []xml.Name

	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return SourceSnapshot{}, fmt.Errorf("parse XMP: %w", err)
		}

		switch t := token.(type) {
		case xml.StartElement:
			if date, ok := metadataDateAttr(t.Attr); ok && snapshot.MetadataDate == nil {
				snapshot.MetadataDate = parseMetadataDate(date)
			}

			if isName(t.Name, nsXMP, "MetadataDate") {
				text, err := readElementText(decoder, t)
				if err != nil {
					return SourceSnapshot{}, fmt.Errorf("parse XMP metadata date: %w", err)
				}
				if snapshot.MetadataDate == nil {
					snapshot.MetadataDate = parseMetadataDate(text)
				}
				continue
			}

			if isName(t.Name, nsRDF, "li") {
				inSubject := hasAncestor(stack, nsDC, "subject")
				inDescription := hasAncestor(stack, nsDC, "description")
				if inSubject || inDescription {
					text, err := readElementText(decoder, t)
					if err != nil {
						return SourceSnapshot{}, fmt.Errorf("parse XMP list item: %w", err)
					}
					if inSubject {
						snapshot.Tags = append(snapshot.Tags, text)
					}
					if inDescription {
						snapshot.Descriptions = append(snapshot.Descriptions, Description{
							Lang: xmlLangAttr(t.Attr),
							Text: text,
						})
					}
					continue
				}
			}

			stack = append(stack, t.Name)

		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}

	return snapshot, nil
}

func isName(name xml.Name, space, local string) bool {
	return name.Space == space && name.Local == local
}

func hasAncestor(stack []xml.Name, space, local string) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		if isName(stack[i], space, local) {
			return true
		}
	}
	return false
}

func metadataDateAttr(attrs []xml.Attr) (string, bool) {
	for _, attr := range attrs {
		if isName(attr.Name, nsXMP, "MetadataDate") {
			return attr.Value, true
		}
	}
	return "", false
}

func xmlLangAttr(attrs []xml.Attr) string {
	for _, attr := range attrs {
		if isName(attr.Name, nsXML, "lang") {
			return attr.Value
		}
	}
	return ""
}

func readElementText(decoder *xml.Decoder, start xml.StartElement) (string, error) {
	var builder strings.Builder
	depth := 1
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		switch t := token.(type) {
		case xml.CharData:
			builder.Write(t)
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
		}
	}
	return builder.String(), nil
}

func parseMetadataDate(raw string) *time.Time {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return nil
	}
	parsed = parsed.UTC()
	return &parsed
}
