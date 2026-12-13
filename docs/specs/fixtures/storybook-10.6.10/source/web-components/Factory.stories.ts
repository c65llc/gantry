// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import preview from './preview';
import { html } from 'lit';
import './fixture-button';
const meta = preview.meta({ title: 'Fixture/WebFactoryButton', component: 'fixture-button', render: ({ label, disabled }) => html`<fixture-button label=${label} ?disabled=${disabled}></fixture-button>`, args: { label: 'Web factory continue', disabled: false } });
export default meta;
export const Default = meta.story({});
export const Disabled = meta.story({ name: 'Web factory unavailable', args: { disabled: true } });
