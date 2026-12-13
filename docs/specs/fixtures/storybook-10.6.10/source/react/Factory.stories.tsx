import preview from './preview';
import { Button } from './Button';
const meta = preview.meta({ title: 'Fixture/FactoryButton', component: Button, args: { label: 'Factory continue' } });
export default meta;
export const Default = meta.story({});
export const Disabled = meta.story({ name: 'Factory unavailable', args: { disabled: true } });
