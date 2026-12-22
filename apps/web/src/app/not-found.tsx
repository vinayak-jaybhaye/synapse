import Link from "next/link";
import { ArrowLeft, MapPinOff } from "lucide-react";
import EmptyState from "../components/ui/EmptyState";

export default function NotFound() {
  return (
    <main className="flex min-h-dvh items-center justify-center bg-bg-primary p-6">
      <EmptyState
        icon={MapPinOff}
        title="Page not found"
        description="The page you’re looking for may have moved or no longer exists."
      >
        <Link href="/" className="ui-button ui-button-primary">
          <ArrowLeft className="size-4" /> Back to Synapse
        </Link>
      </EmptyState>
    </main>
  );
}
