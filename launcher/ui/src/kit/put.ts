// In place of web/src/lib/put.ts: the storage only lets the site itself send from a page.
import { api } from '../api.ts';

export async function put(url: string, file: File, onprogress: (percent?: number) => void) {
	onprogress();
	await api.sendFile(url, await file.arrayBuffer()).catch((cause) => {
		throw new Error(`The file could not be sent: ${cause}. Try again.`);
	});
}
