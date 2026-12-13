import { definePreview, setCustomElementsManifest } from '@storybook/web-components-vite';
import manifest from '../web-components-manifest/custom-elements.json';
setCustomElementsManifest(manifest);
export default definePreview({});
