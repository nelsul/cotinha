// Asking for notifications, in the app only. The system's own prompt never comes out of the blue
// (right after signing in): first the app asks in its own words (NotifyPrompt), at a calm moment,
// the home page with nothing over it, and only after a yes does the system ask. "Agora não" is
// remembered for a month.
import { appInfo, appPlatform, asOwnSheet, isApp, pushPlugin } from './native';
import { openSheets } from './sheets';

// The system prompt was shown (once per install; after that only the phone's settings change it).
const ASKED = 'ct-push-asked';
// When the person last said "Agora não" (ms since the epoch).
const NOT_NOW = 'ct-notify-not-now';
const AGAIN_AFTER = 30 * 24 * 60 * 60 * 1000;
// How long the home page stays on screen, with nothing else open over it, before the question shows.
const SETTLE = 2000;

/** What NotifyPrompt shows. */
export const notifyAsk = $state({ open: false, platform: '' as 'ios' | 'android' | '' });

function getItem(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}

function setItem(key: string, value: string): void {
	try {
		localStorage.setItem(key, value);
	} catch {
		/* not kept: asked again next launch */
	}
}

/** The system hasn't asked yet (Android also after one refusal, when it suggests explaining why). */
async function canAsk(): Promise<boolean> {
	if (getItem(ASKED) || Date.now() - Number(getItem(NOT_NOW) ?? 0) < AGAIN_AFTER) return false;
	if (!(await appInfo())?.push) return false;
	const push = await pushPlugin();
	if (!push) return false;
	try {
		const { receive } = await push.p.checkPermissions();
		return receive === 'prompt' || receive === 'prompt-with-rationale';
	} catch {
		return false;
	}
}

/**
 * Push for this phone, if the person allowed notifications and this build can get pushes (Android
 * only with Firebase): the token comes to app-shell's 'registration' listener. Never asks.
 */
export async function registerPush(): Promise<void> {
	const info = await appInfo();
	const push = info?.push ? await pushPlugin() : null;
	if (!push) return;
	try {
		if ((await push.p.checkPermissions()).receive === 'granted') await push.p.register();
	} catch {
		/* no pushes on this phone */
	}
}

let calm = false;
let timer: ReturnType<typeof setTimeout> | undefined;
let offered = false; // once per launch at most

/** Whether a calm moment is on screen now (the home page, loaded): the question may come. */
export function calmMoment(now: boolean): void {
	calm = now;
	clearTimeout(timer);
	if (now && !offered && isApp()) timer = setTimeout(offer, SETTLE);
}

async function offer(): Promise<void> {
	if (!calm || offered) return;
	// Something else is open over the page, or the app is in the background: a little later.
	if (openSheets().length || document.visibilityState !== 'visible') {
		timer = setTimeout(offer, SETTLE);
		return;
	}
	if (!(await canAsk())) {
		offered = true; // nothing to ask
		return;
	}
	if (!calm || offered || openSheets().length) return; // the moment passed meanwhile
	offered = true;
	notifyAsk.platform = appPlatform() ?? '';
	notifyAsk.open = true;
}

/** "Ativar avisos": now the system asks, and with a yes this phone gets pushes. */
export async function allowNotifications(): Promise<void> {
	notifyAsk.open = false;
	setItem(ASKED, '1');
	const push = await pushPlugin();
	if (!push) return;
	try {
		const { receive } = await asOwnSheet(() => push.p.requestPermissions());
		if (receive === 'granted') await registerPush();
	} catch {
		/* no pushes on this phone */
	}
}

/** "Agora não" (or closed): not asked again for a month. */
export function notNow(): void {
	notifyAsk.open = false;
	setItem(NOT_NOW, String(Date.now()));
}
