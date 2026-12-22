# Synapse design system

Synapse is a community communication application. Its visual language uses restrained graphite and white surfaces, a violet primary action, and expressive colors for community and account avatars. The same components and tokens power the workspace, settings, authentication, public pages and call views.

## Foundations

The source of truth is [globals.css](../../apps/web/src/app/globals.css). Keep surface, foreground, border, action and feedback colors semantic in every theme. Dark is the default graphite theme, Light uses clean neutral surfaces, Midnight uses blue slate, and OLED uses near-black surfaces. These themes share the same component hierarchy and preserve saved appearance choices. [Appearance settings](../../apps/web/src/lib/appearance-settings.ts) defines the allowed preferences and defaults for startup and the store. Browser chrome follows the canvas color. Emoji Mart shares the palette’s RGB channels.

Reserve `border-custom` for dividers and use `border-control-edge` for essential boundaries. Use `--focus-ring` for keyboard focus and `text-on-media` over darkened media. Check text at 4.5:1 and essential edges at 3:1 against adjacent surfaces, including selected rows.

| Role | Utility | Use |
| --- | --- | --- |
| Main canvas | `bg-bg-primary` | Conversations and content |
| Navigation | `bg-bg-secondary` | Sidebars and toolbars |
| Recessed | `bg-bg-tertiary` | Community rail and search surfaces |
| Elevated | `bg-bg-elevated` | Cards, dialogs, composers and popovers |
| Border | `border-border-custom` | Decorative dividers |
| Control boundary | `border-control-edge` | Inputs and essential control outlines |
| Text | `text-text-primary`, `text-text-secondary`, `text-text-muted` | Content, supporting text and metadata |
| Primary action | `bg-accent`, `hover:bg-accent-hover`, `text-accent-foreground` | High-emphasis actions |
| Selection | `bg-surface-selected`, `text-accent-text` | Current navigation and toggles |
| Feedback | `text-success`, `text-warning`, `text-destructive`, `text-info` | Status and feedback, accompanied by text or icons |

Geist is the default typeface, with Inter and system options in Appearance. Use `ui-reading` for message bodies, editing and the composer (15/22 px at normal size), `text-sm` for interface copy (14/20 px) and `text-xs` for metadata (12/16 px). Keep labels at least 12 px in Compact and editable fields at least 16 px on phones. Keep the composer and mention overlay on identical metrics. Keep 12 px between the 40 px avatar and message column. Comfortable density uses 16 px between authors and 4 px within groups. Compact uses 8 px and 2 px respectively. Limit prose to 76ch independently of attachments. Lucide icons are typically 16, 18 or 20 px. Shared controls use 8 px radii, cards 12 px, larger call cards and dialogs 16 px, and round avatars. Use the four-pixel spacing scale.

## Components

Shared React components live in `apps/web/src/components/ui`. Reuse `Button`, `IconButton`, `Avatar`, `ProfileCard`, `Dialog`, `ConfirmActionDialog`, `Notice` and `EmptyState`. Shared CSS classes provide the same appearance for native inputs and selects (`ui-input`), labels (`ui-label`), navigation (`ui-nav-row`), panels (`ui-panel-header`), and Radix menus (`ui-menu`, `ui-menu-item`). Use the existing `cn` helper to compose Tailwind classes.

Use account and community identifiers with `Avatar` for deterministic fallback colors. Use the same `ProfileCard` for public profile displays and profile editing previews.

The first skip link jumps to the conversation. Each writable timeline has a second skip control for its composer. Channel changes restore drafts without focusing a text field. Reply and explicit composition actions may move focus. Keep the drawer modal and return focus to the opening control on dismissal. Use the same pointer and keyboard separator for the workspace and call panel.

Enter sends, Shift+Enter inserts a line break, and input method confirmation stays with the native editor. With mention results, arrows navigate, Tab or Enter selects and Escape dismisses. Empty results must leave Tab and Enter available.

Keep dialog titles, labels, focus management, disabled states and keyboard interaction consistent. Destructive actions use a confirmation dialog with a specific action label. Respect reduced-motion preferences and keep status feedback understandable without color alone.

## Product surfaces

- The workspace uses a 56 px header below 640 px and a 64 px header on larger screens. [workspaceLayout](../../apps/web/src/components/layout/workspaceLayout.ts) reserves 560 px for conversation content where possible. Members move to a drawer first, followed by the 68 px rail and channel navigation below 868 px. Temporary constraints preserve saved widths. Use the header buttons to collapse or reopen panels and drag a divider or use the arrow keys to resize. Drag 24 px past a sidebar’s minimum to collapse it. Reopening restores its pre-drag width. Double-click or press Enter on a divider to reset its width. Chat headers, timelines and composers fill the workspace with matching 16 px insets below 640 px and 20 px on larger screens. Only message prose has a reading-width limit. `MessageTimeline` groups consecutive messages and separates local calendar dates in channels, DMs and voice chat. Show the full welcome only for empty conversations. Use a short history marker when the first message is loaded.
- `SettingsShell` provides the responsive account, server and channel settings navigation. Shared controls style forms, media upload, permission options and confirmation dialogs.
- Voice controls share connection and operation state across the call view, sidebar and dock. Keep the participant grid stable and call actions visible during mobile channel chat. Audio playback is mounted at the workspace level.
- The public landing page, authentication layout and product preview use the same tokens and primitives.

Verify new UI in the dark and light themes, at desktop and phone widths, with actual data and keyboard interaction. The other saved theme variants use the same roles and layout.
