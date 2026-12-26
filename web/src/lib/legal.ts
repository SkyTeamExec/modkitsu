/** The legal texts, in the order to list them: /legal/<key>, written in routes/legal/<key>.md. */
export const LEGAL = {
	terms: { title: 'Terms of use', about: 'What you and ModKitsu can expect of each other.' },
	'content-rules': { title: 'Content rules', about: 'What may be published here and what may not.' },
	copyright: { title: 'Copyright', about: 'What to do when your work is here without your permission.' },
	privacy: { title: 'Privacy', about: 'What we store about you, why, and what you can do about it.' },
	security: { title: 'Security', about: 'How to tell us about a weakness, and how files are checked.' },
	rewards: { title: 'Rewards terms', about: 'The conditions for a share of the ad revenue.' },
	'rewards-info': { title: 'Rewards explained', about: 'How ad revenue would be divided, with an example.' }
} as const;
export type LegalPage = keyof typeof LEGAL;
