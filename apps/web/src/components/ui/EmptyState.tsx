import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";
import { cn } from "../../lib/utils";

export default function EmptyState({
  icon: Icon,
  title,
  description,
  children,
  className,
}: {
  icon: LucideIcon;
  title: string;
  description?: string;
  children?: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn("flex flex-col items-center justify-center text-center px-5 py-10", className)}
    >
      <div className="mb-4 flex size-14 items-center justify-center rounded-2xl border border-accent-border/20 bg-surface-selected text-accent-text">
        <Icon className="size-6" />
      </div>
      <h2 className="text-lg font-semibold tracking-tight text-text-primary">{title}</h2>
      {description && (
        <p className="mt-2 max-w-sm text-sm leading-relaxed text-text-muted">{description}</p>
      )}
      {children && <div className="mt-5 flex flex-wrap justify-center gap-2">{children}</div>}
    </div>
  );
}
