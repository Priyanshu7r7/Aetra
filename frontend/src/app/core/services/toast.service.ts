import { Injectable } from '@angular/core';
import { Subject } from 'rxjs';

export type ToastType = 'success' | 'warning' | 'error';

export interface Toast {
  id: number;
  type: ToastType;
  message: string;
  duration?: number;
}

@Injectable({
  providedIn: 'root'
})
export class ToastService {
  private idCounter = 0;
  private _toasts = new Subject<Toast>();
  readonly toasts$ = this._toasts.asObservable();

  success(message: string) {
    this._emit({ id: ++this.idCounter, type: 'success', message });
  }

  warning(message: string) {
    this._emit({ id: ++this.idCounter, type: 'warning', message });
  }

  error(message: string) {
    this._emit({ id: ++this.idCounter, type: 'error', message });
  }

  private _emit(toast: Toast) {
    this._toasts.next(toast);
  }
}
