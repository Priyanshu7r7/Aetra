import { Component, Input, Output, EventEmitter, HostListener, ViewChild, ElementRef, AfterViewInit } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';

export interface CommandItem {
  id: string;
  label: string;
  icon?: string;
  disabled?: boolean;
  disabledReason?: string;
  action: () => void;
  _globalIndex?: number;
}

export interface CommandCategory {
  name: string;
  items: CommandItem[];
}

@Component({
  selector: 'app-command-palette',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './command-palette.component.html',
  styleUrls: ['./command-palette.component.css']
})
export class CommandPaletteComponent implements AfterViewInit {
  @Input() categories: CommandCategory[] = [];
  @Input() isOpen = false;
  
  @Output() close = new EventEmitter<void>();

  @ViewChild('searchInput') searchInput!: ElementRef<HTMLInputElement>;

  searchQuery = '';
  filteredCategories: CommandCategory[] = [];
  selectedIndex = 0;
  totalVisibleItems = 0;

  ngOnInit() {
    this.filteredCategories = this.categories;
    this.updateTotalItems();
  }

  ngOnChanges() {
    if (this.isOpen) {
      this.searchQuery = '';
      this.filterCommands();
      setTimeout(() => {
        if (this.searchInput) {
          this.searchInput.nativeElement.focus();
        }
      }, 50);
    }
  }

  ngAfterViewInit() {
    if (this.isOpen && this.searchInput) {
      setTimeout(() => this.searchInput.nativeElement.focus(), 50);
    }
  }

  @HostListener('document:keydown', ['$event'])
  handleKeyDown(event: KeyboardEvent) {
    if (!this.isOpen) return;

    if (event.key === 'Escape') {
      this.closePalette();
      return;
    }

    if (event.key === 'ArrowDown') {
      event.preventDefault();
      if (this.selectedIndex < this.totalVisibleItems - 1) {
        this.selectedIndex++;
        this.scrollToSelected();
      }
    }

    if (event.key === 'ArrowUp') {
      event.preventDefault();
      if (this.selectedIndex > 0) {
        this.selectedIndex--;
        this.scrollToSelected();
      }
    }

    if (event.key === 'Enter') {
      event.preventDefault();
      this.executeSelected();
    }
  }

  filterCommands() {
    const q = this.searchQuery.toLowerCase().trim();
    let globalCounter = 0;
    
    if (!q) {
      this.filteredCategories = this.categories.map(cat => ({
        ...cat,
        items: cat.items.map(item => ({...item, _globalIndex: globalCounter++}))
      }));
    } else {
      this.filteredCategories = this.categories.map(cat => ({
        ...cat,
        items: cat.items.filter(item => item.label.toLowerCase().includes(q)).map(item => ({...item, _globalIndex: globalCounter++}))
      })).filter(cat => cat.items.length > 0);
    }
    
    this.selectedIndex = 0;
    this.updateTotalItems();
  }

  updateTotalItems() {
    this.totalVisibleItems = this.filteredCategories.reduce((acc, cat) => acc + cat.items.length, 0);
  }

  getFlatItems(): CommandItem[] {
    return this.filteredCategories.reduce((acc, cat) => [...acc, ...cat.items], [] as CommandItem[]);
  }

  executeSelected() {
    const flatItems = this.getFlatItems();
    if (flatItems.length > 0 && this.selectedIndex < flatItems.length) {
      const selectedItem = flatItems[this.selectedIndex];
      if (!selectedItem.disabled) {
        this.executeCommand(selectedItem);
      }
    }
  }

  executeCommand(item: CommandItem) {
    if (item.disabled) return;
    item.action();
    this.closePalette();
  }

  closePalette() {
    this.close.emit();
  }

  onBackdropClick(event: MouseEvent) {
    if ((event.target as HTMLElement).className === 'cmd-backdrop') {
      this.closePalette();
    }
  }

  private scrollToSelected() {
    setTimeout(() => {
      const selectedEl = document.querySelector('.cmd-item.selected') as HTMLElement;
      if (selectedEl) {
        selectedEl.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
      }
    }, 10);
  }
}
