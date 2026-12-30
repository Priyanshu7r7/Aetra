import { formatDealCode } from '../../core/utils/deal-format.util';

export type QueueCategory = 'sanctions' | 'approval' | 'declaration' | 'commitment' | 'stuck' | 'idle' | 'followup';

export interface PriorityQueueItem {
  id: string;
  category: QueueCategory;
  badge: string;
  title: string;
  subtitle: string;
  message: string;
  severity: 'critical' | 'high' | 'medium';
  priorityRank: number;
  valueUsd: number;
  ownerUserId?: number;
  ownerName?: string;
  ownerRole?: string;
  ownerManagerName?: string;
  actionLabel: string;
  productRef?: number | string;
  leadRef?: number | string;
  tab?: string;
  approvalId?: number;
  urgentCutoff?: boolean;
  declarationProductId?: number;
  commitmentId?: number;
  dueAt?: string;
}

export function formatCompactUSD(val: number | null | undefined): string {
  const n = Number(val) || 0;
  const abs = Math.abs(n);
  const sign = n < 0 ? '-' : '';
  if (abs >= 1_000_000_000) return `${sign}$${(abs / 1_000_000_000).toFixed(2)}B`;
  if (abs >= 1_000_000) return `${sign}$${(abs / 1_000_000).toFixed(2)}M`;
  if (abs >= 1_000) return `${sign}$${(abs / 1_000).toFixed(abs >= 100_000 ? 0 : 1)}K`;
  return `${sign}$${abs.toFixed(0)}`;
}

export function formatDateShort(dateStr: string | null | undefined): string {
  if (!dateStr) return '—';
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return '—';
  const day = String(d.getDate()).padStart(2, '0');
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  return `${day} ${months[d.getMonth()]} ${d.getFullYear()}`;
}

export function daysSinceDate(dateStr: string | null | undefined): number {
  if (!dateStr) return 0;
  const ms = Date.now() - new Date(dateStr).getTime();
  return Math.max(0, Math.floor(ms / 86_400_000));
}

export function daysUntilDate(dateStr: string | null | undefined): number | null {
  if (!dateStr) return null;
  const t = new Date(dateStr).getTime();
  if (Number.isNaN(t)) return null;
  return Math.ceil((t - Date.now()) / 86_400_000);
}

export function isValidIEC(code: string | null | undefined): boolean {
  if (!code) return false;
  return /^[A-Z]{5}[0-9]{4}[A-Z]{1}$/.test(code.trim().toUpperCase());
}

export function countryCodeToFlag(code: string | null | undefined): string {
  const cc = (code || '').trim().toUpperCase();
  if (!/^[A-Z]{2}$/.test(cc)) return '🌐';
  return String.fromCodePoint(...[...cc].map((ch) => 127397 + ch.charCodeAt(0)));
}

export function formatMilestoneLabel(raw: string | null | undefined): string {
  const s = (raw || '').trim();
  if (!s) return 'Tracked';
  return s
    .replace(/_/g, ' ')
    .toLowerCase()
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

export function formatPendingBadge(actionType: string): string {
  switch (actionType) {
    case 'sanctions_review':
      return 'Sanctions';
    case 'commitment_overdue':
      return 'Overdue';
    case 'commitment_critical':
      return 'Due < 1h';
    case 'commitment_due_soon':
      return 'Due Soon';
    case 'follow_up_due':
      return 'Follow Up';
    case 'stage_stuck':
      return 'Stuck';
    default:
      return 'Idle';
  }
}

export function isCutoffWithin24h(cutOffAt?: string | null): boolean {
  if (!cutOffAt) return false;
  const ms = new Date(cutOffAt).getTime() - Date.now();
  return Number.isFinite(ms) && ms <= 86_400_000;
}

export function formatOwnerRole(role: string | null | undefined): string {
  switch (String(role || '').trim().toLowerCase()) {
    case 'firm_owner':
      return 'Firm Owner';
    case 'manager':
      return 'Manager';
    case 'employee':
      return 'Employee';
    case 'individual':
      return 'Owner';
    default:
      return '';
  }
}

export function formatOwnerWithRole(
  name: string | null | undefined,
  role: string | null | undefined,
  managerName?: string | null | undefined
): string {
  const cleanName = String(name || '').trim();
  if (!cleanName) return 'Unassigned';
  const roleLabel = formatOwnerRole(role);
  const base = roleLabel ? `${cleanName} (${roleLabel})` : cleanName;
  const mgr = String(managerName || '').trim();
  return mgr ? `${base} · Manager: ${mgr}` : base;
}

export function buildUnifiedPriorityQueue(params: {
  complianceAlerts: any[];
  pendingActions: any[];
  pendingDeclarations: any[];
  documentName: string;
  approvals: any[];
  hasMakerChecker: boolean;
  ownerFilter?: string;
}): PriorityQueueItem[] {
  const items: PriorityQueueItem[] = [];
  const docName = params.documentName || 'Declaration';

  // 1. Sanctions & Compliance Review Alerts
  for (const a of params.complianceAlerts || []) {
    const isConfirmed = String(a?.overall_compliance_status || '').toUpperCase() === 'MATCH';
    const val = Number(a?.value_usd) || 0;
    items.push({
      id: `sanctions-${a.product_id}`,
      category: 'sanctions',
      badge: isConfirmed ? 'Sanctions Match' : 'Compliance Review',
      title: `${a.product_name || 'Deal'} · ${formatDealCode(a, a.product_id)}`,
      subtitle: a.lead_name || 'Unknown Buyer',
      message: a.message || 'Sanctions screening requires review',
      severity: 'critical',
      priorityRank: isConfirmed ? 0 : 1,
      valueUsd: val,
      ownerUserId: a.owner_user_id,
      ownerName: a.owner_name,
      ownerRole: a.owner_role,
      ownerManagerName: a.owner_manager_name,
      actionLabel: 'Review',
      productRef: a.product_public_id || a.product_id,
      leadRef: a.lead_public_id || a.lead_id,
      tab: 'compliance',
    });
  }

  // 2. Plan-aware Pending Approvals (Maker-Checker)
  if (params.hasMakerChecker) {
    for (const ap of params.approvals || []) {
      const urgent = isCutoffWithin24h(ap?.cut_off_at);
      items.push({
        id: `approval-${ap.id}`,
        category: 'approval',
        badge: urgent ? 'Cut-Off <24h' : 'Approval',
        title: ap.summary || `${String(ap.entity_type || 'Request').replace(/_/g, ' ')} #${ap.id}`,
        subtitle: ap.maker_name ? `Maker: ${ap.maker_name}` : 'Awaiting Checker',
        message: ap.reason || 'Requires four-eyes sign-off',
        severity: urgent ? 'critical' : 'high',
        priorityRank: urgent ? 2 : 4,
        valueUsd: 0,
        ownerUserId: ap.maker_user_id,
        ownerName: ap.maker_name,
        actionLabel: 'Inspect',
        approvalId: ap.id,
        urgentCutoff: urgent,
      });
    }
  }

  // 3. Overdue Export Declarations (eBRC / EEI / C88 / EDN)
  for (const d of params.pendingDeclarations || []) {
    const rawVal = parseFloat(String(d?.total_value || '0')) || 0;
    const usdVal = d?.total_value_usd !== undefined && d?.total_value_usd !== null
      ? Number(d.total_value_usd) || 0
      : (String(d?.target_currency || 'USD').toUpperCase() === 'USD' ? rawVal : 0);
    const days = Number(d?.days_since_payment) || 0;
    items.push({
      id: `decl-${d.product_id}`,
      category: 'declaration',
      badge: `Overdue ${docName}`,
      title: `${d.product_name || 'Deal'} · ${formatDealCode(d, d.product_id)}`,
      subtitle: d.buyer_name || 'Unknown Buyer',
      message: `${days}d since payment · ${d.target_currency || 'USD'} ${rawVal.toLocaleString('en-US', { maximumFractionDigits: 0 })}`,
      severity: 'critical',
      priorityRank: 3,
      valueUsd: usdVal,
      ownerUserId: d.owner_user_id,
      ownerName: d.owner_name,
      ownerRole: d.owner_role,
      ownerManagerName: d.owner_manager_name,
      actionLabel: 'Mark Filed',
      productRef: d.product_public_id || d.product_id,
      leadRef: d.lead_public_id || d.lead_id,
      declarationProductId: d.product_id,
    });
  }

  // 4. Stuck / Idle / Follow-up / Commitments
  for (const a of params.pendingActions || []) {
    const type = String(a?.action_type || 'no_activity');
    let category: QueueCategory = 'idle';
    let rank = 7;
    let severity: PriorityQueueItem['severity'] = 'medium';

    if (type === 'commitment_overdue' || type === 'commitment_critical') {
      category = 'commitment';
      rank = 5;
      severity = 'high';
    } else if (type === 'commitment_due_soon') {
      category = 'commitment';
      rank = 6;
      severity = 'medium';
    } else if (type === 'stage_stuck') {
      category = 'stuck';
      rank = 6;
      severity = 'high';
    } else if (type === 'follow_up_due') {
      category = 'followup';
      rank = 7;
      severity = 'medium';
    }

    items.push({
      id: `act-${type}-${a.product_id}-${a.commitment_id || a.message || ''}`,
      category,
      badge: formatPendingBadge(type),
      title: `${a.product_name || 'Deal'} · ${formatDealCode(a, a.product_id)}`,
      subtitle: a.lead_name || 'Unknown Buyer',
      message: a.message || 'Action required',
      severity,
      priorityRank: rank,
      valueUsd: Number(a?.value_usd) || 0,
      ownerUserId: a.owner_user_id,
      ownerName: a.owner_name,
      ownerRole: a.owner_role,
      ownerManagerName: a.owner_manager_name,
      actionLabel: 'Resolve',
      productRef: a.product_public_id || a.product_id,
      leadRef: a.lead_public_id || a.lead_id,
      tab: a.commitment_id ? 'activity' : undefined,
      commitmentId: a.commitment_id ? Number(a.commitment_id) : undefined,
      dueAt: a.due_at || undefined,
    });
  }

  const filter = (params.ownerFilter || '').trim();
  const filtered = filter
    ? items.filter((item) => String(item.ownerUserId || '') === filter)
    : items;

  filtered.sort((x, y) => {
    if (x.priorityRank !== y.priorityRank) return x.priorityRank - y.priorityRank;
    if (x.valueUsd !== y.valueUsd) return y.valueUsd - x.valueUsd;
    return x.title.localeCompare(y.title);
  });

  return filtered;
}
