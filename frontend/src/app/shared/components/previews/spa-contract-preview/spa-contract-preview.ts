import { BaseDocumentPreviewComponent } from '../base-document-preview';
import { SpaClauseBlockComponent } from '../../spa-clause-block/spa-clause-block.component';
import { ClauseLibraryPanelComponent, ClauseLibraryInsertEvent } from '../../clause-library-panel/clause-library-panel.component';
import { Component, Input, Output, EventEmitter, OnInit, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { SpaClauseService, SpaClauseOverride } from '../../../../core/services/spa-clause.service';

@Component({
  selector: 'app-spa-contract-preview',
  imports: [CommonModule, SpaClauseBlockComponent, ClauseLibraryPanelComponent],
  templateUrl: './spa-contract-preview.html',
  styleUrl: './spa-contract-preview.css',
})
export class SpaContractPreview extends BaseDocumentPreviewComponent implements OnInit {
  @Input() isGlobalEditMode = false;
  @Input() leadId?: number;
  @Output() clauseUpdated = new EventEmitter<void>();

  spaOverrides: { [key: string]: SpaClauseOverride } = {};
  additionalClauses: any[] = [];
  nextCustomClauseIndex = 1;
  showClauseLibrary = false;
  recentlyInsertedKey: string | null = null;
  insertBannerMessage = '';

  constructor(private spaClauseService: SpaClauseService, private cdr: ChangeDetectorRef) {
    super();
  }

  override ngOnInit() {
    super.ngOnInit();
    if (this.doc?.doc_type === 'SPA' || this.doc?.doc_type === 'SalesContract') {
      this.loadOverrides();
    }
  }

  get activeLeadId(): number {
    return this.leadId || this.doc?.lead_id || 0;
  }

  loadOverrides() {
    const activeLeadId = this.activeLeadId;
    if (!activeLeadId || !this.doc?.product_id) return;
    
    this.spaClauseService.getOverrides(activeLeadId, this.doc.product_id).subscribe({
      next: (data: any) => {
        const overrides = data || {};
        this.spaOverrides = {};
        this.additionalClauses = [];
        let highestCustomIndex = 0;

        Object.values(overrides).forEach((o: any) => {
          if (o?.clause_key?.startsWith('custom_')) {
            this.additionalClauses.push(o);
            const parsed = Number.parseInt(o.clause_key.replace('custom_', ''), 10);
            if (Number.isFinite(parsed) && parsed > highestCustomIndex) {
              highestCustomIndex = parsed;
            }
          } else if (o?.clause_key) {
            this.spaOverrides[o.clause_key] = o;
          }
        });
        
        // Sort additional clauses by key so they render in consistent order
        this.additionalClauses.sort((a, b) => {
          const parsedA = Number.parseInt(a.clause_key.replace('custom_', ''), 10);
          const parsedB = Number.parseInt(b.clause_key.replace('custom_', ''), 10);
          return (Number.isFinite(parsedA) ? parsedA : 0) - (Number.isFinite(parsedB) ? parsedB : 0);
        });

        this.nextCustomClauseIndex = highestCustomIndex + 1;
        this.cdr.detectChanges();
      },
      error: (err) => console.error('Failed to load SPA clause overrides', err)
    });
  }

  openClauseLibrary() {
    this.showClauseLibrary = true;
    this.cdr.detectChanges();
  }

  addNewCustomClause() {
    const activeLeadId = this.activeLeadId;
    if (!activeLeadId || !this.doc?.product_id) return;
    
    const key = `custom_${this.nextCustomClauseIndex}`;
    const newOverride = {
      lead_id: activeLeadId,
      product_id: this.doc.product_id,
      clause_key: key,
      clause_title: 'New Additional Clause',
      content_html: '<p>Enter clause content here...</p>',
      is_default: false
    };

    this.spaClauseService.upsertOverride(activeLeadId, this.doc.product_id, key, newOverride).subscribe({
      next: () => {
        this.highlightClause(key, 'Added new clause under Additional Clauses.');
        this.loadOverrides();
      },
      error: (err) => {
        console.error('Failed to insert new custom clause', err);
        alert(err?.error?.error || 'Failed to add custom clause.');
      }
    });
  }

  private highlightClause(key: string, message: string) {
    this.recentlyInsertedKey = key;
    this.insertBannerMessage = message;
    this.cdr.detectChanges();
    setTimeout(() => {
      const el =
        document.querySelector(`[data-clause-key="${key}"]`) ||
        document.getElementById(`spa-clause-wrap-${key}`);
      if (el) {
        el.scrollIntoView({ behavior: 'smooth', block: 'center' });
        el.classList.add('spa-clause-just-inserted');
        setTimeout(() => el.classList.remove('spa-clause-just-inserted'), 4200);
      }
    }, 120);
    setTimeout(() => {
      if (this.recentlyInsertedKey === key) {
        this.recentlyInsertedKey = null;
        this.insertBannerMessage = '';
        this.cdr.detectChanges();
      }
    }, 4500);
  }

  insertFromLibrary(evt: ClauseLibraryInsertEvent) {
    const activeLeadId = this.activeLeadId;
    if (!activeLeadId || !this.doc?.product_id) return;

    const { clause, targetKey } = evt;
    const isReplace = !!targetKey;
    const key = targetKey || `custom_${this.nextCustomClauseIndex}`;
    const newOverride = {
      lead_id: activeLeadId,
      product_id: this.doc.product_id,
      clause_key: key,
      clause_title: clause.clause_title,
      content_html: clause.content_html,
      is_default: false
    };

    this.spaClauseService.upsertOverride(activeLeadId, this.doc.product_id, key, newOverride).subscribe({
      next: () => {
        this.showClauseLibrary = false;
        this.highlightClause(
          key,
          isReplace
            ? `Replaced "${clause.clause_title}" in place.`
            : `Inserted "${clause.clause_title}" under Additional Clauses.`
        );
        this.loadOverrides();
      },
      error: (err) => {
        console.error('Failed to insert clause from library', err);
        alert(err?.error?.error || 'Failed to insert clause from library.');
      }
    });
  }
}
