import type { Metadata } from "next";
import { Suspense, type CSSProperties, type ReactNode } from "react";

import { AuthModal } from "@/components/auth/AuthModal";
import { PlatformConfigurationProvider } from "@/components/configuration/PlatformConfigurationProvider";
import { getPublicPlatformConfiguration } from "@/lib/platform-configuration-api";
import { platformThemeVariables } from "@/lib/platform-configuration";

import "./globals.css";

export async function generateMetadata(): Promise<Metadata> {
  const configuration = await getPublicPlatformConfiguration();
  const favicon = configuration.brand.favicon || "/assets/brand/faucon-tech-favicon.png";
  const publicWebURL = process.env.LMS_PUBLIC_WEB_URL ?? "http://127.0.0.1:3000";
  return {
    metadataBase: new URL(publicWebURL),
    title: { default: configuration.brand.name, template: `%s | ${configuration.brand.name}` },
    description: "Plateforme LMS, carrière, recherche et innovation.",
    icons: { icon: favicon, shortcut: favicon, apple: favicon },
    robots: process.env.LMS_ALLOW_INDEXING === "true" ? { index: true, follow: true } : { index: false, follow: false },
  };
}

export default async function RootLayout({ children }: Readonly<{ children: ReactNode }>) {
  const configuration = await getPublicPlatformConfiguration();
  const locale = configuration.brand.default_locale || "fr";
  const direction = configuration.brand.rtl_locales.includes(locale) ? "rtl" : "ltr";
  const dark = configuration.theme.default_color_mode === "dark";
  return (
    <html className="public-discovery-shell-document" dir={direction} lang={locale}>
      <head>
        <link rel="stylesheet" href="/assets/default/vendors/simplebar/simplebar.css" />
        <link rel="stylesheet" href="/assets/design_1/css/app.min.css" />
        <link rel="stylesheet" href="/assets/design_1/css/parts/theme/headers/header_1.min.css" />
        <link rel="stylesheet" href="/assets/design_1/css/parts/theme/headers/mobile.min.css" />
      </head>
      <body className={`bg-gray ${dark ? "dark-mode" : "light-mode"} public-discovery-shell-active`} style={platformThemeVariables(configuration) as CSSProperties}>
        <PlatformConfigurationProvider value={configuration}>
          {children}
          <Suspense fallback={null}>
            <AuthModal />
          </Suspense>
        </PlatformConfigurationProvider>
      </body>
    </html>
  );
}
