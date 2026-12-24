import type { Mailbox, Schemas } from '$lib/api/client';
import { t } from '$lib/i18n/index.svelte';

export type Status = 'syncing' | 'disabled' | 'paused' | Mailbox['status'];

export const statusOf = (b: Mailbox, syncing = ''): Status =>
	syncing === b.address ? 'syncing' : b.status !== 'ready' ? b.status : !b.active ? 'disabled' : !b.sync ? 'paused' : 'ready';

/** What needs a human, most serious first. */
export function problems(list: Schemas['MailboxList'], overview: Schemas['Overview'], now = Date.now() / 1000): string[] {
	const out: string[] = [];
	if (list.upstreamError) out.push(t('common.upstream_down', { detail: list.upstreamError }));
	for (const b of list.mailboxes) {
		const address = b.address;
		if (b.status === 'error') out.push(t('health.not_created', { address, detail: b.error }));
		if (!b.active || !b.sync) continue;
		if (b.lastSyncError) out.push(t('health.sync_failed', { address, detail: b.lastSyncError }));
		else if (overview.syncInterval && now - Math.max(b.lastSyncAt, b.createdAt) > 3 * overview.syncInterval + 60) out.push(t('health.sync_late', { address }));
		if (b.usageMb !== undefined && b.quotaMb && b.usageMb > 0.8 * b.quotaMb) out.push(t('health.quota', { address }));
	}
	return out;
}

/** Mail that has been waiting for more than 15 minutes, or a queue that cannot be read. */
export function queueProblems(queue: Schemas['Queue'], now = Date.now() / 1000): string[] {
	if (queue.error) return [t('queue.down', { detail: queue.error })];
	const late = queue.messages.filter((m) => now - m.arrivedAt > 15 * 60).length;
	return late ? [t('health.queue', { count: late })] : [];
}
