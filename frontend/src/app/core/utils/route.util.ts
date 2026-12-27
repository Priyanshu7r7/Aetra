export type AppRolePrefix = 'firm' | 'individual';

export function getRoleBasePrefix(roleOrUrl?: string | null): AppRolePrefix {
  const val = (roleOrUrl || '').toLowerCase();
  if (val === 'individual' || val.startsWith('/individual')) {
    return 'individual';
  }
  return 'firm';
}

export function isOpaquePublicId(ref: string | number | null | undefined): boolean {
  if (typeof ref !== 'string') return false;
  return ref.startsWith('lead_') || ref.startsWith('deal_');
}

export function buildLeadRoute(
  leadRef: string | number | null | undefined,
  roleOrUrl?: string | null
): (string | number)[] {
  const prefix = getRoleBasePrefix(roleOrUrl);
  return [`/${prefix}/lead`, leadRef ?? ''];
}

export function buildDealRoute(
  leadRef: string | number | null | undefined,
  dealRef: string | number | null | undefined,
  roleOrUrl?: string | null
): (string | number)[] {
  const prefix = getRoleBasePrefix(roleOrUrl);
  return [`/${prefix}/lead`, leadRef ?? '', 'deal', dealRef ?? ''];
}

export function buildDealDocumentsRoute(
  leadRef: string | number | null | undefined,
  dealRef: string | number | null | undefined,
  roleOrUrl?: string | null
): (string | number)[] {
  const prefix = getRoleBasePrefix(roleOrUrl);
  return [`/${prefix}/lead`, leadRef ?? '', 'deal', dealRef ?? '', 'documents'];
}

/**
 * Rewrites retired docs.wto.org/imrd/directdoc.asp (.doc/.docx) links that 404 silently
 * into live, readable WTO ePing portal pages while preserving valid non-legacy links.
 */
export function resolveWtoNoticeUrl(noticeUrl?: string | null, documentSymbol?: string | null): string {
  const link = String(noticeUrl || '').trim();
  const symbol = String(documentSymbol || '').trim();
  const lower = link.toLowerCase();
  const isLegacyDirectDoc =
    lower.includes('imrd/directdoc.asp') ||
    lower.endsWith('.doc') ||
    lower.endsWith('.docx');

  if (symbol && (!link || isLegacyDirectDoc)) {
    return `https://eping.wto.org/en/Search/Index?documentSymbol=${encodeURIComponent(symbol)}`;
  }
  return link;
}
