// The figures that nodes send every few seconds, on the page without loading it again.
import type { components } from '#lib/api/schema.d.ts';
import { hear } from './live.ts';

type Sample = components['schemas']['usageSample'];
type Beat = { at: number; sample?: Sample; news: object };
type Heard = {
	node?: { id: string; usage: object; sample?: Sample };
	servers: ({ id: string; sample?: Sample } & Record<string, unknown>)[];
};

const beats = $state<Record<string, Beat>>({});
const samples = $state<Record<string, Sample[]>>({});
const HOUR = 3600_000;

function take(id: string, news: object, sample?: Sample) {
	beats[id] = { at: performance.now(), news };
	if (!sample) return;
	const had = (samples[id] ??= []);
	had.push(sample);
	if (had.length > 360) had.shift();
}
hear((topic, data) => {
	// Who is on a server that everybody may look at.
	if (topic === 'servers' || topic.startsWith('server.')) {
		const { id, ...news } = data as { id: string };
		return take(id, news);
	}
	if (topic !== 'user') return;
	const { node, servers } = data as Heard;
	if (node) take(node.id, { usage: node.usage, online: true }, node.sample);
	for (const { sample, ...news } of servers ?? []) take(news.id, news, sample);
});

// What the page loaded after a beat is newer than the beat.
const loaded = new WeakMap<object, number>();

/** A server or a node as it is now. */
export function now<T extends { id: string }>(of: T): T {
	if (!loaded.has(of)) loaded.set(of, performance.now());
	const beat = beats[of.id];
	return beat && beat.at > loaded.get(of)! ? { ...of, ...beat.news } : of;
}

/** The last hour of it: what the page loaded, and what came since. */
export function hour(id: string, had: Sample[]): Sample[] {
	const last = had.at(-1)?.at ?? '';
	const all = [...had, ...(samples[id] ?? []).filter((s) => Date.parse(s.at) > (Date.parse(last) || 0))];
	const from = Date.parse(all.at(-1)?.at ?? '') - HOUR;
	return all.filter((s) => Date.parse(s.at) >= from);
}
