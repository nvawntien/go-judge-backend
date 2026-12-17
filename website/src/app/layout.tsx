import type { Metadata, Viewport } from 'next';
import localFont from 'next/font/local';
import './globals.css';
import { AuthProvider } from '@/components/AuthProvider';
import { ThemeProvider } from '@/components/ThemeProvider';
import { ToastProvider } from '@/components/ToastProvider';

// Unmodified variable fonts from google/fonts@214da10a99e5a6d390cb7465c4bd217f4d3f41ce.
// Both include Vietnamese glyphs. License notices ship in public/fonts.
const plexSans = localFont({
  src: './fonts/ibmplexsans.ttf',
  weight: '400 700',
  variable: '--font-sans',
  display: 'swap',
});

const jetbrainsMono = localFont({
  src: './fonts/jetbrainsmono.ttf',
  weight: '100 800',
  variable: '--font-mono',
  display: 'swap',
  adjustFontFallback: false,
});

export const metadata: Metadata = {
  title: 'AstraCode',
  description: 'Practice algorithms, master system design, compete in rated contests, and track your engineering growth.',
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
      <body className={`${plexSans.variable} ${jetbrainsMono.variable}`} suppressHydrationWarning>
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
