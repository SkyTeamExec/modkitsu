// Google Tag Manager of modkitsu.com only: a copy somebody else hosts must not report there.
export function startGtm(host: string, win: { dataLayer?: unknown[] }, doc: Document): void {
	if (host !== 'modkitsu.com') return;
	const layer = (win.dataLayer ??= []);
	// The tags read a consent command only as an arguments object.
	// eslint-disable-next-line @typescript-eslint/no-unused-vars
	function gtag(..._args: unknown[]) {
		// eslint-disable-next-line prefer-rest-params
		layer.push(arguments);
	}
	// Refused storage keeps the privacy page true: no cookie until somebody can say yes.
	gtag('consent', 'default', {
		ad_storage: 'denied',
		ad_user_data: 'denied',
		ad_personalization: 'denied',
		analytics_storage: 'denied'
	});
	layer.push({ 'gtm.start': Date.now(), event: 'gtm.js' });
	const script = doc.createElement('script');
	script.async = true;
	script.src = 'https://www.googletagmanager.com/gtm.js?id=GTM-5JP7GZ2V';
	doc.head.append(script);
}
