<script lang="ts">
	// Forwards live only at MXRoute: `reload` reads them again after each change.
	import ArrowIcon from '@lucide/svelte/icons/arrow-right';
	import AtSignIcon from '@lucide/svelte/icons/at-sign';
	import PencilIcon from '@lucide/svelte/icons/pencil';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import TrashIcon from '@lucide/svelte/icons/trash-2';
	import AddressField from '$lib/components/address-field.svelte';
	import FormDialog from '$lib/components/form-dialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import { api, expectOk, type Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	let { forwards, targets, domains, available, reload }: { targets: string[]; forwards: Schemas['Forward'][]; domains: string[]; available: boolean; reload: () => Promise<void> } = $props();

	let dialog = $state<'' | 'create' | 'edit' | 'delete' | 'convert'>('');
	let address = $state('');
	let local = $state('');
	let domain = $state('');
	let destinations = $state('');

	const lines = () => destinations.split(/[\s,;]+/).filter(Boolean);
	const close = () => (dialog = '');

	function create() {
		local = destinations = '';
		domain = domains[0];
		dialog = 'create';
	}

	function edit(f: Schemas['Forward']) {
		address = f.address;
		destinations = f.destinations.join('\n');
		dialog = 'edit';
	}

	async function save() {
		if (dialog === 'create') {
			address = `${local.trim().toLowerCase()}@${domain}`;
			await expectOk(api.POST('/forwards', { body: { address, destinations: lines() } }));
			toast.success(t('forward.created', { address }));
		} else {
			await expectOk(api.PUT('/forwards/{address}', { params: { path: { address } }, body: { destinations: lines() } }));
			toast.success(t('forward.saved', { address }));
		}
		await reload();
	}

	async function convert() {
		await expectOk(api.POST('/forwards/{address}/alias', { params: { path: { address } } }));
		toast.success(t('forward.converted', { address }));
		await reload();
	}

	async function remove() {
		await expectOk(api.DELETE('/forwards/{address}', { params: { path: { address } } }));
		toast.success(t('forward.deleted', { address }));
		await reload();
	}
</script>

<section class="mt-10">
	<div class="mb-6 flex flex-wrap items-start justify-between gap-3">
		<div>
			<h2 class="text-xl font-semibold">{t('forward.title')}</h2>
			<p class="text-sm text-muted-foreground">{t('forward.subtitle')}</p>
		</div>
		<Button disabled={!available || !domains.length} onclick={create}><PlusIcon /> {t('forward.new')}</Button>
	</div>
	{#if forwards.length}
		<ul class="divide-y rounded-lg border">
			{#each forwards as f (f.address)}
				<li class="flex items-center gap-3 px-4 py-2">
					<p class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 text-sm">
						<span class="font-medium break-all">{f.address}</span>
						<ArrowIcon class="size-4 text-muted-foreground" aria-label={t('forward.target')} />
						<span class="break-all text-muted-foreground">{f.destinations.join(', ')}</span>
					</p>
					{#if f.destinations.length === 1 && targets.includes(f.destinations[0].toLowerCase())}
						<Button
							variant="ghost"
							size="icon"
							title={t('forward.convert')}
							aria-label="{t('forward.convert')}: {f.address}"
							onclick={() => {
								address = f.address;
								destinations = f.destinations[0];
								dialog = 'convert';
							}}><AtSignIcon /></Button
						>
					{/if}
					<Button variant="ghost" size="icon" aria-label="{t('box.edit')} {f.address}" onclick={() => edit(f)}><PencilIcon /></Button>
					<Button
						variant="ghost"
						size="icon"
						aria-label="{t('common.delete')} {f.address}"
						onclick={() => {
							address = f.address;
							dialog = 'delete';
						}}><TrashIcon /></Button
					>
				</li>
			{/each}
		</ul>
	{:else if available}
		<p class="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('forward.empty')}</p>
	{/if}
</section>

{#if dialog === 'convert'}
	<FormDialog title={t('forward.convert')} description={t('forward.convert_help', { address, mailbox: destinations })} submit={t('forward.convert')} action={convert} onclose={close} />
{:else if dialog === 'delete'}
	<FormDialog title={t('common.delete')} description={t('forward.delete_confirm', { address })} submit={t('common.delete')} destructive action={remove} onclose={close} />
{:else if dialog}
	<FormDialog title={dialog === 'create' ? t('forward.new') : address} submit={dialog === 'create' ? t('common.create') : t('common.save')} action={save} onclose={close}>
		{#if dialog === 'create'}<AddressField {domains} bind:local bind:domain />{/if}
		<div class="grid gap-1.5 text-sm">
			<label for="destinations">{t('forward.target')}</label>
			<textarea
				id="destinations"
				required
				rows="3"
				autocapitalize="none"
				spellcheck="false"
				aria-describedby="destinations-help"
				class="w-full rounded-lg border border-input bg-transparent px-2.5 py-1.5 text-base outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 md:text-sm dark:bg-input/30"
				bind:value={destinations}
			></textarea>
			<p id="destinations-help" class="text-muted-foreground">{t('forward.help')}</p>
		</div>
	</FormDialog>
{/if}
