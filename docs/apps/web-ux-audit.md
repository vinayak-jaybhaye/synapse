# Synapse web experience audit

22 December 2026 · Design review draft · No implementation included

**Start with P0.1, failed sends.** The composer can discard a message precisely when someone needs to retry it. Then isolate drafts by destination and make voice room changes deliberate. These are the highest-impact improvements to how dependable Synapse feels.

The visual priority is the **conversation workspace**. Give messages and speakers the most space, put navigation in a supporting role, and show one unmistakable place to act. Keep the existing graphite, white and violet identity. Give communities more personality through their own images, names and people. Repeating accent-colored controls, decorative panels and larger welcome graphics would compete with those people.

## Basis and limits

Reviewed the current working tree, including the pending redesign and empty-DM fix. Compared the [design system](web-ui.md) with the actual routes, UI components, CSS, stores and interaction handlers under [apps/web/src](../../apps/web/src). Inspected existing desktop and phone captures from the local test workspace, including dark and light chat, voice, drawers, call chat, emoji, inbox, empty DMs, account appearance/profile, roles, confirmation, channel creation, landing and authentication. The captures use sample content.

**Evidence key** — *Screen* describes those captures. *Code* describes a source path or a risk inferred from it. *Measured* uses the declared sizes or opaque sRGB colors. All proposed dimensions and release checks below are design targets. This pass did not run new live calls, real-device, keyboard, assistive technology or usability sessions. Midnight, OLED, degraded networks and rare admin states need rendered verification. A risk inferred from code still needs a reproduction before its fix.

## Review order

| Order | Scope | Reason to do it here | Ready to move on when |
| --- | --- | --- | --- |
| P0 | 1–4. Sending, destination, voice switching, unsaved work | People can lose work or leave a conversation unintentionally. | Each failure or navigation action is recoverable and scoped to its origin. |
| P1 | 1–4. Layout, reading, tokens, input access | These decisions affect nearly every other screen. | A reference conversation works across themes, widths, keyboard and touch. |
| P1 | 5–9. Voice, status, navigation, inbox, creation | Resolve recurring ambiguity in the core flows. | People can tell where they are, what is live and what happened after an action. |
| P2 | 1–9. Public pages, member tools, media, settings, feedback | Apply the established patterns to less frequent paths. | Each surface passes its own checks and the relevant scenarios below. |
| P3 | Follow-up validation | Keep scope small until the main tasks work. | Evidence supports any further feature or visual investment. |

Each numbered item is a separate review unit. The numbers give a suggested sequence within each priority. Keep changes limited to the named behavior and its dependents.

## P0 · Prevent lost work and accidental actions

### P0.1 · Make a failed message recoverable

**Code** — [MessageComposer](../../apps/web/src/components/chat/MessageComposer.tsx) clears text, draft and attachments before awaiting submission. [ChatArea](../../apps/web/src/components/chat/ChatArea.tsx) catches rejection and shows a toast. [VoiceChannelView](../../apps/web/src/components/voice/VoiceChannelView.tsx) catches and logs it. Both paths can resolve as if the send succeeded, skipping the composer's restoration logic. Failed files also count toward send eligibility even though only uploaded IDs go out.

**Decision** — Give text, first DM and call chat the same submission outcome. Keep a local snapshot of text, mention identities, reply target and files until acknowledged. Show a failed row beside the attempted message with “Message didn’t send”, **Retry**, **Edit** and **Discard**. Preserve anything typed since submission. Block sending while a selected file has failed and offer **Retry upload** or **Remove**. If delivery is uncertain, reconcile before resending. Confirm support for deduplication before enabling automatic retries.

**Verify** — Reject text-only, file-only, mixed-file, reply and first-DM sends. Fail the message after DM creation succeeds. Type a second draft during the request. The first message remains recoverable, the second stays untouched and a successful retry produces one message in the intended conversation. A failed file never silently disappears.

### P0.2 · Keep drafts and uploads inside the right conversation

**Code** — On a draft-key change the composer restores text and clears mention names, while pending uploads and the display-name-to-ID map remain in component state. Initial text starts empty on a fresh mount. The chat composer can be reused across channels. A file or a mention can appear to belong to the wrong conversation.

**Decision** — Scope the complete draft to account and destination, including pending DM identity and call chat. Resolve mentions by the selected token and user ID, since two members can share a display name. On navigation, detach uploads from the visible composer and bind late completions to their owner. If retaining a file is unsupported, explain that leaving will cancel it and let the person stay. Clear account-owned data on sign-out.

**Verify** — Attach in A, switch to B mid-upload, type the same display name, return to A through the overview and then change accounts. B never displays or sends A’s files or identities. A recovers its draft. A late callback cannot populate another account.

### P0.3 · Separate browsing voice from joining or switching

**Code** — [ChannelSidebar](../../apps/web/src/components/channels/ChannelSidebar.tsx) starts a join on an eligible voice row click. [useVoice](../../apps/web/src/features/voice/useVoice.ts) leaves the existing room before connecting to the next. The room view already has a disconnected Join action. Someone looking for call chat can interrupt their call.

**Decision** — A row opens the room with its participants, chat and media defaults. **Join voice** connects. While connected elsewhere, show “You’re in Lounge” with **Return to Lounge** and **Switch to Music**. Explain that switching leaves Lounge. Make this the single deliberate switch action, without an additional routine confirmation. Keep the active call reachable while previewing. If switching fails after leaving, offer **Rejoin Lounge** where permitted and **Retry Music**. Never imply the old connection survived.

**Verify** — Browse three rooms during a call, including one without Connect permission. Browsing makes zero join/leave requests. Double-tapping Switch initiates at most one transition. Test cancellation, permission loss and a failed destination. The displayed call, audible room and microphone state agree.

### P0.4 · Protect unsaved settings and pending dialogs

**Code** — Settings tabs conditionally unmount forms. Selecting another role replaces local edits. The existing save bar cannot intercept tab, role, close or backdrop navigation. The global Escape handler in [app/page.tsx](../../apps/web/src/app/page.tsx) also writes modal flags directly, bypassing local pending guards.

**Decision** — Give the topmost dialog ownership of Escape. Route close, backdrop, tab and role changes through one dirty-state decision in SettingsShell. Offer **Keep editing**, **Discard** and **Save changes** for staged edits. Resume the intended navigation only after successful save or discard. Preserve pending upload previews on failure. Keep immediate preferences free of save prompts.

**Verify** — Edit a role, profile image, server overview and channel topic. Exercise every exit, including Escape inside a nested confirmation. Only the top layer closes. A failed save retains the values and shows an inline error. Escape during a pending creation cannot bypass its guard.

## P1 · Establish the workspace and interaction model

### P1.1 · Give the center pane a width budget

**Screen + measured** — The desktop layout has four columns. The rail and sidebar footer repeat the account avatar. The member panel can give five offline names as much space as channel navigation. [SidebarLayout](../../apps/web/src/components/layout/SidebarLayout.tsx) allows a 68 px rail, 400 px channel panel and 480 px member panel. At 1024 px these leave **76 px** for chat before its padding. Even the two default 256 px panels leave only 444 px.

**Decision** — Reserve 560 px for desktop conversation content when space permits. Keep the 68 px rail and default 256 px channel list. Open members as an overlay when the remaining space would fall below the reserve. Then move navigation into a drawer if needed. Compute against available width, including saved sizes. Preserve the user's preferred widths when the window expands. Show the account once in the sidebar footer, using the rail avatar only when that footer is hidden. Keep the 64 px desktop header and use 56 px on phones.

**Verify** — Resize from 1440 through 1024 and 768 to 320 px with both panels at maximum. Check zoom at 200%, long channel names, a file chip and an active call. No horizontal page scroll, clipped Send action or inaccessible panel toggle. Restoring width restores preferences.

### P1.2 · Make the conversation the visual starting point

**Screen + code** — In a short populated channel, the header topic reappears below a large hash, welcome heading and empty space, followed by a date divider. The first message is several hierarchy levels down. Compact density changes the avatar-to-text gap from 16 to 2 px. Wide messages can run across the whole pane.

**Decision** — Keep the full welcome treatment for a genuinely empty channel. Collapse the start of populated history into one quiet “Beginning of #general” line and keep the topic in the header. Use the same content edge for header, messages and composer. Keep the existing five-minute author grouping and date separators. Target a 40 px avatar, fixed 12 px gutter, 16/8 px between author groups and 4/2 px within groups for comfortable/compact. Limit prose to about 76 characters per line, leaving media and code their own available width. Keep the timeline flat.

**Verify** — Compare empty, one-message, six-message and long histories at 390 and 1440 px. A populated channel shows the author and first line without a redundant topic. Compact changes vertical rhythm without moving the text column. Check midnight, grouped replies, long URLs, edited and deleted messages.

### P1.3 · Define readable type, colors and controls

**Measured + code** — [globals.css](../../apps/web/src/app/globals.css) already has semantic roles and four themes. Individual views still use 8–11 px labels, opacity on muted copy, and separate button geometry. Appearance classes apply in a provider effect and browser chrome starts with a fixed dark color. A Light preference can therefore show dark surfaces during startup. Emoji Mart maintains separate RGB values.

| Opaque pair from the stylesheet | Contrast | Design implication |
| --- | ---: | --- |
| Light muted #6b7080 on white / secondary / tertiary | 4.94 / 4.60 / 4.21 to 1 | Darken muted text on recessed surfaces. Avoid further opacity on essential copy. |
| Dark muted #9295a3 on canvas / elevated | 5.77 / 5.14 to 1 | Keep these base values. Check reply excerpts with extra opacity separately. |
| White on Dark, Light, Midnight primary buttons | 4.66 / 5.56 / 4.84 to 1 | Preserve solid action fills and check hover, pending and selected states independently. |
| Dark / Light divider against canvas | 1.35 / 1.31 to 1 | Fine for decoration. Give inputs and controls a stronger outline where the edge is needed to identify them. |

**Proposed reference values** — Test these in chat and a role editor before wider adoption.

| Role | Default target | Application |
| --- | --- | --- |
| Reading | Geist 15/22 px, regular | Message body, composer, DM text. Keep Inter and System choices. |
| Interface | 14/20 px, medium for actions and semibold for names | Navigation, forms, actions. Use 16 px editable text on phones. |
| Metadata | 12/16 px, regular or medium | Time, count, hint, call labels. Use tabular numbers for durations. |
| Titles | 16/22 px semibold panel, 20/28 px dialog, 24/32 px page | One leading title per surface. Reserve larger type for the public hero. |
| Spacing | 4, 8, 12, 16, 24, 32 px | Within controls, between rows, group separation and panel insets. |
| Shape | 8 px control, 12 px popover, 16 px dialog | Reserve shadows for floating layers. Remove nested card outlines in forms. |
| Icons | Lucide 16 px inline, 18–20 px action, consistent stroke | 36–40 px mouse controls, 44 px primary touch targets. Keep icon and hit area independent. |

**Decision** — Add roles for readable secondary copy, control edges, on-media text and focus. Keep violet for selection and primary actions, green for live/success, amber for pending/restricted and red for destructive actions. Pair status with words or a distinct icon. Keep the six deterministic avatar hues. Use community art in identity areas only. Apply stored appearance before first paint, synchronize browser chrome, and derive picker colors from the same palette.

**Verify** — Compare all themes at each text size. Target 4.5 to 1 for ordinary text and 3 to 1 for essential control boundaries and focus indicators on their actual backgrounds. Check blended states, forced colors, native selects and the emoji picker. Reload Light on a throttled device and inspect the first visible frame.

### P1.4 · Make keyboard and touch paths first-class

**Code** — Mobile drawers are fixed containers with no dialog focus management. Panel resizing starts on mouse down. The composer requests focus after 50 ms on channel change and handles Enter without a composition guard. The global focus selector omits textareas. A visually hidden channel-type radio has no focus treatment on its visible card.

**Decision** — Use one labeled drawer built on the existing dialog primitive. Make the obscured workspace inert, return focus to the opener, and close the top layer on Escape. Give resize separators keyboard steps, min/max values and reset. Keep focus on the selected destination when browsing by touch. Focus the composer on explicit typing intent. Respect IME composition, Shift+Enter and mention selection. Expose a visible focus ring on the whole composer and radio card. Add a skip link to the conversation so repeated message actions do not trap readers in a long tab sequence.

**Verify** — Keyboard-only users can find a channel, open and dismiss members, resize, reply, react and return to composing. A phone keyboard stays closed during browsing. Confirming a Japanese input candidate does not send. At 320 px with large text and the keyboard open, Send and the current line remain visible.

### P1.5 · Give voice one control surface and durable feedback

**Screen + code** — The desktop room repeats the same five actions in the sidebar and bottom bar. Two audio-only callers sit in wide video-shaped cards with large empty margins. On mobile, chat and participant toggles wrap underneath the call controls. Device restrictions and failures can be easy to miss.

**Decision** — In the active room, keep a single bottom control bar and a compact sidebar connection indicator. Elsewhere use the existing dock with **Return**, **Mute** and **Leave**, plus access to other controls. Keep audio mounted at workspace level. Use compact near-square audio tiles with names, mute state and stable speaking outline. Give video a landscape frame and shared screens the available stage. Preserve pinned order. On phones move Chat and People to the header, keep mic and Leave fixed, and collapse secondary tools into **More** if space runs out. Show an explicit **Stop sharing** while sharing.

| Situation | Feedback and action |
| --- | --- |
| Preview / restricted | Show room name, available roster, media defaults and Join or a plain-language permission reason. |
| Joining / leaving | Immediate label and spinner in place. Cancel remains available during join. Prevent duplicate transitions. |
| Connected / device pending | Show actual local track state. Reserve the pending control’s width and announce completion or failure. |
| Reconnecting | Keep tiles stable, display “Reconnecting to Lounge” and keep Leave reachable. |
| Browser denial / server mute | Offer device help for browser denial. Explain moderator restrictions separately without suggesting a futile retry. |
| Lost / removed | Persist a room-level explanation. Offer Rejoin for recoverable loss only. |

**Verify** — Test 1, 2, 6 and 12 participants, camera changes, share, disconnect, device removal, chat, navigation and landscape. No duplicate full toolbar, tile reshuffling on speech, or toast covering Leave. Confirm audio continuity with a second participant.

### P1.6 · Distinguish empty, stale, unavailable and restricted

**Code** — GuildList reads only guild data. DM navigation consumes the list and loading flag. InboxPopover treats missing data as “You’re all caught up”. MembersSidebar can show the raw error and an empty list together. ChatArea asks people to try again without providing Retry. Call chat lacks an equivalent history error branch. The previously reported null DM crash is already addressed in this working tree. Keep that regression case.

**Decision** — Use this state order for each independently loaded pane. Give the user one next action. Avoid replacing the entire workspace for a local fault.

| Condition | What the person should see | Interaction |
| --- | --- | --- |
| First load | Matching row placeholders for lists, short labeled status for a single operation | Reserve header and composer space. Do not announce every skeleton. |
| Successful empty result | Specific, permission-aware guidance | Create a channel, start a DM or join a server where appropriate. |
| Filter yields zero | “No channels match ‘music’” | Clear filter while preserving selection and category state. |
| Initial request failed | “Couldn’t load conversations” | Retry the failed query in place. Keep navigation available. |
| Background refresh failed | Previously authorized content plus “Updates delayed” | Keep scroll position and retry. Remove content immediately on access loss. |
| Access denied or destination removed | “This channel is no longer available” | Return to an allowed destination. Never present a missing channel as an empty DM. |
| Realtime disconnected | One persistent workspace notice after a short grace period | Show reconnecting, reconcile missed updates, then dismiss. Keep voice status independent. |

**Verify** — Exercise slow, null, empty, rejected and stale responses independently for servers, channels, DMs, inbox, members, text history and call history. Interrupt only the gateway while HTTP and voice still work. Never show false success, duplicate errors or an endless spinner after a settled request.

### P1.7 · Give home and server navigation useful destinations

**Screen + code** — The Synapse logo opens DMs. A compass means Join. “Overview” leads to a central prompt with three unrelated actions, even for returning users. GuildList clears channel selection on a switch. The server fallback offers the first three text channels, leaving a voice-only server with no desktop shortcut in the main pane.

**Decision** — Use **Messages** for the personal destination and label rail icons on focus and hover. Offer a labeled **Add server** entry with Join and Create choices. For a new account, lead with **Join a server**, then **Create a server**, with **New message** available. For returning users show actual conversations, using existing data only. Restore the last accessible text destination per account and server. Fall back to an allowed channel list including voice previews. Keep the full channel browser one action away. Use “server” consistently in product controls and reserve “community” for descriptive copy.

**Verify** — Walk a new account with an invite, a person with only DMs, a returning member of three servers, a voice-only server and a member whose previous channel was removed. Returning never auto-joins a call. A permission change never restores hidden content.

### P1.8 · Make notifications and replies lead somewhere

**Code** — [InboxPopover](../../apps/web/src/components/chat/InboxPopover.tsx) uses clickable divs that only mark read. Its icon-only delete button lacks a name. [The message registry](../../apps/web/src/store/message-registry.ts) can jump only to mounted elements and otherwise logs a warning. Deleted reply previews still look actionable.

**Decision** — Use a real destination button or link and a separate labeled dismiss button. Open the referenced conversation, locate the message, and highlight it briefly. Resolve unloaded targets through paginated history or a message-context API. If a notification lacks routing data, give it an explicit **Mark read** action until the contract supports navigation. Show unavailable, deleted or restricted targets inline. Keep unread state distinct from selection and acknowledge failed read mutations.

**Verify** — Open a mention in another server, follow a reply older than the loaded history, then dismiss an unrelated notification by keyboard. Focus reaches the intended message or an explanation. Delete never activates the row. The unread count reconciles after a failed request.

### P1.9 · Carry intent through create, join and invite flows

**Code** — Every channel section uses the same Add handler. CreateChannelModal starts with type 0, retains the previous type across closes and submits no category. InviteModal creates a code on open, displays fixed seven-day copy and has no visible clipboard failure. CreateDMModal can combine failed search with “No matching people”, and Enter on a partial username may do nothing.

| Entry | Proposed behavior | Acceptance check |
| --- | --- | --- |
| Add under Voice or a category | Initialize type and parent from the trigger. Show the selected destination. If parent assignment is unsupported, remove category-specific Add until supported. | Create Voice, cancel, then add Text. Each dialog matches its trigger. The result appears where promised. |
| Create server | After success take the owner to the first allowed channel or a focused setup state with Create channel and Invite people. | No stranded owner or duplicate create on double submit. |
| Join server | Keep entered code on failure. Distinguish invalid, expired and already joined when the API permits. Offer Open for an existing membership. | Bad code can be corrected without reopening. Success lands in the joined server. |
| Invite people | Make code generation explicit or reuse an appropriate existing code. Tie results to the initiating server. Use returned expiry and show selectable fallback text if copying fails. | Close A during generation and open B. Only B’s code can be copied. Reopening never creates surprise duplicates. |
| New DM | Keep searching, failed and no-result states exclusive. Support arrow selection and Enter on a highlighted person. Validate a numeric ID before showing a ready composer. | Network failure offers Retry. Ambiguous input never silently chooses a recipient. |

## P2 · Apply the system across the remaining surfaces

### P2.1 · Public landing, login and registration

**Screen + code** — The public preview is useful, but both authentication routes repeat the large marketing panel. “Open Synapse” and “Sign in” point to the same login page. Validation uses a form-level notice even for a single invalid field.

**Decision** — Keep the landing preview as the primary product demonstration. Use **Create account** and **Sign in** consistently. Explain a concrete task in the hero, such as moving from a text channel into a voice room. Use a focused, single-column auth form around 400 px wide with the logo, a clear title and one route switch. Keep password visibility, autocomplete and visible requirements. Associate specific errors with their fields and reserve the summary for server failures.

**Verify** — At 320 px and desktop, complete both forms with autofill, keyboard and a rejected request. Focus moves to the first invalid field. Errors are announced once. Opening the keyboard leaves the submit action reachable by scrolling.

### P2.2 · Message actions, search pickers and history

**Code** — Desktop actions appear on hover/focus, touch has a separate overflow menu, grouped timestamps depend on hover/focus and reaction names omit count and selected state. Text and call chat independently implement scrolling. ChatArea uses an 80 ms second scroll, and new-message and scroll-button thresholds differ.

**Decision** — Share the action definitions and permission checks between toolbar and menu. Keep Reply and React quickest, move destructive actions into overflow and retain confirmation. Provide touch access to exact time. Include count and pressed state on reactions. Connect the mention input to its active option and announce results. Fit emoji and mention panels to the visible keyboard-adjusted viewport. Share a scroll policy that anchors the first visible message on prepend, follows new messages only at the bottom and offers **New messages ↓** while reading history.

**Verify** — Receive a burst while reading older messages, load older media and resize the pane. The same line stays visible. Test reaction rollback, edit cancellation, blocked DMs, a read-only channel, mention dismissal and emoji insertion at a mid-text cursor in both chats.

### P2.3 · Attachment previews, downloads and media viewer

**Code** — MessageContent hides video expansion until hover. CustomVideoPlayer uses a clickable progress surface. MessageComposer supports ten files and a 25 MB per-file check, but these constraints matter before selection as well as after failure.

**Decision** — Put limits in the attachment affordance and drop target. Reserve preview dimensions where known. Keep file name, size, progress, cancel and failure recovery local to each row. Make Expand visible on focus and touch. Use a named range with elapsed and total time for seeking. Offer a download fallback on playback or preview failure. Preserve dark on-media controls in every theme.

**Verify** — Test eleven files, an oversized file, duplicate names, slow image, unsupported video, canceled upload and expired attachment. Seek by keyboard, close fullscreen then viewer and return focus to the original message. Opening the viewer must not leave two audio sources playing.

### P2.4 · Members, presence, public profiles and moderation

**Screen + code** — The sample workspace shows the account as Online while the member list puts the same person under Offline. MembersSidebar recognizes only “online” as present. The presence store also supports idle and do-not-disturb. Role headings can take arbitrary colors. The profile Message failure path logs an error.

**Decision** — Use one mapping for online, idle, do-not-disturb, offline and unknown. Keep unknown neutral during gateway hydration. Show a readable label or accessible description alongside the indicator. Use arbitrary role colors as swatches beside readable names. Keep the shared ProfileCard. Provide an explicit member actions menu for touch and keyboard, with the same eligibility as the context menu. Keep profile action failures visible inside the popover.

**Verify** — Compare one identity across sidebar, DM, profile and role groups before and after reconnect. Verify a pale custom role on Light and a dark role on OLED. Test owner, moderator, peer, blocked member and self. Confirm the named target remains visible before kick or ban.

### P2.5 · Account settings

**Screen + code** — Profile uses repeated bordered cards around media controls and fields alongside a useful live preview. The mobile settings list scrolls horizontally. Accessibility only explains Tab, Enter and Space. “Devices & sessions” can be mistaken for call equipment.

| Area | Proposed change and rationale | Verify |
| --- | --- | --- |
| SettingsShell | On phones use a labeled section chooser with the current section visible. On desktop keep the persistent left navigation. Reset scroll and focus to the new heading on section change. | Reach the final section at 320 px without guessing a sideways gesture. |
| Profile and MediaUploadControl | Use one form with spacing and dividers, preview alongside or below. Put size, crop and format guidance beside each upload. Show failed saves beside Save. | Replace then reset an avatar, fail a banner upload and compare saved view to preview. |
| Appearance | Keep four themes and existing preferences. Use one sample conversation with a reply and reaction to demonstrate combined font, density and color choices. | Each change has an obvious effect and persists through reload. |
| Accessibility | Move the generic keyboard tip into shortcut help. Add meaningful controls such as reduced motion and persistent message actions, or fold the section into Appearance until those exist. | System reduced motion is respected before preferences load. Every visible preference changes the interface. |
| Devices & sessions | Rename to **Signed-in devices**. Lead with current device and last activity. Put IP and session details under disclosure. Keep voice device selection in call settings. | Identify this device and revoke a different session without relying on raw IDs. A failed revoke leaves the correct row available. |

### P2.6 · Server and channel administration

**Screen + code** — Roles starts on the default role, creates “New Role” immediately and places Save below a long list. Channel overrides write on each toggle. The role editor and channel editor look related but commit at different times. The narrow role list inside the settings shell leaves little working space for long permission descriptions.

| Area | Proposed change and rationale | Verify |
| --- | --- | --- |
| Server and channel overview | Reuse the identity form structure. Show the target name and type in the header and distinguish staged fields from immediate actions. Separate destructive actions with space and explicit verbs. | Editing one channel while viewing another always names the target. |
| Roles | Ask for a name before creation. Group permissions by task, isolate Administrator with a consequence summary and keep the save bar visible. Use a role chooser on narrow screens. | Cancel creates no placeholder. Saving a long list retains selection and scroll. |
| Channel permissions | Label Deny, Inherit and Allow visibly. Explain that Inherit removes this override. Show “Saves immediately” with per-row pending, saved and failure feedback. Avoid claiming effective access without accounting for other roles. | Change an override by keyboard, reject the write and verify rollback. Returning to Inherit removes the final override. |
| Members and bans | Keep identity and handle together. Group role assignment separately from moderation. State the reason for restrictions when useful. | Long names and many roles wrap without moving actions offscreen. Restricted users never see enabled actions they cannot use. |
| Invites | Align expiry, copy feedback and revoke terminology with the invite dialog. Separate expired codes from usable ones. | Copy, expire and revoke a code, then reopen the list to verify state. |
| Audit log | Lead with actor, action, target and local time. Keep technical before/after data expandable and stack it on phones. Preserve filters on retry. | Distinguish an empty log from zero filtered results and a failed request. Test a long identifier and an unknown actor. |

### P2.7 · Motion, progress and notifications

**Code** — The transition variables include easing, while several animation shorthands append another easing keyword. This can invalidate those declarations. Reduced-motion CSS exists, but programmatic smooth scrolling is explicitly requested in chat and the message registry. Toast uses one bottom slot and expires after five seconds.

**Decision** — Separate duration and easing tokens. Use 120–150 ms color changes, 160–200 ms popover fades and at most 220 ms for drawer movement. Give immediate pressed feedback. Avoid moving the timeline, pulsing entire tiles or animating every incoming message. When motion is reduced, use instant jumps and static state labels. Show transient confirmations near their trigger. Keep actionable failures inline until resolved and place global notices clear of the composer, safe area and call controls.

**Verify** — Inspect computed animations, rapid open/close, theme switching and reduced motion. Trigger two failures in succession while in mobile call chat. Both remain recoverable and Leave and Send stay usable.

### P2.8 · Startup, 404 and error recovery

**Code** — Home shows a single loading screen during auth initialization. The app error route and shared boundary both offer reset and Home. The root boundary wraps the whole product, so a rendering error in a secondary panel can replace the conversation. The 404 already has a clear way home.

**Decision** — Keep a short startup status. Show “Still connecting” and a safe retry when initialization exceeds its expected interval. Isolate optional member, media and inbox failures inside their panels. Keep navigation, drafts and current call controls available. Distinguish a missing page from an unavailable channel and a session that needs sign-in. Preserve the simple 404.

**Verify** — Delay authentication, expire a session, open an invalid route and force a member panel render error. No endless loading loop or raw stack trace. A panel failure leaves chat operable and a live call controllable.

### P2.9 · Keep component ownership clear

**Code** — Shared controls already exist in [components/ui](../../apps/web/src/components/ui). Some consumers rebuild button states, dialogs, field feedback and tiny labels. The settings shell, profile preview, message timeline and voice controls are useful foundations.

| Reuse | Extend only where needed | First consumers |
| --- | --- | --- |
| Button and IconButton | Shared pending width, accessible name, visible focus, size variants and tooltip behavior | Inbox delete, Invite copy, role save |
| Dialog and ConfirmActionDialog | Top-layer dismissal, initial focus, focus return, pending guard and drawer layout | Mobile navigation, settings, message delete |
| Notice and EmptyState | Consistent retry slot and mutually exclusive loading, error and empty rendering | Members, DM search and call history |
| Native fields and ui-input | Label, hint, error association and visible group focus | Auth, channel type and account profile |
| Avatar and ProfileCard | Shared presence mapping and fallback behavior | Member row, account footer and public profile |
| MessageTimeline and MessageComposer | Shared submission outcome, action definitions and scroll behavior | Channel, DM and call chat |

**Verify** — Review each shared change in at least two real consumers, including a narrow viewport. Update [web-ui.md](web-ui.md) alongside accepted decisions. Keep domain-specific voice and permission logic with their features. Defer broad component rewrites and new UI dependencies.

## P3 · Validate before expanding scope

- Observe a new member joining with a code and finding the right room. If they still stall after P1.7 and P1.9, test a single contextual hint at the point of confusion.
- Observe a returning member finding an old mention in a busy server. If room filtering and message jumps remain insufficient, scope cross-channel search separately with access-aware results.
- Compare the revised workspace with real community images, missing avatars and long multilingual names. Only expand the palette if identities remain difficult to distinguish. Avoid per-server chrome changes that weaken shared status colors.

## Verification and handoff

Use one item per change. Before implementation, reproduce the stated issue or capture the existing screen. Record the chosen behavior, affected consumers and data dependencies. For review, attach the same state before and after, include one failure case and record which checks actually ran.

| Pass | Minimum scenarios for affected surfaces |
| --- | --- |
| Reference screens | Desktop 1440×900, small laptop 1024×768, tablet 768×1024, phone 390×844, narrow 320×640 and phone landscape. Include a real software keyboard and safe-area device for call or composer changes. |
| Visual variants | Dark and Light for every changed surface. Midnight and OLED for token, media, picker and overlay changes. Check Compact, Normal, Large, both densities and 200% zoom. |
| Content | New account, active server, voice-only server, long history, duplicate display names, emoji, unbroken URLs, mixed writing directions, missing images and restricted roles. |
| Interaction | Mouse, touch, keyboard only, reduced motion, forced colors, VoiceOver with Safari and NVDA with a supported desktop browser. Check focus order, return, announcements and visible state without color. |
| Failure and recovery | Delayed response, rejected mutation, empty and null arrays, gateway reconnect, access revoked, account switch, interrupted upload and media device denial where applicable. |
| Regression coverage | Add focused tests for send failure and draft ownership, room switching, dirty dismissal and query-state precedence. Capture visual baselines after design approval. Use two participants for voice checks. |

**First implementation boundary** — P0.1 covers the composer and its text, DM and voice submission callers, including failed attachments. Review that behavior before changing navigation or the visual system. Keep any server-side delivery guarantees as an explicit dependency to verify.
