import type { ButtonHTMLAttributes, ComponentPropsWithRef } from "react";
import { cn } from "../../lib/utils";

type Variant = "primary" | "secondary" | "ghost" | "danger";
interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant;
  compact?: boolean;
}

export function Button({
  variant = "secondary",
  compact,
  className,
  type = "button",
  ...props
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        "ui-button",
        {
          primary: "ui-button-primary",
          secondary: "ui-button-secondary",
          ghost: "ui-button-ghost",
          danger: "ui-button-danger",
        }[variant],
        compact && "ui-button-compact",
        className,
      )}
      {...props}
    />
  );
}

interface IconButtonProps extends ComponentPropsWithRef<"button"> {
  label: string;
}

export function IconButton({ label, type = "button", className, ...props }: IconButtonProps) {
  return (
    <button
      type={type}
      title={label}
      aria-label={label}
      className={cn("ui-icon-button", className)}
      {...props}
    />
  );
}
