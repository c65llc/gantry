// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

export default { stories: ['./*.stories.@(ts|tsx)'], framework: '@storybook/web-components-vite', addons: ['@storybook/addon-docs'], features: { componentsManifest: true }, core: { disableTelemetry: true } };
