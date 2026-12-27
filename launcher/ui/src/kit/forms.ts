import { applyAction, open, page, post, refreshAll, type ActionResult } from './pages.svelte.ts';

export type SubmitFunction = (input: {
	action: URL;
	formData: FormData;
	formElement: HTMLFormElement;
	submitter: HTMLElement | null;
	cancel: () => void;
}) =>
	| void
	| ((after: {
			action: URL;
			formData: FormData;
			formElement: HTMLFormElement;
			result: ActionResult;
			update: (options?: { reset?: boolean }) => Promise<void>;
	  }) => void | Promise<void>);

/** Sends a form as SvelteKit would, to an action that runs here. */
export async function send(e: SubmitEvent, submit?: SubmitFunction) {
	const [formElement, submitter] = [e.target as HTMLFormElement, e.submitter];
	e.preventDefault();
	const to = submitter?.getAttribute('formaction') ?? formElement.getAttribute('action') ?? '';
	const action = new URL(to, page.url);
	const formData = new FormData(formElement, submitter);
	if (formElement.getAttribute('method')?.toLowerCase() !== 'post') {
		action.search = String(new URLSearchParams(formData as unknown as Record<string, string>));
		return open(action.href, { replace: true });
	}
	let cancelled = false;
	const given = { action, formData, formElement };
	const after = submit?.({ ...given, submitter, cancel: () => (cancelled = true) });
	if (cancelled) return;
	const result = await post(action.href, formData);
	const update = async ({ reset = true } = {}) => {
		if (result.type === 'success') {
			if (reset) formElement.reset();
			await refreshAll();
		}
		if (action.pathname === page.url.pathname || result.type === 'redirect' || result.type === 'error')
			await applyAction(result);
	};
	await (after ? after({ ...given, result, update }) : update());
}

export const enhance = (submit?: SubmitFunction) => (form: HTMLFormElement) => {
	const listen = (e: SubmitEvent) => void send(e, submit);
	form.addEventListener('submit', listen);
	return () => form.removeEventListener('submit', listen);
};

/** Of what bridge.ts answers to lib/upload.ts. */
export const deserialize = <Success, Failure>(text: string) =>
	JSON.parse(text) as
		| { type: 'success'; data?: Success }
		| { type: 'failure'; data?: Failure }
		| { type: 'redirect' | 'error' };
