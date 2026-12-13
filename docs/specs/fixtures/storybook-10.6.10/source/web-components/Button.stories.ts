// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Meta, StoryObj } from '@storybook/web-components-vite';
import { html } from 'lit';
import './fixture-button';
const meta = { title: 'Fixture/WebButton', component: 'fixture-button', tags: ['autodocs'], render: ({ label, disabled }) => html`<fixture-button label=${label} ?disabled=${disabled}></fixture-button>`, args: { label: 'Continue', disabled: false }, argTypes: { label: { control: 'text' }, disabled: { control: 'boolean' } } } satisfies Meta;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Disabled: Story = { name: 'Unavailable action', args: { disabled: true } };
