// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// DefaultPenpotOrigin is the hosted instance used when no instance is configured.
const DefaultPenpotOrigin = "https://design.penpot.app"

const maxPenpotURLBytes = 4096

// PenpotAddress identifies a shape in one configured instance. It contains no
// authentication material and retains the page when the link supplied it.
type PenpotAddress struct {
	Origin, FileID, PageID, ShapeID string
}

// InvalidPenpotAddressError retains a fixed safe reason without a rejected URL.
type InvalidPenpotAddressError struct{ Reason string }

func (e *InvalidPenpotAddressError) Error() string {
	return e.Reason + ". Configure the Penpot origin and copy a workspace board link without credentials"
}

var (
	penpotUUID      = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
	penpotHostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

// ParsePenpotOrigin validates and normalizes an instance origin. HTTPS is required
// except for explicitly loopback HTTP development instances. A missing setting
// selects DefaultPenpotOrigin. Paths, queries, fragments and credentials are refused.
func ParsePenpotOrigin(address string) (string, error) {
	if address == "" {
		return DefaultPenpotOrigin, nil
	}
	u, err := parsePenpotURL(address)
	if err != nil {
		return "", err
	}
	if !penpotRootPath(u) || u.ForceQuery || u.RawQuery != "" || strings.Contains(address, "#") {
		return "", &InvalidPenpotAddressError{"The Penpot base URL must contain only the instance origin"}
	}
	return penpotOrigin(u)
}

// Ref returns the credential-free typed citation. A page suffix preserves
// the selection from a copied workspace URL.
func (a PenpotAddress) Ref() string {
	ref := "@penpot:" + a.FileID + "/" + a.ShapeID
	if a.PageID != "" {
		ref += "#" + a.PageID
	}
	return ref
}

// URL returns the canonical Penpot 2.20 workspace link for a validated
// address. With no page, the file opens using the host's page selection.
func (a PenpotAddress) URL() string {
	query := url.Values{"screen": {"workspace"}, "file-id": {a.FileID}, "board-id": {a.ShapeID}}
	if a.PageID != "" {
		query.Set("page-id", a.PageID)
	}
	return a.Origin + "/?" + query.Encode()
}

// ParsePenpotAddress accepts the workspace board link used by Penpot's Copy link to
// board action. The file and shape UUIDs must occur exactly once; the page is optional.
// No request or credential lookup occurs; the instance must match baseOrigin.
func ParsePenpotAddress(address, baseOrigin string) (PenpotAddress, error) {
	configured, err := ParsePenpotOrigin(baseOrigin)
	if err != nil {
		return PenpotAddress{}, err
	}
	if id, ok := strings.CutPrefix(address, "@penpot:"); ok {
		file, shape, split := strings.Cut(id, "/")
		shape, page, pagePresent := strings.Cut(shape, "#")
		if !split || !penpotUUID.MatchString(file) || !penpotUUID.MatchString(shape) || (pagePresent && !penpotUUID.MatchString(page)) {
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot citation must contain a file and shape UUID, with an optional page UUID"}
		}
		return PenpotAddress{Origin: configured, FileID: strings.ToLower(file), PageID: strings.ToLower(page), ShapeID: strings.ToLower(shape)}, nil
	}
	u, err := parsePenpotURL(address)
	if err != nil {
		return PenpotAddress{}, err
	}
	actual, err := penpotOrigin(u)
	if err != nil {
		return PenpotAddress{}, err
	}
	if actual != configured {
		return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot board URL is outside the configured instance"}
	}
	if !penpotRootPath(u) || u.ForceQuery {
		return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot board URL must use the instance root"}
	}
	// Penpot 2.20 routes through ?screen=workspace; older installations
	// use #/workspace. Accept either unambiguous spelling.
	currentRoute := u.RawQuery != ""
	queryText := u.RawQuery
	if currentRoute {
		if strings.Contains(address, "#") {
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace URL mixes query and fragment routes"}
		}
	} else {
		route, fragmentQuery, ok := strings.Cut(u.EscapedFragment(), "?")
		if !ok || route != "/workspace" {
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot board URL must name a workspace board"}
		}
		queryText = fragmentQuery
	}
	query, err := url.ParseQuery(queryText)
	if err != nil {
		return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace query cannot be parsed"}
	}
	if currentRoute {
		screen := query["screen"]
		if len(screen) != 1 || screen[0] != "workspace" {
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot board URL must name exactly one workspace screen"}
		}
		delete(query, "screen")
	}
	for name, values := range query {
		if len(values) != 1 {
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace query repeats a parameter"}
		}
		switch name {
		case "file-id", "page-id", "board-id", "team-id", "component-id":
			if !penpotUUID.MatchString(values[0]) {
				return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace ID must be a UUID"}
			}
		case "layout":
			switch values[0] {
			case "layers", "assets", "tokens", "design", "prototype", "inspect":
			default:
				return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace layout parameter is unsupported"}
			}
		case "update-layout":
			if values[0] != "" {
				return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace update-layout flag must be empty"}
			}
		default:
			return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace URL contains an unsupported parameter"}
		}
	}
	if query.Get("file-id") == "" || query.Get("board-id") == "" {
		return PenpotAddress{}, &InvalidPenpotAddressError{"The Penpot workspace URL needs file-id and board-id"}
	}
	return PenpotAddress{
		Origin: actual,
		FileID: strings.ToLower(query.Get("file-id")), PageID: strings.ToLower(query.Get("page-id")),
		ShapeID: strings.ToLower(query.Get("board-id")),
	}, nil
}

func parsePenpotURL(address string) (*url.URL, error) {
	if len(address) == 0 || len(address) > maxPenpotURLBytes || strings.ContainsFunc(address, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return nil, &InvalidPenpotAddressError{"The Penpot URL is empty, oversized or contains whitespace"}
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, &InvalidPenpotAddressError{"The Penpot URL cannot be parsed"}
	}
	return u, nil
}

func penpotRootPath(u *url.URL) bool {
	return u.EscapedPath() == "" || u.EscapedPath() == "/"
}

func penpotOrigin(u *url.URL) (string, error) {
	host := strings.ToLower(u.Hostname())
	if !validPenpotHostname(host) || u.User != nil || u.Opaque != "" || strings.HasSuffix(u.Host, ":") {
		return "", &InvalidPenpotAddressError{"The Penpot URL must have a host and no credentials"}
	}
	if u.Scheme != "https" && (u.Scheme != "http" || (host != "localhost" && !net.ParseIP(host).IsLoopback())) {
		return "", &InvalidPenpotAddressError{"The Penpot instance requires HTTPS or explicit loopback HTTP"}
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", &InvalidPenpotAddressError{"The Penpot instance port is invalid"}
		}
		if (u.Scheme == "https" && n == 443) || (u.Scheme == "http" && n == 80) {
			port = ""
		} else {
			port = strconv.Itoa(n)
		}
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host, nil
}

// validPenpotHostname accepts IP literals and canonical DNS labels (including
// punycode) without looking up a host. Scoped IPv6 addresses and malformed
// host names are refused before any later network stage sees them.
func validPenpotHostname(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !penpotHostLabel.MatchString(label) {
			return false
		}
	}
	return true
}
