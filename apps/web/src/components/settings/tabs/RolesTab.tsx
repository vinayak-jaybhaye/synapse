"use client";

import ConfirmActionDialog, { type ConfirmAction } from "../../ui/ConfirmActionDialog";
import React, { useState, useEffect, useCallback } from "react";
import { useGuildStore } from "../../../store/guild-store";
import { useRoles } from "../../../services/query/useRoles";
import { ALL_PERMISSIONS, togglePermission as togglePermBit } from "../../../lib/permissions";
import { useSettingsGuard } from "../SettingsGuard";
import UnsavedChangesBar from "../UnsavedChangesBar";

import { Role } from "../../../types";
import { Plus, Trash2 } from "lucide-react";

const PRESET_COLORS = [
  { value: 0, label: "Default", hex: "#94a3b8" },
  { value: 3066993, label: "Green", hex: "#2ecc71" },
  { value: 3447003, label: "Blue", hex: "#3498db" },
  { value: 10181046, label: "Purple", hex: "#9b59b6" },
  { value: 15277667, label: "Pink", hex: "#e91e63" },
  { value: 15844367, label: "Yellow", hex: "#f1c40f" },
  { value: 15105570, label: "Orange", hex: "#e67e22" },
  { value: 15158332, label: "Red", hex: "#e74c3c" },
  { value: 1752220, label: "Teal", hex: "#1abc9c" },
];

export default function RolesTab() {
  const { activeGuildId } = useGuildStore();
  const { roles, createRole, updateRole, deleteRole } = useRoles(activeGuildId || undefined);

  const { request } = useSettingsGuard();
  const [selectedRole, setSelectedRole] = useState<Role | null>(null);
  const selectedRoleId = selectedRole?.id;
  const [editRoleName, setEditRoleName] = useState("");
  const [editRoleColor, setEditRoleColor] = useState(0);
  const [editRoleHoisted, setEditRoleHoisted] = useState(false);
  const [editRolePerms, setEditRolePerms] = useState<bigint>(0n);

  const dirty =
    !!selectedRole &&
    (selectedRole.name !== editRoleName ||
      (selectedRole.color || 0) !== editRoleColor ||
      !!selectedRole.is_hoisted !== editRoleHoisted ||
      BigInt(selectedRole.permissions) !== editRolePerms);

  const selectRoleForEditing = useCallback((role: Role) => {
    setSelectedRole(role);
    setEditRoleName(role.name);
    setEditRoleColor(role.color || 0);
    setEditRoleHoisted(!!role.is_hoisted);
    setEditRolePerms(BigInt(role.permissions));
  }, []);

  // Set default role selection
  useEffect(() => {
    if (roles.length > 0 && !selectedRoleId) {
      const defaultRole = roles.find((r) => r.is_default);
      // eslint-disable-next-line react-hooks/set-state-in-effect
      if (defaultRole) selectRoleForEditing(defaultRole);
    }
  }, [roles, selectedRoleId, selectRoleForEditing]);

  const handleCreateRole = async () => {
    if (!activeGuildId) return;
    const newRole = await createRole({
      name: "New Role",
      permissions: "0",
      color: 0,
      is_hoisted: false,
    });
    selectRoleForEditing(newRole);
  };

  const handleSaveRole = async () => {
    if (!activeGuildId || !selectedRoleId) throw new Error("Role unavailable.");
    const updated = await updateRole({
      roleId: selectedRoleId,
      updates: {
        name: editRoleName,
        color: editRoleColor,
        is_hoisted: editRoleHoisted,
        permissions: editRolePerms.toString(),
      },
    });
    selectRoleForEditing(updated);
  };

  const [confirmAction, setConfirmAction] = React.useState<ConfirmAction | null>(null);
  const handleDeleteRole = (roleId: string) => {
    if (!activeGuildId) return;
    const role = roles.find((item) => item.id === roleId);
    setConfirmAction({
      title: `Delete ${role?.name || "role"}?`,
      description:
        dirty && selectedRoleId === roleId
          ? "This will delete the role, its permissions and your unsaved edits."
          : "This will remove the role and its assigned permissions.",
      confirmLabel: "Delete role",
      run: async () => {
        await deleteRole(roleId);
        if (selectedRoleId === roleId) setSelectedRole(null);
      },
    });
  };

  const togglePermission = (bit: bigint) => {
    setEditRolePerms((prev) => togglePermBit(prev, bit));
  };

  return (
    <div className="flex-1 flex flex-col gap-4 min-h-0">
      <div className="flex items-center justify-between shrink-0 border-b border-border-custom pb-5">
        <div>
          <h3 className="ui-heading">Roles</h3>
          <p className="text-xs text-text-muted mt-1.5">Manage server permissions.</p>
        </div>
        <button
          onClick={() => request(handleCreateRole)}
          className="ui-button ui-button-primary ui-button-compact"
        >
          <Plus className="h-3.5 w-3.5" />
          <span>Create Role</span>
        </button>
      </div>

      <div className="flex-1 flex flex-col md:flex-row gap-4 min-h-0">
        {/* Roles Side list Panel */}
        <div className="w-full md:w-44 rounded-xl border border-border-custom bg-bg-secondary p-2 overflow-x-auto md:overflow-y-auto no-scrollbar flex flex-row md:flex-col gap-1 shrink-0">
          {[...roles]
            .sort((a, b) => b.position - a.position)
            .map((r) => (
              <div
                key={r.id}
                className={`flex min-w-0 items-center rounded-lg ${selectedRoleId === r.id ? "bg-surface-selected" : ""}`}
              >
                <button
                  type="button"
                  onClick={() => r.id !== selectedRoleId && request(() => selectRoleForEditing(r))}
                  aria-current={selectedRoleId === r.id ? "page" : undefined}
                  className="ui-nav-row min-w-0 flex-1 text-left"
                >
                  <span className="truncate">{r.name}</span>
                </button>
                {!r.is_default && (
                  <button
                    type="button"
                    className="ui-icon-button size-8 text-destructive hover:text-destructive"
                    title={`Delete ${r.name}`}
                    aria-label={`Delete ${r.name}`}
                    onClick={() => handleDeleteRole(r.id)}
                  >
                    <Trash2 className="size-4" />
                  </button>
                )}
              </div>
            ))}
        </div>

        {/* Role configuration editing details */}
        {selectedRoleId ? (
          <div className="flex-1 ui-card p-4 overflow-y-auto space-y-3.5">
            {/* Role name */}
            <div className="flex flex-col gap-1">
              <label className="text-xs font-medium text-text-primary">Role Name</label>
              <input
                type="text"
                value={editRoleName}
                onChange={(e) => setEditRoleName(e.target.value)}
                className="ui-input"
              />
            </div>

            {/* Role Color Picker */}
            <div className="flex flex-col gap-1">
              <label className="text-xs font-medium text-text-primary">Role Color</label>
              <div className="flex flex-wrap gap-1.5">
                {PRESET_COLORS.map((c) => (
                  <button
                    key={c.value}
                    type="button"
                    onClick={() => setEditRoleColor(c.value)}
                    style={{ backgroundColor: c.hex }}
                    className={`size-7 rounded-md border cursor-pointer relative transition-transform ${
                      editRoleColor === c.value
                        ? "border-text-primary ring-1 ring-accent-border scale-105"
                        : "border-border-custom/50 hover:scale-105"
                    }`}
                    title={c.label}
                    aria-label={c.label}
                    aria-pressed={editRoleColor === c.value}
                  />
                ))}
              </div>
            </div>

            {/* Role Settings Checkboxes */}
            <div className="flex flex-col gap-1.5 pt-2">
              <label className="text-xs font-medium text-text-primary">Display Settings</label>
              <div className="rounded-lg border border-border-custom bg-bg-primary overflow-hidden">
                <div className="flex items-center justify-between p-2.5 gap-4">
                  <div className="flex flex-col gap-0.5 min-w-0">
                    <span className="text-sm font-medium text-text-primary">
                      Display role members separately from online members
                    </span>
                  </div>
                  <input
                    type="checkbox"
                    aria-label="Display role members separately"
                    checked={editRoleHoisted}
                    onChange={(e) => setEditRoleHoisted(e.target.checked)}
                    className="size-4 rounded border-border-custom shrink-0 cursor-pointer"
                  />
                </div>
              </div>
            </div>

            {/* Role Permissions Checkboxes */}
            <div className="flex flex-col gap-1.5">
              <label className="text-xs font-medium text-text-primary">Role Permissions</label>
              <div className="rounded-lg border border-border-custom divide-y divide-border-custom bg-bg-primary overflow-hidden">
                {ALL_PERMISSIONS.map((p) => {
                  const isEnabled = (editRolePerms & p.bit) === p.bit;
                  return (
                    <div key={p.name} className="flex items-center justify-between px-3 py-3 gap-4">
                      <div className="flex flex-col gap-0.5 min-w-0">
                        <span className="text-sm font-medium text-text-primary">{p.name}</span>
                        <span className="text-xs text-text-muted leading-relaxed">{p.desc}</span>
                      </div>
                      <input
                        type="checkbox"
                        aria-label={p.name}
                        checked={isEnabled}
                        onChange={() => togglePermission(p.bit)}
                        className="size-4 rounded border-border-custom shrink-0 cursor-pointer"
                      />
                    </div>
                  );
                })}
              </div>
            </div>
          </div>
        ) : (
          <div className="flex-1 flex items-center justify-center text-text-muted border border-border-custom rounded text-xs italic">
            Select or create a role to edit
          </div>
        )}
      </div>
      <UnsavedChangesBar
        show={dirty}
        onSave={handleSaveRole}
        onDiscard={() => selectedRole && selectRoleForEditing(selectedRole)}
      />
      {confirmAction && (
        <ConfirmActionDialog action={confirmAction} onClose={() => setConfirmAction(null)} />
      )}
    </div>
  );
}
