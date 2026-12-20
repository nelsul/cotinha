// Whether the page shown has one of the site's own pages before it in history, so the app's back
// (Android's button, iOS's edge swipe) stays in the site. SvelteKit numbers its history entries
// (a step forward adds one, replacing an entry keeps its number); the entry the site opened on is
// the first. After a reload that entry is the reloaded one: going back then counts as leaving.
const KEY = 'sveltekit:history';

let first: number | undefined;

function entry(): number | undefined {
	const i = (history.state as Record<string, unknown> | null)?.[KEY];
	return typeof i === 'number' ? i : undefined;
}

/** Called once the site has started (the root layout): the entry it opened on. */
export function rememberFirstEntry(): void {
	first ??= entry();
}

/** True when history.back() stays on the site. */
export function canGoBack(): boolean {
	const i = entry();
	return i !== undefined && first !== undefined && i > first;
}
