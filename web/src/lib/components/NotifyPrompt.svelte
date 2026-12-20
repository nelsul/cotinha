<script lang="ts">
	// "Avisar quando te pagarem?": the app's own question before the system's notification prompt,
	// which only comes after a yes (lib/notify-ask). Mounted once by app-shell, in the app only.
	import { allowNotifications, notifyAsk, notNow } from '$lib/notify-ask.svelte';

	let allow = $state<HTMLButtonElement | null>(null);
	$effect(() => allow?.focus());

	function onkeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && notifyAsk.open) notNow();
	}
</script>

<svelte:window {onkeydown} />

{#if notifyAsk.open}
	<div class="backdrop" role="presentation" onclick={(e) => e.target === e.currentTarget && notNow()}>
		<div class="sheet" role="dialog" aria-modal="true" aria-labelledby="notify-title" aria-describedby="notify-text">
			<h2 id="notify-title" class="h2">Avisar quando te pagarem?</h2>
			<p id="notify-text">
				O celular avisa quando dividirem uma conta com você, quando te pagarem e quando confirmarem o seu Pix.
			</p>
			<p class="muted">Dá para mudar depois nos ajustes do celular.</p>
			<button bind:this={allow} class="btn" type="button" onclick={allowNotifications}>Ativar avisos</button>
			<button class="btn ghost" type="button" onclick={notNow}>Agora não</button>
		</div>
	</div>
{/if}

<style>
	.backdrop {
		position: fixed;
		inset: 0;
		z-index: 80;
		background: rgba(0, 0, 0, 0.7);
		display: flex;
		align-items: flex-end;
		justify-content: center;
	}
	.sheet {
		width: 100%;
		max-width: 520px;
		background: var(--surface);
		border-radius: 28px 28px 0 0;
		padding: 24px 20px calc(24px + env(safe-area-inset-bottom));
		display: flex;
		flex-direction: column;
		gap: 12px;
	}
	.sheet:focus {
		outline: none;
	}
	h2 {
		margin: 0;
	}
	p {
		margin: 0;
		line-height: 1.45;
		color: var(--soft);
	}
	p.muted {
		color: var(--muted);
		margin-bottom: 4px;
	}
</style>
