import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Family Atlas",
  description: "Erman family genealogy atlas",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="en"><body>{children}</body></html>;
}