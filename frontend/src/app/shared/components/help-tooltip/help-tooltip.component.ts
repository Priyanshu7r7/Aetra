import { Component, Input } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HELP_TEXTS, HelpContent } from '../../../core/constants/help-text.constants';

@Component({
  selector: 'app-help-tooltip',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="tooltip-container" (mouseenter)="show()" (mouseleave)="hide()" (click)="toggle($event)">
      <div class="help-icon">?</div>
      
      <div class="popover glass-morph" *ngIf="isVisible" (click)="$event.stopPropagation()" [ngClass]="{'pos-right': align === 'right', 'pos-left': align === 'left'}">
        <div class="popover-section">
          <label>WHAT IT IS</label>
          <p>{{ content?.what }}</p>
        </div>
        <div class="popover-section">
          <label>EXAMPLE</label>
          <p class="example-text">{{ content?.example }}</p>
        </div>
        <div class="popover-section">
          <label>PRO TIP</label>
          <p class="tip-text">{{ content?.tip }}</p>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .tooltip-container {
      display: inline-flex;
      position: relative;
      margin-left: 6px;
      vertical-align: middle;
      cursor: help;
      z-index: 100;
    }

    .help-icon {
      width: 16px;
      height: 16px;
      border-radius: 50%;
      background: rgba(45, 212, 191, 0.15);
      border: 1px solid rgba(45, 212, 191, 0.3);
      color: #2dd4bf;
      display: flex;
      align-items: center;
      justify-content: center;
      font-size: 10px;
      font-weight: 900;
      transition: all 0.2s ease;
    }

    .tooltip-container:hover .help-icon {
      background: rgba(45, 212, 191, 0.25);
      transform: scale(1.1);
      box-shadow: 0 0 8px rgba(45, 212, 191, 0.4);
    }

    .popover {
      position: absolute;
      bottom: calc(100% + 10px);
      left: 50%;
      margin-left: -140px;
      width: 280px;
      padding: 1.25rem;
      border-radius: 12px;
      background: rgba(13, 17, 23, 0.95);
      border: 1px solid rgba(255, 255, 255, 0.08);
      box-shadow: 0 10px 30px rgba(0, 0, 0, 0.5);
      animation: popIn 0.25s cubic-bezier(0.16, 1, 0.3, 1);
      z-index: 99999;
      transform-origin: bottom center;
    }

    .popover.pos-right {
      left: auto;
      right: -14px;
      margin-left: 0;
      transform-origin: bottom right;
    }

    .popover.pos-left {
      left: -14px;
      margin-left: 0;
      transform-origin: bottom left;
    }

    /* Popover Arrow */
    .popover::after {
      content: '';
      position: absolute;
      top: 100%;
      left: 50%;
      margin-left: -6px;
      border-width: 6px;
      border-style: solid;
      border-color: rgba(255, 255, 255, 0.08) transparent transparent transparent;
    }

    .popover.pos-right::after {
      left: auto;
      right: 17px;
      margin-left: 0;
    }

    .popover.pos-left::after {
      left: 17px;
      margin-left: 0;
    }

    @keyframes popIn {
      from { opacity: 0; transform: translateY(8px) scale(0.95); }
      to { opacity: 1; transform: translateY(0) scale(1); }
    }

    .popover-section {
      margin-bottom: 1rem;
    }

    .popover-section:last-child {
      margin-bottom: 0;
    }

    .popover-section label {
      display: block;
      font-size: 0.6rem;
      font-weight: 800;
      letter-spacing: 0.1em;
      color: rgba(255, 255, 255, 0.3);
      margin-bottom: 0.4rem;
      text-transform: uppercase;
    }

    .popover-section p {
      margin: 0;
      font-size: 0.8rem;
      line-height: 1.5;
      color: #f1f5f9;
    }

    .example-text {
      color: #94a3b8 !important;
      font-style: italic;
    }

    .tip-text {
      color: #2dd4bf !important;
      font-weight: 500;
    }

    /* Glassmorphism utility if not globally available */
    .glass-morph {
      backdrop-filter: blur(12px);
      -webkit-backdrop-filter: blur(12px);
    }
  `]
})
export class HelpTooltipComponent {
  @Input() fieldKey: string = '';
  @Input() align: 'center' | 'left' | 'right' = 'center';
  
  isVisible = false;
  
  get content(): HelpContent | undefined {
    return HELP_TEXTS[this.fieldKey];
  }

  show() { this.isVisible = true; }
  hide() { this.isVisible = false; }
  toggle(event: Event) {
    event.stopPropagation();
    this.isVisible = !this.isVisible;
  }
}
