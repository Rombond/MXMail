<script lang="ts">
	import { onMount } from 'svelte';
	import TrashIcon from '@lucide/svelte/icons/trash-2';
	import CopyRow from '$lib/components/copy-row.svelte';
	import { Button } from '$lib/components/ui/button';
	import * as Dialog from '$lib/components/ui/dialog';
	import { Input } from '$lib/components/ui/input';
	import { api, errorText, expectOk, unwrap, type Schemas } from '$lib/api/client';
	import { dateTime, t } from '$lib/i18n/index.svelte';

	let { address, onclose }: { address: string; onclose: () => void } = $props();

	let list = $state.raw<Schemas['AppPassword'][]>();
	let name = $state('');
	let created = $state.raw<{ name: string; password: string }>();
	let error = $state('');
	let busy = $state(false);

	async function load() {
		list = await unwrap(api.GET('/mailboxes/{address}/app-passwords', { params: { path: { address } } }));
	}

	async function run(job: () => Promise<void>) {
		busy = true;
		error = '';
		try {
			await job();
			await load();
		} catch (e) {
			error = errorText(e);
		} finally {
			busy = false;
		}
	}
	onMount(() => void run(async () => {}));

	function add(e: SubmitEvent) {
		e.preventDefault();
		return run(async () => {
			const { password } = await unwrap(api.POST('/mailboxes/{address}/app-passwords', { params: { path: { address } }, body: { name } }));
			created = { name, password };
			name = '';
		});
	}
	const remove = (id: number) =>
		run(() => {
			created = undefined;
			return expectOk(api.DELETE('/mailboxes/{address}/app-passwords/{id}', { params: { path: { address, id } } }));
		});
</script>

<Dialog.Root open onOpenChange={(open) => !open && onclose()}>
	<Dialog.Content class="max-h-[90svh] overflow-y-auto">
		<Dialog.Header>
			<Dialog.Title>{t('app.title')}</Dialog.Title>
			<Dialog.Description>{t('app.help', { address })}</Dialog.Description>
		</Dialog.Header>
		{#if list?.length}
			<ul class="divide-y rounded-lg border">
				{#each list as a (a.id)}
					<li class="flex items-center gap-2 py-1 pr-1 pl-3 text-sm">
						<span class="min-w-0 flex-1 break-words">{a.name} <span class="text-muted-foreground">{dateTime(a.createdAt)}</span></span>
						<Button variant="ghost" size="icon" disabled={busy} aria-label="{t('common.delete')} {a.name}" onclick={() => remove(a.id)}><TrashIcon /></Button>
					</li>
				{/each}
			</ul>
		{:else if list}
			<p class="text-sm text-muted-foreground">{t('app.empty')}</p>
		{/if}
		{#if created}
			<div class="grid gap-2 rounded-lg border p-3">
				<p class="text-sm">{t('app.created')}</p>
				<dl><CopyRow label={created.name} value={created.password} /></dl>
			</div>
		{/if}
		<form class="flex items-end gap-2" onsubmit={add}>
			<label class="grid flex-1 gap-1.5 text-sm">
				{t('app.name')}
				<Input required maxlength={60} autocomplete="off" bind:value={name} />
			</label>
			<Button type="submit" disabled={busy}>{t('common.create')}</Button>
		</form>
		{#if error}<p class="text-sm text-destructive" role="alert">{error}</p>{/if}
		<Dialog.Footer><Button variant="outline" onclick={onclose}>{t('common.close')}</Button></Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
