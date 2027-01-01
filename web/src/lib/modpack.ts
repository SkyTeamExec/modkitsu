// A modpack put together in the browser: which file of each mod, and the .mrpack that names them.
export type Release = {
	id: string;
	project_id: string;
	version_number: string;
	channel: string;
	loaders: string[];
	dependencies: { project_id?: string; kind: string }[];
	files: {
		url: string;
		filename: string;
		size_bytes: number;
		sha512: string;
		sha1: string;
		is_primary?: boolean;
	}[];
};
/** `asked` is false for one that is only here because another needs it. */
export type Picked = { id: string; title: string; asked: boolean; release: Release };

/** Which loaders' files run on one, the best first. */
export const runs = (loader: string) => (loader === 'quilt' ? ['quilt', 'fabric'] : [loader]);

/** Of releases newest first, the one to take. */
export function pick(releases: Release[], loader: string): Release | undefined {
	for (const one of runs(loader)) {
		const fit = releases.filter((r) => r.loaders.includes(one) && r.files.length);
		if (fit.length) return fit.find((r) => r.channel === 'release') ?? fit[0];
	}
}

/** The titles of those that say they do not work together. */
export function conflicts(picked: Picked[]): [string, string][] {
	return picked.flatMap((a) =>
		a.release.dependencies
			.filter((d) => d.kind === 'incompatible')
			.flatMap((d) =>
				picked.filter((b) => b.id === d.project_id).map((b): [string, string] => [a.title, b.title])
			)
	);
}

const KEY: Record<string, string> = {
	fabric: 'fabric-loader',
	quilt: 'quilt-loader',
	neoforge: 'neoforge',
	forge: 'forge'
};

export function mrpack(name: string, game: string, loader: string, build: string, picked: Picked[]): string {
	return JSON.stringify(
		{
			formatVersion: 1,
			game: 'minecraft',
			versionId: '1.0.0',
			name,
			files: picked.map(({ release }) => {
				const file = release.files.find((f) => f.is_primary) ?? release.files[0]!;
				return {
					path: `mods/${file.filename}`,
					hashes: { sha1: file.sha1, sha512: file.sha512 },
					downloads: [file.url],
					fileSize: file.size_bytes
				};
			}),
			dependencies: { minecraft: game, [KEY[loader]!]: build }
		},
		null,
		2
	);
}

function crc32(bytes: Uint8Array): number {
	let crc = ~0;
	for (const byte of bytes) {
		crc ^= byte;
		for (let i = 0; i < 8; i++) crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
	}
	return ~crc >>> 0;
}

/** A zip of one small text file, stored as it is: all an .mrpack without its own files needs. */
export function zip(name: string, text: string): Uint8Array<ArrayBuffer> {
	const encoder = new TextEncoder();
	const path = encoder.encode(name);
	const data = encoder.encode(text);
	const head = 30 + path.length;
	const central = 46 + path.length;
	const out = new Uint8Array(head + data.length + central + 22);
	const view = new DataView(out.buffer);
	const u16 = (at: number, n: number) => view.setUint16(at, n, true);
	const u32 = (at: number, n: number) => view.setUint32(at, n, true);
	// What both headers say of the file: version, date (1 January 1980), checksum and sizes.
	const about = (at: number) => {
		u16(at, 20);
		u16(at + 8, 0x21);
		u32(at + 10, crc32(data));
		u32(at + 14, data.length);
		u32(at + 18, data.length);
		u16(at + 22, path.length);
	};
	u32(0, 0x04034b50);
	about(4);
	out.set(path, 30);
	out.set(data, head);
	const directory = head + data.length;
	u32(directory, 0x02014b50);
	u16(directory + 4, 20);
	about(directory + 6);
	out.set(path, directory + 46);
	const end = directory + central;
	u32(end, 0x06054b50);
	u16(end + 8, 1);
	u16(end + 10, 1);
	u32(end + 12, central);
	u32(end + 16, directory);
	return out;
}
