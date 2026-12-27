import '@angular/compiler';
import { describe, expect, it, vi } from 'vitest';
import { BuyerPlaybookNotesComponent } from './buyer-playbook-notes.component';

describe('BuyerPlaybookNotesComponent', () => {
  it('defaults Payment Risk & Inspection notes to pinned across deals and emits trimmed note', () => {
    const comp = new BuyerPlaybookNotesComponent();
    comp.openComposer('PREFERENCE');
    expect(comp.draftPinned).toBe(false);

    comp.onSelectCategory('PAYMENT_RISK');
    expect(comp.draftPinned).toBe(true);

    const emitted: any[] = [];
    comp.createNote.subscribe((v) => emitted.push(v));
    comp.draftBody = '  Hold BL until balance wire clears  ';
    comp.submitNote();

    expect(emitted).toEqual([
      { category: 'PAYMENT_RISK', body: 'Hold BL until balance wire clears', is_pinned: true },
    ]);
    expect(comp.showComposer).toBe(false);
    expect(comp.draftBody).toBe('');
  });

  it('computes pinnedCount cleanly and toggles pin on existing entry', () => {
    const comp = new BuyerPlaybookNotesComponent();
    const note = {
      id: 10,
      lead_id: 1,
      firm_id: 1,
      author_user_id: 2,
      author_name: 'Riya',
      author_role: 'firm_owner',
      category: 'INSPECTION' as const,
      body: 'Always book SGS',
      is_pinned: true,
      version: 1,
      created_at: '2026-12-11T00:00:00Z',
      updated_at: '2026-12-11T00:00:00Z',
    };
    comp.notes = [note];
    expect(comp.pinnedCount).toBe(1);

    const spy = vi.fn();
    comp.updateNote.subscribe(spy);
    comp.togglePin(note);
    expect(spy).toHaveBeenCalledWith({ note, is_pinned: false });
  });
});
