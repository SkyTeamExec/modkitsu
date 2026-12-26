type Checked = Pick<HTMLInputElement, 'type' | 'min' | 'max' | 'maxLength' | 'minLength' | 'title'> & {
	validity: Partial<ValidityState>;
	validationMessage: string;
};

/** What to do about a field that does not pass, in our words instead of the browser's. */
export function advice({ validity: v, ...field }: Checked): string {
	if (v.valueMissing)
		return (
			{
				checkbox: 'Tick this box to go on.',
				radio: 'Choose one of these.',
				file: 'Choose a file first.',
				'select-one': 'Choose one from the list.'
			}[field.type] ?? 'Fill this in first.'
		);
	if (v.typeMismatch)
		return field.type === 'email'
			? 'Write an e-mail address, such as name@example.com.'
			: 'Write a whole address that begins with https://.';
	if (v.patternMismatch)
		return field.title ? `Use this form: ${field.title}.` : 'This is not in the right form.';
	if (v.tooLong) return `Use at most ${field.maxLength} characters.`;
	if (v.tooShort) return `Use at least ${field.minLength} characters.`;
	if (v.rangeUnderflow) return `Use ${field.min} or more.`;
	if (v.rangeOverflow) return `Use ${field.max} or less.`;
	if (v.badInput || v.stepMismatch) return 'Write a number that fits here.';
	return field.validationMessage;
}
