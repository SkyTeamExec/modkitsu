import type { SubmitFunction } from '$app/forms';
import { tick } from 'svelte';
import { toast } from '#lib/toast.svelte.ts';

/** What to say at a field: the detail of a problem that has one of its codes. */
export const at = (problem: { code: string; detail: string } | undefined, ...codes: string[]) =>
	problem && codes.includes(problem.code) ? problem.detail : undefined;

/**
 * For `enhance`: keeps what was typed unless `reset`, ignores a second click, confirms success
 * with a toast and moves focus to the first field that needs a correction.
 */
export function submit(done = '', { reset = false } = {}): SubmitFunction {
	return ({ formElement, cancel }) => {
		if (formElement.ariaBusy) return cancel();
		formElement.ariaBusy = 'true';
		return async ({ result, update }) => {
			formElement.ariaBusy = null;
			if (result.type === 'error') {
				// The error page would throw away what was typed.
				toast('This is not working right now. Nothing was saved; try again soon.');
				return;
			}
			// Following it would throw away what was typed.
			if (result.type === 'redirect' && result.location.startsWith('/signin')) {
				toast('Session ended; sign in in another tab, then send again');
				return;
			}
			await update({ reset });
			// SvelteKit leaves the form as it is after a redirect, even one to the same page.
			if (reset && result.type === 'redirect') formElement.reset();
			if (result.type === 'failure') {
				await tick();
				formElement.querySelector<HTMLElement>('[aria-invalid]')?.focus();
			} else if (done && (result.type === 'success' || result.type === 'redirect')) toast(done);
		};
	};
}
