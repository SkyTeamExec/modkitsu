import { expect, test } from 'bun:test';
import { conflicts, mrpack, pick, zip, type Picked, type Release } from './modpack.ts';

const release = (id: string, more: Partial<Release> = {}): Release => ({
	id,
	project_id: id,
	version_number: '1.0',
	channel: 'release',
	loaders: ['fabric'],
	dependencies: [],
	files: [
		{
			url: `https://cdn.modrinth.com/${id}.jar`,
			filename: `${id}.jar`,
			size_bytes: 3,
			sha512: 'a',
			sha1: 'b'
		}
	],
	...more
});
const picked = (id: string, more: Partial<Release> = {}): Picked => ({
	id,
	title: id,
	asked: true,
	release: release(id, more)
});

test('the newest release for the loader is taken, and a beta only if there is nothing else', () => {
	const beta = release('b', { channel: 'beta' });
	const old = release('r');
	const other = release('n', { loaders: ['neoforge'] });
	expect(pick([other, beta, old], 'fabric')?.id).toBe('r');
	expect(pick([beta], 'fabric')?.id).toBe('b');
	// Quilt runs what was made for Fabric, but prefers its own.
	expect(pick([old, release('q', { loaders: ['quilt'] })], 'quilt')?.id).toBe('q');
	expect(pick([old], 'quilt')?.id).toBe('r');
	expect(pick([other], 'fabric')).toBeUndefined();
});

test('two that say they do not work together are told', () => {
	const a = picked('a', { dependencies: [{ project_id: 'b', kind: 'incompatible' }] });
	expect(conflicts([a, picked('b')])).toEqual([['a', 'b']]);
	expect(conflicts([a, picked('c')])).toEqual([]);
});

test('the pack names every file, where it comes from and what it needs', () => {
	const index = JSON.parse(mrpack('My pack', '1.21.4', 'fabric', '0.16.9', [picked('a')]));
	expect(index.dependencies).toEqual({ minecraft: '1.21.4', 'fabric-loader': '0.16.9' });
	expect(index.files[0]).toEqual({
		path: 'mods/a.jar',
		hashes: { sha1: 'b', sha512: 'a' },
		downloads: ['https://cdn.modrinth.com/a.jar'],
		fileSize: 3
	});
	expect(index).toMatchObject({ formatVersion: 1, game: 'minecraft', name: 'My pack' });
});

test('the zip holds the file as it is, with its checksum', () => {
	const bytes = zip('a.txt', 'hello');
	const view = new DataView(bytes.buffer);
	expect(view.getUint32(0, true)).toBe(0x04034b50);
	// CRC-32 of "hello", as everybody has it.
	expect(view.getUint32(14, true)).toBe(0x3610a686);
	expect(new TextDecoder().decode(bytes.subarray(35, 40))).toBe('hello');
	expect(view.getUint32(bytes.length - 22, true)).toBe(0x06054b50);
});
