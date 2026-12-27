import '@fontsource-variable/host-grotesk';
import '#web/app.css';
import { mount } from 'svelte';

const asked = new URLSearchParams(location.search);
document.documentElement.dataset.theme = asked.get('theme') ?? '';
// The installer for Windows is this program too: see app/src/setup.rs.
const { default: Page } = asked.has('setup') ? await import('./Setup.svelte') : await import('./App.svelte');
mount(Page, { target: document.body });
