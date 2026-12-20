// The Cotinha app (mobile/): a native shell whose WebView opens this very site. Inside it, the
// site reaches what a browser can't do through Capacitor plugins: haptics, the share sheet, the
// clipboard, push, deep links and the balance widget.
//
// In a browser none of this runs and none of it is downloaded: the shell injects
// window.Capacitor before the page loads, so isApp() needs no import, and every @capacitor
// module is imported dynamically, only inside the app. Every native call is wrapped: a plugin
// missing from an older app build (or failing) never breaks the site.

// ---- The Cotinha plugin (mobile/, iOS Swift + Android Kotlin): see mobile/README.md ----

/** What the balance widget shows (GET /api/me/widget builds it). */
export interface WidgetData {
	updated_at: string;
	to_receive_cents: number;
	to_pay_cents: number;
	/** Payments waiting for me to confirm. */
	to_confirm: number;
	/** The biggest balances, at most 3: positive, they owe me; negative, I owe them. */
	people: { id: string; name: string; net_cents: number }[];
	/** Unread notifications: the iPhone icon's badge. */
	unread: number;
}

export interface AppInfo {
	platform: 'ios' | 'android';
	version: string;
	build: string;
	/** This build can get pushes (Android: only when Firebase was set up). */
	push: boolean;
	/** iOS: the build uses the APNs sandbox. */
	sandbox: boolean;
}

export interface CotinhaPlugin {
	info(): Promise<AppInfo>;
	/** Saves the widget's snapshot, redraws the widgets and sets the icon's badge (iOS). */
	setWidgetData(options: { data: WidgetData }): Promise<void>;
}

// ---- Where we are ----

interface CapacitorGlobal {
	isNativePlatform?: () => boolean;
	getPlatform?: () => string;
}

function capacitor(): CapacitorGlobal | undefined {
	return typeof window === 'undefined' ? undefined : (window as unknown as { Capacitor?: CapacitorGlobal }).Capacitor;
}

/** True inside the Cotinha app. */
export function isApp(): boolean {
	try {
		return !!capacitor()?.isNativePlatform?.();
	} catch {
		return false;
	}
}

/** 'ios' or 'android' inside the app, null in a browser. */
export function appPlatform(): 'ios' | 'android' | null {
	if (!isApp()) return null;
	const p = capacitor()?.getPlatform?.();
	return p === 'ios' || p === 'android' ? p : null;
}

// ---- Loading plugins, only in the app ----

type Core = typeof import('@capacitor/core');
let core: Promise<Core | null> | undefined;

function loadCore(): Promise<Core | null> {
	return (core ??= isApp() ? import('@capacitor/core').catch(() => null) : Promise.resolve(null));
}

// A plugin proxy answers every property, `then` included, so a promise must never resolve to
// one directly (it would be taken for a promise): plugins travel in a box.
interface Box<T> {
	p: T;
}

/** A plugin loader: null in a browser, or when this app build doesn't have the plugin. */
function lazy<T>(name: string, load: (core: Core) => Promise<Box<T>>): () => Promise<Box<T> | null> {
	let box: Promise<Box<T> | null> | undefined;
	return () =>
		(box ??= (async () => {
			const c = await loadCore();
			if (!c?.Capacitor.isPluginAvailable(name)) return null;
			return await load(c);
		})().catch(() => null));
}

export const cotinhaPlugin = lazy('Cotinha', async ({ registerPlugin }) => ({ p: registerPlugin<CotinhaPlugin>('Cotinha') }));
export const appPlugin = lazy('App', async () => ({ p: (await import('@capacitor/app')).App }));
export const pushPlugin = lazy('PushNotifications', async () => ({ p: (await import('@capacitor/push-notifications')).PushNotifications }));
const sharePlugin = lazy('Share', async () => ({ p: (await import('@capacitor/share')).Share }));
const clipboardPlugin = lazy('Clipboard', async () => ({ p: (await import('@capacitor/clipboard')).Clipboard }));
const hapticsPlugin = lazy('Haptics', async () => ({ p: await import('@capacitor/haptics') }));
const browserPlugin = lazy('Browser', async () => ({ p: (await import('@capacitor/browser')).Browser }));
// Only hide() is used, so no npm package: the native plugin is in the app (mobile/package.json).
const splashPlugin = lazy('SplashScreen', async ({ registerPlugin }) => ({ p: registerPlugin<{ hide(): Promise<void> }>('SplashScreen') }));

// ---- The app's own sheets ----

// The share sheet, a system permission prompt or the browser sheet over the site: the back
// gesture must not reach the page under them.
let sheets = 0;
let browsing = false;
let browserWatched = false;

/** True while one of the app's own sheets covers the site. */
export function ownSheetOpen(): boolean {
	return sheets > 0 || browsing;
}

/** Runs work (a share sheet, a permission prompt) as one of the app's own sheets. */
export async function asOwnSheet<T>(work: () => Promise<T>): Promise<T> {
	sheets++;
	try {
		return await work();
	} finally {
		sheets--;
	}
}

/**
 * Another site's page (another nelsul.com app, a link in a description): over the app, in the
 * system's browser sheet (Safari's on iOS, a Chrome Custom Tab on Android), so closing it comes
 * back here. A new tab on the web.
 */
export async function openExternal(url: string): Promise<void> {
	const browser = await browserPlugin();
	if (browser) {
		try {
			if (!browserWatched) {
				browserWatched = true;
				await browser.p.addListener('browserFinished', () => (browsing = false)).catch(() => {});
			}
			browsing = true;
			await browser.p.open({ url, presentationStyle: 'fullscreen', toolbarColor: '#0B0F0D' });
			return;
		} catch {
			browsing = false; /* falls back to a new window */
		}
	}
	window.open(url, '_blank', 'noopener');
}

/** The launch screen goes: the site has drawn its first page (or the offline page shows). */
export async function hideSplash(): Promise<void> {
	const splash = await splashPlugin();
	await splash?.p.hide().catch(() => {});
}

/** Calls the Cotinha plugin when the app has it. Undefined otherwise, or when the call fails. */
export async function withCotinha<T>(fn: (c: CotinhaPlugin) => Promise<T>): Promise<T | undefined> {
	const box = await cotinhaPlugin();
	if (!box) return undefined;
	try {
		return await fn(box.p);
	} catch {
		return undefined;
	}
}

let info: Promise<AppInfo | null> | undefined;

/** The app's build and what it can do; null in a browser. */
export function appInfo(): Promise<AppInfo | null> {
	return (info ??= withCotinha((c) => c.info()).then((i) => {
		if (!i) info = undefined; // try again next time
		return i ?? null;
	}));
}

// ---- Haptics ----

export type HapticKind = 'tap' | 'select' | 'success' | 'warning';

type HapticsModule = typeof import('@capacitor/haptics');
// undefined: not loaded yet; null: this app has no Haptics plugin.
let haptics: HapticsModule | null | undefined;
let hapticsLoad: Promise<void> | undefined;

/** Loads the Haptics plugin ahead of the first use. */
export function preloadHaptics(): Promise<void> {
	return (hapticsLoad ??= hapticsPlugin().then((box) => {
		haptics = box?.p ?? null;
	}));
}

function play({ Haptics, ImpactStyle, NotificationType }: HapticsModule, kind: HapticKind) {
	try {
		const done =
			kind === 'select'
				? Haptics.selectionChanged()
				: kind === 'success'
					? Haptics.notification({ type: NotificationType.Success })
					: kind === 'warning'
						? Haptics.notification({ type: NotificationType.Warning })
						: Haptics.impact({ style: ImpactStyle.Light });
		done.catch(() => {});
	} catch {
		/* no haptic this time */
	}
}

/** A haptic, in the app only (a payment confirmed, the Pix code copied). Nothing in a browser. */
export function haptic(kind: HapticKind): void {
	if (!isApp() || haptics === null) return;
	if (haptics) play(haptics, kind);
	else void preloadHaptics().then(() => haptics && play(haptics, kind));
}

// ---- Share and copy ----

export type Shared = 'shared' | 'cancelled' | 'failed' | 'unsupported';

/**
 * Opens the share sheet: the system's own in the app (Android's WebView has no navigator.share),
 * navigator.share in browsers that have it.
 */
export async function shareSheet(data: { title?: string; text?: string; url?: string }): Promise<Shared> {
	if (isApp()) {
		const box = await sharePlugin();
		if (box) {
			try {
				await asOwnSheet(() => box.p.share({ ...data, dialogTitle: 'Compartilhar' }));
				return 'shared';
			} catch {
				return 'cancelled'; // closing the sheet rejects, and it's by far the most common failure
			}
		}
	}
	// In a browser this runs right in the tap (no await before it): iOS refuses the sheet later.
	if (typeof navigator.share !== 'function') return 'unsupported';
	try {
		await navigator.share(data);
		return 'shared';
	} catch (err) {
		return (err as DOMException)?.name === 'AbortError' ? 'cancelled' : 'failed';
	}
}

/**
 * Copies text: through the system clipboard in the app (Android's WebView may refuse
 * navigator.clipboard), the browser's elsewhere. False when it couldn't.
 */
export async function copyText(text: string): Promise<boolean> {
	if (isApp()) {
		const box = await clipboardPlugin();
		if (box) {
			try {
				await box.p.write({ string: text });
				haptic('success');
				return true;
			} catch {
				/* the browser's way below */
			}
		}
	}
	try {
		await navigator.clipboard.writeText(text);
		return true;
	} catch {
		return false;
	}
}

// ---- The widget ----

let widgetRun: Promise<void> | null = null;
let widgetAgain = false;
// Signed out (clearWidget, until widgetSignedIn): refreshes do nothing, and one already on its
// way is dropped by its generation, so the widget never shows the person who just left.
let widgetOff = true;
let widgetGen = 0;

async function sendWidget(): Promise<void> {
	const gen = widgetGen;
	// Not through api.ts: a 401 here must not send the page to the login.
	const r = await fetch('/api/me/widget', { credentials: 'same-origin' });
	if (gen !== widgetGen) return; // signed out meanwhile
	if (r.status === 401) return emptyWidget();
	if (!r.ok) return;
	const data = (await r.json()) as WidgetData;
	if (!data || typeof data !== 'object') return;
	await withCotinha((c) => c.setWidgetData({ data }));
}

/**
 * Refreshes the widget (and the icon's badge) from the server. Calls that come while one is on
 * its way share a single follow-up, so a burst costs two fetches at most.
 */
export function refreshWidget(): void {
	if (!isApp() || widgetOff) return;
	if (widgetRun) {
		widgetAgain = true;
		return;
	}
	widgetRun = sendWidget()
		.catch(() => {})
		.finally(() => {
			widgetRun = null;
			if (widgetAgain) {
				widgetAgain = false;
				refreshWidget();
			}
		});
}

/** Nothing owed, nothing to confirm, no badge. */
async function emptyWidget(): Promise<void> {
	const data: WidgetData = { updated_at: new Date().toISOString(), to_receive_cents: 0, to_pay_cents: 0, to_confirm: 0, people: [], unread: 0 };
	await withCotinha((c) => c.setWidgetData({ data }));
}

/** Signing out: the widget is emptied and stays so until someone signs in. */
export async function clearWidget(): Promise<void> {
	widgetOff = true;
	widgetGen++;
	await emptyWidget();
}

/** Someone signed in: the widget follows them (again, after a sign-out). */
export function widgetSignedIn(): void {
	widgetOff = false;
	refreshWidget();
}

// ---- A newer version of the app ----

/** One app's newest build (GET /api/app/release, api/release.json). */
export interface AppRelease {
	version: string;
	build: number;
	/** The APK on Android, the app's page in TestFlight on iOS. */
	url: string;
}

/** A newer build than this app's, to tell people about. */
export interface Update extends AppRelease {
	platform: 'ios' | 'android';
}

let updateSkipped = false;

/**
 * The newest build of this app when it is newer than the one running, else null (also in a
 * browser, or when the server can't say). Neither app updates by itself: Android's is an APK handed
 * around, iOS's comes through TestFlight.
 */
export async function checkUpdate(): Promise<Update | null> {
	if (!isApp() || updateSkipped) return null;
	const info = await appInfo();
	if (!info) return null;
	try {
		const r = await fetch('/api/app/release', { cache: 'no-store' });
		if (!r.ok) return null;
		const releases = (await r.json()) as Record<'ios' | 'android', AppRelease>;
		const newest = releases[info.platform];
		const mine = Number(info.build);
		if (!newest || !Number.isFinite(mine) || !(newest.build > mine) || !/^https:\/\//.test(newest.url)) return null;
		return { ...newest, platform: info.platform };
	} catch {
		return null;
	}
}

/** "Depois": not again until the app opens again. */
export function skipUpdate(): void {
	updateSkipped = true;
}

/**
 * Gets the update. Android: the APK's address goes to the browser, which downloads it, and opening
 * it installs over this one. iOS: TestFlight's own address opens the TestFlight app; when nothing
 * takes it (no TestFlight on the phone), the web page opens over the app.
 */
export async function openUpdate(u: Update): Promise<void> {
	if (u.platform === 'android') return openExternal(u.url);
	let left = false;
	const away = () => (left = document.visibilityState === 'hidden' || left);
	document.addEventListener('visibilitychange', away);
	location.href = u.url.replace(/^https:/, 'itms-beta:');
	await new Promise((r) => setTimeout(r, 1500));
	document.removeEventListener('visibilitychange', away);
	if (!left) await openExternal(u.url);
}
