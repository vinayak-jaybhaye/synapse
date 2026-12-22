import type { ReactNode } from "react";
import Link from "next/link";
import Image from "next/image";
import { ArrowLeft } from "lucide-react";
import ProductPreview from "../landing/ProductPreview";

export default function AuthLayout({
  title,
  description,
  children,
  footer,
}: {
  title: string;
  description: string;
  children: ReactNode;
  footer: ReactNode;
}) {
  return (
    <main className="grid min-h-dvh bg-bg-primary text-text-primary lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <section className="flex flex-col px-4 py-4 sm:px-10 sm:py-6 lg:px-14">
        <header className="flex items-center justify-between gap-3">
          <Link href="/" className="flex items-center gap-2.5 text-lg font-semibold tracking-tight">
            <Image src="/synapse-logo.svg" alt="" width={34} height={34} />
            Synapse
          </Link>
          <Link
            href="/"
            className="flex items-center gap-1.5 text-sm text-text-muted hover:text-text-primary"
          >
            <ArrowLeft className="size-4" /> Home
          </Link>
        </header>
        <div className="mx-auto my-auto w-full max-w-[400px] py-6 sm:py-10">
          <h1 className="text-3xl font-semibold tracking-[-0.035em]">{title}</h1>
          <p className="mt-2 text-sm leading-relaxed text-text-muted">{description}</p>
          <div className="mt-6">{children}</div>
          <div className="mt-6 border-t border-border-custom pt-5 text-center text-sm text-text-muted">
            {footer}
          </div>
        </div>
      </section>
      <aside className="hidden min-w-0 flex-col justify-center gap-8 border-l border-border-custom bg-bg-secondary p-10 lg:flex xl:p-16">
        <div className="max-w-xl">
          <h2 className="text-3xl font-semibold leading-tight tracking-tight xl:text-4xl">
            Good conversations start here.
          </h2>
          <p className="mt-3 max-w-lg text-sm leading-relaxed text-text-muted">
            Your messages, voice channels and favorite communities in one place.
          </p>
        </div>
        <ProductPreview compact />
      </aside>
    </main>
  );
}
