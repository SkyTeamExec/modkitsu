import { fail } from '@sveltejs/kit';
import { encode } from 'uqr';
import { api, attempt, forwardSession, ok } from '#lib/server/api.ts';
import { read } from '#lib/server/form.ts';
import { signedIn } from '#lib/server/session.ts';

/** The key as text and as a QR code: one SVG path, made here so that no other site sees it. */
function enrolment(url: string) {
	const secret = URL.canParse(url) ? new URL(url).searchParams.get('secret') : null;
	if (!url.startsWith('otpauth://totp/') || !secret || url.length > 500) return undefined;
	const { data, size } = encode(url, { border: 2 });
	const path = data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? `M${x} ${y}h1v1h-1z` : [])));
	return { url, secret, size, path: path.join('') };
}

const sixDigits = (value: string) =>
	/^\d{6}$/.test(value.replace(/\s/g, '')) ? value.replace(/\s/g, '') : null;
const notSixDigits = { status: 422, code: 'invalid_code', detail: 'The code has six digits.' };

export async function load(event) {
	await event.parent();
	return { sessions: (await ok(api(event).GET('/v1/me/sessions'))).items };
}

export const actions = {
	// One session, or without an id all but this one.
	end: async (event) => {
		const { csrf } = await signedIn(event);
		const { id } = read(await event.request.formData(), 'id');
		const { problem } = await attempt(
			id
				? api(event).DELETE('/v1/me/sessions/{id}', { params: { header: csrf, path: { id } } })
				: api(event).DELETE('/v1/me/sessions', { params: { header: csrf } })
		);
		// It ended in the meantime, which is what was asked for.
		if (problem && problem.status !== 404) return fail(problem.status, { ending: problem });
	},
	start: async (event) => {
		const { csrf } = await signedIn(event);
		const { data, problem } = await attempt(api(event).POST('/v1/me/mfa/totp', { params: { header: csrf } }));
		if (problem) return fail(problem.status, { problem });
		return { setup: enrolment(data!.otpauth_url) };
	},
	confirm: async (event) => {
		const { csrf } = await signedIn(event);
		const { code, url } = read(await event.request.formData(), 'code', 'url');
		// The form carries the key, so that a wrong code does not mean scanning again.
		const setup = enrolment(url);
		const digits = sixDigits(code);
		if (!digits) return fail(422, { problem: notSixDigits, setup });
		const call = api(event).POST('/v1/me/mfa/totp/confirm', {
			params: { header: csrf },
			body: { code: digits }
		});
		const { problem } = await attempt(call);
		if (problem) return fail(problem.status, { problem, setup });
		forwardSession((await call).response, event.cookies);
	},
	disable: async (event) => {
		const { csrf } = await signedIn(event);
		const digits = sixDigits(read(await event.request.formData(), 'code').code);
		if (!digits) return fail(422, { problem: notSixDigits });
		const { problem } = await attempt(
			api(event).DELETE('/v1/me/mfa/totp', { params: { header: csrf }, body: { code: digits } })
		);
		if (problem) return fail(problem.status, { problem });
	}
};
