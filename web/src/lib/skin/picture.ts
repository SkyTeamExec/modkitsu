import { boxes, CAPE, modern, SIZE, type Pixels } from './skin.ts';

function sheet(width: number, height: number) {
	const canvas = document.createElement('canvas');
	[canvas.width, canvas.height] = [width, height];
	return { canvas, pen: canvas.getContext('2d', { willReadFrequently: true })! };
}

async function pixelsOf(file: Blob, heights: number[], otherwise: string): Promise<Pixels> {
	const image = await createImageBitmap(file).catch(() => null);
	if (image?.width !== SIZE || !heights.includes(image.height))
		throw new Error(`${otherwise} This file is something else.`);
	const { pen } = sheet(SIZE, image.height);
	pen.drawImage(image, 0, 0);
	return pen.getImageData(0, 0, SIZE, image.height).data as Pixels;
}
/** The pixels of a file, or an explanation for whoever chose it. */
export const read = async (file: Blob) =>
	modern(await pixelsOf(file, [SIZE, SIZE / 2], 'A skin is a PNG of 64 by 64 or 64 by 32 pixels.'));
export const readCape = (file: Blob) => pixelsOf(file, [CAPE], 'A cape is a PNG of 64 by 32 pixels.');

export async function png(pixels: Pixels): Promise<Blob> {
	const { canvas, pen } = sheet(SIZE, pixels.length / SIZE / 4);
	pen.putImageData(new ImageData(pixels, SIZE), 0, 0);
	const made = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
	if (!made) throw new Error('The picture could not be made.');
	return made;
}

/** Draws what others see of a cape, 10 by 16. */
export const back = (canvas: HTMLCanvasElement, pixels: Pixels) =>
	canvas.getContext('2d')!.putImageData(new ImageData(pixels, SIZE), -1, -1);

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
