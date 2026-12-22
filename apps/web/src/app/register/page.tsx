"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Loader2, ArrowRight } from "lucide-react";
import AuthLayout from "../../components/auth/AuthLayout";
import PasswordField from "../../components/auth/PasswordField";
import { Button } from "../../components/ui/Button";
import Notice from "../../components/ui/Notice";
import { useAuthStore } from "../../store/auth-store";

/* Password Strength */

function evaluateStrength(pw: string) {
  if (!pw) return { score: 0, label: "", color: "" };
  let s = 0;
  if (pw.length >= 8) s++;
  if (/[A-Z]/.test(pw) && /[a-z]/.test(pw)) s++;
  if (/\d/.test(pw) || /[^A-Za-z0-9]/.test(pw)) s++;
  if (s <= 1) return { score: 1, label: "Weak", color: "bg-destructive" };
  if (s === 2) return { score: 2, label: "Fair", color: "bg-warning" };
  return { score: 3, label: "Strong", color: "bg-success" };
}

/* Component */

export default function RegisterPage() {
  const router = useRouter();
  const { register, isAuthenticated, isLoading, error, clearError } = useAuthStore();

  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  const strength = useMemo(() => evaluateStrength(password), [password]);

  useEffect(() => {
    clearError();
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setLocalError(null);
  }, [clearError]);
  useEffect(() => {
    if (isAuthenticated) router.push("/");
  }, [isAuthenticated, router]);

  const validate = useCallback((): string | null => {
    if (username.length < 3) return "Username must be at least 3 characters.";
    if (username.length > 32) return "Username must be at most 32 characters.";
    if (!email.includes("@") || !email.includes(".")) return "Please enter a valid email address.";
    if (password.length < 8) return "Password must be at least 8 characters.";
    return null;
  }, [username, email, password]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setLocalError(null);
    clearError();
    const err = validate();
    if (err) {
      setLocalError(err);
      return;
    }
    try {
      await register(username, email, password);
      router.push("/");
    } catch {
      /* store handles */
    }
  };

  const displayError = localError || error;

  return (
    <AuthLayout
      title="Create your account"
      description="Join Synapse and bring your people together."
      footer={
        <>
          Already have an account?{" "}
          <Link
            id="link-to-login"
            href="/login"
            className="font-semibold text-accent-text hover:underline"
          >
            Sign in
          </Link>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5" noValidate>
        {displayError && <Notice tone="error">{displayError}</Notice>}
        <label className="block space-y-2">
          <span className="ui-label">Username</span>
          <input
            id="register-username"
            type="text"
            autoComplete="username"
            required
            autoFocus
            disabled={isLoading}
            value={username}
            onChange={(event) => setUsername(event.target.value)}
            maxLength={32}
            placeholder="Choose a username"
            className="ui-input min-h-11"
          />
          <span className="block text-xs text-text-muted">3–32 characters</span>
        </label>
        <label className="block space-y-2">
          <span className="ui-label">Email address</span>
          <input
            id="register-email"
            type="email"
            autoComplete="email"
            required
            disabled={isLoading}
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="you@example.com"
            className="ui-input min-h-11"
          />
        </label>
        <div className="space-y-2">
          <PasswordField
            id="register-password"
            value={password}
            onChange={setPassword}
            disabled={isLoading}
            autoComplete="new-password"
          />
          <div className="flex items-center gap-2" aria-hidden="true">
            {[1, 2, 3].map((level) => (
              <span
                key={level}
                className={`h-1 flex-1 rounded-full ${level <= strength.score ? strength.color : "bg-border-custom"}`}
              />
            ))}
          </div>
          <p className="text-xs text-text-muted">
            At least 8 characters{strength.label && ` · ${strength.label}`}
          </p>
        </div>
        <Button
          id="register-submit"
          type="submit"
          variant="primary"
          className="w-full min-h-11"
          disabled={isLoading}
        >
          {isLoading ? (
            <>
              <Loader2 className="size-4 animate-spin" /> Creating account…
            </>
          ) : (
            <>
              Create account <ArrowRight className="size-4" />
            </>
          )}
        </Button>
      </form>
    </AuthLayout>
  );
}
