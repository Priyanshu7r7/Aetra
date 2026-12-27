import { describe, expect, it } from 'vitest';
import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';

/**
 * Computes WCAG 2.1 relative luminance for a 3- or 6-digit hex color (#rgb / #rrggbb).
 */
function hexLuminance(hex: string): number {
  const raw = hex.replace('#', '').trim();
  const full =
    raw.length === 3
      ? raw
          .split('')
          .map((c) => c + c)
          .join('')
      : raw.slice(0, 6);
  const r = parseInt(full.slice(0, 2), 16) / 255;
  const g = parseInt(full.slice(2, 4), 16) / 255;
  const b = parseInt(full.slice(4, 6), 16) / 255;
  const lin = (c: number) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

/**
 * Parses top-level CSS rules `{ ... }` (ignoring @keyframes / @media wrappers smoothly)
 * and checks that any bright/pastel foreground `color: #...` (luminance > 0.35) outside
 * `:host-context(html.theme-light)` is either paired with a solid dark background on that
 * exact rule OR overridden in a `:host-context(html.theme-light)` rule inside the same file.
 */
function findLightModeContrastViolations(cssText: string): string[] {
  const clean = cssText.replace(/\/\*[\s\S]*?\*\//g, '');
  const lightThemeSelectors = new Set<string>();
  const rules: Array<{ selectors: string[]; body: string; isLightOverride: boolean }> = [];

  // Match simple rule blocks cleanly
  const ruleRegex = /([^{}@]+)\{([^{}]*)\}/g;
  let m: RegExpExecArray | null;
  while ((m = ruleRegex.exec(clean)) !== null) {
    const rawSel = m[1].trim();
    const body = m[2];
    const selectors = rawSel
      .split(',')
      .map((s) => s.trim().replace(/\s+/g, ' '))
      .filter(Boolean);
    const isLight = selectors.some((s) => s.includes('html.theme-light'));
    if (isLight) {
      for (const s of selectors) {
        const stripped = s.replace(/:host-context\(html\.theme-light\)\s*/g, '').trim();
        if (/(?:^|;|\s)color\s*:/i.test(body)) {
          lightThemeSelectors.add(stripped);
        }
      }
    }
    rules.push({ selectors, body, isLightOverride: isLight });
  }

  const violations: string[] = [];
  for (const r of rules) {
    if (r.isLightOverride) continue;

    // Look for direct hex color (ignore `var(--..., #hex)` because CSS variable provides Light Mode!)
    const decls = r.body.split(';');
    let directHexColor: string | null = null;
    let hasSolidDarkBg = false;

    for (const d of decls) {
      const idx = d.indexOf(':');
      if (idx === -1) continue;
      const prop = d.slice(0, idx).trim().toLowerCase();
      const val = d.slice(idx + 1).trim();

      if (prop === 'color' && !val.startsWith('var(')) {
        const hexMatch = val.match(/#([0-9a-fA-F]{3,6})\b/);
        if (hexMatch) {
          const hex = `#${hexMatch[1]}`;
          if (hexLuminance(hex) > 0.35) {
            directHexColor = hex;
          }
        }
      }

      if (
        (prop === 'background' || prop === 'background-color') &&
        (/#6366f1|#5558e6|#18181b|#09090b|#009973|#ef4444|linear-gradient\([^)]*#(?:6366f1|5558ea|09090b|27272a|009973)/i.test(val) ||
          val.includes('var(--accent'))
      ) {
        hasSolidDarkBg = true;
      }
    }

    if (!directHexColor || hasSolidDarkBg) continue;
    if (r.selectors.every((s) => s.startsWith('.hud-'))) continue;

    const allCovered = r.selectors.every((sel) => {
      if (lightThemeSelectors.has(sel)) return true;
      // Check suffix match (e.g., `.cdp-deal-row:hover .cdp-deal-arrow-chip`)
      for (const ls of lightThemeSelectors) {
        if (ls === sel || sel.endsWith(ls) || ls.endsWith(sel)) return true;
      }
      return false;
    });

    if (!allCovered) {
      violations.push(`${r.selectors.join(', ')} -> unguarded light text color ${directHexColor}`);
    }
  }

  return violations;
}

const AUDITED_CSS_FILES = [
  'features/contacts/contacts.component.css',
  'features/contacts/components/contact-dossier-panel/contact-dossier-panel.component.css',
  'features/contacts/components/filter-combobox/filter-combobox.component.css',
  'features/lead-detail/lead-detail.component.css',
  'features/lead-detail/components/buyer-playbook-notes/buyer-playbook-notes.component.css',
  'features/lead-detail/components/buyer-trust-rail/buyer-trust-rail.component.css',
];

describe('Light Mode contrast regression guard', () => {
  it('ensures no pastel/white foreground text lacks a var(--...) token or html.theme-light override', () => {
    const appRoot = resolve(__dirname, '../..');
    for (const relPath of AUDITED_CSS_FILES) {
      const css = readFileSync(resolve(appRoot, relPath), 'utf8');
      const violations = findLightModeContrastViolations(css);
      expect(violations, `Contrast gaps in ${relPath}`).toEqual([]);
    }
  });
});
