import { Component, Input, OnInit, forwardRef, HostListener } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule, ControlValueAccessor, NG_VALUE_ACCESSOR } from '@angular/forms';
import { getAllCountries } from 'country-phonecode-flag/dist';

interface Country {
  name: string;
  code: string;
  flag: string;
  phoneCode: string;
}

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
export class CountrySelectComponent implements OnInit, ControlValueAccessor {
  allCountries: Country[] = [];
  filteredCountries: Country[] = [];
  selectedCountry: Country | null = null;
  searchQuery = '';
  isOpen = false;

  // ControlValueAccessor functions
  private onChange = (value: any) => {};
  private onTouched = () => {};

  ngOnInit() {
    this.allCountries = getAllCountries();
    this.filteredCountries = this.allCountries;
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
      this.selectedCountry = this.allCountries.find(c => c.phoneCode === value) || null;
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
