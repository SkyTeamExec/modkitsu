import { defineParams } from '@sveltejs/kit/params';

export const params = defineParams({
	legal: (param) => {
		if (param === 'terms' || param === 'privacy' || param === 'content-rules') return param;
	}
});
