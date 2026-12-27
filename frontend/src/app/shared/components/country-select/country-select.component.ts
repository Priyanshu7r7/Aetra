import { Component, Input, OnInit, OnChanges, SimpleChanges, forwardRef, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule, ControlValueAccessor, NG_VALUE_ACCESSOR } from '@angular/forms';
import { COUNTRIES, Country } from '../../../core/constants/countries.constants';

@Component({
  selector: 'app-country-select',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './country-select.component.html',
  styleUrls: ['./country-select.component.css'],
  providers: [
    {
      provide: NG_VALUE_ACCESSOR,
      useExisting: forwardRef(() => CountrySelectComponent),
      multi: true
    }
  ]
})
export class CountrySelectComponent implements OnInit, OnChanges, ControlValueAccessor {
  @Input() countryCode?: string;

  allCountries: Country[] = COUNTRIES;
  filteredCountries: Country[] = COUNTRIES;
  selectedCountry: Country | null = null;
  searchQuery = '';
  isOpen = false;

  // ControlValueAccessor functions
  private onChange = (value: any) => {};
  private onTouched = () => {};

  ngOnInit() {
    this.allCountries = COUNTRIES;
    this.filteredCountries = this.allCountries;
    if (this.countryCode && !this.selectedCountry) {
      this.syncWithCountryCode(this.countryCode);
    }
  }

  ngOnChanges(changes: SimpleChanges) {
    if (changes['countryCode'] && changes['countryCode'].currentValue) {
      this.syncWithCountryCode(changes['countryCode'].currentValue);
    }
  }

  syncWithCountryCode(code: string) {
    if (!code) return;
    const match = this.allCountries.find(c => c.code.toUpperCase() === code.toUpperCase());
    if (match) {
      this.selectedCountry = match;
      this.onChange(match.phoneCode);
      this.onTouched();
    }
  }

  toggleDropdown() {
    this.isOpen = !this.isOpen;
    if (this.isOpen) {
      this.searchQuery = '';
      this.filteredCountries = this.allCountries;
    }
  }

  @HostListener('document:mousedown', ['$event'])
  onDocumentClick(event: MouseEvent) {
    this.isOpen = false;
  }

  filterCountries() {
    const query = this.searchQuery.toLowerCase();
    this.filteredCountries = this.allCountries.filter(c => 
      c.name.toLowerCase().includes(query) || 
      c.phoneCode.includes(query) || 
      c.code.toLowerCase().includes(query)
    );
  }

  selectCountry(country: Country) {
    this.selectedCountry = country;
    this.isOpen = false;
    this.onChange(country.phoneCode);
    this.onTouched();
  }

  // Implementation of ControlValueAccessor
  writeValue(value: any): void {
    if (value) {
      if (this.countryCode) {
        const exact = this.allCountries.find(
          c => c.code.toUpperCase() === this.countryCode!.toUpperCase() && c.phoneCode === value
        );
        if (exact) {
          this.selectedCountry = exact;
          return;
        }
      }
      this.selectedCountry = this.allCountries.find(c => c.phoneCode === value) || null;
    } else if (this.countryCode) {
      this.syncWithCountryCode(this.countryCode);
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
