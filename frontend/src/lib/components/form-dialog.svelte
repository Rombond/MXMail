<script lang="ts">
	// Every dialog of the app: a form that runs `action`, shows its error, and closes when it succeeds.
	import type { Snippet } from 'svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Dialog from '$lib/components/ui/dialog';
	import { errorText } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';

	let {
		title,
		description,
		submit,
		destructive = false,
		action,
		onclose,
		children,
	}: {
		title: string;
		description?: string;
		submit: string;
		destructive?: boolean;
		action: () => Promise<void>;
		onclose: () => void;
		children?: Snippet;
	} = $props();

	let error = $state('');
	let busy = $state(false);

	async function run(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			await action();
			onclose();
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root open onOpenChange={(open) => !open && !busy && onclose()}>
	<Dialog.Content>
		<form class="grid gap-4" onsubmit={run}>
			<Dialog.Header>
				<Dialog.Title class="break-words">{title}</Dialog.Title>
				{#if description}<Dialog.Description>{description}</Dialog.Description>{/if}
			</Dialog.Header>
			{@render children?.()}
			{#if error}<p class="text-sm break-words text-destructive" role="alert">{error}</p>{/if}
			<Dialog.Footer>
				<Button type="button" variant="outline" disabled={busy} onclick={onclose}>{t('common.cancel')}</Button>
				<Button type="submit" variant={destructive ? 'destructive' : 'default'} disabled={busy}>{submit}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
