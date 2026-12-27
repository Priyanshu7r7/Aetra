import { Injectable, Inject, NgZone, PLATFORM_ID } from '@angular/core';
import { isPlatformBrowser } from '@angular/common';
import { BehaviorSubject } from 'rxjs';

interface ViewTransitionLike {
  ready: Promise<void>;
  finished: Promise<void>;
  skipTransition?: () => void;
}

type DocumentWithViewTransition = Document & {
  startViewTransition?: (updateCallback: () => void | Promise<void>) => ViewTransitionLike;
};

@Injectable({
  providedIn: 'root'
})
export class ThemeService {
  private currentTheme: string = 'dark';
  private isBrowser: boolean;
  private activeTransition: ViewTransitionLike | null = null;
  private fallbackTimer: ReturnType<typeof setTimeout> | null = null;
  public themeChanged$ = new BehaviorSubject<string>('dark');

  constructor(
    @Inject(PLATFORM_ID) platformId: Object,
    private zone?: NgZone
  ) {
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

  toggle(origin?: Event | { x: number; y: number } | null) {
    const nextTheme = this.currentTheme === 'dark' ? 'light' : 'dark';
    if (!this.isBrowser) {
      this.applyTheme(nextTheme);
      return;
    }

    const doc = document as DocumentWithViewTransition;
    const reducedMotion =
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    if (!reducedMotion && typeof doc.startViewTransition === 'function') {
      const root = document.documentElement;
      const { x, y } = this.resolveOriginPoint(origin);
      const vw = window.innerWidth || root.clientWidth || 1280;
      const vh = window.innerHeight || root.clientHeight || 800;
      const endRadius = Math.hypot(Math.max(x, vw - x), Math.max(y, vh - y));

      if (this.activeTransition?.skipTransition) {
        try {
          this.activeTransition.skipTransition();
        } catch {
          // Ignore stale view transition state.
        }
      }

      root.classList.remove('theme-switching');
      root.classList.add('theme-vt-active');

      let transition: ViewTransitionLike;
      try {
        transition = doc.startViewTransition(() => {
          if (this.zone) {
            this.zone.run(() => this.applyTheme(nextTheme));
          } else {
            this.applyTheme(nextTheme);
          }
        });
      } catch {
        root.classList.remove('theme-vt-active');
        this.runCssFallbackTransition(nextTheme);
        return;
      }

      this.activeTransition = transition;

      transition.ready
        .then(() => {
          if (typeof root.animate === 'function') {
            root.animate(
              {
                clipPath: [
                  `circle(0px at ${x}px ${y}px)`,
                  `circle(${endRadius}px at ${x}px ${y}px)`,
                ],
              },
              {
                duration: 460,
                easing: 'cubic-bezier(0.22, 1, 0.36, 1)',
                pseudoElement: '::view-transition-new(root)',
              } as KeyframeAnimationOptions
            );
          }
        })
        .catch(() => {});

      transition.finished
        .catch(() => {})
        .finally(() => {
          if (this.activeTransition === transition) {
            this.activeTransition = null;
          }
          root.classList.remove('theme-vt-active');
        });
      return;
    }

    if (reducedMotion) {
      this.applyTheme(nextTheme);
      return;
    }

    this.runCssFallbackTransition(nextTheme);
  }

  getTheme(): string {
    return this.currentTheme;
  }

  isDark(): boolean {
    return this.currentTheme === 'dark';
  }

  private resolveOriginPoint(
    origin?: Event | { x: number; y: number } | null
  ): { x: number; y: number } {
    const vw = typeof window !== 'undefined' ? window.innerWidth || 1280 : 1280;
    const vh = typeof window !== 'undefined' ? window.innerHeight || 800 : 800;

    if (origin && 'clientX' in origin) {
      const mouse = origin as MouseEvent;
      if (mouse.clientX > 0 || mouse.clientY > 0) {
        return { x: mouse.clientX, y: mouse.clientY };
      }
    }
    if (origin && 'currentTarget' in origin) {
      const target = (origin.currentTarget || origin.target) as HTMLElement | null;
      if (target && typeof target.getBoundingClientRect === 'function') {
        const rect = target.getBoundingClientRect();
        return {
          x: rect.left + rect.width / 2,
          y: rect.top + rect.height / 2,
        };
      }
    } else if (origin && 'x' in origin && typeof origin.x === 'number' && typeof origin.y === 'number') {
      return { x: origin.x, y: origin.y };
    }

    return { x: Math.round(vw * 0.08), y: Math.round(vh * 0.84) };
  }

  private runCssFallbackTransition(theme: string): void {
    const root = document.documentElement;
    if (this.fallbackTimer) {
      clearTimeout(this.fallbackTimer);
    }
    root.classList.add('theme-switching');
    this.applyTheme(theme);
    this.fallbackTimer = setTimeout(() => {
      root.classList.remove('theme-switching');
      this.fallbackTimer = null;
    }, 320);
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
