import { appearanceScript } from "../lib/appearance-settings";
import type { Metadata, Viewport } from "next";
import { Geist, Geist_Mono, Inter } from "next/font/google";
import "./globals.css";
import AuthInitializer from "../components/AuthInitializer";
import Providers from "../components/shared/Providers";
import ErrorBoundary from "../components/shared/ErrorBoundary";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
  display: "swap",
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
  display: "swap",
});

const inter = Inter({
  variable: "--font-inter",
  subsets: ["latin"],
  display: "swap",
});

export const metadata: Metadata = {
  title: "Synapse — Real-Time Collaboration",
  description: "Real-time messaging, voice, and video for communities.",
  keywords: ["chat", "real-time", "voice", "collaboration", "open-source", "team communication"],
  authors: [{ name: "Synapse" }],
  openGraph: {
    title: "Synapse — Real-Time Collaboration",
    description: "Real-time messaging, voice, and video for communities.",
    type: "website",
    siteName: "Synapse",
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  interactiveWidget: "resizes-content",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} ${inter.variable} h-full`}
      suppressHydrationWarning
    >
      <body className="min-h-full flex flex-col bg-bg-primary text-text-primary antialiased">
        <script dangerouslySetInnerHTML={{ __html: appearanceScript }} />
        <AuthInitializer />
        <Providers>
          <ErrorBoundary>{children}</ErrorBoundary>
        </Providers>
      </body>
    </html>
  );
}
