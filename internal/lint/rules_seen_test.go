// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

const seenManifest = "docs/design/evidence/manifest.yaml"

// frameYAML is a manifest entry for frame id on platform in pass.
func frameYAML(id, platform, pass string) string { return deviceFrameYAML(id, platform, "", pass) }

// deviceFrameYAML is a manifest entry for frame id on platform and device
// in pass.
func deviceFrameYAML(id, platform, device, pass string) string {
	dev := ""
	if device != "" {
		dev = ", device: " + device
	}
	return "  - {id: " + id + ", sha256: " + strings.Repeat("a", 64) + ", bytes: 1, mime: image/png, platform: " + platform + dev +
		", appearance: light, pass: \"" + pass + "\"}\n"
}

// seenProject is clean() with tab-bar at status, citing the frames in an
// amendment, and the manifest listing frames.
func seenProject(status string, cites []string, frames ...string) project.MemFS {
	m := clean()
	r := strings.Replace(cleanRuling, "status: ruled", "status: "+status, 1)
	if len(cites) > 0 {
		r = strings.Replace(r, "---\nBody.", "amendments:\n  - {date: 2026-12-01, summary: s, replaces: none, evidence: ["+strings.Join(cites, ", ")+"]}\n---\nBody.", 1)
	}
	m["docs/design/rulings/tab-bar.md"] = []byte(r)
	m[seenManifest] = []byte("frames:\n" + strings.Join(frames, ""))
	if len(frames) == 0 {
		m[seenManifest] = []byte("frames: []\n")
	}
	return m
}

func TestShippedUnseenRulings(t *testing.T) {
	base := seenProject("proposed", nil, frameYAML("old-ios", "ios", "001"))

	res := lintAgainst(t, seenProject("ruled", nil, frameYAML("old-ios", "ios", "001")), base)
	got := only(res, ShippedUnseen)
	require.Len(t, got, 1)
	assert.Equal(t, "docs/design/rulings/tab-bar.md", got[0].File)
	assert.Equal(t, "ruling tab-bar moved from proposed to ruled with no new frame of it on ios: capture the build, record it with gantry evidence add, and cite the frame in an amendment's evidence", got[0].Message)
	assert.Equal(t, 1, row(t, res, ShippedUnseen).Examined)

	res = lintAgainst(t, seenProject("ruled", []string{"old-ios"}, frameYAML("old-ios", "ios", "001")), base)
	got = only(res, ShippedUnseen)
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "on ios (it cites only old-ios, from before)")

	head := seenProject("ruled", []string{"old-ios", "new-ios", "gone"}, frameYAML("old-ios", "ios", "001"), frameYAML("new-ios", "ios", "002"))
	assert.Empty(t, only(lintAgainst(t, head, base), ShippedUnseen))

	// Already ruled at the fork point, or still proposed: nothing moved.
	ruled := seenProject("ruled", nil)
	assert.Empty(t, only(lintAgainst(t, ruled, ruled), ShippedUnseen))
	assert.Empty(t, only(lintAgainst(t, base, base), ShippedUnseen))
}

func TestShippedUnseenAsksAnNACellWithAnAppAnswer(t *testing.T) {
	withApp := func(m map[string][]byte) map[string][]byte {
		m["docs/design/rulings/tab-bar.md"] = []byte(strings.Replace(string(m["docs/design/rulings/tab-bar.md"]),
			`web: "n/a: web has no tab bar"`, `web: {default: "n/a: web has no tab bar", apps: {tasks: Five destinations}}`, 1))
		return m
	}
	base := withApp(seenProject("proposed", nil))
	head := withApp(seenProject("ruled", nil))
	got := only(lintAgainst(t, head, base), ShippedUnseen)
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "on ios, web:")
}

func TestShippedUnseenExcusesUncapturedPlatforms(t *testing.T) {
	base := seenProject("proposed", nil)
	head := seenProject("ruled", nil)
	head["gantry.yaml"] = []byte(cleanConfig + "evidence:\n  uncaptured:\n    ios: No capture harness yet.\n")
	assert.Empty(t, only(lintAgainst(t, head, base), ShippedUnseen))
}

const seenScreens = "screens:\n  home:\n    status: STATUS\n  list:\n    status: {web: proposed}\n"

// withScreens adds a Starboard registry whose home screen has status.
func withScreens(m project.MemFS, status, extra string) project.MemFS {
	m["starboard.yaml"] = []byte("version: 1\n")
	m["docs/flows/screens.yaml"] = []byte(strings.Replace(seenScreens, "STATUS", status, 1) + extra)
	return m
}

func TestShippedUnseenScreens(t *testing.T) {
	base := withScreens(seenProject("ruled", nil), "proposed", "")
	head := withScreens(seenProject("ruled", nil), "shipped", "  fresh: {}\n")
	res := lintAgainst(t, head, base)
	got := only(res, ShippedUnseen)
	require.Len(t, got, 1, got)
	assert.Equal(t, "docs/flows/screens.yaml", got[0].File)
	assert.Equal(t, "screens.home.status", got[0].Path)
	assert.Equal(t, "screen home moved to shipped on web, ios with no new capture of it: run starboard capture --pass <pass> to record one", got[0].Message)
	assert.Equal(t, 2, row(t, res, ShippedUnseen).Examined, "home on web and ios; list and fresh did not move")

	// starboard capture's frames see it; a frame of another screen or platform does not.
	head = withScreens(seenProject("ruled", nil,
		deviceFrameYAML("002-web-home-web-wide", "web", "web-wide", "002"),
		frameYAML("002-web-home", "ios", "002"),
		deviceFrameYAML("002-ios-homepage-phone", "ios", "phone", "002"),
		deviceFrameYAML("002-ios-home-detail-phone", "ios", "phone", "002"), // home.detail's, not home's
	), "shipped", "")
	got = only(lintAgainst(t, head, base), ShippedUnseen)
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Message, "on ios with no new capture")

	head = withScreens(seenProject("ruled", nil, frameYAML("002-ios-home", "ios", "002")), "shipped", "")
	head["gantry.yaml"] = []byte(cleanConfig + "evidence:\n  uncaptured:\n    web: Manual for now.\n")
	assert.Empty(t, only(lintAgainst(t, head, base), ShippedUnseen))

	// Without a registry at the fork point there is nothing to compare.
	assert.Empty(t, only(lintAgainst(t, head, seenProject("ruled", nil)), ShippedUnseen))
}

func TestShippedUnseenRequiresActualCaptures(t *testing.T) {
	design := func(id, platform string) string {
		return strings.Replace(frameYAML(id, platform, "002"), "}\n",
			", source: figma, figma: {file: DesignKey, node: '1:2', version: '123'}}\n", 1)
	}
	ruleBase := seenProject("proposed", nil)
	ruleHead := seenProject("ruled", []string{"designed"}, design("designed", "ios"))
	result := lintAgainst(t, ruleHead, ruleBase)
	require.Len(t, only(result, ShippedUnseen), 1)
	assert.Empty(t, only(result, "frame-unresolved"))

	// A design reference alone supplies no old-capture hint either.
	result = lintAgainst(t, ruleHead, seenProject("proposed", nil, design("designed", "ios")))
	findings := only(result, ShippedUnseen)
	require.Len(t, findings, 1)
	assert.NotContains(t, findings[0].Message, "from before")

	capture := strings.Replace(frameYAML("actual", "ios", "002"), "}\n", ", source: capture}\n", 1)
	ruleHead = seenProject("ruled", []string{"designed", "actual"}, design("designed", "ios"), capture)
	assert.Empty(t, only(lintAgainst(t, ruleHead, ruleBase), ShippedUnseen))

	screenBase := withScreens(seenProject("ruled", nil), "proposed", "")
	screenHead := withScreens(seenProject("ruled", nil,
		design("002-ios-home", "ios"), frameYAML("002-web-home", "web", "002")), "shipped", "")
	findings = only(lintAgainst(t, screenHead, screenBase), ShippedUnseen)
	require.Len(t, findings, 1)
	assert.Contains(t, findings[0].Message, "on ios with no new capture")
}
