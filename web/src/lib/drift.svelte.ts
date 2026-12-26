// Whether snow, petals, fireflies or leaves move over the page. Kept on this device only.
let on = $state(false);

export const drift = {
	get on() {
		return on;
	},
	/** Called once, in the browser. */
	start() {
		try {
			on = localStorage.getItem('drift') !== 'off';
		} catch {
			on = true;
		}
	},
	toggle() {
		on = !on;
		try {
			localStorage.setItem('drift', on ? 'on' : 'off');
		} catch {
			// Storage may be blocked; then it starts again with the next page.
		}
	}
};
