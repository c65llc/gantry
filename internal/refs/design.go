// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// DesignAddress is a provider-independent validated design reference. The
// canonical citation retains its existing provider-specific wire spelling.
type DesignAddress struct {
	Provider, File, Shape, Page, Citation, Link string
}

// IsPenpotURL recognizes a standalone candidate using either Penpot workspace
// route. Validation happens separately, so invalid and private URLs can be
// diagnosed without including their input.
func IsPenpotURL(address string) bool {
	if strings.ContainsFunc(address, unicode.IsSpace) || !strings.Contains(address, "://") {
		return false
	}
	u, err := url.Parse(address)
	if err != nil {
		return strings.Contains(address, "?screen=workspace") || strings.Contains(address, "#/workspace?")
	}
	return strings.HasPrefix(u.Fragment, "/workspace?") || u.Query().Get("screen") == "workspace"
}

// ParseDesignAddress translates supported providers into a common identity
// without reaching a service or looking up credentials. penpotBase is the
// configured Penpot instance; it has no effect on existing Figma addresses.
func ParseDesignAddress(address, penpotBase string) (DesignAddress, error) {
	switch {
	case strings.HasPrefix(address, "@figma:") || IsFigmaURL(address):
		a, err := ParseFigmaAddress(address)
		if err != nil {
			return DesignAddress{}, err
		}
		return DesignAddress{Provider: "figma", File: a.FileKey, Shape: a.NodeID, Citation: a.Ref(), Link: a.URL()}, nil
	case strings.HasPrefix(address, "@penpot:") || IsPenpotURL(address):
		a, err := ParsePenpotAddress(address, penpotBase)
		if err != nil {
			return DesignAddress{}, err
		}
		return DesignAddress{Provider: "penpot", File: a.FileID, Shape: a.ShapeID, Page: a.PageID, Citation: a.Ref(), Link: a.URL()}, nil
	case strings.HasPrefix(address, "@sketch:"):
		a, err := ParseSketchAddress(address)
		if err != nil {
			return DesignAddress{}, err
		}
		return DesignAddress{Provider: "sketch", File: a.Document, Shape: a.Frame, Citation: a.Ref()}, nil
	default:
		return DesignAddress{}, fmt.Errorf("a design citation must name a supported Figma, Penpot or Sketch reference")
	}
}
