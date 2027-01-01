// The policy (vite.config.ts) refuses every style attribute in the page the server sends, so each one
// is only an error in the console. Without them Svelte sets the styles itself as the page wakes up.
export const unstyled = (html: string) => html.replace(/(<[a-z][^<>]*?) style="[^"]*"/g, '$1');
