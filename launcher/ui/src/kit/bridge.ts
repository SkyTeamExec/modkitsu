// The pages of web/ ask with fetch. What is meant for ModKitsu goes through Rust, which has the session.
import { api } from '../api.ts';
import { toast } from '#web/lib/toast.svelte.ts';
import { act, app } from '../state.svelte.ts';
import { post } from './pages.svelte.ts';

const real = window.fetch.bind(window);

/** Pictures of people, skins and servers come as a path on the site. No text can hold this: its quotes are escaped. */
export const whole = (json: string, site: string) =>
	json.replace(/"(avatar_url|url|icon|banner)":"(?=\/(v1|news)\/)/g, `"$1":"${site}`);

/** A file on a server, which can be any bytes: `ask` only carries text. */
const fileOf = (url: URL) => /^\/v1\/servers\/([^/]+)\/files\/content$/.exec(url.pathname)?.[1];

/** Saves what a link of the site downloads. False if it is none that has to come through here. */
export function save(link: HTMLAnchorElement): boolean {
	const url = new URL(link.getAttribute('href') ?? '', location.origin);
	if (!link.hasAttribute('download')) return false;
	const [, of, snapshot] = /^\/v1\/servers\/([^/]+)\/snapshots\/([^/]+)\/content$/.exec(url.pathname) ?? [];
	const server = of ?? fileOf(url);
	if (!server) return false;
	void act('save', async () => {
		const name = link.download || 'file';
		if (await api.saveServerFile({ server, query: url.search.slice(1), snapshot, name }))
			toast(`${name} saved`);
	});
	return true;
}

let turn = Date.now();
/** The console of a server, as lib of web/ opens it. There is one at a time. */
class Stream {
	static readonly [Symbol.toStringTag] = 'EventSource';
	static readonly CLOSED = 2;
	readyState = 0;
	onopen?: () => void;
	onmessage?: (e: { data: string }) => void;
	onerror?: () => void;
	#turn = 0;
	#server?: string;
	#again?: ReturnType<typeof setTimeout>;
	constructor(path: string) {
		this.#server = /^\/v1\/servers\/([^/]+)\/console$/.exec(path)?.[1];
		// Whoever makes it says what to call only afterwards.
		this.#again = setTimeout(() => void this.#read());
	}
	async #read() {
		const mine = (this.#turn = ++turn);
		const over = (state: number) => {
			if (this.readyState === Stream.CLOSED || this.#turn !== mine) return;
			this.readyState = state;
			// Before it is told, as whoever hears it may close this.
			if (state === 0) this.#again = setTimeout(() => void this.#read(), 3000);
			this.onerror?.();
		};
		let opened = false;
		const tell = (lines: string[]) => {
			if (this.readyState === Stream.CLOSED) return;
			if (!opened) {
				opened = true;
				this.readyState = 1;
				this.onopen?.();
			}
			for (const data of lines) this.onmessage?.({ data });
		};
		await api
			.console(mine, this.#server ?? null, tell)
			// What the site refused is not tried again; a connection that broke is.
			.then(
				() => over(0),
				() => over(opened ? 0 : Stream.CLOSED)
			);
	}
	close() {
		this.readyState = Stream.CLOSED;
		clearTimeout(this.#again);
		void api.console(++turn, null, () => {});
	}
}
window.EventSource = Stream as unknown as typeof EventSource;

/** The WebSocket of web/src/lib/live.ts. Rust holds it, as only Rust knows the session. */
class Socket {
	onopen?: () => void;
	onmessage?: (e: { data: string }) => void;
	onclose?: (e: { code: number }) => void;
	#turn = ++turn;
	constructor() {
		let opened = false;
		const tell = (news: string[]) => {
			if (!opened) this.onopen?.();
			opened = true;
			for (const data of news) this.onmessage?.({ data });
		};
		// Whoever makes it says what to call only afterwards.
		void Promise.resolve()
			.then(() => api.live(this.#turn, true, tell))
			.catch(() => 1006)
			.then((code) => this.onclose?.({ code }));
	}
	send(what: string) {
		void api.askLive({ what });
	}
	close() {
		void api.live(++turn, false, () => {});
	}
}
window.WebSocket = Socket as unknown as typeof WebSocket;

// The small window to pay in (web/src/lib/pay.ts). The web view opens none itself, so Rust does.
const popup = window.open.bind(window);
window.open = (url, name, features) => {
	if (name !== 'paypal') return popup(url, name, features);
	const location = {
		set href(to: string) {
			void act('payment', () => api.openPayment({ url: to }));
		}
	};
	return { location, close: () => {} } as unknown as Window;
};

window.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
	// An action of the open page, from lib/upload.ts.
	if (typeof input === 'string' && input.startsWith('?/'))
		return Response.json(await post(input, init?.body as FormData));
	const request = new Request(input, init);
	const url = new URL(request.url);
	const ours = url.origin === location.origin || url.origin === app.site;
	if (!ours || !url.pathname.startsWith('/v1/')) return real(input, init);
	if (/\/(skins|avatar)\//.test(url.pathname)) return new Response(await api.skinPicture({ url: url.href }));
	const server = fileOf(url);
	if (server) {
		const query = url.search.slice(1);
		try {
			if (request.method === 'GET') return new Response(await api.serverFile({ server, query }));
			await api.putServerFile(server, query, await request.arrayBuffer());
			return new Response(null, { status: 204 });
		} catch (cause) {
			return Response.json({ detail: String(cause) }, { status: 502 });
		}
	}
	const { status, body } = await api.ask({
		of: {
			method: request.method,
			path: decodeURI(url.pathname.slice('/v1/'.length)),
			query: url.search.slice(1),
			kind: request.headers.get('content-type') ?? '',
			body: [...new Uint8Array(await request.arrayBuffer())]
		}
	});
	return new Response(status === 204 ? null : whole(body, app.site), {
		status,
		headers: { 'content-type': 'application/json' }
	});
}) as typeof fetch;
