import type { SubmitFunction } from '$app/forms';
import { refreshAll } from '$app/navigation';
import { tick } from 'svelte';
import { loads } from '#lib/loads.svelte.ts';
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
		loads.now++;
		return async ({ result, update }) => {
			formElement.ariaBusy = null;
			loads.now--;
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

/** For `enhance` of a form that belongs to another page: stays here and loads what it changed. */
export function stay(done = ''): SubmitFunction {
	return ({ formElement, cancel }) => {
		if (formElement.ariaBusy) return cancel();
		formElement.ariaBusy = 'true';
		loads.now++;
		return async ({ result }) => {
			formElement.ariaBusy = null;
			loads.now--;
			if (result.type === 'failure') return toast(result.data?.problem?.detail ?? 'This did not work.');
			if (result.type === 'error') return toast('This is not working right now. Try again soon.');
			if (result.type === 'redirect' && result.location.startsWith('/signin'))
				return toast('Your session ended. Sign in again.');
			formElement.reset();
			await refreshAll();
			if (done) toast(done);
		};
	};
}

/** For a link that opens a dialog where scripts run: false if it should open a tab or window instead. */
export function takes(e: MouseEvent): boolean {
	if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return false;
	e.preventDefault();
	return true;
}
