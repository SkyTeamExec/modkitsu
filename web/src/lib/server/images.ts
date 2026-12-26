import { IMAGES_URL, IMGPROXY_KEY, IMGPROXY_SALT } from '$app/env/private';
import { createHmac } from 'node:crypto';

export type Picture = { avif: string; webp: string };

const sizes = {
	icon: 'rs:fill:96:96',
	logo: 'rs:fill:256:256',
	cover: 'rs:fill:640:360',
	full: 'rs:fit:1600:1200'
};

/** Signed imgproxy URLs of an uploaded image, or null for no image. */
export function picture(sha512: string, size: keyof typeof sizes): Picture | null {
	if (!sha512) return null;
	// The format is part of the URL: a CDN would mix up answers chosen by Accept.
	const url = (format: string) => {
		const path = `/${sizes[size]}/plain/${sha512}@${format}`;
		const signature = createHmac('sha256', IMGPROXY_KEY).update(IMGPROXY_SALT).update(path);
		return `${IMAGES_URL}/${signature.digest('base64url')}${path}`;
	};
	return { avif: url('avif'), webp: url('webp') };
}
