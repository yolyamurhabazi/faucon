"use client";

import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCallback, useEffect, useState, type ReactNode } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import { usePlatformConfiguration } from "@/components/configuration/PlatformConfigurationProvider";

export interface RailItem {
  href: string;
  title: string;
  meta?: string;
}

interface DiscoveryShellProps {
  children: ReactNode;
  railItems?: RailItem[];
  activeModule?: string;
  searchAction?: string;
  searchPlaceholder?: string;
  railTitle?: string;
  railIcon?: IconName;
}

interface NavigationItem {
  href: string;
  icon: IconName;
  label: string;
  module: string;
  next?: boolean;
  audience?: "authenticated" | "learner" | "instructor" | "admin";
  permission?: string;
}

interface PublicPrincipal {
  id: string;
  display_name: string;
  username?: string;
  verified: boolean;
  roles?: string[];
  permissions?: string[];
}

const topItems: NavigationItem[] = [
  { href: "/", icon: "home-2", label: "Accueil", module: "home", next: true },
  { href: "/classes", icon: "book-1", label: "Cours", module: "courses", next: true },
  { href: "/research", icon: "archive-book", label: "Recherche", module: "research", next: true },
  { href: "/ecosystem", icon: "category-2", label: "Écosystème", module: "ecosystem", next: true },
  { href: "/forums", icon: "messages", label: "Communauté", module: "community", next: true },
];

const menuGroups: { title: string; items: NavigationItem[] }[] = [
  {
    title: "Apprendre",
    items: [
      { href: "/", icon: "home-2", label: "Accueil", module: "home", next: true },
      { href: "/classes", icon: "book-1", label: "Cours", module: "courses", next: true },
      { href: "/bundles", icon: "category-2", label: "Packs de cours", module: "bundles", next: true },
      { href: "/meeting-packages", icon: "calendar", label: "Forfaits de rendez-vous", module: "meeting-packages", next: true },
      { href: "/panel/certificates/my-achievements", icon: "medal", label: "Mes certificats", module: "courses" },
      { href: "/panel/calendar", icon: "calendar-tick", label: "Mon calendrier", module: "courses", next: true },
      { href: "/panel/meetings/reservation", icon: "calendar-tick", label: "Mes rendez-vous", module: "meeting-reservations", next: true, permission: "panel_meetings_my_reservation" },
      { href: "/panel/meetings/requests", icon: "calendar-edit", label: "Demandes de rendez-vous", module: "meeting-requests", next: true, permission: "panel_meetings_requests" },
      { href: "/panel/meetings/settings", icon: "setting", label: "Configurer mes rendez-vous", module: "meeting-settings", next: true, permission: "panel_meetings_settings" },
      { href: "/panel/results", icon: "document", label: "Mes résultats", module: "courses", next: true },
      { href: "/panel/purchases", icon: "shopping-bag", label: "Mes achats", module: "store", next: true },
      { href: "/panel/event-tickets", icon: "ticket", label: "Mes billets", module: "explore", next: true },
      { href: "/panel/events", icon: "calendar-edit", label: "Mes événements", module: "managed-events", next: true, permission: "panel_events_create" },
      { href: "/panel/admin/events/moderation", icon: "shield-tick", label: "Modération événements", module: "managed-events", next: true, audience: "admin" },
      { href: "/panel/research", icon: "document", label: "Mes recherches", module: "managed-research", next: true, permission: "panel_research" },
      { href: "/panel/admin/research/moderation", icon: "shield-tick", label: "Modération recherches", module: "managed-research", next: true, audience: "admin" },
      { href: "/panel/products", icon: "shopping-bag", label: "Mes produits", module: "store", next: true },
      { href: "/panel/courses", icon: "teacher", label: "Mes cours formateur", module: "courses", next: true, audience: "instructor" },
      { href: "/panel/admin/enrollments", icon: "key", label: "Gestion des inscriptions", module: "courses", next: true, audience: "admin" },
      { href: "/panel/admin/accounts", icon: "profile-2user", label: "Comptes utilisateurs", module: "accounts-admin", next: true, audience: "admin" },
      { href: "/panel/admin/instructor-applications", icon: "teacher", label: "Candidatures formateur", module: "instructor-applications-admin", next: true, permission: "admin_become_instructors_list" },
      { href: "/panel/admin/account-groups", icon: "people", label: "Groupes utilisateurs", module: "account-groups-admin", next: true, permission: "admin_group_list" },
      { href: "/panel/admin/login-sessions", icon: "shield-security", label: "Historique des connexions", module: "login-sessions-admin", next: true, permission: "admin_user_login_history" },
      { href: "/panel/admin/account-deletion-requests", icon: "trash", label: "Suppressions de compte", module: "account-deletion-admin", next: true, permission: "admin_delete_account_requests" },
      { href: "/panel/admin/ip-restrictions", icon: "global", label: "Restrictions IP", module: "ip-restrictions-admin", next: true, permission: "admin_user_ip_restriction_lists" },
      { href: "/panel/admin/roles", icon: "shield-tick", label: "Rôles et permissions", module: "roles-admin", next: true, permission: "admin_roles_list" },
      { href: "/panel/admin/badges", icon: "award", label: "Badges et seuils", module: "badges-admin", next: true, permission: "admin_users_badges" },
      { href: "/panel/admin/product-badges", icon: "ticket", label: "Badges produits", module: "product-badges-admin", next: true, permission: "admin_product_badges_lists" },
      { href: "/panel/admin/regions", icon: "location", label: "Régions géographiques", module: "regions-admin", next: true, permission: "admin_regions_countries" },
      { href: "/panel/admin/categories", icon: "category-2", label: "Catégories pédagogiques", module: "categories-admin", next: true, permission: "admin_categories_list" },
      { href: "/panel/admin/course-filters", icon: "menu-1", label: "Filtres pédagogiques", module: "course-filters-admin", next: true, permission: "admin_filters_list" },
      { href: "/panel/admin/tags", icon: "ticket", label: "Tags de contenu", module: "tags-admin", next: true, permission: "admin_tags_list" },
      { href: "/panel/admin/trending-categories", icon: "status-up", label: "Catégories tendances", module: "trending-categories-admin", next: true, permission: "admin_trending_categories" },
      { href: "/panel/admin/store-categories", icon: "shopping-bag", label: "Catégories boutique", module: "store-categories-admin", next: true, permission: "admin_store_categories_list" },
      { href: "/panel/admin/store-highlights/featured", icon: "magic-star", label: "Vitrine boutique", module: "store-highlights-admin", next: true, permission: "admin_store_featured_categories" },
      { href: "/panel/admin/store-highlights/top", icon: "status-up", label: "Têtes de gondole", module: "store-highlights-admin", next: true, permission: "admin_store_top_categories" },
      { href: "/panel/admin/store-filters", icon: "menu-1", label: "Filtres boutique", module: "store-filters-admin", next: true, permission: "admin_store_filters_list" },
      { href: "/panel/admin/store-specifications", icon: "task-square", label: "Spécifications boutique", module: "store-specifications-admin", next: true, permission: "admin_store_specifications" },
      { href: "/panel/admin/store-reviews", icon: "star-1", label: "Avis produits", module: "store-reviews-admin", next: true, permission: "admin_store_products_reviews" },
      { href: "/panel/admin/store-sellers", icon: "shopping-bag", label: "Vendeurs boutique", module: "store-sellers-admin", next: true, permission: "admin_store_products_sellers" },
      { href: "/panel/admin/store-discounts", icon: "discount-shape", label: "Remises produits", module: "store-discounts-admin", next: true, permission: "admin_store_discounts" },
      { href: "/panel/admin/store-products", icon: "shopping-bag", label: "Produits boutique", module: "store-products-admin", next: true, permission: "admin_store_products" },
      { href: "/panel/admin/store-products/in-house", icon: "shopping-cart", label: "Produits maison", module: "store-in-house-products-admin", next: true, permission: "admin_store_in_house_products" },
      { href: "/panel/admin/store-orders", icon: "receipt-item", label: "Commandes boutique", module: "store-orders-admin", next: true, permission: "admin_store_products_orders" },
      { href: "/panel/admin/store-orders/in-house", icon: "receipt-item", label: "Commandes maison", module: "store-in-house-orders-admin", next: true, permission: "admin_store_in_house_orders" },
      { href: "/panel/admin/store-settings", icon: "setting", label: "Réglages boutique", module: "store-settings-admin", next: true, permission: "admin_store_settings" },
      { href: "/panel/admin/job-categories", icon: "hierarchy", label: "Catégories d’offres", module: "job-categories-admin", next: true, permission: "admin_jobs_categories" },
      { href: "/panel/admin/job-employment-types", icon: "briefcase", label: "Types de contrat", module: "job-employment-types-admin", next: true, permission: "admin_jobs_employment_types" },
      { href: "/panel/admin/job-experience-levels", icon: "medal", label: "Niveaux d’expérience", module: "job-experience-levels-admin", next: true, permission: "admin_jobs_experience_levels" },
      { href: "/panel/admin/operations", icon: "status-up", label: "État de la plateforme", module: "operations", next: true, audience: "admin" },
      { href: "/panel/admin/configuration", icon: "setting", label: "Configuration plateforme", module: "configuration-admin", next: true, audience: "admin" },
      { href: "/panel/admin/offline-payments", icon: "card", label: "Paiements hors ligne", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/financial-journal", icon: "receipt-item", label: "Journal financier", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/payment-reconciliation", icon: "search-status", label: "Rapprochement paiements", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/payouts", icon: "send-2", label: "Reversements vendeurs", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/tax", icon: "receipt-item", label: "Taxes et reçus", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/discount-codes", icon: "discount-shape", label: "Codes promotionnels", module: "store", next: true, audience: "admin" },
      { href: "/panel/admin/products/moderation", icon: "shield-tick", label: "Modération boutique", module: "store", next: true, audience: "admin" },
      { href: "/instructors", icon: "teacher", label: "Formateurs", module: "people", next: true },
      { href: "/organizations", icon: "building-4", label: "Organisations", module: "people", next: true },
    ],
  },
  {
    title: "Carrière",
    items: [
      { href: "/ecosystem", icon: "category-2", label: "Vue d’ensemble", module: "ecosystem", next: true },
      { href: "/panel/professional", icon: "status-up", label: "Tableau professionnel", module: "professional-dashboard", next: true },
      { href: "/panel/professional/portfolio", icon: "profile-2user", label: "Mon portfolio", module: "professional-portfolio", next: true },
      { href: "/panel/professional/network", icon: "people", label: "Mon réseau", module: "professional-network", next: true, permission: "panel_professional_network" },
      { href: "/panel/professional/impact", icon: "flag", label: "Mon objectif", module: "professional-impact", next: true, permission: "panel_professional_profile" },
      { href: "/panel/professional/messages", icon: "message", label: "Messagerie", module: "messages", next: true },
      { href: "/jobs", icon: "briefcase", label: "Emplois", module: "ecosystem", next: true },
      { href: "/startups", icon: "building-4", label: "Startups", module: "ecosystem", next: true },
      { href: "/panel/startups", icon: "building-4", label: "Mes startups", module: "managed-startups", next: true },
      { href: "/projects", icon: "folder-open", label: "Projets", module: "ecosystem", next: true },
      { href: "/panel/professional/projects", icon: "folder-open", label: "Mes projets", module: "managed-projects", next: true },
      { href: "/panel/freelance", icon: "briefcase", label: "Mon espace freelance", module: "managed-freelance", next: true },
      { href: "/panel/financial/payouts", icon: "card", label: "Mes reversements", module: "store", next: true, permission: "panel_financial_payout" },
      { href: "/freelancers", icon: "people", label: "Freelances", module: "ecosystem", next: true },
      { href: "/portfolios", icon: "profile-2user", label: "Portfolios", module: "ecosystem", next: true },
    ],
  },
  {
    title: "Connaissance",
    items: [
      { href: "/research", icon: "archive-book", label: "Recherche", module: "research", next: true },
      { href: "/blog", icon: "note-2", label: "Blog", module: "blog", next: true },
      { href: "/forums", icon: "messages", label: "Forums", module: "community", next: true },
    ],
  },
  {
    title: "Explorer",
    items: [
      { href: "/events", icon: "calendar", label: "Événements", module: "explore", next: true },
      { href: "/products", icon: "shopping-bag", label: "Boutique", module: "store", next: true },
      { href: "/upcoming_courses", icon: "calendar-tick", label: "Cours à venir", module: "upcoming", next: true },
      { href: "/contact", icon: "sms", label: "Nous contacter", module: "contact", next: true },
    ],
  },
  {
    title: "Compte",
    items: [
      { href: "/become-instructor", icon: "teacher", label: "Devenir formateur", module: "become-instructor", next: true, audience: "learner" },
      { href: "/panel/notifications", icon: "notification", label: "Notifications", module: "notifications", next: true, audience: "authenticated" },
      { href: "/panel/security/sessions", icon: "shield-tick", label: "Appareils et sessions", module: "account-security", next: true, audience: "authenticated" },
      { href: "/panel/security/account-deletion", icon: "trash", label: "Supprimer mon compte", module: "account-deletion", next: true, audience: "authenticated" },
    ],
  },
];

function NavigationLink({ item, className }: { item: NavigationItem; className: string }) {
  const content = (
    <>
      <Icon name={item.icon} size={className.includes("header__nav") ? 25 : 21} />
      <span>{item.label}</span>
    </>
  );

  return item.next ? (
    <Link className={className} href={item.href as Route}>{content}</Link>
  ) : (
    <a className={className} href={item.href}>{content}</a>
  );
}

function MenuGroups({ activeModule, currentPath, principal, closeDrawer }: { activeModule: string; currentPath: string; principal: PublicPrincipal | null; closeDrawer?: () => void }) {
  return menuGroups.map((group) => (
    <div className="public-discovery-menu-group" key={group.title}>
      <div className="public-discovery-menu-group__title">{group.title}</div>
      {group.items.filter((item) => {
        if (item.permission && !principal?.permissions?.includes(item.permission) && !principal?.roles?.includes("admin")) return false;
        if (!item.audience) return true;
        if (item.audience === "authenticated") return Boolean(principal);
        if (item.audience === "learner") return Boolean(principal) && !principal?.roles?.some((role) => ["teacher", "organization", "admin"].includes(role));
        if (item.audience === "admin") return principal?.roles?.includes("admin");
        return principal?.roles?.some((role) => ["teacher", "organization", "admin"].includes(role));
      }).map((item) => {
        const careerPathActive = currentPath === item.href || currentPath.startsWith(`${item.href}/`) || (item.href === "/portfolios" && currentPath.startsWith("/portfolio/"));
        const active = group.title === "Carrière" ? careerPathActive : item.module === activeModule;
        return (
        <span key={`${group.title}-${item.href}`} onClick={closeDrawer}>
          <NavigationLink className={`public-discovery-menu-item ${active ? "is-active" : ""}`} item={item} />
        </span>
        );
      })}
    </div>
  ));
}

export function DiscoveryShell({
  children,
  railItems = [],
  activeModule = "research",
  searchAction = "/search",
  searchPlaceholder = "Rechercher partout",
  railTitle = "Nouvelles recherches",
  railIcon = "archive-book",
}: DiscoveryShellProps) {
  const platform = usePlatformConfiguration();
  const currentPath = usePathname();
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [rightRailOpen, setRightRailOpen] = useState(true);
  const [darkMode, setDarkMode] = useState(platform.theme.default_color_mode === "dark");
  const [principal, setPrincipal] = useState<PublicPrincipal | null>(null);
  const [identityChecked, setIdentityChecked] = useState(false);
  const [cartCount, setCartCount] = useState(0);
  const [messageUnread, setMessageUnread] = useState(0);
  const [notificationUnread, setNotificationUnread] = useState(0);

  const loadIdentity = useCallback(async () => {
    try {
      const response = await fetch("/api/v3/auth/me", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      if (!response.ok) {
        setPrincipal(null);
        return;
      }
      const payload = await response.json() as { success?: boolean; data?: PublicPrincipal };
      setPrincipal(payload.success && payload.data ? payload.data : null);
    } catch {
      setPrincipal(null);
    } finally {
      setIdentityChecked(true);
    }
  }, []);

  const loadCartCount = useCallback(async () => {
    try {
      const response = await fetch("/api/v3/cart", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      if (!response.ok) { setCartCount(0); return; }
      const payload = await response.json() as { success?: boolean; data?: { item_count?: number } };
      setCartCount(payload.success && typeof payload.data?.item_count === "number" ? payload.data.item_count : 0);
    } catch { setCartCount(0); }
  }, []);

  const loadMessageUnread = useCallback(async () => {
    try {
      const response = await fetch("/api/v3/me/conversations/unread-count", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      if (!response.ok) { setMessageUnread(0); return; }
      const payload = await response.json() as { success?: boolean; data?: { unread?: number } };
      setMessageUnread(payload.success && typeof payload.data?.unread === "number" ? Math.max(0, payload.data.unread) : 0);
    } catch { setMessageUnread(0); }
  }, []);

  const loadNotificationUnread = useCallback(async () => {
    try {
      const response = await fetch("/api/v3/me/notifications/unread-count", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      if (!response.ok) { setNotificationUnread(0); return; }
      const payload = await response.json() as { success?: boolean; data?: { unread?: number } };
      setNotificationUnread(payload.success && typeof payload.data?.unread === "number" ? Math.max(0, payload.data.unread) : 0);
    } catch { setNotificationUnread(0); }
  }, []);

  useEffect(() => {
    const stored = localStorage.getItem("lms-color-mode");
    const preferred = stored ? stored === "dark" : platform.theme.default_color_mode === "dark";
    document.body.classList.toggle("dark-mode", preferred);
    document.body.classList.toggle("light-mode", !preferred);
    queueMicrotask(() => setDarkMode(preferred));
  }, [platform.theme.default_color_mode]);

  useEffect(() => {
    const initialTimer = window.setTimeout(() => void loadIdentity(), 0);
    const refresh = () => void loadIdentity();
    window.addEventListener("identity:authenticated", refresh);
    return () => {
      window.clearTimeout(initialTimer);
      window.removeEventListener("identity:authenticated", refresh);
    };
  }, [loadIdentity]);

  useEffect(() => {
    const initialTimer = window.setTimeout(() => {
      if (principal) void loadCartCount();
      else setCartCount(0);
    }, 0);
    const refresh = (event: Event) => {
      const value = (event as CustomEvent<{ item_count?: number }>).detail?.item_count;
      if (typeof value === "number") setCartCount(Math.max(0, value));
      else if (principal) void loadCartCount();
    };
    window.addEventListener("cart:updated", refresh);
    return () => {
      window.clearTimeout(initialTimer);
      window.removeEventListener("cart:updated", refresh);
    };
  }, [loadCartCount, principal]);

  useEffect(() => {
    if (!principal) {
      const resetTimer = window.setTimeout(() => setMessageUnread(0), 0);
      return () => window.clearTimeout(resetTimer);
    }
    const refresh = () => void loadMessageUnread();
    const initialTimer = window.setTimeout(refresh, 0);
    const interval = window.setInterval(() => { if (document.visibilityState === "visible") refresh(); }, 15_000);
    window.addEventListener("messaging:updated", refresh);
    return () => {
      window.clearTimeout(initialTimer);
      window.clearInterval(interval);
      window.removeEventListener("messaging:updated", refresh);
    };
  }, [loadMessageUnread, principal]);

  useEffect(() => {
    if (!principal) {
      const resetTimer = window.setTimeout(() => setNotificationUnread(0), 0);
      return () => window.clearTimeout(resetTimer);
    }
    const refresh = () => void loadNotificationUnread();
    const initialTimer = window.setTimeout(refresh, 0);
    const interval = window.setInterval(() => { if (document.visibilityState === "visible") refresh(); }, 30_000);
    window.addEventListener("notifications:updated", refresh);
    return () => {
      window.clearTimeout(initialTimer);
      window.clearInterval(interval);
      window.removeEventListener("notifications:updated", refresh);
    };
  }, [loadNotificationUnread, principal]);

  useEffect(() => {
    document.body.classList.toggle("discovery-drawer-open", drawerOpen);
    return () => document.body.classList.remove("discovery-drawer-open");
  }, [drawerOpen]);

  const toggleTheme = () => {
    const next = !darkMode;
    setDarkMode(next);
    localStorage.setItem("lms-color-mode", next ? "dark" : "light");
    document.body.classList.toggle("dark-mode", next);
    document.body.classList.toggle("light-mode", !next);
  };

  return (
    <div className={`public-discovery-shell ${rightRailOpen ? "" : "is-right-rail-collapsed"}`}>
      <header className="public-discovery-header">
        <div className="public-discovery-header__inner">
          <div className="public-discovery-header__brand">
            <button aria-controls="publicDiscoveryDrawer" aria-expanded={drawerOpen} aria-label="Ouvrir le menu" className="public-discovery-icon-btn d-lg-none" onClick={() => setDrawerOpen(true)} type="button">
              <Icon name="menu-1" size={24} />
            </button>
            <Link aria-label={platform.brand.name} className="public-discovery-header__logo" href="/">
              <Image alt={platform.brand.name} height={42} priority src={(darkMode ? platform.brand.dark_mark : platform.brand.mark) || "/assets/brand/faucon-tech-mark.png"} style={{ height: 42, width: 44 }} unoptimized width={44} />
            </Link>
            <form action={searchAction} className="public-discovery-search" method="get" role="search">
              <Icon className="public-discovery-search__icon" name="search-normal" size={20} />
              <input aria-label={searchPlaceholder} autoComplete="off" maxLength={200} name="search" placeholder={searchPlaceholder} type="search" />
            </form>
          </div>

          <nav aria-label="Navigation principale" className="public-discovery-header__nav">
            {topItems.map((item) => (
              <NavigationLink className={`public-discovery-header__nav-item ${item.module === activeModule ? "is-active" : ""}`} item={item} key={item.href} />
            ))}
          </nav>

          <div className="public-discovery-header__actions">
            {platform.navigation.show_color_mode ? <button aria-label={darkMode ? "Activer le mode clair" : "Activer le mode sombre"} aria-pressed={darkMode} className={`public-discovery-icon-btn theme-color-toggle ${darkMode ? "dark-mode" : ""}`} onClick={toggleTheme} type="button">
              <Icon className="icons light-icon" name="sun-1" size={21} />
              <Icon className="icons dark-icon" name="moon" size={21} />
            </button> : null}
            <button aria-controls="publicDiscoveryRight" aria-expanded={rightRailOpen} aria-label={rightRailOpen ? "Masquer les recommandations" : "Afficher les recommandations"} className="public-discovery-icon-btn d-none d-xl-flex" onClick={() => setRightRailOpen((value) => !value)} type="button">
              <Icon name="sidebar-right" size={22} />
            </button>
            {principal ? <>
              <Link aria-label={`Messages, ${messageUnread} non lu${messageUnread > 1 ? "s" : ""}`} className="public-discovery-icon-btn public-discovery-cart-btn d-none d-sm-flex" href="/panel/professional/messages" title="Messages"><Icon name="message" size={22} />{messageUnread > 0 ? <span className="public-discovery-cart-btn__count">{messageUnread > 99 ? "99+" : messageUnread}</span> : null}</Link>
              <Link aria-label={`Notifications, ${notificationUnread} non lue${notificationUnread > 1 ? "s" : ""}`} className="public-discovery-icon-btn public-discovery-cart-btn d-none d-sm-flex" href="/panel/notifications" title="Notifications"><Icon name="notification" size={22} />{notificationUnread > 0 ? <span className="public-discovery-cart-btn__count">{notificationUnread > 99 ? "99+" : notificationUnread}</span> : null}</Link>
              <Link aria-label={`Panier, ${cartCount} élément${cartCount > 1 ? "s" : ""}`} className="public-discovery-icon-btn public-discovery-cart-btn d-none d-sm-flex" href="/cart" title="Panier"><Icon name="shopping-cart" size={22} />{cartCount > 0 ? <span className="public-discovery-cart-btn__count">{cartCount > 99 ? "99+" : cartCount}</span> : null}</Link>
              <Link aria-label={`Compte de ${principal.display_name}`} className="public-discovery-profile-btn" href="/panel/professional"><Icon name="profile-circle" size={24} /><span className="d-none d-xl-inline">{principal.display_name}</span></Link>
            </> : <>
              <Link aria-label="Boutique" className="public-discovery-icon-btn d-none d-sm-flex" href="/products" title="Boutique"><Icon name="shopping-bag" size={22} /></Link>
              <a className="btn btn-primary btn-sm d-none d-sm-inline-flex" href="/login">Connexion</a>
            </>}
          </div>
        </div>
      </header>

      <div className="public-discovery-shell__grid">
        <aside aria-label="Navigation secondaire" className="public-discovery-left">
          <div className="public-discovery-left__scroll">
            {!identityChecked ? (
              <div aria-busy="true" aria-label="Chargement du compte" className="public-discovery-login-card public-discovery-login-card--loading">
                <span aria-hidden="true" className="public-discovery-loading-dots"><i /><i /><i /></span>
              </div>
            ) : principal ? (
              <div className="public-discovery-login-card">
                <Icon name="profile-circle" size={28} />
                <p><strong>{principal.display_name}</strong><br />Retrouvez vos cours, messages et opportunités.</p>
                <Link className="btn btn-primary btn-sm btn-block" href="/panel/professional">Mon tableau de bord</Link>
              </div>
            ) : (
              <div className="public-discovery-login-card">
                <Icon name="profile-circle" size={28} />
                <p>Connectez-vous pour retrouver vos cours, recommandations et opportunités.</p>
                <div className="d-flex gap-8">
                  <a className="btn btn-primary btn-sm flex-grow-1" href="/login">Connexion</a>
                  <a className="btn btn-outline-primary btn-sm flex-grow-1" href="/register">Inscription</a>
                </div>
              </div>
            )}
            <MenuGroups activeModule={activeModule} currentPath={currentPath} principal={principal} />
            <div className="public-discovery-left__legal">{platform.footer.copyright}</div>
          </div>
        </aside>

        <main aria-live="polite" className="public-discovery-shell__center" id="publicDiscoveryCenter">{children}</main>

        {rightRailOpen ? (
          <aside aria-label="Recommandations" className="public-discovery-right" id="publicDiscoveryRight">
            <div className="public-discovery-right__scroll">
              <div className="public-discovery-right__toolbar">
                <span>Recommandations</span>
                <button aria-label="Masquer les recommandations" className="public-discovery-icon-btn" onClick={() => setRightRailOpen(false)} type="button"><Icon name="close-circle" size={19} /></button>
              </div>
              <section className="public-discovery-rail-block">
                <h2><Icon name={railIcon} size={20} /><span>{railTitle}</span></h2>
                <div className="public-discovery-rail-block__items">
                  {railItems.length > 0 ? railItems.map((item) => (
                    <Link className="public-discovery-rail-item" href={item.href as "/research" | "/classes"} key={item.href}>
                      <span className="public-discovery-rail-item__media"><Icon name={railIcon} size={22} /></span>
                      <span className="public-discovery-rail-item__body"><strong>{item.title}</strong>{item.meta ? <small>{item.meta}</small> : null}</span>
                      <Icon className="public-discovery-rail-item__arrow" name="arrow-right-3" size={16} />
                    </Link>
                  )) : <p className="font-13 text-gray-500 mb-0">Aucune recommandation pour le moment.</p>}
                </div>
              </section>
            </div>
          </aside>
        ) : null}
      </div>

      <nav aria-label="Navigation mobile" className="public-discovery-mobile-nav">
        {topItems.slice(0, 4).map((item) => <NavigationLink className={item.module === activeModule ? "is-active" : ""} item={item} key={`mobile-${item.href}`} />)}
        <Link href={(principal ? "/panel/professional" : "/login") as Route}><Icon name="profile-circle" size={22} /><span>Compte</span></Link>
      </nav>

      <div aria-hidden={!drawerOpen} className={`public-discovery-drawer ${drawerOpen ? "is-open" : ""}`} id="publicDiscoveryDrawer">
        <button aria-label="Fermer le menu" className="public-discovery-drawer__backdrop" onClick={() => setDrawerOpen(false)} tabIndex={drawerOpen ? 0 : -1} type="button" />
        <aside aria-label="Navigation" aria-modal="true" className="public-discovery-drawer__panel" role="dialog">
          <div className="public-discovery-drawer__header">
            <strong>{platform.brand.name}</strong>
            <button aria-label="Fermer le menu" className="public-discovery-icon-btn" onClick={() => setDrawerOpen(false)} type="button"><Icon name="close-circle" size={24} /></button>
          </div>
          <div className="public-discovery-drawer__body">
            <MenuGroups activeModule={activeModule} currentPath={currentPath} principal={principal} closeDrawer={() => setDrawerOpen(false)} />
            <div className="public-discovery-left__legal">{platform.footer.copyright}</div>
          </div>
        </aside>
      </div>
    </div>
  );
}
