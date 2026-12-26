// Whether the fox is about. Kept on this device only.
let out = $state(false);
type News = 'download' | 'nothing';
// Nothing on the page is drawn from it.
// eslint-disable-next-line svelte/prefer-svelte-reactivity
const listeners = new Set<(news: News) => void>();

const keep = (value: string) => {
	try {
		localStorage.setItem('fox', value);
	} catch {
		// Storage may be blocked; then it comes back with the next page.
	}
};

export const fox = {
	get out() {
		return out;
	},
	/** Called once, in the browser. */
	start() {
		try {
			out = localStorage.getItem('fox') !== 'home';
		} catch {
			out = true;
		}
	},
	toggle() {
		out = !out;
		keep(out ? 'out' : 'home');
	},
	/** Tells it what just happened on the page. */
	tell(news: News) {
		for (const listener of listeners) listener(news);
	},
	listen(listener: (news: News) => void) {
		listeners.add(listener);
		return () => void listeners.delete(listener);
	}
};
