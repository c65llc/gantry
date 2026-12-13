// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import type { Meta, StoryObj } from '@storybook/react-vite';
import { Button } from './Button';
const meta = { id: 'stable-button', title: 'Fixture/IdentityButton', component: Button, includeStories: ['Primary'], args: { label: 'Stable identity' } } satisfies Meta<typeof Button>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Primary: Story = { name: 'Friendly label' };
export const Excluded: Story = { args: { label: 'Excluded' } };
export const Helper = { label: 'Not a story' };
