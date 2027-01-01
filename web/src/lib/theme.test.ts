import { expect, test } from 'bun:test';
import { curtain } from './theme.ts';

test('the curtain of blocks starts outside the window and ends over all of it', () => {
	for (const night of [true, false]) {
		const [from, to] = curtain(night);
		// The same points, or the browser cannot move from one to the other.
		expect(from.split(',').length).toBe(to.split(',').length);
		expect(from).toStartWith('polygon(');
	}
	expect(curtain(true)[0]).toContain('calc(0% + -112px)');
	expect(curtain(true)[1]).toContain('calc(100% + 0px)');
	expect(curtain(false)[1]).toContain('calc(0% + -112px)');
});
