import { staff } from '#lib/server/session.ts';

export async function load(event) {
	await staff(event);
}
