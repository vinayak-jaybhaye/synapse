package permissions

import "testing"

func TestPermissionBitValues(t *testing.T) {
	expected := []struct {
		name string
		bit  uint
	}{
		{"CREATE_INSTANT_INVITE", 0}, {"KICK_MEMBERS", 1}, {"BAN_MEMBERS", 2},
		{"ADMINISTRATOR", 3}, {"MANAGE_CHANNELS", 4}, {"MANAGE_GUILD", 5},
		{"ADD_REACTIONS", 6}, {"VIEW_AUDIT_LOG", 7}, {"VIEW_CHANNEL", 10},
		{"SEND_MESSAGES", 11}, {"MANAGE_MESSAGES", 13}, {"EMBED_LINKS", 14},
		{"ATTACH_FILES", 15}, {"READ_MESSAGE_HISTORY", 16}, {"MENTION_EVERYONE", 17},
		{"CONNECT", 20}, {"SPEAK", 21}, {"MUTE_MEMBERS", 22}, {"DEAFEN_MEMBERS", 23},
		{"MOVE_MEMBERS", 24}, {"CHANGE_NICKNAME", 26}, {"MANAGE_NICKNAMES", 27},
		{"MANAGE_ROLES", 28},
	}
	if len(allPermissions) != len(expected) {
		t.Fatalf("got %d permission flags, want %d", len(allPermissions), len(expected))
	}
	for i, flag := range expected {
		if got := allPermissions[i]; got != Permission(1)<<flag.bit || PermissionName(got) != flag.name {
			t.Errorf("permission %d = %d (%s), want %s at bit %d", i, got, PermissionName(got), flag.name, flag.bit)
		}
	}
	if DefaultGuildPermissions != 104188993 {
		t.Fatal("default guild permissions changed")
	}
}

func TestHasPermission_CombinedMask(t *testing.T) {
	required := VIEW_CHANNEL | SEND_MESSAGES
	if HasPermission(VIEW_CHANNEL, required) {
		t.Fatal("one bit must not satisfy a two-bit permission requirement")
	}
	if !HasPermission(required, required) || !HasPermission(ADMINISTRATOR, required) {
		t.Fatal("expected all bits and administrator to satisfy the combined requirement")
	}
	if !HasAnyPermission(VIEW_CHANNEL, VIEW_CHANNEL, SEND_MESSAGES) || HasAllPermissions(VIEW_CHANNEL, VIEW_CHANNEL, SEND_MESSAGES) {
		t.Fatal("incorrect any/all permission semantics")
	}
}

func TestResolveGuildPermissions(t *testing.T) {
	roles := []Role{
		{ID: 1, IsDefault: true, Permissions: VIEW_CHANNEL},
		{ID: 2, Permissions: SEND_MESSAGES},
	}
	if got := ResolveGuildPermissions(roles, false); got != VIEW_CHANNEL|SEND_MESSAGES {
		t.Fatalf("role aggregation = %d", got)
	}
	owner := ResolveGuildPermissions(nil, true)
	admin := ResolveGuildPermissions([]Role{{Permissions: ADMINISTRATOR}}, false)
	for _, flag := range allPermissions {
		if owner&flag == 0 || admin&flag == 0 {
			t.Errorf("owner and administrator should contain explicit permission %s", PermissionName(flag))
		}
	}
}

func TestResolveChannelPermissions_Precedence(t *testing.T) {
	roles := []Role{
		{ID: 1, IsDefault: true, Permissions: VIEW_CHANNEL | SEND_MESSAGES},
		{ID: 2, Permissions: CONNECT},
		{ID: 3},
	}
	base := ResolveGuildPermissions(roles, false)
	overrides := IndexChannelOverrides([]ChannelRolePermission{
		{RoleID: 1, AllowPermissions: ADD_REACTIONS, DenyPermissions: VIEW_CHANNEL | SEND_MESSAGES},
		{RoleID: 2, AllowPermissions: VIEW_CHANNEL, DenyPermissions: CONNECT},
		{RoleID: 3, AllowPermissions: CONNECT, DenyPermissions: VIEW_CHANNEL},
		{RoleID: 4, AllowPermissions: SEND_MESSAGES | ADMINISTRATOR}, // unassigned role
	})
	want := VIEW_CHANNEL | ADD_REACTIONS | CONNECT
	if got := ResolveChannelPermissions(base, roles, overrides); got != want {
		t.Fatalf("effective permissions = %d, want %d", got, want)
	}
	if got := ApplyRoleOverrides(base, ADD_REACTIONS, VIEW_CHANNEL|SEND_MESSAGES, VIEW_CHANNEL|CONNECT, CONNECT|VIEW_CHANNEL); got != want {
		t.Fatalf("pre-aggregated gateway permissions = %d, want %d", got, want)
	}
}

func TestApplyRoleOverrides_AdministratorIsGuildOnly(t *testing.T) {
	base := VIEW_CHANNEL
	got := ApplyRoleOverrides(base, ADMINISTRATOR, 0, 0, VIEW_CHANNEL)
	if got != 0 {
		t.Fatalf("channel override must not grant administrator or bypass a role deny, got %d", got)
	}
	admin := ResolveGuildPermissions([]Role{{Permissions: ADMINISTRATOR}}, false)
	if got := ApplyRoleOverrides(admin, 0, VIEW_CHANNEL, 0, SEND_MESSAGES); got != admin {
		t.Fatal("administrator must bypass all channel overrides")
	}
}
