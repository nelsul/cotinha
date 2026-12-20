// The site's side of the Cotinha app, wired once from the root layout and loaded only inside the
// app: links that open the app (universal/app links, the widget, shortcuts) and notification taps
// open their page, links to other sites open over the app, Android's back button and iOS's edge
// swipe walk back, the widget follows the app going to the background and coming back, the launch
// screen stays until the first page is drawn, and signing in sets up push (asking for
// notifications at a calm moment, $lib/notify-ask). See $lib/native for the plugins themselves.
import type { EdgeGestureListenerEvent } from '@capacitor/app';
import { mount } from 'svelte';
import { goto } from '$app/navigation';
import { canGoBack } from './back';
import NotifyPrompt from './components/NotifyPrompt.svelte';
import {
	appInfo,
	appPlatform,
	appPlugin,
	clearWidget,
	hideSplash,
	isApp,
	openExternal,
	ownSheetOpen,
	preloadHaptics,
	pushPlugin,
	refreshWidget,
	widgetSignedIn
} from './native';
import { registerPush } from './notify-ask.svelte';
import { session } from './session.svelte';
import { openSheets } from './sheets';

const APP_ID = 'com.nelsul.cotinha';
const SITE = 'cotinha.nelsul.com';
// This phone's push token, to drop it from the server on sign-out (even after a reload).
const TOKEN = 'ct-push-token';

function getItem(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null;
	}
}

function setItem(key: string, value: string | null): void {
	try {
		if (value === null) localStorage.removeItem(key);
		else localStorage.setItem(key, value);
	} catch {
		/* not kept */
	}
}

/** A path on this site, or null: never another origin ("//evil", "/\evil"). */
export function safePath(path: string): string | null {
	return /^\/(?![/\\])/.test(path) && !/[\u0000-\u001f\\]/.test(path) ? path : null;
}

/**
 * The page a link that opened the app points to: https://cotinha.nelsul.com/pagamento/<id> or
 * cotinha://pagamento/<id> (the widget, shortcuts) → /pagamento/<id>. Null for anything that
 * isn't ours.
 */
export function linkPath(url: string): string | null {
	// The custom scheme by hand: older Android WebViews parse "scheme://host/path" URLs differently.
	const custom = /^cotinha:(?:\/\/)?(.*)$/i.exec(url);
	if (custom) return safePath('/' + custom[1].replace(/^\/+/, ''));
	try {
		const u = new URL(url);
		const ours = (u.protocol === 'https:' && u.hostname === SITE) || u.origin === location.origin;
		return ours ? safePath(u.pathname + u.search + u.hash) : null;
	} catch {
		return null;
	}
}

/** Waits until the layout knows who is signed in, so its own redirect can't race ours. */
async function sessionLoaded(): Promise<void> {
	for (let i = 0; i < 100 && !session.loaded; i++) await new Promise((r) => setTimeout(r, 50));
}

async function open(path: string | null): Promise<void> {
	if (!path) return;
	await sessionLoaded();
	await goto(path).catch(() => {});
}

// ---- Back: Android's back button, iOS's edge swipe ----

/**
 * The top open sheet closes the way Escape closes it, and the back is over once it is gone (up to
 * 400 ms for its fade).
 */
async function closeSheet(): Promise<void> {
	const open = openSheets();
	const top = open.at(-1);
	if (!top) return;
	const focused = document.activeElement;
	const el = focused instanceof HTMLElement && top.contains(focused) ? focused : top;
	el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
	for (let waited = 0; waited < 400; waited += 25) {
		await new Promise((r) => setTimeout(r, 25));
		if (openSheets().length < open.length) return;
	}
}

/**
 * A back. With a sheet open it only closes the sheet, never the page under it. Else the site's
 * history goes back, except from the home page, where Android goes to the background.
 */
async function back(canGoBack: boolean): Promise<void> {
	if (openSheets().length) return closeSheet();
	if (canGoBack && location.pathname !== '/') history.back();
	else if (appPlatform() === 'android') (await appPlugin())?.p.minimizeApp().catch(() => {});
}

// iOS: how much of the screen's width a swipe from the left edge must cover to count.
const SWIPE = 0.2;

/** iOS: a swipe from the left edge is a back, as Android's back button (Safari's own gesture). */
function edgeSwipe(e: EdgeGestureListenerEvent): void {
	if (e.phase !== 'commit' || e.swipeEdge !== 'left' || (e.progress ?? 0) < SWIPE) return;
	// The browser sheet or the share sheet is over the site: the swipe is its own.
	if (ownSheetOpen()) return;
	void back(canGoBack());
}

// ---- Links to other sites ----

/**
 * A link to another site opens over the app in the system's browser sheet instead of switching
 * out to Safari or Chrome. The site's own links stay in the app.
 */
function externalLink(e: MouseEvent): void {
	if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
	const a = e.target instanceof Element ? e.target.closest('a[href]') : null;
	if (!(a instanceof HTMLAnchorElement) || a.hasAttribute('download')) return;
	let url: URL;
	try {
		url = new URL(a.href);
	} catch {
		return;
	}
	if ((url.protocol !== 'https:' && url.protocol !== 'http:') || url.origin === location.origin || url.hostname === SITE) return;
	e.preventDefault();
	void openExternal(url.href);
}

// ---- Push ----

/** A push token for this phone (new, or the same one again on each launch): it gets my pushes. */
async function registered(token: string): Promise<void> {
	if (!token) return;
	setItem(TOKEN, token);
	const info = await appInfo();
	if (!info || !session.me?.onboarded) return;
	await fetch('/api/me/devices', {
		method: 'POST',
		credentials: 'same-origin',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ token, platform: info.platform, app: APP_ID, sandbox: info.sandbox })
	}).catch(() => {});
}

/** A token as a path segment: APNs tokens are hex and FCM's use [A-Za-z0-9_:-]; anything else is escaped. */
function tokenSegment(token: string): string {
	return token.replace(/[^A-Za-z0-9_:.-]/g, (c) => encodeURIComponent(c));
}

// ---- Wiring ----

async function listen(): Promise<void> {
	const app = await appPlugin();
	if (app) {
		try {
			await app.p.addListener('appUrlOpen', (e) => void open(linkPath(e.url)));
			// The widget shows what the app saw last: brought up to date on the way out and back in.
			await app.p.addListener('pause', () => refreshWidget());
			await app.p.addListener('resume', () => refreshWidget());
			if (appPlatform() === 'android') await app.p.addListener('backButton', (e) => void back(e.canGoBack));
			if (appPlatform() === 'ios') {
				await app.p.addListener('edgeGesture', edgeSwipe);
				await app.p.toggleEdgeGestureHandler({ enabled: true });
			}
		} catch {
			/* without these the app still works as the site does */
		}
		if (appPlatform() === 'android') {
			try {
				// A cold start from a link: Android hands it over only here (iOS sends appUrlOpen).
				const url = (await app.p.getLaunchUrl())?.url;
				const path = url ? linkPath(url) : null;
				// Once: not again when the page reloads.
				if (url && path && sessionStorage.getItem('ct-launch') !== url) {
					sessionStorage.setItem('ct-launch', url);
					if (path !== location.pathname + location.search + location.hash) void open(path);
				}
			} catch {
				/* opens on the home page instead */
			}
		}
	}

	const info = await appInfo();
	const push = info?.push ? await pushPlugin() : null;
	if (push) {
		try {
			await push.p.addListener('registration', (t) => void registered(t.value));
			await push.p.addListener('pushNotificationActionPerformed', (a) => {
				const path = (a.notification?.data as { path?: unknown } | undefined)?.path;
				void open(typeof path === 'string' ? safePath(path) : null);
			});
			// A push that arrives with the app open: the widget and the badge catch up.
			await push.p.addListener('pushNotificationReceived', () => refreshWidget());
		} catch {
			/* no notification taps */
		}
	}
}

let started = false;

/** Wires the app's events, once, as the site starts. */
export function startApp(): void {
	if (started || !isApp()) return;
	started = true;
	void preloadHaptics();
	void listen();
	document.addEventListener('click', externalLink);
	mount(NotifyPrompt, { target: document.body });
}

let shown = false;

/**
 * The root layout drew its first page (or the login): the launch screen, kept up until now so no
 * blank screen shows between it and the site (capacitor.config.ts), can go.
 */
export function siteShown(): void {
	if (shown || !isApp()) return;
	shown = true;
	// A moment for the page to paint under it. Not requestAnimationFrame: Android draws nothing of
	// the app, the WebView included, while its launch screen is up.
	setTimeout(() => void hideSplash(), 50);
}

let signedIn: string | null = null;

/**
 * Someone is signed in and past the login and onboarding (once per person per launch): the
 * widget gets their data, and a moment later push is set up if notifications are allowed (never
 * asked here: the question comes at a calm moment, $lib/notify-ask).
 */
export function appSignedIn(userId: string): void {
	if (!isApp() || signedIn === userId) return;
	signedIn = userId;
	widgetSignedIn();
	setTimeout(() => {
		if (signedIn === userId) void registerPush();
	}, 1500);
}

/**
 * Before signing out, while the session still works: this phone stops getting the person's
 * pushes, and the widget forgets them. Never holds the sign-out up for long.
 */
export async function appSignOut(): Promise<void> {
	if (!isApp()) return;
	signedIn = null;
	const token = getItem(TOKEN);
	const work = Promise.allSettled([
		token ? fetch(`/api/me/devices/${tokenSegment(token)}`, { method: 'DELETE', credentials: 'same-origin' }) : null,
		clearWidget()
	]);
	await Promise.race([work, new Promise((r) => setTimeout(r, 3000))]);
	setItem(TOKEN, null);
}
