let message = $state('');
let timer: ReturnType<typeof setTimeout>;

export const current = () => message;

/** Shows a short confirmation for a few seconds. Errors belong next to what failed. */
export function toast(text: string) {
	message = text;
	clearTimeout(timer);
	timer = setTimeout(() => (message = ''), 5000);
}
