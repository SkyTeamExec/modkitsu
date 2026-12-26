export const TYPES = {
	mod: { one: 'Mod', many: 'Mods' },
	plugin: { one: 'Plugin', many: 'Plugins' },
	modpack: { one: 'Modpack', many: 'Modpacks' },
	resourcepack: { one: 'Resource pack', many: 'Resource packs' },
	datapack: { one: 'Data pack', many: 'Data packs' }
} as const;
export type ProjectType = keyof typeof TYPES;

const LOADER_NAMES: Record<string, string> = {
	fabric: 'Fabric',
	neoforge: 'NeoForge',
	forge: 'Forge',
	quilt: 'Quilt',
	paper: 'Paper',
	spigot: 'Spigot',
	vanilla: 'No loader'
};
export const LOADERS = Object.keys(LOADER_NAMES);
export const loaderName = (loader: string) => LOADER_NAMES[loader] ?? loader;

/** Suggestions only: the filter takes any version. */
export const GAME_VERSIONS = [
	...['26.1', '1.21.11', '1.21.10', '1.21.8', '1.21.5', '1.21.4', '1.21.1', '1.20.6', '1.20.4', '1.20.1'],
	...['1.19.4', '1.19.2', '1.18.2', '1.16.5', '1.12.2', '1.8.9']
];

export const SIDES = { client: 'Client', server: 'Server', both: 'Client and server' } as const;

const collator = new Intl.Collator('en', { numeric: true });
export const newestFirst = (versions: string[]) => versions.toSorted((a, b) => collator.compare(b, a));

/** The first few of a list and how many more there are. */
export function shorten(items: string[], keep: number): string {
	const rest = items.length - keep;
	return items.slice(0, keep).join(', ') + (rest > 0 ? ` +${rest}` : '');
}

/** Roles in a project's team; each may do what the ones before it may. */
export const ROLES = {
	viewer: 'Viewer: sees drafts',
	uploader: 'Uploader: adds versions',
	maintainer: 'Maintainer: also edits the page',
	owner: 'Owner: also manages the team'
} as const;
export type Role = keyof typeof ROLES;
const rank = (role: Role | undefined) => (role ? Object.keys(ROLES).indexOf(role) : -1);
export const atLeast = (role: Role | undefined, need: Role) => rank(role) >= rank(need);

type Tone = 'neutral' | 'ok' | 'warn' | 'bad';
export const VISIBILITIES: Record<string, { label: string; tone: Tone }> = {
	draft: { label: 'Draft', tone: 'neutral' },
	unlisted: { label: 'Unlisted', tone: 'warn' },
	public: { label: 'Public', tone: 'ok' },
	hidden: { label: 'Hidden by moderators', tone: 'bad' }
};
export const STATUSES: Record<string, { label: string; tone: Tone }> = {
	draft: { label: 'Draft', tone: 'neutral' },
	scanning: { label: 'Scanning', tone: 'warn' },
	in_review: { label: 'In review', tone: 'warn' },
	published: { label: 'Published', tone: 'ok' },
	rejected: { label: 'Rejected', tone: 'bad' },
	withdrawn: { label: 'Withdrawn', tone: 'neutral' }
};

/** What the page of a version says about its state. `decision` is the latest one. */
export function versionSays(v: {
	status: string;
	visibility: string;
	role: Role | undefined;
	decision?: string;
}): string {
	const edits = atLeast(v.role, 'uploader');
	// Catalog hears of a rejection a moment after moderation.
	if (v.status === 'rejected' || (v.decision === 'rejected' && v.status !== 'published'))
		return `This version was not published.${edits ? ' The reason is below.' : ''}`;
	if (v.status === 'draft')
		return edits
			? 'Add the file, then submit the version. Its files are fixed from then on.'
			: 'This version is a draft. Uploaders of the team add its files and submit it.';
	if (v.status === 'published') {
		if (v.visibility === 'hidden')
			return 'This version passed, but the project is hidden, so it cannot be downloaded.';
		if (v.visibility === 'draft')
			return atLeast(v.role, 'maintainer')
				? 'This version passed. It can be downloaded once the project is public.'
				: 'This version passed. The owner or a maintainer can now make the project public.';
		return 'This version passed and can be downloaded.';
	}
	const says: Record<string, string> = {
		scanning: 'The files are being scanned. This page updates by itself.',
		in_review: 'The scan is done and a moderator will look at this version. This page updates by itself.',
		withdrawn: 'This version is no longer offered.'
	};
	return says[v.status] ?? '';
}

const dates = new Intl.DateTimeFormat('en-GB', { dateStyle: 'medium', timeZone: 'UTC' });
export const formatDate = (iso: string) => dates.format(new Date(iso));

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
/** 1234567 as 1.2M. */
export const formatCount = (n: number) => compact.format(n);

const dollars = new Intl.NumberFormat('en-US', {
	style: 'currency',
	currency: 'USD',
	maximumFractionDigits: 6
});

/** Money comes and goes as integer micros; no step rounds it. */
export function formatMoney(micros: number): string {
	const abs = Math.abs(micros);
	const fraction = String(abs % 1_000_000).padStart(6, '0');
	// A string keeps every digit.
	return dollars.format(`${micros < 0 ? '-' : ''}${Math.trunc(abs / 1_000_000)}.${fraction}` as `${number}`);
}

/** Reads "82.5" as a whole number of 10^-places, or nothing if it is not one. */
export function parseDecimal(text: string, places: number): number | undefined {
	const [, whole, fraction = ''] = /^(\d{1,9})(?:\.(\d+))?$/.exec(text) ?? [];
	if (whole === undefined || fraction.length > places) return undefined;
	return Number(whole + fraction.padEnd(places, '0'));
}

export function formatBytes(bytes: number): string {
	if (bytes < 1024) return `${bytes} B`;
	const kib = bytes / 1024;
	return kib < 1024 ? `${kib.toFixed(1)} KiB` : `${(kib / 1024).toFixed(1)} MiB`;
}
