export function formatDealCode(
  dealOrNumber?: { deal_number?: number | null; id?: number | null } | number | null,
  fallbackId?: number | null
): string {
  let num: number | null | undefined;
  let fb = fallbackId;

  if (typeof dealOrNumber === 'object' && dealOrNumber !== null) {
    num = dealOrNumber.deal_number;
    if (fb === undefined || fb === null) {
      fb = dealOrNumber.id;
    }
  } else {
    num = dealOrNumber;
  }

  const effective = num && num > 0 ? num : fb && fb > 0 ? fb : 0;
  if (!effective) return '';
  return `DEAL-${String(effective).padStart(3, '0')}`;
}
