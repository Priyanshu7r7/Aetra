import { Component, Input } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-compliance-dot',
  standalone: true,
  imports: [CommonModule],
  templateUrl: './compliance-dot.component.html',
  styleUrls: ['./compliance-dot.component.scss']
})
export class ComplianceDotComponent {
  @Input() status: string = 'UNSCREENED';
  @Input() size: 'sm' | 'md' = 'sm';

  getTooltip(): string {
    const s = this.status ? this.status.toUpperCase() : 'UNSCREENED';
    switch (s) {
      case 'CLEAR': return 'Sanctions: Clear';
      case 'POSSIBLE': return 'Possible match — action required';
      case 'MATCH': return 'Confirmed match — deal locked';
      default: return 'Not yet screened';
    }
  }

  getDotClass(): string {
    const s = this.status ? this.status.toUpperCase() : 'UNSCREENED';
    return `compliance-dot compliance-dot--${s.toLowerCase()} compliance-dot--${this.size}`;
  }
}
