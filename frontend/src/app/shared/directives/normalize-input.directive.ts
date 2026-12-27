import { Directive, ElementRef, HostListener, Input, Optional } from '@angular/core';
import { NgControl } from '@angular/forms';
import { NormalizeInputMode, normalizeByMode } from '../../core/utils/text-normalize.util';

@Directive({
  selector: 'input[appNormalizeInput], textarea[appNormalizeInput]',
  standalone: true
})
export class NormalizeInputDirective {
  @Input('appNormalizeInput') mode: NormalizeInputMode = 'none';

  constructor(
    private el: ElementRef<HTMLInputElement | HTMLTextAreaElement>,
    @Optional() private ngControl: NgControl | null
  ) {}

  @HostListener('blur')
  onBlur(): void {
    if (!this.mode || this.mode === 'none') return;
    const raw = this.el.nativeElement.value;
    if (typeof raw !== 'string' || raw === '') return;

    const next = normalizeByMode(raw, this.mode);
    if (next === raw) return;

    this.el.nativeElement.value = next;
    if (this.ngControl?.control) {
      this.ngControl.control.setValue(next, { emitEvent: true });
    }
  }
}
