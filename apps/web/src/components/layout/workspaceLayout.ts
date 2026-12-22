export const railWidth = 68;
export const conversationWidth = 560;
export const limits = {
  channels: { min: 240, max: 400 },
  members: { min: 180, max: 480 },
};

// Leave room to park a divider at its minimum without accidentally hiding it.
const collapseDistance = 24;

export function sidebarDragWidth(panel: keyof typeof limits, startWidth: number, deltaX: number) {
  const { min } = limits[panel];
  const requested = startWidth + (panel === "channels" ? deltaX : -deltaX);
  return requested <= min - collapseDistance ? 0 : Math.max(min, requested);
}

interface Preferences {
  channelSidebarWidth: number;
  membersSidebarWidth: number;
  channelSidebarCollapsed: boolean;
  membersSidebarCollapsed: boolean;
}

function preferred(value: number, range: { min: number; max: number }) {
  return Math.min(range.max, Math.max(range.min, Number.isFinite(value) ? value : 256));
}

// The available width can change without changing either saved preference.
// Members move into a drawer first, then the whole navigation column.
export function workspaceLayout(width: number, prefs: Preferences) {
  const budget = width - conversationWidth - railWidth;
  const navigationDrawer = budget < limits.channels.min;
  const channelsMax = Math.min(limits.channels.max, budget);
  const channelsWidth =
    navigationDrawer || prefs.channelSidebarCollapsed
      ? 0
      : Math.min(channelsMax, preferred(prefs.channelSidebarWidth, limits.channels));
  const membersMax = Math.min(limits.members.max, budget - channelsWidth);
  const preferredMembers = preferred(prefs.membersSidebarWidth, limits.members);
  const membersDrawer = navigationDrawer || preferredMembers > membersMax;
  const membersWidth = membersDrawer || prefs.membersSidebarCollapsed ? 0 : preferredMembers;
  return { navigationDrawer, channelsWidth, channelsMax, membersDrawer, membersWidth, membersMax };
}
