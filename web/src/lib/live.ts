import { refresh } from '#lib/poll.ts';

// One WebSocket for the whole visit, to the service realtime. It says that something changed, and the
// page asks for its data again, or it brings the new figures along (lib/beats.svelte.ts).
type News = { topic: string; data?: unknown; within?: number };

const RESTART = 1012; // what the server says when it goes away: everybody comes back, but not at once

let socket: WebSocket | undefined;
let up = false;
let tries = 0;
let missed = false;
let again: ReturnType<typeof setTimeout> | undefined;
let leaving: ReturnType<typeof setTimeout> | undefined;
let due: ReturnType<typeof setTimeout> | undefined;
const wishes = new Set<string[]>();
const hearers = new Set<(topic: string, data: unknown) => void>();
// Forms that somebody has begun to fill in: new data would undo choices that are not saved.
const begun = new Set<HTMLFormElement>();

/** Whether changes are heard of, so that nobody has to ask again and again. */
export const live = () => up;

/** Hears what comes with data. For modules: nobody leaves again. */
export const hear = (tell: (topic: string, data: unknown) => void) => void hearers.add(tell);

/**
 * Whether a dialog with a form is open: new data would close it, as the address does not name it. Others may
 * wait for news, such as for a node that connects.
 */
export const held = () => !!document.querySelector('dialog[open] form[method="post" i]');

function renew() {
	for (const form of begun) if (!form.isConnected) begun.delete(form);
	const busy = document.hidden || held() || begun.size || document.querySelector('form [aria-invalid]');
	due = busy ? setTimeout(renew, 3000) : undefined;
	if (busy) return;
	void refresh();
	// For what is not among the data of a page.
	window.dispatchEvent(new Event('news'));
}
/** Several changes come together, and thousands who look at the same do not all ask at once. */
const soon = (within = 0) => (due ??= setTimeout(renew, 150 + Math.random() * within));

const ask = () => {
	if (up) socket?.send(JSON.stringify({ follow: [...new Set([...wishes].flat())] }));
};

function open() {
	clearTimeout(again);
	again = undefined;
	if (socket || document.hidden || !wishes.size) return;
	const mine = (socket = new WebSocket(`${location.origin.replace(/^http/, 'ws')}/v1/live`));
	let stood = 0;
	mine.onopen = () => {
		up = true;
		stood = Date.now();
		document.documentElement.dataset.live = '';
		ask();
		// Whatever happened in between.
		if (missed) soon(1000);
		missed = false;
	};
	mine.onmessage = ({ data }) => {
		const news = JSON.parse(data) as News;
		if (news.topic === 'following') return;
		if (news.data !== undefined) for (const tell of hearers) tell(news.topic, news.data);
		else soon(news.within);
	};
	mine.onclose = ({ code }) => {
		if (socket !== mine) return;
		socket = undefined;
		up = false;
		missed = true;
		delete document.documentElement.dataset.live;
		if (stood && Date.now() - stood > 30_000) tries = 0;
		const wait = code === RESTART ? 10_000 * Math.random() : Math.min(1000 * 2 ** tries++, 60_000);
		again = setTimeout(open, wait * (1 + Math.random()));
	};
}
function close() {
	clearTimeout(again);
	const old = socket;
	socket = undefined;
	up = false;
	delete document.documentElement.dataset.live;
	old?.close();
	missed = true;
}

// Who looks away for a minute frees the place, and hears what was missed on coming back.
function turned() {
	clearTimeout(leaving);
	if (document.hidden) leaving = setTimeout(close, 60_000);
	else open();
}
const typed = ({ target }: Event) => {
	const form = (target as Element).closest('form');
	if (form?.method === 'post') begun.add(form);
};
const sent = ({ target }: Event) => begun.delete(target as HTMLFormElement);
let listening = false;
function listen() {
	if (listening) return;
	listening = true;
	document.addEventListener('visibilitychange', turned);
	document.addEventListener('input', typed);
	document.addEventListener('change', typed);
	document.addEventListener('submit', sent);
}

/**
 * For `$effect`: keeps the page up to date with these topics, as api/openapi.yaml names them, and with
 * what is a signed-in person's own.
 */
export function follow(...topics: string[]) {
	listen();
	wishes.add(topics);
	clearTimeout(leaving);
	open();
	ask();
	return () => {
		wishes.delete(topics);
		ask();
		// The next page mostly follows something too.
		if (!wishes.size) leaving = setTimeout(close, 1000);
	};
}

/** Another person now, or nobody: the connection still speaks for the one before. */
export function reconnect() {
	close();
	missed = false;
	open();
}
