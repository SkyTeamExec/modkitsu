/** The named fields of a form, trimmed; a missing one is empty. */
export function read<Name extends string>(data: FormData, ...names: Name[]) {
	const values = names.map((name) => {
		const value = data.get(name);
		// Browsers send line breaks as CRLF.
		return [name, typeof value === 'string' ? value.replaceAll('\r\n', '\n').trim() : ''];
	});
	return Object.fromEntries(values) as Record<Name, string>;
}
