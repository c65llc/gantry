// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Meta, StoryObj } from '@storybook/react-vite';
import { fn } from 'storybook/test';
import { Button } from './Button';
const meta = { title: 'Fixture/Button', component: Button, tags: ['autodocs'], args: { label: 'Continue', disabled: false, size: 'medium', count: 1, onClick: fn() }, argTypes: { size: { control: 'select', options: ['small', 'medium'] }, count: { control: { type: 'number', min: 1 } } } } satisfies Meta<typeof Button>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Disabled: Story = { name: 'Unavailable action', args: { disabled: true } };
