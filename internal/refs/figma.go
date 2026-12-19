// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// FigmaAddress identifies a design node without any sharing query or credential.
// Obtain an address from ParseFigmaAddress before using it as a link.
type FigmaAddress struct {
	FileKey string
	NodeID  string
}

// Ref returns the canonical Gantry citation for the node.
func (a FigmaAddress) Ref() string { return "@figma:" + a.FileKey + "/" + a.NodeID }

// URL is the canonical HTTPS link to the node in Figma.
func (a FigmaAddress) URL() string {
	u := url.URL{Scheme: "https", Host: "www.figma.com", Path: "/design/" + a.FileKey}
	u.RawQuery = url.Values{"node-id": {strings.ReplaceAll(a.NodeID, ":", "-")}}.Encode()
	return u.String()
}

// InvalidFigmaAddressError reports a fixed, corrective reason without including
// the original input, which could contain credentials or private sharing data.
type InvalidFigmaAddressError struct{ Reason string }

// Error describes how to supply a valid design-node citation.
func (e *InvalidFigmaAddressError) Error() string {
	return e.Reason + ". Use @figma:<fileKey>/<nodeId> (such as @figma:ExampleKey/1:2) or a Figma HTTPS design URL without credentials"
}

var figmaKeyPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)
var figmaNodePattern = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

// ParseFigmaAddress accepts a complete Gantry citation or Figma design/file URL.
// It validates the same address shape as Starboard's comp sources without
// making a network request; a valid shape does not prove the node exists.
func ParseFigmaAddress(address string) (FigmaAddress, error) {
	if strings.ContainsFunc(address, unicode.IsSpace) {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma address must be a standalone URL or citation without raw whitespace"}
	}
	if id, ok := strings.CutPrefix(address, "@figma:"); ok {
		key, node, _ := strings.Cut(id, "/")
		return figmaIdentity(key, node)
	}
	u, err := url.Parse(address)
	if err != nil {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL cannot be parsed"}
	}
	if u.Scheme != "https" || (u.Host != "www.figma.com" && u.Host != "figma.com") || u.User != nil || u.Fragment != "" {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL must use its HTTPS host without credentials, port or fragment"}
	}
	parts := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if (len(parts) != 2 && len(parts) != 3) || (parts[0] != "design" && parts[0] != "file") {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL must name a design or file key"}
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL query cannot be parsed"}
	}
	for key := range query {
		// Copying a design address can include these Figma UI/share options.
		switch key {
		case "node-id", "t", "m", "mode", "viewport", "scaling", "page-id", "p", "type", "starting-point-node-id", "show-proto-sidebar", "hide-ui":
		default:
			return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL contains an unsupported query parameter"}
		}
	}
	ids := query["node-id"]
	if len(ids) != 1 {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma URL needs exactly one node-id"}
	}
	return figmaIdentity(parts[1], strings.ReplaceAll(ids[0], "-", ":"))
}

// IsFigmaURL identifies a Figma-host URL candidate, including malformed paths
// and credentialed addresses that need a diagnostic. ParseFigmaAddress remains
// the only validation boundary.
func IsFigmaURL(address string) bool {
	if strings.ContainsFunc(address, unicode.IsSpace) {
		return false
	}
	if !strings.Contains(address, "://") && !strings.HasPrefix(address, "//") {
		return false
	}
	u, err := url.Parse(address)
	if err == nil {
		return u.Hostname() == "www.figma.com" || u.Hostname() == "figma.com"
	}
	return strings.HasPrefix(address, "https://www.figma.com/") || strings.HasPrefix(address, "https://figma.com/")
}

func figmaIdentity(key, node string) (FigmaAddress, error) {
	if !figmaKeyPattern.MatchString(key) {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma file key must contain ASCII letters and digits"}
	}
	if !figmaNodePattern.MatchString(node) {
		return FigmaAddress{}, &InvalidFigmaAddressError{Reason: "The Figma node ID must contain two numeric parts separated by a colon"}
	}
	return FigmaAddress{FileKey: key, NodeID: node}, nil
}
