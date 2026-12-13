// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

import { definePreview, setCustomElementsManifest } from '@storybook/web-components-vite';
import manifest from '../web-components-manifest/custom-elements.json';
setCustomElementsManifest(manifest);
export default definePreview({});
