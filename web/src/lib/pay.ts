/**
 * A small window for PayPal. It is opened at the click, before the address is known, as a browser
 * blocks one that comes later. In the launcher, kit/bridge.ts answers this window.open.
 * `leave` takes the whole page there where no window may open.
 */
export function payWindow(leave: (url: string) => void) {
	const win = window.open('', 'paypal', 'popup,width=480,height=720');
	return {
		go: (url: string) => void (win && !win.closed ? (win.location.href = url) : leave(url)),
		close: () => win?.close()
	};
}
