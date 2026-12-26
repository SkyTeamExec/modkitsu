import { defineParams } from '@sveltejs/kit/params';
import { LEGAL, type LegalPage } from '#lib/legal.ts';

export const params = defineParams({
	legal: (param) => {
		if (Object.hasOwn(LEGAL, param)) return param as LegalPage;
	}
});
