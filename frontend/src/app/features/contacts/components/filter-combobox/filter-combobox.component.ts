import {
  ChangeDetectionStrategy,
  ChangeDetectorRef,
  Component,
  ElementRef,
  EventEmitter,
  HostBinding,
  HostListener,
  Input,
  OnChanges,
  Output,
  SimpleChanges,
  ViewChild,
} from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import type { FilterFacetOption } from '../../utils/contacts-triage.util';

export interface ComboboxMenuItem {
  key: string;
  isAll: boolean;
  value: string;
  option?: FilterFacetOption;
}

@Component({
  selector: 'app-filter-combobox',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './filter-combobox.component.html',
  styleUrls: ['./filter-combobox.component.css'],
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class FilterComboboxComponent implements OnChanges {
  @Input() label = 'Filter';
  @Input() allLabel = 'All';
  @Input() kind: 'role' | 'country' | 'calendar' = 'role';
  @Input() value = '';
  @Input() options: readonly FilterFacetOption[] = [];
  @Input() searchable: boolean | null = null;
  @Input() searchPlaceholder = 'Type to filter…';

  @Output() valueChange = new EventEmitter<string>();

  @ViewChild('triggerBtn') triggerBtn?: ElementRef<HTMLButtonElement>;
  @ViewChild('menuSearch') menuSearch?: ElementRef<HTMLInputElement>;

  @HostBinding('class.is-open')
  get hostIsOpen(): boolean {
    return this.isOpen;
  }

  isOpen = false;
  query = '';
  highlightedIdx = 0;
  menuItems: ComboboxMenuItem[] = [{ key: '__ALL__', isAll: true, value: '' }];
  totalCount = 0;

  constructor(private host: ElementRef<HTMLElement>, private cdr: ChangeDetectorRef) {}

  ngOnChanges(changes: SimpleChanges): void {
    if (changes['options'] || changes['value']) {
      this.rebuildMenuItems();
      this.cdr.markForCheck();
    }
  }

  get isSearchEnabled(): boolean {
    if (this.searchable !== null) return this.searchable;
    return this.options.length > 5;
  }

  get selectedOption(): FilterFacetOption | undefined {
    return this.options.find((o) => o.value === this.value);
  }

  trackByMenuItem(_index: number, item: ComboboxMenuItem): string {
    return item.key;
  }

  private rebuildMenuItems(): void {
    let total = 0;
    const opts = this.options || [];
    for (const o of opts) {
      total += o.count || 0;
    }
    this.totalCount = total;

    const q = this.query.trim().toLowerCase();
    const filtered = q
      ? opts.filter((o) => o.label.toLowerCase().includes(q) || o.value.toLowerCase().includes(q))
      : opts;

    const next: ComboboxMenuItem[] = [];
    if (!q) {
      next.push({ key: '__ALL__', isAll: true, value: '' });
    }
    for (const o of filtered) {
      next.push({ key: `opt:${o.value}`, isAll: false, value: o.value, option: o });
    }
    this.menuItems = next;
  }

  toggleOpen(): void {
    if (this.isOpen) {
      this.closeMenu(false);
    } else {
      this.openMenu();
    }
  }

  openMenu(): void {
    this.isOpen = true;
    this.query = '';
    this.rebuildMenuItems();
    const currentIdx = this.menuItems.findIndex((i) => i.value === this.value);
    this.highlightedIdx = currentIdx >= 0 ? currentIdx : 0;
    this.cdr.markForCheck();
    if (this.isSearchEnabled) {
      setTimeout(() => this.menuSearch?.nativeElement?.focus(), 20);
    }
  }

  closeMenu(restoreFocus = true): void {
    if (!this.isOpen) return;
    this.isOpen = false;
    this.query = '';
    this.rebuildMenuItems();
    this.cdr.markForCheck();
    if (restoreFocus) {
      setTimeout(() => this.triggerBtn?.nativeElement?.focus(), 0);
    }
  }

  onOptionMouseDown(ev: MouseEvent): void {
    // Prevent blurring #menuSearch or #triggerBtn between mousedown and mouseup so click always completes cleanly.
    ev.preventDefault();
  }

  onOptionHover(index: number): void {
    if (this.highlightedIdx !== index) {
      this.highlightedIdx = index;
    }
  }

  selectValue(val: string): void {
    this.value = val;
    this.valueChange.emit(val);
    this.closeMenu(true);
  }

  clearSelection(ev: Event): void {
    ev.stopPropagation();
    this.value = '';
    this.valueChange.emit('');
    this.isOpen = false;
    this.query = '';
    this.rebuildMenuItems();
    this.cdr.markForCheck();
  }

  onSearchInput(): void {
    this.rebuildMenuItems();
    this.highlightedIdx = 0;
    this.cdr.markForCheck();
  }

  onKeydown(ev: KeyboardEvent): void {
    if (!this.isOpen) {
      if (ev.key === 'ArrowDown' || ev.key === 'Enter' || ev.key === ' ') {
        ev.preventDefault();
        this.openMenu();
      }
      return;
    }

    const items = this.menuItems;
    if (ev.key === 'Escape') {
      ev.preventDefault();
      ev.stopPropagation();
      this.closeMenu(true);
      return;
    }
    if (ev.key === 'ArrowDown') {
      ev.preventDefault();
      if (items.length > 0) {
        this.highlightedIdx = (this.highlightedIdx + 1) % items.length;
      }
      return;
    }
    if (ev.key === 'ArrowUp') {
      ev.preventDefault();
      if (items.length > 0) {
        this.highlightedIdx = (this.highlightedIdx - 1 + items.length) % items.length;
      }
      return;
    }
    if (ev.key === 'Enter') {
      ev.preventDefault();
      const target = items[this.highlightedIdx];
      if (target) {
        this.selectValue(target.value);
      }
    }
  }

  @HostListener('document:click', ['$event'])
  onDocClick(ev: MouseEvent): void {
    if (!this.isOpen) return;
    if (!this.host.nativeElement.contains(ev.target as Node)) {
      this.closeMenu(false);
    }
  }
}
