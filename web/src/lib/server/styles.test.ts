import { describe, expect, it } from 'bun:test';
import { unstyled } from './styles.ts';

describe('unstyled', () => {
	it('takes the style attributes out of elements', () => {
		expect(unstyled('<i style="width: 12%;"></i><img alt="" class="a" style="--frames: 16;">')).toBe(
			'<i></i><img alt="" class="a">'
		);
	});

	it('leaves text and scripts as they are', () => {
		const page = '<p>write style="x" here</p><script>const a = "\\u003Ci style=\\"x\\">"</script>';
		expect(unstyled(page)).toBe(page);
	});
});
