import { startGtm } from '#lib/gtm.ts';

startGtm(location.hostname, window as unknown as { dataLayer?: unknown[] }, document);
