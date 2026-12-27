import { Component, ElementRef, HostListener, Input, forwardRef } from '@angular/core';
import { CommonModule } from '@angular/common';
import { ControlValueAccessor, NG_VALUE_ACCESSOR } from '@angular/forms';

@Component({
  selector: 'app-custom-select',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './custom-select.html',
  styleUrls: ['./custom-select.css'],
  providers: [
    {
      provide: NG_VALUE_ACCESSOR,
      useExisting: forwardRef(() => CustomSelectComponent),
      multi: true
    }
  ]
})
export class CustomSelectComponent implements ControlValueAccessor {
  @Input() options: any[] | readonly any[] = [];
  @Input() placeholder: string = 'Select...';
  @Input() disabled: boolean = false;
  @Input() width: string = '100%';

  isOpen: boolean = false;
  value: string = '';

  onChange: any = () => {};
  onTouched: any = () => {};

  constructor(private elementRef: ElementRef) {}

  @HostListener('document:click', ['$event'])
  onClickOutside(event: Event) {
    if (!this.elementRef.nativeElement.contains(event.target)) {
      this.isOpen = false;
    }
  }

  toggleDropdown() {
    if (this.disabled) return;
    this.isOpen = !this.isOpen;
    this.onTouched();
  }

  selectOption(option: any, event: Event) {
    event.stopPropagation();
    if (typeof option === 'object' && option !== null && 'value' in option) {
      this.value = option.value;
    } else {
      this.value = option;
    }
    this.onChange(this.value);
    this.isOpen = false;
  }

  getOptionLabel(option: any): string {
    if (typeof option === 'object' && option !== null && 'label' in option) {
      return option.label;
    }
    return option;
  }

  getDisplayValue(): string {
    if (!this.value && this.value !== '') return '';
    const selected = this.options.find(opt => {
      if (typeof opt === 'object' && opt !== null && 'value' in opt) return opt.value === this.value;
      return opt === this.value;
    });
    return selected ? this.getOptionLabel(selected) : this.value;
  }

  writeValue(val: any): void {
    if (val !== undefined) {
      this.value = val;
    }
  }

  registerOnChange(fn: any): void {
    this.onChange = fn;
  }

  registerOnTouched(fn: any): void {
    this.onTouched = fn;
  }

  setDisabledState(isDisabled: boolean): void {
    this.disabled = isDisabled;
  }
}
