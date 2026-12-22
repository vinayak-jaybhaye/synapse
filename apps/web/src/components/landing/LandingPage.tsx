import Link from "next/link";
import Image from "next/image";
import { ArrowRight, Headphones, MessageCircle, ShieldCheck } from "lucide-react";
import ProductPreview from "./ProductPreview";

const features = [
  {
    Icon: MessageCircle,
    title: "Keep conversations flowing",
    description: "Organize discussions into text channels, share files, and send direct messages.",
  },
  {
    Icon: Headphones,
    title: "Talk in real time",
    description: "Join voice channels, turn on video, or share your screen with your community.",
  },
  {
    Icon: ShieldCheck,
    title: "Make the space your own",
    description:
      "Manage access with roles and channel permissions, and invite the people you want.",
  },
];

export default function LandingPage() {
  return (
    <div className="min-h-dvh bg-bg-primary text-text-primary">
      <header className="border-b border-border-custom bg-bg-secondary">
        <nav
          className="mx-auto flex min-h-16 sm:min-h-18 max-w-7xl items-center justify-between gap-4 px-4 sm:px-8"
          aria-label="Main navigation"
        >
          <Link href="/" className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
            <Image src="/synapse-logo.svg" alt="" width={34} height={34} />
            Synapse
          </Link>
          <div className="flex items-center gap-2">
            <Link href="/login" className="ui-button ui-button-ghost">
              Sign in
            </Link>
            <Link href="/register" className="ui-button ui-button-primary hidden sm:inline-flex">
              Create account <ArrowRight className="size-4" />
            </Link>
          </div>
        </nav>
      </header>
      <main>
        <section className="mx-auto grid max-w-7xl items-center gap-8 sm:gap-10 px-4 py-10 sm:px-8 sm:py-20 lg:grid-cols-[0.88fr_1.12fr] lg:gap-14 lg:py-24">
          <div>
            <h1 className="max-w-[630px] text-[clamp(2.75rem,5.2vw,5rem)] font-semibold leading-[1.06] tracking-[-0.055em]">
              A place for your <span className="text-accent-text">people.</span>
            </h1>
            <p className="mt-6 max-w-lg text-lg leading-relaxed text-text-secondary">
              Bring your communities together with real-time messages, voice conversations, and
              spaces built around what you share.
            </p>
            <div className="mt-8 flex flex-wrap items-center gap-3">
              <Link
                id="hero-register-btn"
                href="/register"
                className="ui-button ui-button-primary px-6 min-h-12"
              >
                Create an account <ArrowRight className="size-4" />
              </Link>
              <Link
                id="hero-open-app-btn"
                href="/login"
                className="ui-button ui-button-secondary px-6 min-h-12"
              >
                Open Synapse
              </Link>
            </div>
          </div>
          <ProductPreview />
        </section>
        <section className="border-y border-border-custom bg-bg-secondary">
          <div className="mx-auto max-w-7xl px-4 py-10 sm:px-8 sm:py-16">
            <h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">
              Everything for your community
            </h2>
            <div className="mt-8 grid gap-3 md:grid-cols-3">
              {features.map(({ Icon, title, description }) => (
                <article key={title} className="ui-card p-4 sm:p-6">
                  <span className="inline-flex size-11 items-center justify-center rounded-xl bg-surface-selected text-accent-text">
                    <Icon className="size-5" />
                  </span>
                  <h3 className="mt-5 text-base font-semibold">{title}</h3>
                  <p className="mt-2 text-sm leading-relaxed text-text-muted">{description}</p>
                </article>
              ))}
            </div>
          </div>
        </section>
        <section className="mx-auto flex max-w-7xl flex-col items-start justify-between gap-6 px-4 py-10 sm:flex-row sm:items-center sm:px-8 sm:py-14">
          <div>
            <h2 className="text-2xl font-semibold tracking-tight">Start your community</h2>
            <p className="mt-2 text-sm text-text-muted">Create a server and invite your people.</p>
          </div>
          <Link href="/register" className="ui-button ui-button-primary min-h-11">
            Get started <ArrowRight className="size-4" />
          </Link>
        </section>
      </main>
      <footer className="border-t border-border-custom bg-bg-secondary">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center justify-between gap-3 px-4 py-6 text-sm text-text-muted sm:px-8">
          <span className="flex items-center gap-2">
            <Image src="/synapse-logo.svg" alt="" width={22} height={22} />
            Synapse
          </span>
          <span>© {new Date().getFullYear()} Synapse</span>
        </div>
      </footer>
    </div>
  );
}
