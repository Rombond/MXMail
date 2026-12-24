<script lang="ts">
	import { onMount } from 'svelte';
	import MailQueue from '$lib/components/mail-queue.svelte';
	import SimpleSelect from '$lib/components/ui/simple-select.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, unwrap, type Schemas } from '$lib/api/client';
	import { dateTime, number, seconds, size, t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	const MB = 1024 * 1024;
	let runs = $state.raw<Schemas['SyncRun'][]>();
	let overview = $state.raw<Schemas['Overview']>();

	let queue = $state.raw<Schemas['Queue']>();

	let mailbox = $state('');
	let errorsOnly = $state(false);
	const addresses = $derived([...new Set(runs?.map((r) => r.mailbox))].sort());
	const shown = $derived(runs?.filter((r) => (!mailbox || r.mailbox === mailbox) && (!errorsOnly || r.error)) ?? []);

	onMount(async () => {
		try {
			[runs, overview, queue] = await Promise.all([unwrap(api.GET('/sync-runs')), unwrap(api.GET('/overview')), unwrap(api.GET('/queue'))]);
		} catch (e) {
			toast.error(errorText(e));
		}
	});
</script>

<h1 class="text-xl font-semibold">{t('sync.title')}</h1>
{#if !runs || !overview}
	<Skeleton class="mt-6 h-40 w-full" />
{:else}
	<p class="text-sm text-muted-foreground">
		{overview.syncInterval ? t('sync.every', { minutes: number(Math.round(overview.syncInterval / 6) / 10) }) : t('sync.manual')}
	</p>
	{#if overview.quotaLimit}
		<p class="text-sm text-muted-foreground">{t('sync.quota', { used: size(overview.quotaUsed / MB), limit: size(overview.quotaLimit / MB) })}</p>
	{/if}
	{#if queue}<MailQueue {queue} />{/if}
	<h2 class="font-medium">{t('sync.history')}</h2>
	{#if !runs.length}
		<p class="mt-3 rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('sync.empty')}</p>
	{:else}
		<div class="my-3 flex flex-wrap items-center gap-4">
			<SimpleSelect
				label={t('sync.mailbox')}
				value={mailbox}
				options={[{ value: '', label: t('sync.all_boxes') }, ...addresses.map((a) => ({ value: a, label: a }))]}
				onchange={(v) => (mailbox = v)}
			/>
			<label class="flex items-center gap-2 text-sm"><input type="checkbox" class="size-4" bind:checked={errorsOnly} /> {t('sync.errors_only')}</label>
			<p class="text-sm text-muted-foreground" aria-live="polite">{t('sync.count', { count: number(shown.length) })}</p>
		</div>
		<div class="overflow-x-auto rounded-lg border">
			<table class="w-full text-left text-sm">
				<thead class="border-b text-muted-foreground">
					<tr>
						<th class="px-4 py-2 font-medium">{t('sync.when')}</th>
						<th class="px-4 py-2 font-medium">{t('sync.mailbox')}</th>
						<th class="px-4 py-2 text-right font-medium">{t('sync.moved')}</th>
						<th class="px-4 py-2 text-right font-medium">{t('sync.duration')}</th>
						<th class="px-4 py-2 font-medium">{t('sync.result')}</th>
					</tr>
				</thead>
				<tbody class="divide-y">
					{#each shown as r (r.id)}
						<tr>
							<td class="px-4 py-2 whitespace-nowrap">{dateTime(r.startedAt)}</td>
							<td class="px-4 py-2">{r.mailbox}</td>
							<td class="px-4 py-2 text-right tabular-nums">{number(r.moved)}</td>
							<td class="px-4 py-2 text-right tabular-nums">{seconds(r.duration)}</td>
							<td class={['px-4 py-2', r.error && 'text-destructive']}>{r.error || t('sync.ok')}</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>
	{/if}
{/if}
