<script lang="ts">
	import { onMount } from 'svelte';
	import { resolve } from '$app/paths';
	import AlertIcon from '@lucide/svelte/icons/triangle-alert';
	import CheckIcon from '@lucide/svelte/icons/circle-check';
	import RefreshIcon from '@lucide/svelte/icons/refresh-cw';
	import XIcon from '@lucide/svelte/icons/circle-x';
	import BarChart from '$lib/components/bar-chart.svelte';
	import MailboxTable from '$lib/components/mailbox-table.svelte';
	import StatTile from '$lib/components/stat-tile.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, expectOk, unwrap, type Schemas } from '$lib/api/client';
	import { problems, queueProblems } from '$lib/health';
	import { dateTime, day, number, size, t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	const MB = 1024 * 1024;
	const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
	type Data = { list: Schemas['MailboxList']; overview: Schemas['Overview']; days: Schemas['Day'][]; runs: Schemas['SyncRun'][]; queue: Schemas['Queue'] };
	let data = $state.raw<Data>();
	let dns = $state.raw<Schemas['DomainDNS'][]>([]);
	const dnsIssues = $derived(
		dns.flatMap((d) => d.records.filter((r) => r.status === 'missing' || r.status === 'wrong').map((r) => t('health.dns', { kind: r.kind.toUpperCase(), domain: d.domain }))),
	);

	async function load() {
		const [list, overview, days, runs, queue] = await Promise.all([
			unwrap(api.GET('/mailboxes')),
			unwrap(api.GET('/overview')),
			unwrap(api.GET('/daily', { params: { query: { tz } } })),
			unwrap(api.GET('/sync-runs')),
			unwrap(api.GET('/queue')),
		]);
		data = { list, overview, days, runs, queue };
	}

	onMount(() => {
		load().catch((e) => toast.error(errorText(e)));
		// once per visit: DNS records rarely change
		unwrap(api.GET('/dns'))
			.then((all) => (dns = all))
			.catch(() => {});
		const timer = setInterval(() => document.visibilityState === 'visible' && load().catch(() => {}), 30_000);
		return () => clearInterval(timer);
	});

	async function syncAll() {
		try {
			await expectOk(api.POST('/sync'));
			toast.success(t('dash.sync_started'));
			setTimeout(() => load().catch(() => {}), 5000);
		} catch (e) {
			toast.error(errorText(e));
		}
	}

	const sum = (values: number[]) => values.reduce((a, b) => a + b, 0);
</script>

{#if !data}
	<Skeleton class="h-96 w-full" />
{:else}
	{const { list, overview, days, runs, queue } = $derived(data)}
	{const boxes = $derived(list.mailboxes)}
	{const issues = $derived([...problems(list, overview), ...queueProblems(queue), ...dnsIssues])}
	{const week = $derived(sum(days.slice(-7).map((d) => d.moved)))}
	{const before = $derived(sum(days.slice(-14, -7).map((d) => d.moved)))}
	{const recent = $derived(runs.filter((r) => r.moved || r.error).slice(0, 5))}
	{const lastSync = $derived(Math.max(0, ...boxes.map((b) => b.lastSyncAt)))}

	<div class="mb-4 flex items-center justify-between gap-3">
		<h1 class="text-xl font-semibold">{t('nav.dashboard')}</h1>
		<Button variant="outline" disabled={!!list.syncing || !boxes.some((b) => b.active && b.sync)} onclick={syncAll}><RefreshIcon class={list.syncing ? 'animate-spin' : ''} /> {t('dash.sync_all')}</Button>
	</div>
	<div class="grid grid-cols-2 gap-4 lg:grid-cols-4">
		{#if issues.length}
			<section class="rounded-lg border border-destructive/50 p-4 col-span-full" aria-labelledby="issues">
				<h2 id="issues" class="flex items-center gap-2 font-medium"><AlertIcon class="size-4 text-destructive" /> {t('dash.attention')}</h2>
				<ul class="mt-2 grid gap-1 text-sm">
					{#each issues as text (text)}<li class="break-words">{text}</li>{/each}
				</ul>
			</section>
		{:else}
			<p class="flex items-center gap-2 col-span-full text-sm">
				<CheckIcon class="size-4 text-emerald-600 dark:text-emerald-500" />
				{lastSync ? t('dash.all_good', { date: dateTime(lastSync) }) : t('dash.no_sync')}
			</p>
		{/if}

		<StatTile
			label={t('dash.active')}
			value={number(boxes.filter((b) => b.active).length)}
			detail={t('dash.active_detail', { total: boxes.length, unmanaged: list.unmanaged.length })}
		/>
		<StatTile
			label={t('dash.stored')}
			value={number(sum(boxes.map((b) => b.messages ?? 0)))}
			detail={t('dash.stored_detail', { size: size(sum(boxes.map((b) => b.bytes ?? 0)) / MB) })}
		/>
		<StatTile label={t('dash.week')} value={number(week)} detail={t('dash.week_detail', { count: number(before) })} />
		<StatTile
			label={t('dash.account')}
			value={overview.quotaLimit ? size(overview.quotaUsed / MB) : '–'}
			detail={overview.quotaLimit ? t('dash.account_detail', { limit: size(overview.quotaLimit / MB) }) : undefined}
		/>

		<section class="col-span-2 flex flex-col rounded-lg border p-4 lg:col-span-3" aria-labelledby="moved">
			<h2 id="moved" class="font-medium">{t('dash.chart')}</h2>
			<div class="mt-auto pt-10">
				{#if days.some((d) => d.moved)}
					<BarChart direction="vertical" caption={t('dash.chart')} labelEvery={5} data={days.map((d) => ({ label: day(d.date), value: d.moved, text: number(d.moved) }))} />
				{:else}
					<p class="py-16 text-center text-sm text-muted-foreground">{t('sync.empty')}</p>
				{/if}
			</div>
		</section>

		<section class="col-span-2 rounded-lg border p-4 lg:col-span-1" aria-labelledby="recent">
			<div class="flex items-baseline justify-between gap-2">
				<h2 id="recent" class="font-medium">{t('dash.recent')}</h2>
				<a class="text-sm text-muted-foreground hover:text-foreground" href={resolve('/sync')}>{t('dash.see_all')}</a>
			</div>
			<ul class="mt-3 grid gap-3 text-sm">
				{#each recent as r (r.id)}
					<li class="flex items-start gap-2">
						{#if r.error}<XIcon class="mt-0.5 size-4 shrink-0 text-destructive" />{:else}<CheckIcon class="mt-0.5 size-4 shrink-0 text-muted-foreground" />{/if}
						<div class="min-w-0">
							<p class="break-words">{r.error ? t('dash.run_failed') : t('dash.run_moved', { count: number(r.moved) })}</p>
							<p class="break-words text-muted-foreground">{r.mailbox}, {dateTime(r.startedAt)}</p>
						</div>
					</li>
				{:else}
					<li class="text-muted-foreground">{t('sync.empty')}</li>
				{/each}
			</ul>
		</section>

		<section class="col-span-full min-w-0" aria-labelledby="boxes">
			<div class="mb-3 flex items-baseline justify-between gap-2">
				<h2 id="boxes" class="font-medium">{t('nav.mailboxes')}</h2>
				<a class="text-sm text-muted-foreground hover:text-foreground" href={resolve('/mailboxes')}>{t('dash.manage')}</a>
			</div>
			{#if boxes.length}
				<MailboxTable mailboxes={boxes} syncing={list.syncing} />
			{:else}
				<p class="rounded-lg border border-dashed p-8 text-center text-sm text-muted-foreground">{t('box.empty')}</p>
			{/if}
		</section>
	</div>
{/if}
