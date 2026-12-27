import '@fontsource-variable/host-grotesk';
import '#web/app.css';
import { mount } from 'svelte';
import App from './App.svelte';

document.documentElement.dataset.theme = new URLSearchParams(location.search).get('theme') ?? '';
mount(App, { target: document.body });
