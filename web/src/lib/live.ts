import { refresh } from '#lib/poll.ts';

/** Passes on what the server says, until the connection ends. `open` is called once it stands. */
type Way = (
	query: string,
	open: () => void,
	heard: (name: string) => void,
	end: AbortSignal
) => Promise<void>;

/** Over HTTP/3, with a ticket because it sends no cookies, to a certificate that the ticket names. */
const quic: Way = async (query, open, heard, end) => {
	const answer = await fetch(`/v1/live/ticket?${query}`, { signal: end });
	if (!answer.ok) throw new Error(`no ticket: ${answer.status}`);
	const { url, certificate_hash } = (await answer.json()) as { url: string; certificate_hash: string };
	const value = Uint8Array.from(atob(certificate_hash), (c) => c.charCodeAt(0));
	const session = new WebTransport(url, { serverCertificateHashes: [{ algorithm: 'sha-256', value }] });
	const close = () => session.close();
	// It rejects when the connection is lost, which the reader below notices too.
	session.closed.catch(() => {});
	// Where UDP is blocked nothing answers at all.
	const patience = setTimeout(close, 5000);
	end.addEventListener('abort', close);
	try {
		await session.ready;
		const { value: news } = await session.incomingUnidirectionalStreams.getReader().read();
		if (!news) return;
		clearTimeout(patience);
		open();
		const reader = (news as ReadableStream<Uint8Array<ArrayBuffer>>)
			.pipeThrough(new TextDecoderStream())
			.getReader();
		for (let rest = ''; ;) {
			const { value: text, done } = await reader.read();
			if (done) return;
			const lines = (rest + text).split('\n');
			rest = lines.pop()!;
			for (const name of lines) if (name) heard(name);
		}
	} finally {
		clearTimeout(patience);
		end.removeEventListener('abort', close);
	}
};

const events: Way = (query, open, heard, end) =>
	new Promise((resolve) => {
		const source = new EventSource(`/v1/live?${query}`);
		const close = () => {
			source.close();
			end.removeEventListener('abort', close);
			resolve();
		};
		end.addEventListener('abort', close);
		source.onopen = open;
		source.onmessage = (e) => heard(e.data);
		// It would come back by itself, but all pages at the same time.
		source.onerror = close;
	});

// Does not work on this network or in this browser; asked once per visit.
let refused = false;

/**
 * For `$effect`: keeps the page up to date with what the server says has changed, while it is on
 * screen. `query` names what the page shows, `fast` whether the server has WebTransport.
 */
export function follow(query: string, fast: boolean) {
	let connection: AbortController | undefined;
	let due: ReturnType<typeof setTimeout> | undefined;
	// Forms that somebody has begun to fill in: new data would undo choices that are not saved.
	const begun = new Set<HTMLFormElement>();
	const typed = ({ target }: Event) => {
		const form = (target as Element).closest('form');
		if (form?.method === 'post') begun.add(form);
	};
	const sent = ({ target }: Event) => begun.delete(target as HTMLFormElement);
	function renew() {
		for (const form of begun) if (!form.isConnected) begun.delete(form);
		const busy = begun.size || document.querySelector('form [aria-invalid]');
		due = busy ? setTimeout(renew, 3000) : undefined;
		if (busy) return;
		void refresh();
		// For what is not among the data of a page.
		window.dispatchEvent(new Event('news'));
	}
	// Several changes come together. Everybody who looks at a project hears of it at once.
	const heard = (name: string) => {
		due ??= setTimeout(renew, name === 'project' ? 150 + Math.random() * 1500 : 150);
	};
	async function listen(end: AbortSignal, missed: boolean) {
		for (let wait = 1000; !end.aborted; wait = Math.min(wait * 2, 60_000)) {
			let stood = Infinity;
			const open = () => {
				stood = Date.now();
				document.documentElement.dataset.live = way === quic ? 'webtransport' : 'events';
				// Whatever happened in between.
				if (missed) heard('missed');
				missed = false;
			};
			const way = fast && !refused && 'WebTransport' in window ? quic : events;
			try {
				await way(query, open, heard, end);
			} catch {
				if (end.aborted) return;
				if (way === quic && !document.documentElement.dataset.live) {
					refused = true;
					continue;
				}
			} finally {
				delete document.documentElement.dataset.live;
			}
			if (end.aborted) return;
			missed = true;
			if (Date.now() - stood > 30_000) wait = 1000;
			await new Promise((next) => setTimeout(next, wait * (1 + Math.random())));
		}
	}
	function look(missed: boolean) {
		connection?.abort();
		connection = undefined;
		if (document.hidden) return;
		connection = new AbortController();
		void listen(connection.signal, missed);
	}
	const turned = () => look(true);
	look(false);
	document.addEventListener('visibilitychange', turned);
	document.addEventListener('input', typed);
	document.addEventListener('change', typed);
	document.addEventListener('submit', sent);
	return () => {
		document.removeEventListener('visibilitychange', turned);
		document.removeEventListener('input', typed);
		document.removeEventListener('change', typed);
		document.removeEventListener('submit', sent);
		connection?.abort();
		clearTimeout(due);
	};
}
