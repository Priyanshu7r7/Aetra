import { Component, OnInit, Output, EventEmitter, Input, ChangeDetectorRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ClauseLibraryService, ClauseLibraryItem } from '../../../core/services/clause-library.service';
import { FormsModule } from '@angular/forms';

export interface ClauseLibraryInsertEvent {
  clause: ClauseLibraryItem;
  targetKey?: string;
}

@Component({
  selector: 'app-clause-library-panel',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './clause-library-panel.component.html',
  styleUrls: ['./clause-library-panel.component.css']
})
export class ClauseLibraryPanelComponent implements OnInit {
  clauses: ClauseLibraryItem[] = [];
  filteredClauses: ClauseLibraryItem[] = [];
  searchQuery: string = '';
  selectedCategory: string = 'All';
  categories: string[] = ['All'];
  loadError: string = '';
  isLoading: boolean = false;
  expandedIds = new Set<number>();

  @Input() isLCPayment = false;
  @Output() insertClause = new EventEmitter<ClauseLibraryInsertEvent>();

  constructor(private clauseLibraryService: ClauseLibraryService, private cdr: ChangeDetectorRef) {}

  ngOnInit() {
    this.loadClauses();
  }

  loadClauses() {
    this.loadError = '';
    this.isLoading = true;
    this.cdr.detectChanges();
    this.clauseLibraryService.getClauses().subscribe({
      next: (data) => {
        const list = Array.isArray(data) ? data : [];
        this.clauses = list;
        
        // Extract unique categories
        const catSet = new Set(list.map(c => c.category).filter(c => c));
        this.categories = ['All', ...Array.from(catSet).sort()];
        
        this.filterClauses();
        this.isLoading = false;
        this.cdr.detectChanges();
      },
      error: (err) => {
        console.error('Failed to load clause library', err);
        this.loadError = err?.error?.error || 'Failed to load clause library.';
        this.isLoading = false;
        this.cdr.detectChanges();
      }
    });
  }

  filterClauses() {
    this.filteredClauses = this.clauses.filter(clause => {
      const matchesSearch = clause.clause_title.toLowerCase().includes(this.searchQuery.toLowerCase()) || 
                            clause.content_html.toLowerCase().includes(this.searchQuery.toLowerCase());
      const matchesCategory = this.selectedCategory === 'All' || clause.category === this.selectedCategory;
      return matchesSearch && matchesCategory;
    });
  }

  onSearchChange() {
    this.filterClauses();
  }

  onCategoryChange(cat: string) {
    this.selectedCategory = cat;
    this.filterClauses();
  }

  getMatchingArticle(clause: ClauseLibraryItem): { key: string; label: string } | null {
    const match = (clause.clause_title || '').match(/^\s*ARTICLE\s+(\d{1,2})\b/i);
    if (!match) return null;
    const num = Number.parseInt(match[1], 10);
    if (!Number.isFinite(num) || num < 1 || num > 24) return null;
    let key = `article_${num}`;
    if (num === 2) key = 'article_2_intro';
    else if (num === 3) key = 'article_3_intro';
    else if (num === 4) key = 'article_4_intro';
    else if (num === 5) key = this.isLCPayment ? 'article_5_lc' : 'article_5_tt_intro';
    else if (num === 6) key = 'article_6_intro';
    return { key, label: `ARTICLE ${num}` };
  }

  onReplace(clause: ClauseLibraryItem, targetKey: string) {
    this.insertClause.emit({ clause, targetKey });
  }

  onInsert(clause: ClauseLibraryItem) {
    this.insertClause.emit({ clause });
  }

  toggleExpand(id: number | undefined, event: Event) {
    event.stopPropagation();
    if (!id) return;
    if (this.expandedIds.has(id)) {
      this.expandedIds.delete(id);
    } else {
      this.expandedIds.add(id);
    }
  }

  isExpanded(id: number | undefined): boolean {
    return !!id && this.expandedIds.has(id);
  }

  onDelete(id: number, event: Event) {
    event.stopPropagation();
    if (!id) return;
    if (confirm('Delete this clause from your Firm Library?')) {
      this.clauseLibraryService.deleteClause(id).subscribe({
        next: () => {
          this.expandedIds.delete(id);
          this.loadClauses();
        },
        error: (err) => {
          console.error('Failed to delete clause', err);
          alert(err?.error?.error || 'Failed to delete clause from library.');
        }
      });
    }
  }
}
