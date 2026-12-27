// @vitest-environment jsdom
import '@angular/compiler';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ThemeService } from './theme.service';

describe('ThemeService', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
    delete (document as any).startViewTransition;
    document.documentElement.classList.remove('theme-light', 'theme-vt-active', 'theme-switching');
    localStorage.clear();
  });

  it('uses View Transitions API radial clip-path wipe when supported and cleans up theme-vt-active', async () => {
    const animateSpy = vi.fn().mockReturnValue({});
    document.documentElement.animate = animateSpy;

    let resolveFinished!: () => void;
    const finishedPromise = new Promise<void>((res) => {
      resolveFinished = res;
    });

    (document as any).startViewTransition = vi.fn((cb: () => void) => {
      cb();
      return {
        ready: Promise.resolve(),
        finished: finishedPromise,
        skipTransition: vi.fn(),
      };
    });

    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({ matches: false }));

    const service = new ThemeService('browser');
    service.toggle({ x: 80, y: 720 });

    expect(service.isDark()).toBe(false);
    expect(document.documentElement.classList.contains('theme-light')).toBe(true);
    expect(document.documentElement.classList.contains('theme-vt-active')).toBe(true);

    await Promise.resolve();
    await Promise.resolve();
    expect(animateSpy).toHaveBeenCalledTimes(1);
    const [keyframes, timing] = animateSpy.mock.calls[0];
    expect(keyframes.clipPath[0]).toBe('circle(0px at 80px 720px)');
    expect(timing.pseudoElement).toBe('::view-transition-new(root)');

    resolveFinished();
    await finishedPromise;
    await Promise.resolve();
    expect(document.documentElement.classList.contains('theme-vt-active')).toBe(false);
  });

  it('falls back to synchronized CSS transition class when startViewTransition is unavailable', () => {
    vi.useFakeTimers();
    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({ matches: false }));

    const service = new ThemeService('browser');
    service.toggle({ x: 50, y: 50 });

    expect(service.isDark()).toBe(false);
    expect(document.documentElement.classList.contains('theme-light')).toBe(true);
    expect(document.documentElement.classList.contains('theme-switching')).toBe(true);

    vi.advanceTimersByTime(330);
    expect(document.documentElement.classList.contains('theme-switching')).toBe(false);
  });

  it('skips animation cleanly when prefers-reduced-motion is enabled', () => {
    const startVtSpy = vi.fn();
    (document as any).startViewTransition = startVtSpy;
    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({ matches: true }));

    const service = new ThemeService('browser');
    service.toggle({ x: 50, y: 50 });

    expect(startVtSpy).not.toHaveBeenCalled();
    expect(document.documentElement.classList.contains('theme-vt-active')).toBe(false);
    expect(document.documentElement.classList.contains('theme-switching')).toBe(false);
    expect(service.isDark()).toBe(false);
  });
});
