import { boxes, modern, SIZE, type Pixels } from './skin.ts';

function sheet(width: number, height: number) {
	const canvas = document.createElement('canvas');
	[canvas.width, canvas.height] = [width, height];
	return { canvas, pen: canvas.getContext('2d', { willReadFrequently: true })! };
}

/** The pixels of a file, or an explanation for whoever chose it. */
export async function read(file: Blob): Promise<Pixels> {
	const image = await createImageBitmap(file).catch(() => null);
	if (image?.width !== SIZE || (image.height !== SIZE && image.height !== SIZE / 2))
		throw new Error('A skin is a PNG of 64 by 64 or 64 by 32 pixels. This file is something else.');
	const { pen } = sheet(SIZE, image.height);
	pen.drawImage(image, 0, 0);
	return modern(pen.getImageData(0, 0, SIZE, image.height).data as Pixels);
}

export async function png(pixels: Pixels): Promise<Blob> {
	const { canvas, pen } = sheet(SIZE, SIZE);
	pen.putImageData(new ImageData(pixels, SIZE), 0, 0);
	const made = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
	if (!made) throw new Error('The picture could not be made.');
	return made;
}

/** Draws the front, flat, 16 by 32. */
export function front(canvas: HTMLCanvasElement, pixels: Pixels, slim: boolean) {
	const { canvas: from, pen } = sheet(SIZE, SIZE);
	pen.putImageData(new ImageData(pixels, SIZE), 0, 0);
	const to = canvas.getContext('2d')!;
	to.clearRect(0, 0, 16, 32);
	for (const { faces } of boxes(slim)) {
		const { from: corner, u, v, w, h } = faces.find((f) => f.side === 'front')!;
		to.drawImage(from, u, v, w, h, Math.round(corner[0] + 8), Math.round(16 - corner[1]), w, h);
	}
}
