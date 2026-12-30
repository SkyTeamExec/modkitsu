export const EDITABLE = 1024 * 1024;
// Not worth opening as text; everything else is tried.
const BINARY =
	/\.(jar|zip|gz|tar|7z|rar|dat|dat_old|mca|mcc|nbt|schem|schematic|png|jpe?g|gif|webp|ico|ogg|mp3|lock|db|exe|dll|so|class)$/i;
type Entry = { name: string; dir: boolean; link?: boolean; size: number };

export const opens = (f: Entry) => !f.dir && !f.link && f.size <= EDITABLE && !BINARY.test(f.name);
export const parent = (path: string) => path.split('/').slice(0, -1).join('/');
export const join = (folder: string, name: string) => (folder ? `${folder}/${name}` : name);
/** Whether `folder` is `path` or in it: nothing can be moved into itself. */
export const within = (folder: string, path: string) => `${folder}/`.startsWith(`${path}/`);

/** A name for a copy that nothing in the folder has yet. */
export function freeName(name: string, taken: Iterable<string>, dir = false) {
	const used = new Set([...taken].map((t) => t.toLowerCase()));
	const dot = dir ? -1 : name.lastIndexOf('.');
	const [stem, end] = dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, ''];
	let free = name;
	for (let n = 1; used.has(free.toLowerCase()); n++) free = `${stem} - Copy${n > 1 ? ` (${n})` : ''}${end}`;
	return free;
}
