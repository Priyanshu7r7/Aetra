export type LeadNoteCategory = 'PAYMENT_RISK' | 'PREFERENCE' | 'INSPECTION' | 'GENERAL';

export interface LeadNoteEntry {
  id: number;
  lead_id: number;
  firm_id: number;
  author_user_id: number;
  author_name: string;
  author_role: string;
  category: LeadNoteCategory;
  body: string;
  is_pinned: boolean;
  version: number;
  created_at: string;
  updated_at: string;
}

export const LEAD_NOTE_CATEGORY_META: Record<LeadNoteCategory, { label: string; tone: 'bad' | 'info' | 'warn' | 'muted' }> = {
  PAYMENT_RISK: { label: 'Payment Risk', tone: 'bad' },
  PREFERENCE: { label: 'Preference', tone: 'info' },
  INSPECTION: { label: 'Inspection', tone: 'warn' },
  GENERAL: { label: 'General', tone: 'muted' },
};
