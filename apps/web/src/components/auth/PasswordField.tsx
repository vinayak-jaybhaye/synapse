"use client";

import { useState } from "react";
import { Eye, EyeOff } from "lucide-react";
import { IconButton } from "../ui/Button";

export default function PasswordField({
  id,
  value,
  onChange,
  disabled,
  autoComplete,
}: {
  id: string;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  autoComplete: "current-password" | "new-password";
}) {
  const [visible, setVisible] = useState(false);
  return (
    <div className="space-y-2">
      <label className="ui-label" htmlFor={id}>
        Password
      </label>
      <div className="relative">
        <input
          id={id}
          required
          className="ui-input min-h-11 pr-12"
          type={visible ? "text" : "password"}
          value={value}
          onChange={(event) => onChange(event.target.value)}
          disabled={disabled}
          autoComplete={autoComplete}
        />
        <IconButton
          label={visible ? "Hide password" : "Show password"}
          onClick={() => setVisible(!visible)}
          className="absolute right-1 top-1/2 -translate-y-1/2"
        >
          {visible ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </IconButton>
      </div>
    </div>
  );
}
