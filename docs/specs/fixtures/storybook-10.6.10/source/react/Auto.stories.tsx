import type { Meta, StoryObj } from '@storybook/react-vite';
import { Button } from './Button';
const meta = { component: Button, args: { label: 'Auto title fixture' } } satisfies Meta<typeof Button>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Playable: Story = { play: async ({ canvasElement }) => { const button = canvasElement.querySelector('button'); if (!button) throw new Error('Fixture button missing'); button.setAttribute('data-play', 'done'); } };
