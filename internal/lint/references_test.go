// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package lint

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/c65llc/gantry/internal/project"
)

// siblings is a project beside a Starboard and an Airframe one, whose ruling has body.
func siblings(t *testing.T, body string) *project.Project {
	t.Helper()
	m := clean()
	m["starboard.yaml"] = []byte("version: 1\n")
	m["docs/flows/screens.yaml"] = []byte(`screens:
  cart.main:
    title: Your cart
    status: {web: shipped, ios: proposed}
    states: [ready, empty]
    layout: [{region: list}, {region: checkout-bar}]
  cart.review: {status: proposed}
widgets:
  price-card: {title: Price card, layout: [{region: price}]}
`)
	m["airframe.yaml"] = []byte("version: 1\n")
	m["design-system/tokens/a.tokens.json"] = []byte(`{"cart-row-target-height": {"$value": "44px"}, "ink": {"$value": "#111"}}`)
	m["design-system/components/button.yaml"] = []byte("id: button\nnoun: Button\ndescription: The one action.\n")
	m["design-system/components/list-row.yaml"] = []byte("id: list-row\n")
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", body+"\n"))
	p, _, err := project.Load(m)
	require.NoError(t, err)
	return p
}

func TestReferencesSayWhatASiblingHolds(t *testing.T) {
	got := References(siblings(t, "@token:ink @component:button @component:list-row @screen:cart.main @screen:cart.review~x @screen:cart.main~empty#list @widget:price-card @ruling:tab-bar"))
	assert.Equal(t, Reference{Facts: []project.Fact{{Label: "Value", Value: "#111", Color: "#111"}}}, got["@token:ink"])
	assert.Equal(t, Reference{Title: "Button", Facts: []project.Fact{{Label: "Description", Value: "The one action."}}}, got["@component:button"])
	assert.Equal(t, Reference{}, got["@component:list-row"])
	assert.Equal(t, Reference{Title: "Your cart", Facts: []project.Fact{{Label: "Status", Value: "ios proposed, web shipped"}}}, got["@screen:cart.main"])
	assert.Equal(t, Reference{Title: "Your cart", Facts: []project.Fact{
		{Label: "Region", Value: "list"}, {Label: "State", Value: "empty"}, {Label: "Status", Value: "ios proposed, web shipped"},
	}}, got["@screen:cart.main~empty#list"])
	assert.Equal(t, Reference{Title: "Price card"}, got["@widget:price-card"])
	assert.NotContains(t, got, "@ruling:tab-bar", "the ledger's own records are in the model already")
}

func TestReferencesSuggestTheNearestName(t *testing.T) {
	for _, c := range [][2]string{
		{"@token:cart-row-min-height", "@token:cart-row-target-height"},
		{"@token:cart.row.target.height", "@token:cart-row-target-height"},
		{"@token:shadow", ""},
		{"@component:buton", "@component:button"},
		{"@screen:cart.mian~empty", "@screen:cart.main"},
		{"@screen:cart.reveiw#list", "@screen:cart.review"},
		{"@screen:cart.main~emty", "@screen:cart.main~empty"},
		{"@screen:cart.main~loading", ""},
		{"@screen:cart.main#chekout-bar", "@screen:cart.main#checkout-bar"},
		{"@screen:cart.main#footer", ""},
		{"@widget:price-crd", "@widget:price-card"},
		{"@widget:price-card#prise", "@widget:price-card#price"},
		{"@ruling:tab-bars", "@ruling:tab-bar"},
		{"@pass:009", ""},
	} {
		ref, want := c[0], c[1]
		t.Run(ref, func(t *testing.T) {
			got, ok := References(siblings(t, ref))[ref]
			require.True(t, ok)
			assert.NotEmpty(t, got.Broken)
			assert.Equal(t, want, got.Nearest)
		})
	}
}

func TestReferencesLeaveOutWhatCannotBeChecked(t *testing.T) {
	m := clean()
	m["docs/design/rulings/tab-bar.md"] = []byte(withBody("tab-bar", "@token:a @screen:x.y\n"))
	p, _, err := project.Load(m)
	require.NoError(t, err)
	assert.Empty(t, References(p))
}
