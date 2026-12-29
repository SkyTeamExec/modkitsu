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

function crc(bytes: Uint8Array): number {
	let sum = ~0;
	for (const byte of bytes) {
		sum ^= byte;
		for (let bit = 0; bit < 8; bit++) sum = (sum >>> 1) ^ (sum & 1 ? 0xedb88320 : 0);
	}
	return ~sum >>> 0;
}
function chunk(name: string, data: Uint8Array): Uint8Array<ArrayBuffer> {
	const made = new Uint8Array(data.length + 12);
	const view = new DataView(made.buffer);
	view.setUint32(0, data.length);
	made.set(new TextEncoder().encode(name), 4);
	made.set(data, 8);
	view.setUint32(data.length + 8, crc(made.subarray(4, data.length + 8)));
	return made;
}
/** Written here and not by a canvas, which some browsers let change the colours. */
export async function png(pixels: Pixels): Promise<Blob> {
	const row = SIZE * 4;
	const height = pixels.length / row;
	// Each row begins with a zero: it is stored as it is.
	const rows = new Uint8Array(height * (row + 1));
	for (let y = 0; y < height; y++) rows.set(pixels.subarray(y * row, (y + 1) * row), y * (row + 1) + 1);
	const packed = new Blob([rows]).stream().pipeThrough(new CompressionStream('deflate'));
	const header = new Uint8Array(13);
	new DataView(header.buffer).setUint32(0, SIZE);
	new DataView(header.buffer).setUint32(4, height);
	// Eight bits for each of red, green, blue and alpha.
	header.set([8, 6], 8);
	return new Blob(
		[
			new Uint8Array([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
			chunk('IHDR', header),
			chunk('IDAT', new Uint8Array(await new Response(packed).arrayBuffer())),
			chunk('IEND', new Uint8Array())
		],
		{ type: 'image/png' }
	);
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
