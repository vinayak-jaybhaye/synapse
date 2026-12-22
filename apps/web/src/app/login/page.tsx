"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Loader2, ArrowRight } from "lucide-react";
import AuthLayout from "../../components/auth/AuthLayout";
import PasswordField from "../../components/auth/PasswordField";
import { Button } from "../../components/ui/Button";
import Notice from "../../components/ui/Notice";
import { useAuthStore } from "../../store/auth-store";

/* Component */

export default function LoginPage() {
  const router = useRouter();
  const { login, isAuthenticated, isLoading, error, clearError } = useAuthStore();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [localError, setLocalError] = useState<string | null>(null);

  useEffect(() => {
    clearError();
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setLocalError(null);
  }, [clearError]);
  useEffect(() => {
    if (isAuthenticated) router.push("/");
  }, [isAuthenticated, router]);

  const validate = useCallback((): string | null => {
    if (!email.includes("@") || !email.includes(".")) return "Please enter a valid email address.";
    if (!password) return "Password is required.";
    return null;
  }, [email, password]);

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
      await login(email, password);
      router.push("/");
    } catch {
      /* store handles */
    }
  };

  const displayError = localError || error;

  return (
    <AuthLayout
      title="Welcome back"
      description="Sign in to your Synapse account."
      footer={
        <>
          New to Synapse?{" "}
          <Link
            id="link-to-register"
            href="/register"
            className="font-semibold text-accent-text hover:underline"
          >
            Create an account
          </Link>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5" noValidate>
        {displayError && <Notice tone="error">{displayError}</Notice>}
        <label className="block space-y-2">
          <span className="ui-label">Email address</span>
          <input
            id="login-email"
            type="email"
            autoComplete="email"
            required
            autoFocus
            disabled={isLoading}
            value={email}
            onChange={(event) => setEmail(event.target.value)}
            placeholder="you@example.com"
            className="ui-input min-h-11"
          />
        </label>
        <PasswordField
          id="login-password"
          value={password}
          onChange={setPassword}
          disabled={isLoading}
          autoComplete="current-password"
        />
        <Button
          id="login-submit"
          type="submit"
          variant="primary"
          className="w-full min-h-11"
          disabled={isLoading}
        >
          {isLoading ? (
            <>
              <Loader2 className="size-4 animate-spin" /> Signing in…
            </>
          ) : (
            <>
              Sign in <ArrowRight className="size-4" />
            </>
          )}
        </Button>
      </form>
    </AuthLayout>
  );
}
