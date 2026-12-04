import type { Metadata, Viewport } from "next";
import "./globals.css";
import { LanguageProvider } from "../i18n/provider";
import { BottomNav } from "../components/BottomNav";
import { ServiceWorkerRegister } from "../components/ServiceWorkerRegister";

export const metadata: Metadata = {
  title: "体育电竞 · 赛事信息与虚拟积分模拟",
  description:
    "体育与电竞赛事信息展示、虚拟积分模拟。无真实授权数据源时只显示空状态，不伪造比分、赔率和赛事。",
  manifest: "/manifest.webmanifest",
  icons: {
    icon: "/icons/icon-192.png",
    apple: "/icons/apple-touch-icon.png",
  },
  appleWebApp: {
    capable: true,
    statusBarStyle: "black-translucent",
    title: "体育电竞",
  },
  formatDetection: { telephone: false },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  viewportFit: "cover",
  themeColor: "#05070D",
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="zh-CN">
      <body>
        <LanguageProvider>
          <ServiceWorkerRegister />
          <div className="mx-auto min-h-dvh max-w-2xl px-4 pb-24 pt-4 sm:max-w-3xl">
            {children}
          </div>
          <BottomNav />
        </LanguageProvider>
      </body>
    </html>
  );
}
