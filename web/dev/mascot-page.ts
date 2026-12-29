import { FRAMES, type Clip } from '../src/lib/fox/clips.ts';
import { CLIPS, FRAME, model, stage, STILLS, type Shape } from './mascot-scene.ts';

declare global {
	interface Window {
		draw: (season: string, shape: Shape, sheet: boolean, paint: boolean) => Promise<Record<string, string>>;
	}
}
const HIGH = 264;
const STILL = 640;
/** For brand/, to print. */
const PRINT = 1600;
const wide = (high: number) => Math.round((high * FRAME.width) / FRAME.height);

window.draw = async (season, shape, sheet, paint) => {
	const { renderer, scene, camera } = stage();
	const { mesh, take, long, tail } = await model(`/${season}.glb`, shape, paint);
	console.log(season, long, JSON.stringify(tail));
	scene.add(mesh);
	const made: Record<string, string> = {};
	const picture = (across: number, high: number) => {
		const canvas = document.createElement('canvas');
		[canvas.width, canvas.height] = [across, high];
		const pen = canvas.getContext('2d')!;
		pen.imageSmoothingQuality = 'high';
		return { canvas, pen };
	};
	/** Drawn at twice the size, for smooth edges. */
	const shoot = (pen: CanvasRenderingContext2D, x: number, y: number, high: number) => {
		renderer.setSize(wide(high) * 2, high * 2, false);
		renderer.render(scene, camera);
		pen.drawImage(renderer.domElement, x, y, wide(high), high);
	};
	if (sheet) {
		const high = 360;
		const names = Object.keys(CLIPS) as Clip[];
		const { canvas, pen } = picture(wide(high) * 10, high * 5);
		names.forEach((name, n) => {
			for (let k = 0; k < 4; k++) {
				take(CLIPS[name].pose(k / 4));
				shoot(pen, wide(high) * ((n % 2) * 5 + k), high * Math.floor(n / 2), high);
			}
		});
		Object.values(STILLS).forEach((pose, n) => {
			take(pose);
			shoot(pen, wide(high) * (n === 3 ? 9 : 4), high * n, high);
		});
		made.sheet = canvas.toDataURL('image/png');
	} else {
		for (const name of Object.keys(CLIPS) as Clip[]) {
			const frames = FRAMES[name];
			const { canvas, pen } = picture(wide(HIGH) * frames, HIGH);
			for (let k = 0; k < frames; k++) {
				take(CLIPS[name].pose(k / frames));
				shoot(pen, wide(HIGH) * k, 0, HIGH);
			}
			made[name] = canvas.toDataURL('image/webp', 0.76);
		}
		for (const [name, pose] of Object.entries(STILLS)) {
			const { canvas, pen } = picture(wide(STILL), STILL);
			take(pose);
			shoot(pen, 0, 0, STILL);
			made[name] = canvas.toDataURL('image/webp', 0.86);
			if (season !== 'none' && name !== 'hello') continue;
			const large = picture(wide(PRINT), PRINT);
			shoot(large.pen, 0, 0, PRINT);
			made[`print/${season === 'none' ? name : season}`] = large.canvas.toDataURL('image/webp', 0.92);
		}
	}
	renderer.dispose();
	renderer.forceContextLoss();
	return made;
};
