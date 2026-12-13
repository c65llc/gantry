// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import React from 'react';
import './tokens.css';
import { definePreview } from '@storybook/react-vite';
export default definePreview({ globalTypes: { appearance: { description: 'Fixture appearance', toolbar: { items: ['light', 'dark'] } } }, initialGlobals: { appearance: 'light' }, decorators: [(Story, context) => { document.documentElement.setAttribute('data-appearance', context.globals.appearance); return <Story />; }] });
