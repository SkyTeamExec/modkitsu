/** The sites whose accounts people sign in with, as they write themselves. */
const names: Record<string, string> = {
	...{ github: 'GitHub', discord: 'Discord', google: 'Google' },
	...{ gitlab: 'GitLab', microsoft: 'Microsoft', modrinth: 'Modrinth', steam: 'Steam' }
};
export const providerName = (id: string) => names[id] ?? id;
