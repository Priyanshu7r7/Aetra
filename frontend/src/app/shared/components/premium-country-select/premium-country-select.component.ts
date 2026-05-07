import { Component, OnInit, Input, forwardRef, ElementRef, HostListener, ViewChild } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule, ControlValueAccessor, NG_VALUE_ACCESSOR } from '@angular/forms';
import { COUNTRIES } from '../../../core/constants/countries.constants';

@Component({
  selector: 'app-premium-country-select',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './premium-country-select.component.html',
  styleUrl: './premium-country-select.component.css',
  providers: [
    {
      provide: NG_VALUE_ACCESSOR,
      useExisting: forwardRef(() => PremiumCountrySelectComponent),
      multi: true
    }
  ]
})
export class PremiumCountrySelectComponent implements OnInit, ControlValueAccessor {
  @Input() label: string = 'Select Country';
  @Input() placeholder: string = 'Search countries...';

  allCountries = COUNTRIES;
  filteredCountries = COUNTRIES;
  selectedCountry: any = null;
  searchQuery = '';
  isOpen = false;
  activeIndex = -1;

  private onChange: any = () => {};
  private onTouched: any = () => {};

  @ViewChild('searchInput') searchInput!: ElementRef;

  constructor(private elementRef: ElementRef) {}

  ngOnInit() {
    // Initial filtered list
    this.filteredCountries = this.allCountries;
  }

  toggleDropdown() {
    this.isOpen = !this.isOpen;
    if (this.isOpen) {
      this.searchQuery = '';
      this.filteredCountries = this.allCountries;
      this.activeIndex = -1;
      setTimeout(() => {
        this.searchInput?.nativeElement?.focus();
      }, 100);
    }
  }

  filterCountries() {
    const query = this.searchQuery.toLowerCase().trim();
    this.activeIndex = -1;
    if (!query) {
      this.filteredCountries = this.allCountries;
      return;
    }
    this.filteredCountries = this.allCountries.filter(c => 
      c.name.toLowerCase().includes(query) || 
      c.code.toLowerCase().includes(query)
    );
  }

  @HostListener('keydown', ['$event'])
  handleKeyDown(event: KeyboardEvent) {
    if (!this.isOpen) return;

    switch (event.key) {
      case 'ArrowDown':
        event.preventDefault();
        this.activeIndex = (this.activeIndex + 1) % this.filteredCountries.length;
        this.scrollToActive();
        break;
      case 'ArrowUp':
        event.preventDefault();
        this.activeIndex = (this.activeIndex - 1 + this.filteredCountries.length) % this.filteredCountries.length;
        this.scrollToActive();
        break;
      case 'Enter':
        event.preventDefault();
        if (this.activeIndex >= 0 && this.activeIndex < this.filteredCountries.length) {
          this.selectCountry(this.filteredCountries[this.activeIndex]);
        }
        break;
      case 'Escape':
        this.isOpen = false;
        break;
    }
  }

  private scrollToActive() {
    setTimeout(() => {
      const activeEl = this.elementRef.nativeElement.querySelector('.country-option.active');
      if (activeEl) {
        activeEl.scrollIntoView({ block: 'nearest' });
      }
    });
  }

  selectCountry(country: any) {
    this.selectedCountry = country;
    this.onChange(country.code);
    this.onTouched();
    this.isOpen = false;
    this.searchQuery = '';
  }

  @HostListener('document:click', ['$event'])
  onClickOutside(event: MouseEvent) {
    if (!this.elementRef.nativeElement.contains(event.target)) {
      this.isOpen = false;
    }
  }

  // ControlValueAccessor Implementation
  writeValue(code: string): void {
    if (code) {
      this.selectedCountry = this.allCountries.find(c => c.code === code) || null;
    } else {
      this.selectedCountry = null;
    }
  }

  registerOnChange(fn: any): void {
    this.onChange = fn;
  }

  registerOnTouched(fn: any): void {
    this.onTouched = fn;
  }
}
