import { expect, test } from 'bun:test';
import { advice } from './validity.ts';

test('a field that does not pass says what to do', () => {
	const says = (flag: string, more = {}) =>
		advice({
			...{ type: 'text', min: '1', max: '9', maxLength: 5, minLength: 2, title: '' },
			...{ validationMessage: 'from the page', validity: { [flag]: true }, ...more }
		});
	expect(says('valueMissing')).toBe('Fill this in first.');
	expect(says('valueMissing', { type: 'file' })).toBe('Choose a file first.');
	expect(says('patternMismatch', { title: 'small letters' })).toBe('Use this form: small letters.');
	expect(says('rangeOverflow')).toBe('Use 9 or less.');
	expect(says('customError')).toBe('from the page');
});
