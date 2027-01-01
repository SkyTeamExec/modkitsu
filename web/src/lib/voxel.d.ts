export type World = { lamps: number[][]; water: number[][] };
export type Camera = {
	angle: number;
	pitch: number;
	dist: number;
	at: [number, number, number];
	shift?: [number, number];
};
/** The floating island: the same seed always gives the same one. */
export function heroWorld(seed?: number): World;
export class Renderer {
	constructor(canvas: HTMLCanvasElement, opts?: { still?: boolean });
	/** Missing where the browser has no WebGL2. */
	gl: WebGL2RenderingContext | null;
	load(world: World): void;
	draw(frame: { time?: number; night?: number; build?: number; cam: Camera; sky?: boolean }): void;
}
