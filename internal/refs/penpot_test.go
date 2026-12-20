// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package refs

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	penpotFile  = "12345678-1234-1234-1234-123456789abc"
	penpotPage  = "23456789-1234-1234-1234-123456789abc"
	penpotShape = "3456789a-1234-1234-1234-123456789abc"
	penpotBase  = "https://design.example.test:8443"
)

func TestPenpotDesignAddressesPreservePageAndNormalizeOrigin(t *testing.T) {
	query := "file-id=" + penpotFile + "&page-id=" + penpotPage + "&board-id=" + penpotShape
	for _, s := range []string{
		"@penpot:" + strings.ToUpper(penpotFile) + "/" + penpotShape + "#" + penpotPage,
		penpotBase + "/?screen=workspace&" + query,
		penpotBase + "/#/workspace?" + query + "&layout=layers",
	} {
		a, err := ParsePenpotAddress(s, penpotBase)
		require.NoError(t, err, s)
		assert.Equal(t, penpotFile, a.FileID)
		assert.Equal(t, penpotPage, a.PageID)
		assert.Equal(t, penpotShape, a.ShapeID)
		assert.Equal(t, "@penpot:"+penpotFile+"/"+penpotShape+"#"+penpotPage, a.Ref())
		assert.Equal(t, penpotBase+"/?board-id="+penpotShape+"&file-id="+penpotFile+"&page-id="+penpotPage+"&screen=workspace", a.URL())
	}
	a, err := ParsePenpotAddress("@penpot:"+penpotFile+"/"+penpotShape, "")
	require.NoError(t, err)
	assert.Equal(t, "@penpot:"+penpotFile+"/"+penpotShape, a.Ref())
	assert.Equal(t, "https://design.penpot.app/?board-id="+penpotShape+"&file-id="+penpotFile+"&screen=workspace", a.URL())
	again, err := ParsePenpotAddress(a.URL(), "")
	require.NoError(t, err)
	assert.Equal(t, a, again)
}

func TestPenpotAddressRefusesPrivateOrAmbiguousLinks(t *testing.T) {
	query := "screen=workspace&file-id=" + penpotFile + "&page-id=" + penpotPage + "&board-id=" + penpotShape
	private := "fixture-private-value"
	for _, s := range []string{
		"@penpot:" + penpotFile + "/bad", "@penpot:" + penpotFile + "/" + penpotShape + "#bad",
		"@penpot:" + penpotFile + "/" + penpotShape + "#",
		penpotBase + "/?" + query + "&token=" + private,
		"https://" + private + "@design.example.test:8443/?" + query,
		"https://other.example.test/?" + query,
		penpotBase + "/app/?" + query, penpotBase + "/?" + query + "#/workspace",
		penpotBase + "/?" + query + "&board-id=" + penpotShape,
		penpotBase + "/?screen=workspace&file-id=" + penpotFile,

		penpotBase + "/?" + query + "&layout=" + private,
		penpotBase + "/?" + query + "&update-layout=" + private,
		penpotBase + "/?" + query + " @ruling:demo",
	} {
		_, err := ParsePenpotAddress(s, penpotBase)
		require.Error(t, err, s)
		assert.NotContains(t, err.Error(), private)
	}
	for _, invalid := range []string{"http://remote.example.test", "https://user:" + private + "@design.example.test", "https://example.test/?token=" + private, "https://example.test/app", "https://example.test:99999"} {
		_, err := ParsePenpotOrigin(invalid)
		require.Error(t, err)
		assert.NotContains(t, err.Error(), private)
	}
	assert.Equal(t, "http://127.0.0.1:9001", mustPenpotOrigin(t, "http://127.0.0.1:9001/"))
	assert.Equal(t, "https://design.example.test", mustPenpotOrigin(t, "https://DESIGN.example.test:443"))
	assert.Equal(t, "http://[::1]", mustPenpotOrigin(t, "http://[::1]:80"))
}

func mustPenpotOrigin(t *testing.T, origin string) string {
	t.Helper()
	value, err := ParsePenpotOrigin(origin)
	require.NoError(t, err)
	return value
}

func TestDesignAddressProviderSeamAndCitationOffsets(t *testing.T) {
	penpot := "@penpot:" + penpotFile + "/" + penpotShape
	f, err := ParseDesignAddress("@figma:TestFile/1:2", "")
	require.NoError(t, err)
	assert.Equal(t, "figma", f.Provider)
	assert.Equal(t, "TestFile", f.File)
	assert.Equal(t, "@figma:TestFile/1:2", f.Citation)
	p, err := ParseDesignAddress(penpot+"#"+penpotPage, penpotBase)
	require.NoError(t, err)
	assert.Equal(t, "penpot", p.Provider)
	assert.Equal(t, penpotPage, p.Page)
	assert.Equal(t, penpotShape, p.Shape)
	assert.Equal(t, penpot+"#"+penpotPage, p.Citation)
	text := "See **" + penpot + "#" + penpotPage + "**, @figma:TestFile/1:2 and @penpot:missing. `" + penpot + "`"
	r := Find([]byte(text), "")
	require.Len(t, r, 3)
	assert.Equal(t, "penpot", r[0].Kind)
	assert.Equal(t, penpot+"#"+penpotPage, text[r[0].Offset:r[0].Offset+len("@penpot:")+len(r[0].ID)])
	assert.Equal(t, "figma", r[1].Kind)
	assert.Equal(t, "missing", r[2].ID)
}

func TestPenpotCandidateAndProviderFailures(t *testing.T) {
	for _, text := range []string{
		penpotBase + "/?screen=workspace",
		penpotBase + "/#/workspace?file-id=invalid",
		"https://[invalid/?screen=workspace",
	} {
		assert.True(t, IsPenpotURL(text), text)
	}
	for _, text := range []string{
		"@penpot:" + penpotFile + "/" + penpotShape,
		penpotBase + "/?screen=workspace prose",
		"https://[invalid/",
		penpotBase + "/?screen=dashboard",
	} {
		assert.False(t, IsPenpotURL(text), text)
	}
	for _, text := range []string{"@figma:bad/1", "@penpot:bad/1", "ordinary text"} {
		_, err := ParseDesignAddress(text, "")
		require.Error(t, err)
	}
	_, err := ParsePenpotAddress("@penpot:"+penpotFile+"/"+penpotShape, "http://remote.example.test")
	require.Error(t, err)
	for _, address := range []string{
		penpotBase + "/#/dashboard?file-id=" + penpotFile,
		penpotBase + "/?screen=workspace&bad=%",
		penpotBase + "/?screen=dashboard&file-id=" + penpotFile,
		penpotBase + "/?screen=workspace&file-id=bad&board-id=" + penpotShape,
	} {
		_, err := ParsePenpotAddress(address, penpotBase)
		require.Error(t, err)
	}
	for _, address := range []string{"https://[invalid/", "https://bad_host.test", "https://" + strings.Repeat("a", 254)} {
		_, err := ParsePenpotOrigin(address)
		require.Error(t, err)
	}
}
