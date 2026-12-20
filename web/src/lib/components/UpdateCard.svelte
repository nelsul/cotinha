<script lang="ts">
	// "Tem versão nova do Cotinha": at the top of the home page, in the app only, when the server
	// knows of a newer build than the one running (as in Albums). Android downloads the APK; iOS
	// opens TestFlight. "Depois" hides it until the app opens again.
	import { checkUpdate, openUpdate, skipUpdate, type Update } from '$lib/native';
	import Icon from './Icon.svelte';

	let update = $state<Update | null>(null);
	checkUpdate().then((u) => (update = u));

	function later() {
		skipUpdate();
		update = null;
	}
</script>

{#if update}
	<section class="update" aria-labelledby="update-title">
		<div class="text">
			<strong id="update-title">Tem versão nova do Cotinha</strong>
			<span>
				{#if update.platform === 'android'}
					Baixe a versão {update.version} e abra o arquivo para atualizar.
				{:else}
					A versão {update.version} já está no TestFlight.
				{/if}
			</span>
		</div>
		<div class="buttons">
			<button class="btn" type="button" onclick={() => update && openUpdate(update)}>
				<Icon name="download" size={18} stroke={2.4} />
				{update.platform === 'android' ? 'Baixar' : 'Abrir TestFlight'}
			</button>
			<button class="btn ghost" type="button" onclick={later}>Depois</button>
		</div>
	</section>
{/if}

<style>
	.update {
		background: var(--note-bg);
		border: 1px solid var(--note-line);
		border-radius: 20px;
		padding: 16px;
		display: flex;
		flex-direction: column;
		gap: 14px;
	}
	.text {
		display: flex;
		flex-direction: column;
		gap: 4px;
	}
	.text span {
		color: var(--soft);
		font-size: 14px;
		line-height: 1.4;
	}
	.buttons {
		display: grid;
		grid-template-columns: minmax(0, 1fr) auto;
		gap: 10px;
	}
	.buttons .ghost {
		width: auto;
	}
</style>
