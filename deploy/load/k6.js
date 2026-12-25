// Read load on the gateway at a fixed request rate; see README.md.
import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const fx = JSON.parse(open('/load/fixtures.json'));
const BASE = __ENV.BASE_URL || 'http://localhost:8080';
const keywordOnly = new Counter('search_without_meaning');

// Requests per second. Search must answer in 300 ms at p95, reads in 200 ms.
const rates = {
	search_typo: 10, search_filter: 15, search_meaning: 10,
	project_page: 40, version_list: 25, project_list: 15, file_lookup: 10, stats: 5
};
const limit = (name) => (name.startsWith('search') ? 300 : 200);

// ONLY=search or ONLY=reads runs that half, when the data of one half is loaded.
const only = __ENV.ONLY;
for (const name of Object.keys(rates)) if (only && name.startsWith('search') !== (only === 'search')) delete rates[name];

export const options = {
	discardResponseBodies: false,
	summaryTrendStats: ['med', 'p(95)', 'p(99)', 'max', 'count'],
	scenarios: Object.fromEntries(Object.entries(rates).map(([name, rate]) => [name, {
		executor: 'constant-arrival-rate', exec: name, rate, timeUnit: '1s',
		duration: __ENV.DURATION || '5m', preAllocatedVUs: rate, maxVUs: rate * 10, tags: { name }
	}])),
	thresholds: {
		http_req_failed: ['rate<0.001'],
		checks: ['rate>0.999'],
		dropped_iterations: ['count==0'],
		...Object.fromEntries(Object.keys(rates).map((n) => [`http_req_duration{scenario:${n}}`, [`p(95)<${limit(n)}`]]))
	}
};

const random = (n) => Math.floor(Math.random() * n);
const pick = (list) => list[random(list.length)];

// The vocabulary of seed/catalog.sql.
const english = 'cave farm craft magic storage dragon biome village machine armor weapon ocean forest nether sky stone copper iron quest map light dark horror food crop rail train pipe chest door boat river mountain castle portal ore tool mob world block'.split(' ');
const syllables = 'ba be bo da de do fa fe fo ga go ka ke ko la le lo ma me mo na ne no pa pe po ra re ro sa se so ta te to va ve vo za zo'.split(' ');
function word() {
	const k = Math.floor(Math.random() ** 3 * 8000);
	if (k < 40) return english[k];
	return syllables[k % 40] + syllables[Math.floor(k / 40) % 40] + (k >= 1640 ? syllables[Math.floor(k / 1600) % 40] : '');
}
function typo() {
	let w = word();
	while (w.length < 5) w = word();
	const i = 1 + random(w.length - 2);
	return pick([w.slice(0, i) + w.slice(i + 1), w.slice(0, i) + w[i + 1] + w[i] + w.slice(i + 2), w.slice(0, i) + 'x' + w.slice(i + 1)]);
}

// Popular projects are asked for far more often than the rest.
const project = () => 1 + Math.floor(Math.random() ** 3 * fx.projects);
const publicProject = () => {
	const i = project();
	return i % 20 === 0 ? i - 1 : i; // every twentieth is a draft
};
const id = (i) => '00000000-0000-7000-8000-' + i.toString(16).padStart(12, '0');

// Each request comes from one of 10,000 addresses, as from that many visitors,
// so the per-address limit stays what the product ships with.
const from = () => ({ 'X-Forwarded-For': `10.${random(40)}.${random(250)}.1` });

function get(path, headers = {}) {
	const r = http.get(BASE + path, { headers: { ...from(), ...headers } });
	check(r, { 'status 200': (res) => res.status === 200 });
	return r;
}

const query = (params) => Object.entries(params).map(([k, v]) => `${k}=${encodeURIComponent(v)}`).join('&');

function search(params) {
	const r = get('/v1/search?' + query(params));
	if (r.status !== 200) return;
	const next = r.json('next_cursor');
	if (next && next.startsWith('k')) keywordOnly.add(1);
	// Some visitors go on to the next page.
	if (next && Math.random() < 0.2) get('/v1/search?' + query({ ...params, cursor: next }));
}

export function search_typo() {
	search({ q: Math.random() < 0.5 ? typo() : `${typo()} ${word()}` });
}
export function search_filter() {
	const f = pick([
		{ loader: pick(['fabric', 'forge', 'neoforge', 'paper']), game_version: pick(['1.21.4', '1.21.1', '1.20.1']) },
		{ type: pick(['mod', 'plugin', 'modpack']), sort: pick(['downloads', 'updated']) },
		{ side: pick(['client', 'server']), loader: 'fabric' },
		{}
	]);
	search(Math.random() < 0.5 ? { ...f, q: word() } : { ...f, sort: f.sort || 'downloads' });
}
const wishes = ['a mod that makes {} scarier', 'something to organise my {} automatically', 'better {} generation with new {}', 'play with friends around a {}'];
export function search_meaning() {
	search({ q: pick(wishes).replace(/\{\}/g, () => pick(english)) });
}
export function project_page() {
	get(`/v1/projects/synth-${publicProject()}`);
}
export function version_list() {
	// Every thousandth project has some 200 versions.
	const i = Math.random() < 0.1 ? 1 + 1000 * random(Math.ceil(fx.projects / 1000)) : publicProject();
	const r = get(`/v1/projects/${id(i)}/versions`);
	const next = r.status === 200 && r.json('next_cursor');
	if (next && Math.random() < 0.3) get(`/v1/projects/${id(i)}/versions?cursor=${next}`);
}
export function project_list() {
	// Cursors from anywhere in the list, most of them far down it.
	get(`/v1/projects?cursor=${pick(fx.cursors)}`);
}
export function file_lookup() {
	const sha512s = Array.from({ length: 1 + random(30) }, () => pick(fx.hashes));
	const r = http.post(BASE + '/v1/files/lookup', JSON.stringify({ sha512s }), {
		headers: { 'Content-Type': 'application/json', ...from() }
	});
	check(r, { 'status 200': (res) => res.status === 200, found: (res) => res.status === 200 && res.json('items').length > 0 });
}
export function stats() {
	// Each user is on the team of a block of projects, see run.sh.
	const per = Math.min(1000, Math.floor(fx.projects / 10));
	const user = random(fx.sessions.length);
	get(`/v1/projects/${id(user * per + 1 + random(per))}/stats?days=${pick([30, 90, 365])}`, { Cookie: `__Host-session=${fx.sessions[user]}` });
}
