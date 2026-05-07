import { Component, Input, Output, EventEmitter } from '@angular/core';
import { CommonModule } from '@angular/common';

@Component({
  selector: 'app-empty-state',
  standalone: true,
  imports: [CommonModule],
  template: `
    <div class="empty-state">
      <div class="icon-container">
        <ng-container [ngSwitch]="icon">
          <!-- contacts -->
          <svg *ngSwitchCase="'contacts'" width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>
          <!-- box -->
          <svg *ngSwitchCase="'box'" width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M21 8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16Z"/><path d="M3.3 7 12 12l8.7-5"/><path d="M12 22V12"/></svg>
          <!-- chat -->
          <svg *ngSwitchCase="'chat'" width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>
          <!-- document -->
          <svg *ngSwitchCase="'document'" width="64" height="64" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>
        </ng-container>
      </div>

      <h3 class="title">{{ title }}</h3>
      <p class="description">{{ description }}</p>

      <button *ngIf="ctaLabel" class="cta-button" (click)="ctaClicked.emit()">
        {{ ctaLabel }}
      </button>
    </div>
  `,
  styles: [`
    .empty-state {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      text-align: center;
      padding: 4rem 2rem;
      background: rgba(255, 255, 255, 0.02);
      border: 1px dashed rgba(255, 255, 255, 0.1);
      border-radius: 24px;
      max-width: 500px;
      margin: 2rem auto;
    }

    .icon-container {
      color: rgba(255, 255, 255, 0.15);
      margin-bottom: 1.5rem;
    }

    .title {
      font-size: 1.1rem;
      font-weight: 600;
      color: #f1f5f9;
      margin: 0 0 0.75rem 0;
    }

    .description {
      font-size: 0.85rem;
      line-height: 1.6;
      color: rgba(255, 255, 255, 0.4);
      margin: 0 0 2rem 0;
      max-width: 320px;
    }

    .cta-button {
      background: var(--accent, #6366f1);
      color: white;
      border: none;
      padding: 0.75rem 1.5rem;
      border-radius: 10px;
      font-size: 0.85rem;
      font-weight: 600;
      cursor: pointer;
      transition: all 0.2s ease;
      box-shadow: 0 4px 12px rgba(99, 102, 241, 0.2);
    }

    .cta-button:hover {
      transform: translateY(-2px);
      box-shadow: 0 6px 16px rgba(99, 102, 241, 0.3);
      background: #4f46e5;
    }
  `]
})
export class EmptyStateComponent {
  @Input() icon: 'contacts' | 'box' | 'chat' | 'document' = 'box';
  @Input() title: string = '';
  @Input() description: string = '';
  @Input() ctaLabel?: string;

  @Output() ctaClicked = new EventEmitter<void>();
}
