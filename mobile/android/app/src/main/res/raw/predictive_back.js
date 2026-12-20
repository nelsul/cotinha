// Injected by PredictiveBack.kt at the start of every page of the site. It reports what the app needs to
// know about the page to tell whether a back would stay in the site (the rule web/src/lib/app-shell.ts
// follows): is a sheet open, is this the home page, and which history entry this is (so the app reads
// WebView's history again after each navigation). ctBack is the app's WebMessageListener.
(() => {
	if (window !== window.top) return;
	// The site's sheets and dialogs, as web/src/lib/sheets.ts tells them apart.
	const SHEETS = '[aria-modal="true"], dialog[open], [role="dialog"], [role="alertdialog"]';
	let sent = '';
	let queued = false;

	function check() {
		queued = false;
		if (!window.ctBack) return;
		const state = JSON.stringify({
			sheet: [...document.querySelectorAll(SHEETS)].some((el) => el.getClientRects().length > 0),
			root: location.pathname === '/',
			entry: window.navigation?.currentEntry?.id ?? location.href
		});
		if (state === sent) return;
		sent = state;
		window.ctBack.postMessage(state);
	}

	// Batches a burst of DOM changes into one look.
	function queue() {
		if (queued) return;
		queued = true;
		setTimeout(check, 0);
	}

	window.navigation?.addEventListener('currententrychange', queue);
	addEventListener('popstate', queue);
	addEventListener('DOMContentLoaded', queue);
	new MutationObserver(queue).observe(document, {
		subtree: true,
		childList: true,
		attributes: true,
		attributeFilter: ['aria-modal', 'open', 'role']
	});
	queue();
})();
