import type { components } from '#lib/api/schema.d.ts';

export type Method = components['schemas']['payoutMethod'];
/** The ways to be paid: what they are called, and what is asked for each. */
export const METHODS: Record<Method['id'], { name: string; about: string; to: string; hint: string }> = {
	paypal: {
		name: 'PayPal',
		about: 'To the email address of your PayPal account.',
		to: 'PayPal email address',
		hint: 'The account has to be yours.'
	},
	usdc: {
		name: 'Crypto (USDC)',
		about: 'To a wallet on the Polygon network.',
		to: 'Polygon wallet address',
		hint: 'It starts with 0x. What is sent to a wrong address is lost.'
	},
	gift_card: {
		name: 'Gift card',
		about: 'A code by email, for a shop in your country.',
		to: 'Email address for the code',
		hint: 'We write to it to ask which shop you want.'
	},
	charity: {
		name: 'Charity',
		about: 'Given to an organization you name.',
		to: 'Name of the charity',
		hint: 'With its website, if several have that name.'
	}
};

/** What sending an amount costs. Whole cents are left, as the ledger does it: less cannot be sent. */
export const fee = (method: Method, micros: number) =>
	micros -
	Math.floor(
		(micros - Math.max(Math.ceil((micros * method.fee_bps) / 10_000), method.min_fee_micros)) / 10_000
	) *
		10_000;

/** "3.84%, at least $0.25", from basis points and micros. */
export const feeText = (method: Method, money: (micros: number) => string) =>
	method.fee_bps || method.min_fee_micros
		? `${method.fee_bps / 100}%${method.min_fee_micros ? `, at least ${money(method.min_fee_micros)}` : ''}`
		: 'No fee';

const codes =
	'AD AE AF AG AI AL AM AO AR AS AT AU AW AX AZ BA BB BD BE BF BG BH BI BJ BL BM BN BO BQ BR BS BT BW BY BZ CA CC CD CF CG CH CI CK CL CM CN CO CR CU CV CW CX CY CZ DE DJ DK DM DO DZ EC EE EG EH ER ES ET FI FJ FK FM FO FR GA GB GD GE GF GG GH GI GL GM GN GP GQ GR GS GT GU GW GY HK HN HR HT HU ID IE IL IM IN IO IQ IR IS IT JE JM JO JP KE KG KH KI KM KN KP KR KW KY KZ LA LB LC LI LK LR LS LT LU LV LY MA MC MD ME MF MG MH MK ML MM MN MO MP MQ MR MS MT MU MV MW MX MY MZ NA NC NE NF NG NI NL NO NP NR NU NZ OM PA PE PF PG PH PK PL PM PN PR PS PT PW PY QA RE RO RS RU RW SA SB SC SD SE SG SH SI SJ SK SL SM SN SO SR SS ST SV SX SY SZ TC TD TG TH TJ TK TL TM TN TO TR TT TV TW TZ UA UG US UY UZ VA VC VE VG VI VN VU WF WS YE YT ZA ZM ZW';
const names = new Intl.DisplayNames('en', { type: 'region' });
export const country = (code: string) => names.of(code) ?? code;
export const COUNTRIES = codes
	.split(' ')
	.map((value) => ({ value, label: country(value) }))
	.toSorted((a, b) => a.label.localeCompare(b.label));

/** What each month brought, oldest first. One that may go on over the edge of a page is left out. */
export function monthly(
	entries: { period: string; amount_micros: number }[],
	{ older = false, newer = false } = {}
): [month: string, micros: number][] {
	const sums: Record<string, number> = {};
	for (const { period, amount_micros } of entries)
		if (period) sums[period] = (sums[period] ?? 0) + amount_micros;
	const all = Object.entries(sums).sort(([a], [b]) => a.localeCompare(b));
	return all.slice(older ? 1 : 0, newer ? -1 : undefined);
}
