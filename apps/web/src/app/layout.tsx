import type { Metadata } from "next";
import { Inter, JetBrains_Mono, Space_Grotesk } from "next/font/google";
import "./globals.css";
import { AppHeader } from "@/components/app-header";
import { Providers } from "./providers";

// Variable names match the font stacks generated from design/tokens.json
// (--font-display, --font-sans, --font-mono read --nf-*).
const display = Space_Grotesk({ variable: "--nf-display", subsets: ["latin"] });
const sans = Inter({ variable: "--nf-sans", subsets: ["latin"] });
const mono = JetBrains_Mono({ variable: "--nf-mono", subsets: ["latin"] });

export const metadata: Metadata = {
  title: "Solosprint",
  description: "Agile tooling, for a team of one.",
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html
      lang="en"
      className={`${display.variable} ${sans.variable} ${mono.variable} h-full antialiased`}
    >
      <body className="min-h-full flex flex-col">
        <Providers>
          <AppHeader />
          {children}
        </Providers>
      </body>
    </html>
  );
}
