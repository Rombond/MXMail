<script lang="ts">
	import { onMount } from 'svelte';
	import ArrowIcon from '@lucide/svelte/icons/arrow-right';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import TrashIcon from '@lucide/svelte/icons/trash-2';
	import AddressField from '$lib/components/address-field.svelte';
	import Forwards from '$lib/components/forwards.svelte';
	import FormDialog from '$lib/components/form-dialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import SimpleSelect from '$lib/components/ui/simple-select.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, expectOk, unwrap, type Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	let list = $state.raw<Schemas['AliasList']>();
	let targets = $state.raw<string[]>([]);
	let domains = $state.raw<string[]>([]);
	let creating = $state(false);
	let deleting = $state('');
	let local = $state('');
	let domain = $state('');
	let mailbox = $state('');

	async function load() {
		list = await unwrap(api.GET('/aliases'));
	}
	onMount(async () => {
		try {
			const [, boxes, overview] = await Promise.all([load(), unwrap(api.GET('/mailboxes')), unwrap(api.GET('/overview'))]);
			targets = boxes.mailboxes.filter((b) => b.status === 'ready').map((b) => b.address);
			domains = overview.domains;
		} catch (e) {
			toast.error(errorText(e));
		}
	});

	function open() {
		local = '';
		domain = domains[0];
		mailbox = targets[0];
		creating = true;
	}

	async function create() {
		const address = `${local.trim().toLowerCase()}@${domain}`;
		await expectOk(api.POST('/aliases', { body: { address, mailbox } }));
		toast.success(t('alias.created', { address }));
		await load();
	}

	async function remove() {
		await expectOk(api.DELETE('/aliases/{address}', { params: { path: { address: deleting } } }));
		toast.success(t('alias.deleted', { address: deleting }));
		await load();
	}
</script>

<div class="mb-6 flex flex-wrap items-start justify-between gap-3">
	<div>
		<h1 class="text-xl font-semibold">{t('alias.title')}</h1>
		<p class="text-sm text-muted-foreground">{t('alias.subtitle')}</p>
	</div>
	<Button disabled={!targets.length || !domains.length} onclick={open}><PlusIcon /> {t('alias.new')}</Button>
</div>

{#if !list}
	<Skeleton class="h-40 w-full" />
{:else}
	{#if list.upstreamError}
		<p class="mb-4 rounded-lg border border-destructive/40 p-3 text-sm text-destructive" role="alert">{t('common.upstream_down', { detail: list.upstreamError })}</p>
	{/if}
	{#if !list.aliases.length}
		<p class="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('alias.empty')}</p>
	{:else}
		<ul class="divide-y rounded-lg border">
			{#each list.aliases as a (a.address)}
				<li class="flex items-center gap-3 px-4 py-2">
					<p class="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 text-sm">
						<span class="font-medium break-all">{a.address}</span>
						<ArrowIcon class="size-4 text-muted-foreground" aria-label={t('alias.target')} />
						<span class="break-all text-muted-foreground">{a.mailbox}</span>
					</p>
					<Button variant="ghost" size="icon" aria-label="{t('common.delete')} {a.address}" onclick={() => (deleting = a.address)}><TrashIcon /></Button>
				</li>
			{/each}
		</ul>
	{/if}
	<Forwards forwards={list.forwards} {targets} {domains} available={!list.upstreamError} reload={load} />
{/if}

{#if creating}
	<FormDialog title={t('alias.new')} description={t('alias.subtitle')} submit={t('common.create')} action={create} onclose={() => (creating = false)}>
		<AddressField {domains} bind:local bind:domain />
		<div class="grid gap-1.5 text-sm">
			<span>{t('alias.target')}</span>
			<SimpleSelect label={t('alias.target')} value={mailbox} options={targets.map((a) => ({ value: a, label: a }))} onchange={(v) => (mailbox = v)} />
		</div>
	</FormDialog>
{:else if deleting}
	<FormDialog title={t('common.delete')} description={t('alias.delete_confirm', { address: deleting })} submit={t('common.delete')} destructive action={remove} onclose={() => (deleting = '')} />
{/if}
