"use client";

import { createContext, useContext, type ReactNode } from "react";

import { fallbackPlatformConfiguration, type PublicPlatformConfiguration } from "@/lib/platform-configuration";

const PlatformConfigurationContext = createContext<PublicPlatformConfiguration>(fallbackPlatformConfiguration);

export function PlatformConfigurationProvider({ children, value }: { children: ReactNode; value: PublicPlatformConfiguration }) {
  return <PlatformConfigurationContext.Provider value={value}>{children}</PlatformConfigurationContext.Provider>;
}

export function usePlatformConfiguration() {
  return useContext(PlatformConfigurationContext);
}
