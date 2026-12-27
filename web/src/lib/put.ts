// In a file of its own, as the launcher sends files another way (launcher/ui/src/kit/put.ts).

/** fetch() cannot report how much was sent. */
export function put(url: string, file: File, onprogress: (percent?: number) => void) {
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
