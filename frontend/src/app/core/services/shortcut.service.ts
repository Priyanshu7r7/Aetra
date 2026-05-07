import { Injectable } from '@angular/core';
import { Subject, Observable } from 'rxjs';

export type ShortcutAction = 'FOCUS_SEARCH' | 'NEW_CONTACT' | 'SAVE' | 'CLOSE';

@Injectable({
  providedIn: 'root'
})
export class ShortcutService {
  private shortcutSubject = new Subject<ShortcutAction>();

  get shortcuts$(): Observable<ShortcutAction> {
    return this.shortcutSubject.asObservable();
  }

  handleKeyDown(event: KeyboardEvent) {
    const isMac = navigator.platform.toUpperCase().indexOf('MAC') >= 0;
    const modifier = isMac ? event.metaKey : event.ctrlKey;

    // Focus Search: Ctrl/Cmd + K
    if (modifier && event.key.toLowerCase() === 'k') {
      event.preventDefault();
      this.shortcutSubject.next('FOCUS_SEARCH');
    }

    // New Contact: Ctrl/Cmd + N
    if (modifier && event.key.toLowerCase() === 'n') {
      event.preventDefault();
      this.shortcutSubject.next('NEW_CONTACT');
    }

    // Save: Ctrl/Cmd + S
    if (modifier && event.key.toLowerCase() === 's') {
      event.preventDefault();
      this.shortcutSubject.next('SAVE');
    }

    // Close: Escape
    if (event.key === 'Escape') {
      this.shortcutSubject.next('CLOSE');
    }
  }
}
