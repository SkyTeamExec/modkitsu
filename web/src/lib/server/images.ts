import { IMAGES_URL, IMGPROXY_KEY, IMGPROXY_SALT } from '$app/env/private';
import { createHmac } from 'node:crypto';
import type { Card } from '#lib/seo.ts';

export type Picture = { avif: string; webp: string };

const sizes = {
	icon: 'rs:fill:96:96',
	logo: 'rs:fill:256:256',
	cover: 'rs:fill:640:360',
	full: 'rs:fit:1600:1200',
	share: 'rs:fill:1200:630'
};

// The format is part of the URL: a CDN would mix up answers chosen by Accept.
function signed(sha512: string, size: keyof typeof sizes, format: string) {
	return sign(`/${sizes[size]}/plain/own:${sha512}@${format}`);
}
function sign(path: string) {
	const signature = createHmac('sha256', IMGPROXY_KEY).update(IMGPROXY_SALT).update(path);
	return `${IMAGES_URL}/${signature.digest('base64url')}${path}`;
}

/** Signed imgproxy URLs of an uploaded image, or null for no image. */
export function picture(sha512: string, size: keyof typeof sizes): Picture | null {
	if (!sha512) return null;
	return { avif: signed(sha512, size, 'avif'), webp: signed(sha512, size, 'webp') };
}

/** An image from elsewhere, fetched and made smaller by imgproxy. It keeps its format: a drawing (SVG)
 * would otherwise grow to the full width. Null when the address is too long for one of ours. */
export function outside(url: string): string | null {
	return url.length > 2000 ? null : sign(`/rs:fit:1600:0/${Buffer.from(url).toString('base64url')}`);
}

/** An image from elsewhere, cut to a size of ours, or null for no image. */
export function remote(url: string, size: keyof typeof sizes): Picture | null {
	if (!url || url.length > 2000) return null;
	const path = `/${sizes[size]}/${Buffer.from(url).toString('base64url')}`;
	return { avif: sign(`${path}.avif`), webp: sign(`${path}.webp`) };
}

/** What a shared link shows of a project: its first screenshot, or else its icon. As JPEG or PNG,
 * since not every place that shows links reads newer formats. */
export function shared(title: string, icon: string, screenshot = ''): Card | null {
	if (screenshot)
		return {
			url: signed(screenshot, 'share', 'jpg'),
			width: 1200,
			height: 630,
			alt: `Screenshot of ${title}`
		};
	if (icon) return { url: signed(icon, 'logo', 'png'), width: 256, height: 256, alt: `Icon of ${title}` };
	return null;
}
