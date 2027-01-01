/* eslint-disable @typescript-eslint/ban-ts-comment */
// @ts-nocheck: plain WebGL2 and matrix arithmetic; voxel.d.ts says what the rest of the code may use.
import { LOOKS } from './voxel.seasons.js';

// A small voxel renderer on raw WebGL2, so the home page needs no 3D library.
// Why shading is baked into the mesh: the blocks never move, so it need not be worked out every frame.
const rng = (s) => () => (
	(s = (s + 0x6d2b79f5) | 0),
	(s = Math.imul(s ^ (s >>> 15), 1 | s)),
	(s ^= s + Math.imul(s ^ (s >>> 7), 61 | s)),
	((s ^ (s >>> 14)) >>> 0) / 4294967296
);
function valueNoise(seed) {
	const h = (x, y) => rng((x * 374761393 + y * 668265263 + seed * 1442695041) | 0)();
	const f = (t) => t * t * (3 - 2 * t);
	return (x, y) => {
		const ix = Math.floor(x),
			iy = Math.floor(y),
			fx = f(x - ix),
			fy = f(y - iy);
		const a = h(ix, iy),
			b = h(ix + 1, iy),
			c = h(ix, iy + 1),
			d = h(ix + 1, iy + 1);
		return a + (b - a) * fx + (c - a) * fy + (a - b - c + d) * fx * fy;
	};
}
const hex = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
const C = {
	grass: '#6fae4e',
	grass2: '#86bd55',
	dirt: '#8a5a3b',
	stone: '#6d7780',
	stone2: '#535c66',
	sand: '#dcc48a',
	wood: '#6e4529',
	plank: '#b07a47',
	leaf: '#3f8a55',
	leaf2: '#55a35f',
	roof: '#c8561b',
	roof2: '#f27a24',
	lamp: '#ffc46b',
	win: '#ffd48a',
	crate: '#a8703f',
	strap: '#f2701d',
	crystal: '#b78cff',
	moss: '#4f9a66',
	flower: '#ff8fa3',
	snow: '#eef6fb',
	ice: '#9fd4ee',
	lava: '#ff6a2a',
	basalt: '#2f2b35',
	cloth: '#3a8c9e',
	dark: '#262c36',
	white: '#f6f8fb',
	red: '#d43a2f',
	gold: '#ffc83d',
	pink: '#ff86ac',
	blue: '#4aa8e8',
	pumpkin: '#ef7d18',
	flame: '#ffb02e',
	sponge: '#b9793f'
};

class World {
	map = new Map();
	lamps = [];
	water = [];
	constructor(colours = C) {
		this.colours = colours;
	}
	key = (x, y, z) => `${x},${y},${z}`;
	set(x, y, z, c, glow = 0) {
		this.map.set(this.key(x, y, z), { x, y, z, c: hex(this.colours[c]), glow });
	}
	del(x, y, z) {
		this.map.delete(this.key(x, y, z));
	}
	has(x, y, z) {
		return this.map.has(this.key(x, y, z));
	}
	lamp(x, y, z, c = 'lamp') {
		this.set(x, y, z, c, 1);
		this.lamps.push([x + 0.5, y + 0.5, z + 0.5, ...hex(this.colours[c])]);
	}
}

function tree(w, x, y, z, r, leaf = 'leaf') {
	const h = 3 + ((r() * 2) | 0);
	for (let i = 0; i < h; i++) w.set(x, y + i, z, 'wood');
	for (let dx = -2; dx <= 2; dx++)
		for (let dz = -2; dz <= 2; dz++)
			for (let dy = -1; dy <= 2; dy++)
				if (dx * dx + dz * dz + dy * dy * 1.6 <= 4.4 + r() && !(dx === 0 && dz === 0 && dy < 0))
					w.set(x + dx, y + h + dy, z + dz, r() > 0.75 ? 'leaf2' : leaf);
}

function pine(w, x, y, z) {
	for (let i = 0; i < 2; i++) w.set(x, y + i, z, 'wood');
	for (const [dy, r] of [
		[2, 2],
		[3, 1],
		[4, 2],
		[5, 1],
		[6, 1],
		[7, 0]
	])
		for (let dx = -r; dx <= r; dx++)
			for (let dz = -r; dz <= r; dz++)
				if (Math.abs(dx) + Math.abs(dz) <= r)
					w.set(x + dx, y + dy, z + dz, dy === 7 || Math.abs(dx) + Math.abs(dz) === 2 ? 'leaf2' : 'leaf');
}

function bare(w, x, y, z) {
	for (let i = 0; i < 5; i++) w.set(x, y + i, z, 'wood');
	for (const [dx, dy, dz] of [
		[1, 2, 0],
		[2, 3, 0],
		[-1, 3, 0],
		[-1, 4, -1],
		[0, 5, 1],
		[0, 6, 1]
	])
		w.set(x + dx, y + dy, z + dz, 'wood');
}

function palm(w, x, y, z) {
	for (let i = 0; i < 5; i++) w.set(x, y + i, z, 'wood');
	w.set(x, y + 5, z, 'leaf');
	for (const [dx, dz] of [
		[1, 0],
		[-1, 0],
		[0, 1],
		[0, -1]
	]) {
		w.set(x + dx, y + 5, z + dz, 'leaf');
		w.set(x + dx * 2, y + 5, z + dz * 2, 'leaf2');
		w.set(x + dx * 3, y + 4, z + dz * 3, 'leaf2');
		w.set(x + dx, y + 4, z + dz, 'crate');
	}
}

const TREES = { oak: tree, pine, bare, palm };

function crates(w, x, y, z) {
	for (const [dx, dy, dz] of [
		[0, 0, 0],
		[1, 0, 0],
		[0, 0, 1],
		[1, 0, 1],
		[0, 1, 0]
	])
		w.set(x + dx, y + dy, z + dz, (dx + dy + dz) % 2 ? 'strap' : 'crate');
}

function house(w, x, y, z) {
	for (let i = 0; i < 6; i++)
		for (let k = 0; k < 5; k++)
			for (let j = 0; j < 3; j++) {
				const edge = i === 0 || i === 5 || k === 0 || k === 4;
				if (!edge) continue;
				const corner = (i === 0 || i === 5) && (k === 0 || k === 4);
				w.set(x + i, y + j, z + k, corner ? 'wood' : 'plank');
			}
	for (const [i, k] of [
		[1, 4],
		[4, 4],
		[5, 2]
	])
		w.lamp(x + i, y + 1, z + k, 'win');
	w.del(x + 2, y, z + 4);
	w.del(x + 2, y + 1, z + 4);
	w.set(x + 2, y, z + 3, 'dark');
	w.set(x + 2, y + 1, z + 3, 'dark');
	for (let s = 0; s < 4; s++)
		for (let i = -1; i < 7; i++) {
			const k0 = z - 1 + s,
				k1 = z + 5 - s;
			w.set(x + i, y + 3 + s, k0, s % 2 ? 'roof2' : 'roof');
			w.set(x + i, y + 3 + s, k1, s % 2 ? 'roof2' : 'roof');
			if (i === 0 || i === 5) for (let k = k0 + 1; k < k1; k++) w.set(x + i, y + 3 + s, k, 'plank');
		}
}

/** The floating island of the home page, dressed for a season of voxel.seasons.js. */
function heroWorld(seed = 7, season = 'none') {
	const look = LOOKS[season] ?? {};
	const grow = TREES[look.tree] ?? tree;
	const w = new World({ ...C, ...look.colours }),
		r = rng(seed),
		n = valueNoise(seed),
		R = 17;
	const top = new Map();
	for (let x = -R; x <= R; x++)
		for (let z = -R; z <= R; z++) {
			const d = Math.hypot(x, z * 1.08) / R + (n(x * 0.18, z * 0.18) - 0.5) * 0.35;
			if (d > 1) continue;
			const hill = Math.max(0, (-x - z) / R) * 5;
			const h = Math.round(n(x * 0.11, z * 0.11) * 3 + hill);
			const depth = Math.round((1 - d * d) * 11 + n(x * 0.4, z * 0.4) * 3) + 1;
			const pond = Math.hypot(x - 5, z - 7) < 4.4;
			const H = pond ? 0 : h;
			for (let y = -depth; y <= H; y++)
				w.set(
					x,
					y,
					z,
					y === H
						? pond
							? 'sand'
							: r() > 0.82
								? 'grass2'
								: 'grass'
						: y > H - 3
							? 'dirt'
							: r() > 0.6
								? 'stone2'
								: 'stone'
				);
			if (pond) {
				if (look.frozen) w.set(x, 0, z, 'ice');
				else {
					w.del(x, 0, z);
					w.water.push([x, -0.15, z]);
				}
				w.set(x, -1, z, 'sand');
			}
			top.set(`${x},${z}`, H);
		}
	const y = (x, z) => (top.get(`${x},${z}`) ?? 0) + 1;
	const flat = (x0, z0, sx, sz, h) => {
		for (let x = x0; x < x0 + sx; x++)
			for (let z = z0; z < z0 + sz; z++) {
				for (let q = h + 1; q < h + 9; q++) w.del(x, q, z);
				for (let q = -1; q <= h; q++) w.set(x, q, z, q === h ? 'grass' : 'dirt');
				top.set(`${x},${z}`, h);
			}
	};
	flat(-9, -5, 9, 9, 2);
	house(w, -8, 3, -3);
	for (const [x, z] of [
		[-13, -2],
		[-9, -11],
		[-2, -13],
		[4, -11],
		[11, -6],
		[-12, 6],
		[13, 1]
	])
		if (top.has(`${x},${z}`)) grow(w, x, y(x, z), z, r);
	crates(w, 2, y(2, 0), 0);
	for (let i = 0; i < 9; i++) {
		const x = -5 + i,
			z = 3 + ((i / 3) | 0);
		w.set(x, y(x, z) - 1, z, 'sand');
	}
	for (const [x, z] of [
		[-1, 4],
		[8, 2],
		[-9, 7],
		[2, -6]
	]) {
		w.set(x, y(x, z), z, 'wood');
		w.set(x, y(x, z) + 1, z, 'wood');
		w.lamp(x, y(x, z) + 2, z);
	}
	for (let i = 0; i < (look.flowers ?? 40); i++) {
		const x = ((r() - 0.5) * 2 * R) | 0,
			z = ((r() - 0.5) * 2 * R) | 0;
		if (top.has(`${x},${z}`) && Math.hypot(x - 5, z - 7) > 5 && !w.has(x, y(x, z), z))
			w.set(x, y(x, z), z, r() > 0.5 ? 'flower' : 'leaf2');
	}
	for (const [ox, oy, oz] of [
		[-24, 5, 8],
		[22, 9, -14],
		[20, -6, 12]
	]) {
		for (let x = -3; x <= 3; x++)
			for (let z = -3; z <= 3; z++) {
				const d = Math.hypot(x, z);
				if (d > 3.2) continue;
				for (let q = -Math.round(4 - d); q <= 0; q++)
					w.set(ox + x, oy + q, oz + z, q === 0 ? 'grass' : q > -2 ? 'dirt' : 'stone');
			}
		grow(w, ox, oy + 1, oz, r);
	}
	look.decorate?.(w, y);
	w.sky = look.sky;
	w.drift = look.drift;
	return w;
}

const DIRS = [
	[
		[1, 0, 0],
		[0, 1, 0],
		[0, 0, 1]
	],
	[
		[-1, 0, 0],
		[0, 0, 1],
		[0, 1, 0]
	],
	[
		[0, 1, 0],
		[0, 0, 1],
		[1, 0, 0]
	],
	[
		[0, -1, 0],
		[1, 0, 0],
		[0, 0, 1]
	],
	[
		[0, 0, 1],
		[1, 0, 0],
		[0, 1, 0]
	],
	[
		[0, 0, -1],
		[0, 1, 0],
		[1, 0, 0]
	]
];
const SUN = [0.45, 0.82, 0.36];
const STRIDE = 15;

/** Only faces that can be seen, with ambient occlusion, sun shadow and lamp light written into them. */
function mesh(w) {
	const out = [],
		delays = [],
		s = rng(3);
	const lit = (p) => {
		for (let t = 0.7; t < 22; t += 0.55)
			if (w.has(Math.floor(p[0] + SUN[0] * t), Math.floor(p[1] + SUN[1] * t), Math.floor(p[2] + SUN[2] * t)))
				return 0;
		return 1;
	};
	for (const v of w.map.values()) {
		const jit = 0.92 + s() * 0.14,
			delay = s() * 0.35 + Math.min(1, Math.hypot(v.x, v.z) / 30) * 0.65;
		for (const [n, u, t] of DIRS) {
			const o = [v.x + n[0], v.y + n[1], v.z + n[2]];
			if (w.has(...o)) continue;
			const shade = lit([v.x + 0.5 + n[0] * 0.55, v.y + 0.5 + n[1] * 0.55, v.z + 0.5 + n[2] * 0.55]);
			const q = [
				[-1, -1],
				[1, -1],
				[1, 1],
				[-1, 1]
			].map(([a, b]) => {
				const s1 = w.has(o[0] + u[0] * a, o[1] + u[1] * a, o[2] + u[2] * a);
				const s2 = w.has(o[0] + t[0] * b, o[1] + t[1] * b, o[2] + t[2] * b);
				const cn = w.has(o[0] + u[0] * a + t[0] * b, o[1] + u[1] * a + t[1] * b, o[2] + u[2] * a + t[2] * b);
				const ao = s1 && s2 ? 0 : 3 - (s1 + s2 + cn);
				const p = [0, 1, 2].map((i) => [v.x, v.y, v.z][i] + 0.5 + (n[i] + u[i] * a + t[i] * b) * 0.5);
				let warm = [0, 0, 0];
				for (const l of w.lamps) {
					const d = [l[0] - p[0], l[1] - p[1], l[2] - p[2]],
						len = Math.hypot(...d);
					if (len > 9) continue;
					const k =
						(1 - len / 9) ** 2 *
						(0.35 + 0.65 * Math.max(0, (d[0] * n[0] + d[1] * n[1] + d[2] * n[2]) / (len || 1)));
					warm = warm.map((c, i) => c + l[3 + i] * k);
				}
				return { p, ao: ao / 3, warm };
			});
			const order = q[0].ao + q[2].ao > q[1].ao + q[3].ao ? [0, 1, 2, 0, 2, 3] : [1, 2, 3, 1, 3, 0];
			for (const i of order)
				out.push(...q[i].p, ...n, ...v.c.map((c) => c * jit), q[i].ao, shade, v.glow, ...q[i].warm);
		}
		// One build-up delay per vertex of this voxel.
		while (delays.length < out.length / STRIDE) delays.push(delay);
	}
	const count = out.length / STRIDE,
		data = new Float32Array(count * (STRIDE + 1));
	for (let i = 0; i < count; i++) {
		data.set(out.slice(i * STRIDE, (i + 1) * STRIDE), i * (STRIDE + 1));
		data[i * (STRIDE + 1) + STRIDE] = delays[i];
	}
	return data;
}

// ---------- matrices ----------
const mul = (a, b) => {
	const o = new Float32Array(16);
	for (let c = 0; c < 4; c++)
		for (let r = 0; r < 4; r++)
			o[c * 4 + r] =
				a[r] * b[c * 4] + a[4 + r] * b[c * 4 + 1] + a[8 + r] * b[c * 4 + 2] + a[12 + r] * b[c * 4 + 3];
	return o;
};
const persp = (fov, asp, sx, sy) => {
	const f = 1 / Math.tan(fov / 2);
	return new Float32Array([f / asp, 0, 0, 0, 0, f, 0, 0, -sx, -sy, -1.005, -1, 0, 0, -2.005, 0]);
};
function look(eye, at) {
	const norm = (v) => {
		const l = Math.hypot(...v);
		return v.map((x) => x / l);
	};
	const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]];
	const dot = (a, b) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
	const z = norm([eye[0] - at[0], eye[1] - at[1], eye[2] - at[2]]),
		x = norm(cross([0, 1, 0], z)),
		y = cross(z, x);
	return new Float32Array([
		x[0],
		y[0],
		z[0],
		0,
		x[1],
		y[1],
		z[1],
		0,
		x[2],
		y[2],
		z[2],
		0,
		-dot(x, eye),
		-dot(y, eye),
		-dot(z, eye),
		1
	]);
}

// ---------- shaders ----------
const COMMON = `#version 300 es
precision highp float;
uniform float uNight, uTime;
uniform vec3 uHorD, uHorN, uZenD, uZenN;
vec3 mix3(vec3 day, vec3 dusk, vec3 night){ return uNight<.5 ? mix(day,dusk,uNight*2.) : mix(dusk,night,uNight*2.-1.); }
vec3 horizon(){ return mix3(uHorD, vec3(.98,.55,.33), uHorN); }
vec3 zenith(){ return mix3(uZenD, vec3(.24,.25,.46), uZenN); }
`;
const SKY_V = `#version 300 es
out vec2 uv; void main(){ vec2 p=vec2((gl_VertexID<<1)&2, gl_VertexID&2); uv=p; gl_Position=vec4(p*2.-1.,.9999,1.); }`;
const SKY_F =
	COMMON +
	`
in vec2 uv; out vec4 o; uniform float uAsp;
float h(vec2 p){ return fract(sin(dot(p,vec2(127.1,311.7)))*43758.5453); }
float n(vec2 p){ vec2 i=floor(p), f=fract(p); f=f*f*(3.-2.*f); return mix(mix(h(i),h(i+vec2(1,0)),f.x), mix(h(i+vec2(0,1)),h(i+1.),f.x), f.y); }
float fbm(vec2 p){ float a=.5,s=0.; for(int i=0;i<4;i++){ s+=a*n(p); p*=2.03; a*=.5; } return s; }
void main(){
	vec2 q=vec2(uv.x*uAsp, uv.y);
	vec3 c=mix(horizon(), zenith(), smoothstep(.0,.95,uv.y));
	// sun by day, moon by night: one disc that sinks and rises again
	vec2 sp=vec2((uAsp<1.?.88:.64)*uAsp, mix(.86,.84,uNight) - sin(uNight*3.14159)*.42);
	float d=length(q-sp);
	vec3 disc=mix3(vec3(1.,.97,.85), vec3(1.,.72,.42), vec3(.86,.93,1.));
	float moonCut=smoothstep(.040,.043,length(q-sp-vec2(.018,.014)));
	c=mix(c, disc, smoothstep(.046,.042,d)*mix(1.,moonCut,step(.6,uNight)));
	c+=disc*exp(-d*9.)*.22;
	// stars
	vec2 g=q*90.; vec2 id=floor(g); float s=step(.985,h(id))*smoothstep(.32,.05,length(fract(g)-.5));
	c+=s*(.55+.45*sin(uTime*2.+h(id)*40.))*smoothstep(.55,1.,uNight)*smoothstep(.25,.7,uv.y);
	// aurora, a nod to the teal of the scarf
	float band=exp(-pow((uv.y-.70-fbm(vec2(q.x*1.6-uTime*.03,uTime*.02))*.22)*9.,2.));
	c+=vec3(.10,.55,.52)*band*fbm(vec2(q.x*7.+uTime*.08,uv.y*2.))*smoothstep(.6,1.,uNight)*.75;
	// clouds in blocks
	vec2 cp=floor(vec2(q.x*38.+uTime*.9, uv.y*70.))/vec2(38.,70.);
	float cl=smoothstep(.56,.66,fbm(cp*vec2(2.6,7.)))*smoothstep(.15,.45,uv.y)*smoothstep(1.,.7,uv.y);
	c=mix(c, mix3(vec3(1.), vec3(1.,.78,.66), vec3(.11,.17,.23)), cl*.55);
	o=vec4(c+(h(uv*uTime*.0+uv*913.)-.5)/255.,1.);
}`;
const VOX_V = `#version 300 es
in vec3 p, n, col, warm; in float ao, sh, glow, delay;
uniform mat4 uVP; uniform float uBuild;
out vec3 vN, vC, vW, vP; out float vAo, vSh, vG, vFog;
void main(){
	float k=clamp(uBuild*2.2-delay*1.2,0.,1.), e=1.+2.4*pow(k-1.,3.)+1.4*pow(k-1.,2.);
	vec3 q=p+vec3(0.,(1.-e)*14.,0.);
	gl_Position=uVP*vec4(q,1.); if(k<=0.) gl_Position=vec4(2.,2.,2.,1.);
	vN=n; vC=col; vW=warm; vAo=ao; vSh=sh; vG=glow; vP=p; vFog=gl_Position.w;
}`;
const VOX_F =
	COMMON +
	`
in vec3 vN, vC, vW, vP; in float vAo, vSh, vG, vFog; out vec4 o; uniform float uFog;
void main(){
	vec3 sun=mix3(vec3(1.05,.98,.86), vec3(1.15,.58,.32), vec3(.20,.32,.52));
	vec3 amb=mix3(vec3(.52,.60,.70), vec3(.42,.34,.52), vec3(.11,.17,.27));
	float nl=max(dot(vN,normalize(vec3(.45,.82,.36))),0.);
	float ao=mix(.42,1.,vAo);
	vec3 l=amb*(.75+.25*vN.y) + sun*nl*vSh*.85;
	// a hint of the pixel grid on every face
	vec3 f=floor(vP*4.+.001-vN*.5); float grain=fract(sin(dot(f,vec3(12.9898,78.233,37.719)))*43758.5453);
	vec3 base=vC*(.94+.12*grain);
	vec3 c=base*l*ao + base*vW*uNight*1.5*ao;
	c=mix(c, vC*1.25, vG*(.35+.65*uNight));
	float fog=smoothstep(uFog, uFog*1.9, vFog);
	o=vec4(mix(c, horizon(), fog*.85), 1.);
}`;
const WAT_V = `#version 300 es
in vec3 p; uniform mat4 uVP; uniform float uTime, uBuild; out vec3 vP;
void main(){ vec3 q=p; q.y+=sin(q.x*1.3+uTime*1.6)*.07+cos(q.z*1.1+uTime*1.2)*.07; vP=q; gl_Position=uVP*vec4(q,1.); if(uBuild<.75) gl_Position=vec4(2.,2.,2.,1.); }`;
const WAT_F =
	COMMON +
	`
in vec3 vP; out vec4 o;
void main(){
	float w=sin(vP.x*3.1+uTime*2.)*sin(vP.z*2.7-uTime*1.4);
	vec3 c=mix3(vec3(.22,.62,.72), vec3(.45,.35,.55), vec3(.05,.20,.31));
	c+=smoothstep(.75,1.,w)*mix3(vec3(.6), vec3(.7,.4,.2), vec3(.25,.4,.55));
	o=vec4(c,.82);
}`;
const GLOW_V = `#version 300 es
in vec3 p, col; uniform mat4 uVP; uniform float uPx, uTime, uBuild; out vec3 vC; out float vF;
void main(){ vC=col; gl_Position=uVP*vec4(p,1.); gl_PointSize=uPx*5.5/gl_Position.w; vF=(.9+.1*sin(uTime*7.+p.x*3.))*step(.9,uBuild); }`;
const GLOW_F =
	COMMON +
	`
in vec3 vC; in float vF; out vec4 o;
void main(){ float d=length(gl_PointCoord-.5)*2.; o=vec4(vC*exp(-d*d*4.)*.55*uNight*vF*step(d,1.),0.); }`;
const MOTE_V = `#version 300 es
in vec3 p; uniform mat4 uVP; uniform float uTime, uPx; out float vA;
void main(){ vec3 q=p+vec3(sin(uTime*.4+p.z)*1.2, sin(uTime*.6+p.x*2.)*.8, cos(uTime*.35+p.y)*1.2); gl_Position=uVP*vec4(q,1.); gl_PointSize=uPx*.28/gl_Position.w; vA=.5+.5*sin(uTime*2.5+p.x*7.); }`;
const MOTE_F =
	COMMON +
	`
in float vA; out vec4 o;
void main(){ float d=length(gl_PointCoord-.5)*2.; o=vec4(vec3(1.,.82,.42)*exp(-d*d*3.)*vA*smoothstep(.6,1.,uNight),0.); }`;

const DRIFT_V = `#version 300 es
in vec3 p, col; uniform mat4 uVP; uniform float uTime, uPx, uFall, uSway, uSize; out vec3 vC;
void main(){
	vec3 q=p; q.y=mod(p.y+uTime*uFall+4.,24.)-4.;
	q.x+=sin(uTime*.7+p.z)*uSway; q.z+=cos(uTime*.5+p.x)*uSway*.5;
	vC=col; gl_Position=uVP*vec4(q,1.); gl_PointSize=uPx*uSize/gl_Position.w;
}`;
const DRIFT_F = `#version 300 es
precision highp float;
in vec3 vC; out vec4 o;
void main(){ o=vec4(vC,.92); }`;

function program(gl, v, f) {
	const p = gl.createProgram();
	for (const [type, src] of [
		[gl.VERTEX_SHADER, v],
		[gl.FRAGMENT_SHADER, f]
	]) {
		const s = gl.createShader(type);
		gl.shaderSource(s, src);
		gl.compileShader(s);
		if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s));
		gl.attachShader(p, s);
	}
	gl.linkProgram(p);
	if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(p));
	const u = {};
	return { p, u: (n) => (u[n] ??= gl.getUniformLocation(p, n)) };
}

function buffer(gl, prog, data, layout) {
	const vao = gl.createVertexArray();
	gl.bindVertexArray(vao);
	gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer());
	gl.bufferData(gl.ARRAY_BUFFER, data, gl.STATIC_DRAW);
	const stride = layout.reduce((a, [, n]) => a + n, 0);
	let off = 0;
	for (const [name, size] of layout) {
		const at = gl.getAttribLocation(prog.p, name);
		if (at >= 0) {
			gl.enableVertexAttribArray(at);
			gl.vertexAttribPointer(at, size, gl.FLOAT, false, stride * 4, off * 4);
		}
		off += size;
	}
	gl.bindVertexArray(null);
	return { vao, count: data.length / stride };
}

class Renderer {
	constructor(canvas, opts = {}) {
		this.canvas = canvas;
		const gl = (this.gl = canvas.getContext('webgl2', {
			antialias: true,
			preserveDrawingBuffer: !!opts.still,
			premultipliedAlpha: true
		}));
		// A context that is lost compiles nothing, and getContext still hands it out.
		if (gl?.isContextLost()) this.gl = null;
		if (!this.gl) return;
		this.sky = program(gl, SKY_V, SKY_F);
		this.vox = program(gl, VOX_V, VOX_F);
		this.wat = program(gl, WAT_V, WAT_F);
		this.glow = program(gl, GLOW_V, GLOW_F);
		this.mote = program(gl, MOTE_V, MOTE_F);
		this.fly = program(gl, DRIFT_V, DRIFT_F);
		this.empty = gl.createVertexArray();
	}
	load(world) {
		const gl = this.gl;
		if (!gl) return;
		this.mesh = buffer(gl, this.vox, mesh(world), [
			['p', 3],
			['n', 3],
			['col', 3],
			['ao', 1],
			['sh', 1],
			['glow', 1],
			['warm', 3],
			['delay', 1]
		]);
		const water = [];
		for (const [x, y, z] of world.water)
			for (const [a, b] of [
				[0, 0],
				[1, 0],
				[1, 1],
				[0, 0],
				[1, 1],
				[0, 1]
			])
				water.push(x + a, y + 0.75, z + b);
		this.water = water.length ? buffer(gl, this.wat, new Float32Array(water), [['p', 3]]) : null;
		this.lamps = world.lamps.length
			? buffer(gl, this.glow, new Float32Array(world.lamps.flat()), [
					['p', 3],
					['col', 3]
				])
			: null;
		const r = rng(11),
			motes = [];
		for (let i = 0; i < 70; i++) motes.push((r() - 0.5) * 34, r() * 12 + 1, (r() - 0.5) * 34);
		this.motes = buffer(gl, this.mote, new Float32Array(motes), [['p', 3]]);
		this.skyColours = {
			horizon: '#cce8ed',
			zenith: '#5ca8d4',
			horizonNight: '#17303d',
			zenithNight: '#050b13',
			...world.sky
		};
		this.drift = world.drift;
		const bits = [];
		for (let i = 0; i < (world.drift?.count ?? 0); i++)
			bits.push(
				(r() - 0.5) * 60,
				r() * 24,
				(r() - 0.5) * 50,
				...hex(world.drift.colours[i % world.drift.colours.length])
			);
		this.bits = bits.length
			? buffer(gl, this.fly, new Float32Array(bits), [
					['p', 3],
					['col', 3]
				])
			: null;
	}
	// shortcut: one mesh per canvas and no level of detail, enough for an island of a few thousand blocks.
	/** cam: { angle, pitch, dist, at, shift: [x, y] } */
	draw({ time = 0, night = 1, build = 1, cam, sky = true }) {
		const gl = this.gl;
		if (!gl || !this.mesh) return;
		const c = this.canvas,
			dpr = Math.min(devicePixelRatio || 1, 1.75);
		const W = Math.round(c.clientWidth * dpr) || c.width,
			H = Math.round(c.clientHeight * dpr) || c.height;
		if (c.width !== W || c.height !== H) {
			c.width = W;
			c.height = H;
		}
		gl.viewport(0, 0, W, H);
		gl.clearColor(0, 0, 0, 0);
		gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT);
		const use = (p) => {
			gl.useProgram(p.p);
			gl.uniform1f(p.u('uNight'), night);
			gl.uniform1f(p.u('uTime'), time);
			for (const [name, key] of [
				['uHorD', 'horizon'],
				['uHorN', 'horizonNight'],
				['uZenD', 'zenith'],
				['uZenN', 'zenithNight']
			])
				gl.uniform3fv(p.u(name), hex(this.skyColours[key]));
		};
		if (sky) {
			gl.disable(gl.DEPTH_TEST);
			use(this.sky);
			gl.uniform1f(this.sky.u('uAsp'), W / H);
			gl.bindVertexArray(this.empty);
			gl.drawArrays(gl.TRIANGLES, 0, 3);
		}
		const { angle, pitch, dist, at, shift = [0, 0] } = cam;
		const eye = [
			at[0] + Math.sin(angle) * Math.cos(pitch) * dist,
			at[1] + Math.sin(pitch) * dist,
			at[2] + Math.cos(angle) * Math.cos(pitch) * dist
		];
		const vp = mul(persp(0.5, W / H, shift[0], shift[1]), look(eye, at));
		gl.enable(gl.DEPTH_TEST);
		gl.enable(gl.CULL_FACE);
		gl.cullFace(gl.BACK);
		gl.disable(gl.BLEND);
		use(this.vox);
		gl.uniformMatrix4fv(this.vox.u('uVP'), false, vp);
		gl.uniform1f(this.vox.u('uBuild'), build);
		gl.uniform1f(this.vox.u('uFog'), dist * 1.05);
		gl.bindVertexArray(this.mesh.vao);
		gl.drawArrays(gl.TRIANGLES, 0, this.mesh.count);
		gl.disable(gl.CULL_FACE);
		gl.enable(gl.BLEND);
		if (this.water) {
			gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
			use(this.wat);
			gl.uniformMatrix4fv(this.wat.u('uVP'), false, vp);
			gl.uniform1f(this.wat.u('uBuild'), build);
			gl.bindVertexArray(this.water.vao);
			gl.drawArrays(gl.TRIANGLES, 0, this.water.count);
		}
		if (this.bits && sky && build >= 1) {
			const { fall, sway = 0.8, size = 0.38 } = this.drift;
			gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
			use(this.fly);
			gl.uniformMatrix4fv(this.fly.u('uVP'), false, vp);
			gl.uniform1f(this.fly.u('uPx'), H);
			gl.uniform1f(this.fly.u('uFall'), fall);
			gl.uniform1f(this.fly.u('uSway'), sway);
			gl.uniform1f(this.fly.u('uSize'), size);
			gl.bindVertexArray(this.bits.vao);
			gl.drawArrays(gl.POINTS, 0, this.bits.count);
		}
		gl.blendFunc(gl.ONE, gl.ONE);
		gl.depthMask(false);
		for (const [prog, buf] of [
			[this.glow, this.lamps],
			[this.mote, sky && !this.bits ? this.motes : null]
		]) {
			if (!buf) continue;
			use(prog);
			gl.uniformMatrix4fv(prog.u('uVP'), false, vp);
			gl.uniform1f(prog.u('uPx'), H);
			if (prog === this.glow) gl.uniform1f(prog.u('uBuild'), build);
			gl.bindVertexArray(buf.vao);
			gl.drawArrays(gl.POINTS, 0, buf.count);
		}
		gl.depthMask(true);
	}
}

export { heroWorld, Renderer };
