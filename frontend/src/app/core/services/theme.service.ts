import { Injectable, Inject, PLATFORM_ID } from '@angular/core';
import { isPlatformBrowser } from '@angular/common';
import { BehaviorSubject } from 'rxjs';

@Injectable({
  providedIn: 'root'
})
export class ThemeService {
  private currentTheme: string = 'dark';
  private isBrowser: boolean;
  public themeChanged$ = new BehaviorSubject<string>('dark');

  constructor(@Inject(PLATFORM_ID) platformId: Object) {
    this.isBrowser = isPlatformBrowser(platformId);
  }

  init() {
    if (this.isBrowser) {
      const savedTheme = localStorage.getItem('revoxim_theme');
      if (savedTheme === 'light') {
        this.applyTheme('light');
      } else {
        this.applyTheme('dark');
      }
    }
  }

  toggle() {
    if (this.currentTheme === 'dark') {
      this.applyTheme('light');
    } else {
      this.applyTheme('dark');
    }
  }

  getTheme(): string {
    return this.currentTheme;
  }

  isDark(): boolean {
    return this.currentTheme === 'dark';
  }

  private applyTheme(theme: string) {
    this.currentTheme = theme;
    this.themeChanged$.next(theme);
    if (this.isBrowser) {
      localStorage.setItem('revoxim_theme', theme);
      if (theme === 'light') {
        document.documentElement.classList.add('theme-light');
      } else {
        document.documentElement.classList.remove('theme-light');
      }
    }
  }
}
