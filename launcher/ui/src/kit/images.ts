// In place of web/src/lib/server/images.ts, whose addresses only the site can sign.
import type { Picture } from '#web/lib/shapes.ts';
import { app } from '../state.svelte.ts';

/** One address for both formats. */
export const iconAt = (url: string): Picture => ({ avif: url, webp: url });
export const picture = (sha512: string, size: string): Picture | null =>
	sha512 ? iconAt(`${app.site}/launcher/icon/${sha512}?size=${size}`) : null;
/** An image of somebody else becomes a link: loading it would tell its host who reads the page. */
export const outside = (): null => null;
/** Of Modrinth, whose pictures the search shows too. */
export const remote = (url: string): Picture | null => (url ? iconAt(url) : null);
export const shared = (): null => null;
