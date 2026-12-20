<script lang="ts">
	import '../app.css';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { loadMe, session } from '$lib/session.svelte';
	import Nav from '$lib/components/Nav.svelte';
	import { onMount } from 'svelte';
	import { rememberFirstEntry } from '$lib/back';
	import { isApp } from '$lib/native';

	let { children } = $props();

	// The app's own wiring (deep links, push, the widget, the back button), loaded only in the app.
	const shell = isApp() ? import('$lib/app-shell').catch(() => null) : null;
	// In the app the site's chrome behaves like an app's (app.css: html.in-app).
	if (shell) document.documentElement.classList.add('in-app');
	onMount(() => {
		rememberFirstEntry();
		shell?.then((m) => m?.startApp());
	});

	// Signed in and past the login and onboarding: the app sets up the widget and push.
	$effect(() => {
		const id = session.me?.onboarded ? session.me.id : null;
		const path = page.url.pathname;
		if (shell && id && path !== '/login' && path !== '/onboarding') shell.then((m) => m?.appSignedIn(id));
	});

	const publicPaths = ['/login'];
	const navPaths = ['/', '/amigos', '/estatisticas', '/perfil'];

	let ready = $state(false);

	$effect(() => {
		const path = page.url.pathname;
		(async () => {
			if (!session.loaded) await loadMe();
			const me = session.me;
			if (!me && !publicPaths.includes(path)) {
				const next = path === '/' ? '' : `?next=${encodeURIComponent(path + page.url.search)}`;
				await goto('/login' + next, { replaceState: true });
			} else if (me && !me.onboarded && path !== '/onboarding') {
				const next = path === '/' ? '' : `?next=${encodeURIComponent(path + page.url.search)}`;
				await goto('/onboarding' + next, { replaceState: true });
			} else if (me && me.onboarded && (path === '/login' || path === '/onboarding')) {
				await goto('/', { replaceState: true });
			}
			ready = true;
			// The app keeps its launch screen up until the first page is drawn.
			shell?.then((m) => m?.siteShown());
		})();
	});
</script>

{#if shell}<div class="statusbar" aria-hidden="true"></div>{/if}
{#if ready}
	{@render children()}
	{#if session.me?.onboarded && navPaths.includes(page.url.pathname)}
		<Nav />
	{/if}
{/if}
