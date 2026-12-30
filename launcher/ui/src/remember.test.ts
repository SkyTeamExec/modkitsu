import { expect, setSystemTime, test } from 'bun:test';
import { remember } from './remember.ts';

const soon = () => new Promise((done) => setTimeout(done, 0));

test('answers again without asking, then asks behind the old answer', async () => {
	let asked = 0;
	const look = remember(async (word: string) => `${word} ${++asked}`);
	const newer: string[] = [];
	setSystemTime(new Date(0));
	expect(await look('a')).toBe('a 1');
	expect(await look('a')).toBe('a 1');
	setSystemTime(new Date(60_000));
	expect(await look('a', (value) => newer.push(value))).toBe('a 1');
	await soon();
	expect(newer).toEqual(['a 2']);
	expect(await look('a')).toBe('a 2');
	setSystemTime(new Date(3_600_000));
	expect(await look('a')).toBe('a 3');
	setSystemTime();
});

test('a failure is asked again, and an old answer survives one', async () => {
	let fail = true;
	const look = remember(async (_: number) => {
		if (fail) throw new Error('away');
		return 'here';
	});
	setSystemTime(new Date(0));
	await expect(look(1)).rejects.toThrow('away');
	fail = false;
	expect(await look(1)).toBe('here');
	fail = true;
	setSystemTime(new Date(60_000));
	expect(await look(1)).toBe('here');
	await soon();
	expect(await look(1)).toBe('here');
	setSystemTime();
});
