# Duq Design System

Unified visual language for all Duq interfaces: Telegram Mini App (`web/`), `duq-hub` board, and future web, desktop, or mobile clients.

## Aesthetic Direction: Precision Industrial Dark

Inspired by engineering-grade dark interfaces (Linear, Raycast, Vercel Geist, Teenage Engineering). Depth is communicated via stepped dark surfaces and hairline `1px` translucent borders rather than heavy drop shadows. Signal yellow is reserved for primary actions, active states, focus rings, and brand anchors.

## Color Tokens

```css
:root {
  color-scheme: dark;

  /* Surfaces (stepped obsidian/graphite — never pure #000000) */
  --duq-bg: #09090B;
  --duq-surface: #121215;
  --duq-elevated: #1A1A1F;

  /* Hairline borders */
  --duq-border: rgba(255, 255, 255, 0.08);
  --duq-border-strong: rgba(255, 255, 255, 0.14);

  /* Signal Duck Yellow */
  --duq-yellow: #FACC15;
  --duq-yellow-hover: #EAB308;
  --duq-yellow-soft: rgba(250, 204, 21, 0.12);
  --duq-on-yellow: #09090B;

  /* Text */
  --duq-text: #F4F4F5;
  --duq-muted: #8E8E98;

  /* Semantic statuses */
  --duq-ok: #34D399;
  --duq-ok-soft: rgba(52, 211, 153, 0.14);
  --duq-danger: #F87171;
  --duq-danger-soft: rgba(248, 113, 113, 0.14);
}
```

## Typography

- **UI & Headings:** Geometric/system sans-serif (`Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif`) with tight heading tracking (`-0.02em`).
- **Technical Metadata:** Monospace (`ui-monospace, "JetBrains Mono", SFMono-Regular, Menlo, monospace`) for engine names, tool names, tool counts, URLs, statuses, and card IDs.
- **Section Labels:** `11px` uppercase monospace with `0.08em` letter-spacing in `--duq-muted`.

## Layout, Radii, and Spacing

- **Grid:** `4px` / `8px` spatial scale (`4px`, `8px`, `12px`, `16px`).
- **Radii:**
  - Cards / grouped sections: `14px`
  - Inputs / primary buttons: `10px`
  - Segmented controls / compact badges: `8px`
  - Status pills: `999px`
- **Focus Ring:** `border-color: var(--duq-yellow); box-shadow: 0 0 0 2px rgba(250, 204, 21, 0.25);`
- **Tactile Feedback:** Interactive rows shift to `--duq-elevated` on hover and apply `transform: scale(0.992)` on `:active`.

## Contrast & Accessibility Rules

1. **Never** set long body copy in `--duq-yellow` on dark surfaces. Use `--duq-text` (`#F4F4F5`) for primary copy and `--duq-muted` (`#8E8E98`) for secondary metadata.
2. **Always** pair `--duq-yellow` fills (primary buttons, active segmented pills, `MainButton`) with `--duq-on-yellow` (`#09090B`) text.
3. In Telegram Mini App, sync native chrome via `WebApp.setHeaderColor('#09090B')` and `WebApp.setBackgroundColor('#09090B')`.
