import { deserialize } from '$app/forms';

export type Progress = { text: string; percent?: number };

/** Calls a form action of the current page. */
async function action(name: string, fields: Record<string, string>) {
	const body = new FormData();
	for (const [key, value] of Object.entries(fields)) body.set(key, value);
	const response = await fetch(`?/${name}`, {
		method: 'POST',
		body,
		headers: { accept: 'application/json', 'x-sveltekit-action': 'true' }
	});
	let result;
	try {
		result = deserialize<Record<string, string>, { problem?: { status: number; detail: string } }>(
			await response.text()
		);
	} catch {
		// A gateway's own error page.
		throw new Error(
			'The server took too long to answer. Press Upload again: what already arrived is not sent twice.'
		);
	}
	if (result.type === 'success') return result.data ?? {};
	if (result.type === 'failure')
		throw new Error(result.data?.problem?.detail, { cause: result.data?.problem?.status });
	throw new Error(result.type === 'redirect' ? 'Your session has ended. Reload the page.' : undefined);
}

/** fetch() cannot report how much was sent. */
function put(url: string, file: File, onprogress: (percent: number) => void) {
	return new Promise<void>((resolve, reject) => {
		const request = new XMLHttpRequest();
		const failed = () => reject(new Error('The connection broke while sending the file. Try again.'));
		request.upload.onprogress = (e) => onprogress(Math.floor((100 * e.loaded) / e.total));
		request.onload = () => (request.status < 300 ? resolve() : failed());
		request.onerror = failed;
		request.open('PUT', url);
		request.setRequestHeader('content-type', 'application/octet-stream');
		request.send(file);
	});
}

/** Files that are in storage but not yet checked: pressing Upload again only checks them. */
const arrived = new WeakMap<File, string>();

/**
 * Sends a file from the browser straight to quarantine storage, between the page's actions `begin`
 * and `complete`. Returns its SHA-512; an error's message is for the person.
 */
export async function upload(
	file: File,
	fields: Record<string, string>,
	report: (progress: Progress) => void
): Promise<string> {
	let id = arrived.get(file);
	if (!id) {
		report({ text: 'Asking for a place to put the file' });
		const begun = await action('begin', { ...fields, filename: file.name, size: String(file.size) });
		await put(begun.url ?? '', file, (percent) =>
			report(percent < 100 ? { text: `Sending ${file.name}`, percent } : { text: 'Checking size and hash' })
		);
		id = begun.id ?? '';
		arrived.set(file, id);
	}
	report({ text: 'Checking size and hash' });
	try {
		const { sha512 = '' } = await action('complete', { id });
		arrived.delete(file);
		return sha512;
	} catch (cause) {
		// A refusal is final; anything else may pass.
		const status = cause instanceof Error ? Number(cause.cause) : 0;
		if (status >= 400 && status < 500 && status !== 401 && status !== 429) arrived.delete(file);
		throw cause;
	}
}
