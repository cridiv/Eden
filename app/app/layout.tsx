import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import localFont from "next/font/local";
import "./globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

const eleko = localFont({
  src: "../public/font/Eleko[wght].ttf",
  variable: "--font-eleko",
  weight: "300 800",
  display: "swap",
});

export const metadata: Metadata = {
  title: "Eden — Pull requests for running machines",
  description:
    "Fork a running machine, let agents or people work in each fork, then merge the code, database rows, packages and services — and verify the result with tests.",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} ${eleko.variable} h-full antialiased`}
    >
      <body suppressHydrationWarning className="min-h-full flex flex-col">
        {children}
      </body>
    </html>
  );
}
