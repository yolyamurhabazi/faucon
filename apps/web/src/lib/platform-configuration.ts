export interface PublicPlatformConfiguration {
  brand: {
    name: string;
    logo?: string;
    dark_logo?: string;
    mark?: string;
    dark_mark?: string;
    favicon?: string;
    default_locale: string;
    supported_locales: string[];
    rtl_locales: string[];
    timezone: string;
    currency: string;
  };
  theme: {
    title: string;
    default_color_mode: "light" | "dark";
    light_colors: Record<string, string>;
    dark_colors: Record<string, string>;
    fonts: Record<string, Record<string, string>>;
  };
  navigation: { show_color_mode: boolean; links: Array<{ title: string; url: string }>; buttons: Array<{ title: string; url: string; icon?: string; role?: string }> };
  footer: { copyright: string };
  features: Record<string, boolean>;
  home_landing_slug?: string;
}

export const fallbackPlatformConfiguration: PublicPlatformConfiguration = {
  brand: {
    name: "FAUCON TECH",
    logo: "/assets/brand/faucon-tech-logo.png",
    dark_logo: "/assets/brand/faucon-tech-logo-white.png",
    mark: "/assets/brand/faucon-tech-mark.png",
    dark_mark: "/assets/brand/faucon-tech-mark-white.png",
    favicon: "/assets/brand/faucon-tech-favicon.png",
    default_locale: "fr",
    supported_locales: ["fr", "en"],
    rtl_locales: [],
    timezone: "UTC",
    currency: "USD",
  },
  theme: { title: "FAUCON TECH Native", default_color_mode: "light", light_colors: {}, dark_colors: {}, fonts: {} },
  navigation: { show_color_mode: true, links: [], buttons: [] },
  footer: { copyright: `© ${new Date().getFullYear()} FAUCON TECH. Tous droits réservés.` },
  features: {},
};

export function platformThemeVariables(configuration: PublicPlatformConfiguration) {
  const variables: Record<string, string> = {};
  for (const [key, value] of Object.entries(configuration.theme.light_colors)) variables[`--platform-light-${key.replaceAll("_", "-")}`] = value;
  for (const [key, value] of Object.entries(configuration.theme.dark_colors)) variables[`--platform-dark-${key.replaceAll("_", "-")}`] = value;
  return variables;
}
