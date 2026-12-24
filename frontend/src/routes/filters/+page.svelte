<script lang="ts">
	import { onMount } from 'svelte';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import XIcon from '@lucide/svelte/icons/x';
	import FormDialog from '$lib/components/form-dialog.svelte';
	import { Button } from '$lib/components/ui/button';
	import { Input } from '$lib/components/ui/input';
	import SimpleSelect from '$lib/components/ui/simple-select.svelte';
	import { Skeleton } from '$lib/components/ui/skeleton';
	import { api, errorText, expectOk, unwrap, type Schemas } from '$lib/api/client';
	import { t } from '$lib/i18n/index.svelte';
	import { toast } from '$lib/toast.svelte';

	type CatchAll = Schemas['CatchAll'];
	type List = 'allowed' | 'blocked';
	const lists: List[] = ['allowed', 'blocked'];
	const types: CatchAll['type'][] = ['fail', 'blackhole', 'address'];

	let filters = $state.raw<Schemas['DomainFilters'][]>();
	let dialog = $state<'' | 'catchall' | 'score' | 'add' | 'remove'>('');
	let domain = $state('');
	let type = $state<CatchAll['type']>('fail');
	let address = $state('');
	let score = $state(15);
	let list = $state<List>('allowed');
	let entry = $state('');

	async function load() {
		filters = await unwrap(api.GET('/filters'));
	}
	onMount(() => void load().catch((e) => toast.error(errorText(e))));

	const close = () => (dialog = '');

	function editCatchAll(name: string, c: CatchAll) {
		[domain, type, address] = [name, c.type, c.address ?? ''];
		dialog = 'catchall';
	}
	function editScore(name: string, value: number) {
		[domain, score] = [name, value];
		dialog = 'score';
	}
	function editList(what: 'add' | 'remove', name: string, which: List, value = '') {
		[domain, list, entry] = [name, which, value];
		dialog = what;
	}

	async function save() {
		const path = { domain };
		if (dialog === 'catchall') await expectOk(api.PUT('/filters/{domain}/catch-all', { params: { path }, body: type === 'address' ? { type, address: address.trim() } : { type } }));
		else if (dialog === 'score') await expectOk(api.PUT('/filters/{domain}/spam-score', { params: { path }, body: { score } }));
		else if (dialog === 'add') await expectOk(api.POST('/filters/{domain}/{list}', { params: { path: { domain, list } }, body: { entry: entry.trim() } }));
		else await expectOk(api.DELETE('/filters/{domain}/{list}/{entry}', { params: { path: { domain, list, entry } } }));
		toast.success(t('filter.saved', { domain }));
		await load();
	}
</script>

<h1 class="text-xl font-semibold">{t('filter.title')}</h1>
<p class="mb-6 text-sm text-muted-foreground">{t('filter.subtitle')}</p>

{#if !filters}
	<Skeleton class="h-72 w-full" />
{:else}
	{#each filters as f (f.domain)}
		<section class="mb-8" aria-label={f.domain}>
			<h2 class="mb-3 font-medium">{f.domain}</h2>
			{#if f.error}
				<p class="mb-4 rounded-lg border border-destructive/40 p-3 text-sm break-words text-destructive" role="alert">{t('common.upstream_down', { detail: f.error })}</p>
			{/if}
			<div class="grid gap-4 lg:grid-cols-2">
				{#if f.catchAll}
					{const c = $derived(f.catchAll)}
					<article class="flex items-start justify-between gap-3 rounded-lg border p-4 text-sm">
						<div class="min-w-0">
							<h3 class="text-base font-medium">{t('filter.catchall')}</h3>
							<p class="text-muted-foreground">{t('filter.catchall_help')}</p>
							<p class="mt-2 break-words">{t(`filter.catchall.${c.type}`)}{c.type === 'address' ? `: ${c.address}` : ''}</p>
						</div>
						<Button variant="outline" aria-label="{t('box.edit')}: {t('filter.catchall')} {f.domain}" onclick={() => editCatchAll(f.domain, c)}>{t('box.edit')}</Button>
					</article>
				{/if}
				{#if f.spam}
					{const spam = $derived(f.spam)}
					<article class="flex items-start justify-between gap-3 rounded-lg border p-4 text-sm">
						<div class="min-w-0">
							<h3 class="text-base font-medium">{t('filter.score')}</h3>
							<p class="text-muted-foreground">{t('filter.score_help')}</p>
							<p class="mt-2 tabular-nums">{spam.score}</p>
						</div>
						<Button variant="outline" aria-label="{t('box.edit')}: {t('filter.score')} {f.domain}" onclick={() => editScore(f.domain, spam.score)}>{t('box.edit')}</Button>
					</article>
					{#each lists as l (l)}
						<article class="rounded-lg border p-4 text-sm">
							<div class="flex items-start justify-between gap-3">
								<div>
									<h3 class="text-base font-medium">{t(`filter.${l}`)}</h3>
									<p class="text-muted-foreground">{t(`filter.${l}_help`)}</p>
								</div>
								<Button variant="outline" aria-label="{t('filter.add')}: {t(`filter.${l}`)} {f.domain}" onclick={() => editList('add', f.domain, l)}><PlusIcon /> {t('filter.add')}</Button>
							</div>
							<ul class="mt-2">
								{#each spam[l] as e (e)}
									<li class="flex items-center justify-between gap-2">
										<span class="break-all">{e}</span>
										<Button variant="ghost" size="icon" aria-label="{t('common.delete')} {e}" onclick={() => editList('remove', f.domain, l, e)}><XIcon /></Button>
									</li>
								{:else}
									<li class="text-muted-foreground">{t('filter.empty')}</li>
								{/each}
							</ul>
						</article>
					{/each}
				{/if}
			</div>
		</section>
	{/each}
{/if}

{#if dialog === 'remove'}
	<FormDialog title={t('common.delete')} description={t('filter.remove_confirm', { entry, domain })} submit={t('common.delete')} destructive action={save} onclose={close} />
{:else if dialog === 'catchall'}
	<FormDialog title={t('filter.catchall')} description={domain} submit={t('common.save')} action={save} onclose={close}>
		<SimpleSelect label={t('filter.catchall')} value={type} options={types.map((v) => ({ value: v, label: t(`filter.catchall.${v}`) }))} onchange={(v) => (type = v as CatchAll['type'])} />
		{#if type === 'address'}
			<div class="grid gap-1.5 text-sm">
				<label for="catchall-address">{t('common.address')}</label>
				<Input id="catchall-address" type="email" required bind:value={address} />
			</div>
		{/if}
	</FormDialog>
{:else if dialog === 'score'}
	<FormDialog title={t('filter.score')} description={t('filter.score_help')} submit={t('common.save')} action={save} onclose={close}>
		<div class="grid gap-1.5 text-sm">
			<label for="score">{t('filter.score_label')}</label>
			<Input id="score" type="number" required min={1} max={50} step={1} bind:value={score} />
		</div>
	</FormDialog>
{:else if dialog === 'add'}
	<FormDialog title={t(`filter.${list}`)} description={domain} submit={t('filter.add')} action={save} onclose={close}>
		<div class="grid gap-1.5 text-sm">
			<label for="entry">{t('filter.entry')}</label>
			<Input id="entry" required maxlength={254} autocapitalize="none" spellcheck={false} placeholder="*@example.com" bind:value={entry} />
		</div>
	</FormDialog>
{/if}
