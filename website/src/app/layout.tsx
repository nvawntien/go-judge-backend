import type { Metadata, Viewport } from 'next';
import { Inter, JetBrains_Mono } from 'next/font/google';
import './globals.css';
import { AuthProvider } from '@/components/AuthProvider';
import { ThemeProvider } from '@/components/ThemeProvider';
import { ToastProvider } from '@/components/ToastProvider';

// Inter covers Latin, Latin Extended and Vietnamese (diacritics render without fallback).
const inter = Inter({
  subsets: ['latin', 'latin-ext', 'vietnamese'],
  variable: '--font-sans',
  display: 'swap',
});

const jetbrainsMono = JetBrains_Mono({
  subsets: ['latin', 'latin-ext', 'vietnamese'],
  variable: '--font-mono',
  display: 'swap',
});

export const metadata: Metadata = {
  title: 'AstraCode',
  description: 'Practice algorithms, review judge verdicts, and track your progress.',
};

export const viewport: Viewport = {
  width: 'device-width',
  initialScale: 1,
};

// Applies the saved theme before first paint so a returning visitor never sees a flash.
// "system" (or no saved value) leaves the attribute off and lets prefers-color-scheme decide.
const THEME_BOOT = `try{var t=localStorage.getItem('astra-theme');if(t==='light'||t==='dark'){document.body.setAttribute('data-theme',t)}}catch(e){}`;

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className={`${inter.variable} ${jetbrainsMono.variable}`} suppressHydrationWarning>
        <script dangerouslySetInnerHTML={{ __html: THEME_BOOT }} />
        <ThemeProvider>
          <ToastProvider>
            <AuthProvider>{children}</AuthProvider>
          </ToastProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
