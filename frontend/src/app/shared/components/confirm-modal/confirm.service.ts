import { Injectable, signal } from '@angular/core';

export interface ConfirmOptions {
  title: string;
  message: string;
  confirmLabel?: string;
  cancelLabel?: string;
  isDestructive?: boolean;
  type?: 'danger' | 'warning' | 'info' | 'success';
  icon?: string;
}

@Injectable({
  providedIn: 'root'
})
export class ConfirmService {
  isOpen = signal(false);
  options = signal<ConfirmOptions | null>(null);
  private resolveFn: (value: boolean) => void = () => {};

  confirm(options: ConfirmOptions): Promise<boolean> {
    this.options.set({
      confirmLabel: 'Confirm',
      cancelLabel: 'Cancel',
      isDestructive: false,
      ...options
    });
    this.isOpen.set(true);
    return new Promise((resolve) => {
      this.resolveFn = resolve;
    });
  }

  handleAction(result: boolean) {
    this.isOpen.set(false);
    this.resolveFn(result);
  }
}
