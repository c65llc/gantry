// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

/**
 * Native custom element used only by the integration fixture.
 * @attr {string} label - Visible label.
 * @attr {boolean} disabled - Whether the action is unavailable.
 */
class FixtureButton extends HTMLElement {
  static observedAttributes = ['label', 'disabled'];
  connectedCallback() { this.render(); }
  attributeChangedCallback() { if (this.isConnected) this.render(); }
  render() { const button = document.createElement('button'); button.textContent = this.getAttribute('label') || 'Continue'; button.disabled = this.hasAttribute('disabled'); this.replaceChildren(button); }
}
if (!customElements.get('fixture-button')) customElements.define('fixture-button', FixtureButton);
