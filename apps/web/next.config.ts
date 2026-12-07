import type { NextConfig } from "next";
import { dirname } from "node:path";
import { fileURLToPath } from "node:url";

const projectRoot = dirname(fileURLToPath(import.meta.url));
const legacyOrigin = (process.env.LMS_LEGACY_WEB_ORIGIN ?? "http://127.0.0.1:8000").replace(/\/$/, "");

const nextConfig: NextConfig = {
  poweredByHeader: false,
  reactStrictMode: true,
  typedRoutes: true,
  allowedDevOrigins: ["127.0.0.1", "localhost", "lms.test"],
  turbopack: {
    root: projectRoot,
  },
  async redirects() {
    return [
      {
        source: "/admin/contacts",
        destination: "/panel/admin/contact-messages",
        permanent: true,
      },
      {
        source: "/admin/all-users",
        destination: "/panel/admin/accounts",
        permanent: true,
      },
      {
        source: "/admin/all-users/excel",
        destination: "/api/v3/admin/accounts/export",
        permanent: true,
      },
      {
        source: "/admin/users/create",
        destination: "/panel/admin/accounts?mode=create",
        permanent: true,
      },
      {
        source: "/admin/users/:id/edit",
        destination: "/panel/admin/accounts/legacy/:id",
        permanent: true,
      },
      {
        source: "/admin/students",
        destination: "/panel/admin/accounts?role=user",
        permanent: true,
      },
      {
        source: "/admin/students/excel",
        destination: "/api/v3/admin/accounts/export?role=user",
        permanent: true,
      },
      {
        source: "/admin/instructors",
        destination: "/panel/admin/accounts?role=teacher",
        permanent: true,
      },
      {
        source: "/admin/instructors/excel",
        destination: "/api/v3/admin/accounts/export?role=teacher",
        permanent: true,
      },
      {
        source: "/admin/organizations",
        destination: "/panel/admin/accounts?role=organization",
        permanent: true,
      },
      {
        source: "/admin/organizations/excel",
        destination: "/api/v3/admin/accounts/export?role=organization",
        permanent: true,
      },
      {
        source: "/admin/staffs",
        destination: "/panel/admin/accounts?role=admin",
        permanent: true,
      },
      {
        source: "/admin/users/not-access-to-content",
        destination: "/panel/admin/accounts?access=blocked",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/instructors",
        destination: "/panel/admin/instructor-applications?role=teacher",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/organizations",
        destination: "/panel/admin/instructor-applications?role=organization",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/:id/reject",
        destination: "/panel/admin/instructor-applications",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/:id/delete",
        destination: "/panel/admin/instructor-applications",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/settings",
        destination: "/panel/admin/configuration",
        permanent: true,
      },
      {
        source: "/admin/users/become-instructors/:page",
        destination: "/panel/admin/instructor-applications",
        permanent: true,
      },
      {
        source: "/admin/users/:id/acceptRequestToInstructor",
        destination: "/panel/admin/instructor-applications",
        permanent: true,
      },
      {
        source: "/admin/roles",
        destination: "/panel/admin/roles",
        permanent: true,
      },
      {
        source: "/admin/users/groups",
        destination: "/panel/admin/account-groups",
        permanent: true,
      },
      {
        source: "/admin/users/groups/create",
        destination: "/panel/admin/account-groups?mode=create",
        permanent: true,
      },
      {
        source: "/admin/users/groups/:id/edit",
        destination: "/panel/admin/account-groups",
        permanent: true,
      },
      {
        source: "/admin/users/groups/:id/delete",
        destination: "/panel/admin/account-groups",
        permanent: true,
      },
      {
        source: "/admin/users/login-history",
        destination: "/panel/admin/login-sessions",
        permanent: true,
      },
      {
        source: "/admin/users/login-history/export",
        destination: "/api/v3/admin/login-sessions/export",
        permanent: true,
      },
      {
        source: "/admin/users/login-history/:id/end-session",
        destination: "/panel/admin/login-sessions",
        permanent: true,
      },
      {
        source: "/admin/users/login-history/:id/delete",
        destination: "/panel/admin/login-sessions",
        permanent: true,
      },
      {
        source: "/admin/users/:userId/end-all-login-sessions",
        destination: "/panel/admin/accounts",
        permanent: true,
      },
      {
        source: "/admin/users/delete-account-requests",
        destination: "/panel/admin/account-deletion-requests",
        permanent: true,
      },
      {
        source: "/admin/users/delete-account-requests/:id/confirm",
        destination: "/panel/admin/account-deletion-requests",
        permanent: true,
      },
      {
        source: "/admin/users/delete-account-requests/:id/delete",
        destination: "/panel/admin/account-deletion-requests",
        permanent: true,
      },
      {
        source: "/admin/users/ip-restriction",
        destination: "/panel/admin/ip-restrictions",
        permanent: true,
      },
      {
        source: "/admin/users/ip-restriction/get-form",
        destination: "/panel/admin/ip-restrictions",
        permanent: true,
      },
      {
        source: "/admin/users/ip-restriction/:id/edit",
        destination: "/panel/admin/ip-restrictions",
        permanent: true,
      },
      {
        source: "/admin/users/ip-restriction/:id/delete",
        destination: "/panel/admin/ip-restrictions",
        permanent: true,
      },
      {
        source: "/admin/roles/create",
        destination: "/panel/admin/roles?mode=create",
        permanent: true,
      },
      {
        source: "/admin/roles/:id/edit",
        destination: "/panel/admin/roles?role=:id",
        permanent: true,
      },
      {
        source: "/admin/roles/:id/delete",
        destination: "/panel/admin/roles?role=:id",
        permanent: true,
      },
      {
        source: "/admin/users/badges",
        destination: "/panel/admin/badges",
        permanent: true,
      },
      {
        source: "/admin/users/badges/:id/edit",
        destination: "/panel/admin/badges",
        permanent: true,
      },
      {
        source: "/admin/users/badges/:id/delete",
        destination: "/panel/admin/badges",
        permanent: true,
      },
      {
        source: "/admin/product-badges",
        destination: "/panel/admin/product-badges",
        permanent: true,
      },
      {
        source: "/admin/categories/create",
        destination: "/panel/admin/categories?mode=create",
        permanent: true,
      },
      {
        source: "/admin/categories/:id/edit",
        destination: "/panel/admin/categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/categories/:id/delete",
        destination: "/panel/admin/categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/categories",
        destination: "/panel/admin/categories",
        permanent: true,
      },
      {
        source: "/admin/filters/get-by-category-id/:categoryId",
        destination: "/panel/admin/course-filters?category=:categoryId",
        permanent: true,
      },
      {
        source: "/admin/filters/create",
        destination: "/panel/admin/course-filters?mode=create",
        permanent: true,
      },
      {
        source: "/admin/filters/:id/edit",
        destination: "/panel/admin/course-filters?filter=:id",
        permanent: true,
      },
      {
        source: "/admin/filters/:id/delete",
        destination: "/panel/admin/course-filters?filter=:id",
        permanent: true,
      },
      {
        source: "/admin/filters",
        destination: "/panel/admin/course-filters",
        permanent: true,
      },
      {
        source: "/admin/tags/create",
        destination: "/panel/admin/tags?mode=create",
        permanent: true,
      },
      {
        source: "/admin/tags/:id/edit",
        destination: "/panel/admin/tags?tag=:id",
        permanent: true,
      },
      {
        source: "/admin/tags/:id/delete",
        destination: "/panel/admin/tags?tag=:id",
        permanent: true,
      },
      {
        source: "/admin/tags",
        destination: "/panel/admin/tags",
        permanent: true,
      },
      {
        source: "/admin/store/reviews/:id/toggleStatus",
        destination: "/panel/admin/store-reviews?review=:id",
        permanent: true,
      },
      {
        source: "/admin/store/reviews/:id/reply",
        destination: "/panel/admin/store-reviews?review=:id",
        permanent: true,
      },
      {
        source: "/admin/store/reviews/:id/delete",
        destination: "/panel/admin/store-reviews?review=:id",
        permanent: true,
      },
      {
        source: "/admin/store/reviews",
        destination: "/panel/admin/store-reviews",
        permanent: true,
      },
      {
        source: "/admin/store/sellers",
        destination: "/panel/admin/store-sellers",
        permanent: true,
      },
      {
        source: "/admin/store/discounts/create",
        destination: "/panel/admin/store-discounts?mode=create",
        permanent: true,
      },
      {
        source: "/admin/store/discounts/:id/edit",
        destination: "/panel/admin/store-discounts?discount=:id",
        permanent: true,
      },
      {
        source: "/admin/store/discounts/:id/delete",
        destination: "/panel/admin/store-discounts?discount=:id",
        permanent: true,
      },
      {
        source: "/admin/store/discounts",
        destination: "/panel/admin/store-discounts",
        permanent: true,
      },
      {
        source: "/admin/store/products/create",
        destination: "/panel/admin/store-products?mode=create",
        permanent: true,
      },
      {
        source: "/admin/store/products/excel",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/:id/edit",
        destination: "/panel/admin/store-products?product=:id",
        permanent: true,
      },
      {
        source: "/admin/store/products/:id/approve",
        destination: "/panel/admin/store-products?product=:id",
        permanent: true,
      },
      {
        source: "/admin/store/products/:id/reject",
        destination: "/panel/admin/store-products?product=:id",
        permanent: true,
      },
      {
        source: "/admin/store/products/:id/unpublish",
        destination: "/panel/admin/store-products?product=:id",
        permanent: true,
      },
      {
        source: "/admin/store/products/:id/delete",
        destination: "/panel/admin/store-products?product=:id",
        permanent: true,
      },
      {
        source: "/admin/store/products/faqs/:id/delete",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/files/:id/delete",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/filters/get-by-category-id/:id",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/specifications/get-by-category-id/:id",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/specifications/:id/get",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products/specifications/:id/delete",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/products",
        destination: "/panel/admin/store-products",
        permanent: true,
      },
      {
        source: "/admin/store/in-house-products",
        destination: "/panel/admin/store-products/in-house",
        permanent: true,
      },
      {
        source: "/admin/store/orders/export",
        destination: "/panel/admin/store-orders",
        permanent: true,
      },
      {
        source: "/admin/store/orders/:id/refund",
        destination: "/panel/admin/store-orders?search=:id",
        permanent: true,
      },
      {
        source: "/admin/store/orders/:id/invoice",
        destination: "/panel/admin/store-orders?search=:id",
        permanent: true,
      },
      {
        source: "/admin/store/orders/:id/getProductOrder/:order",
        destination: "/panel/admin/store-orders?search=:id",
        permanent: true,
      },
      {
        source: "/admin/store/orders",
        destination: "/panel/admin/store-orders",
        permanent: true,
      },
      {
        source: "/admin/store/in-house-orders",
        destination: "/panel/admin/store-orders/in-house",
        permanent: true,
      },
      {
        source: "/admin/store/settings",
        destination: "/panel/admin/store-settings",
        permanent: true,
      },
      {
        source: "/admin/store/featured-products",
        destination: "/panel/admin/store-settings",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories/create",
        destination: "/panel/admin/job-categories?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories/search",
        destination: "/panel/admin/job-categories",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories/:id/edit",
        destination: "/panel/admin/job-categories?category=:id",
        permanent: true,
      },
      {
        // La source supprimait sur un GET. La redirection ouvre la fiche ;
        // la suppression reste un DELETE versionné, jamais une lecture.
        source: "/admin/jobs/categories/:id/delete",
        destination: "/panel/admin/job-categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories/:id/update",
        destination: "/panel/admin/job-categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories/store",
        destination: "/panel/admin/job-categories?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/categories",
        destination: "/panel/admin/job-categories",
        permanent: true,
      },
      {
        source: "/admin/jobs/employment-types/create",
        destination: "/panel/admin/job-employment-types?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/employment-types/store",
        destination: "/panel/admin/job-employment-types?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/employment-types/:id/edit",
        destination: "/panel/admin/job-employment-types?entry=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/employment-types/:id/update",
        destination: "/panel/admin/job-employment-types?entry=:id",
        permanent: true,
      },
      {
        // La source supprimait sur un GET : la redirection ouvre la fiche,
        // et la suppression reste un DELETE versionne.
        source: "/admin/jobs/employment-types/:id/delete",
        destination: "/panel/admin/job-employment-types?entry=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/employment-types",
        destination: "/panel/admin/job-employment-types",
        permanent: true,
      },
      {
        source: "/admin/jobs/experience-levels/create",
        destination: "/panel/admin/job-experience-levels?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/experience-levels/store",
        destination: "/panel/admin/job-experience-levels?mode=create",
        permanent: true,
      },
      {
        source: "/admin/jobs/experience-levels/:id/edit",
        destination: "/panel/admin/job-experience-levels?entry=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/experience-levels/:id/update",
        destination: "/panel/admin/job-experience-levels?entry=:id",
        permanent: true,
      },
      {
        // La source supprimait sur un GET : la redirection ouvre la fiche,
        // et la suppression reste un DELETE versionne.
        source: "/admin/jobs/experience-levels/:id/delete",
        destination: "/panel/admin/job-experience-levels?entry=:id",
        permanent: true,
      },
      {
        source: "/admin/jobs/experience-levels",
        destination: "/panel/admin/job-experience-levels",
        permanent: true,
      },
      {
        source: "/admin/store/specifications/create",
        destination: "/panel/admin/store-specifications?mode=create",
        permanent: true,
      },
      {
        source: "/admin/store/specifications/:id/edit",
        destination: "/panel/admin/store-specifications?specification=:id",
        permanent: true,
      },
      {
        source: "/admin/store/specifications/:id/delete",
        destination: "/panel/admin/store-specifications?specification=:id",
        permanent: true,
      },
      {
        source: "/admin/store/specifications",
        destination: "/panel/admin/store-specifications",
        permanent: true,
      },
      {
        source: "/admin/store/products/specifications/get-by-category-id/:categoryId",
        destination: "/panel/admin/store-specifications?category=:categoryId",
        permanent: true,
      },
      {
        source: "/admin/store/products/filters/get-by-category-id/:categoryId",
        destination: "/panel/admin/store-filters?category=:categoryId",
        permanent: true,
      },
      {
        source: "/admin/store/filters/create",
        destination: "/panel/admin/store-filters?mode=create",
        permanent: true,
      },
      {
        source: "/admin/store/filters/:id/edit",
        destination: "/panel/admin/store-filters?filter=:id",
        permanent: true,
      },
      {
        source: "/admin/store/filters/:id/delete",
        destination: "/panel/admin/store-filters?filter=:id",
        permanent: true,
      },
      {
        source: "/admin/store/filters",
        destination: "/panel/admin/store-filters",
        permanent: true,
      },
      {
        source: "/admin/store/featured-categories/:id/edit",
        destination: "/panel/admin/store-highlights/featured?highlight=:id",
        permanent: true,
      },
      {
        source: "/admin/store/featured-categories/:id/delete",
        destination: "/panel/admin/store-highlights/featured?highlight=:id",
        permanent: true,
      },
      {
        source: "/admin/store/featured-categories",
        destination: "/panel/admin/store-highlights/featured",
        permanent: true,
      },
      {
        source: "/admin/store/top-categories/:id/edit",
        destination: "/panel/admin/store-highlights/top?highlight=:id",
        permanent: true,
      },
      {
        source: "/admin/store/top-categories/:id/delete",
        destination: "/panel/admin/store-highlights/top?highlight=:id",
        permanent: true,
      },
      {
        source: "/admin/store/top-categories",
        destination: "/panel/admin/store-highlights/top",
        permanent: true,
      },
      {
        source: "/admin/store/categories/create",
        destination: "/panel/admin/store-categories?mode=create",
        permanent: true,
      },
      {
        source: "/admin/store/categories/:id/edit",
        destination: "/panel/admin/store-categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/store/categories/:id/delete",
        destination: "/panel/admin/store-categories?category=:id",
        permanent: true,
      },
      {
        source: "/admin/store/categories",
        destination: "/panel/admin/store-categories",
        permanent: true,
      },
      {
        source: "/admin/categories/trends/create",
        destination: "/panel/admin/trending-categories?mode=create",
        permanent: true,
      },
      {
        source: "/admin/categories/trends/:id/edit",
        destination: "/panel/admin/trending-categories?trend=:id",
        permanent: true,
      },
      {
        source: "/admin/categories/trends/:id/delete",
        destination: "/panel/admin/trending-categories?trend=:id",
        permanent: true,
      },
      {
        source: "/admin/categories/trends",
        destination: "/panel/admin/trending-categories",
        permanent: true,
      },
      {
        source: "/admin/regions/new",
        destination: "/panel/admin/regions?mode=create",
        permanent: true,
      },
      {
        source: "/admin/regions/provincesByCountry/:countryId",
        destination: "/regions/provincesByCountry/:countryId",
        permanent: true,
      },
      {
        source: "/admin/regions/citiesByProvince/:provinceId",
        destination: "/regions/citiesByProvince/:provinceId",
        permanent: true,
      },
      {
        source: "/admin/regions/:id/edit",
        destination: "/panel/admin/regions?region=:id",
        permanent: true,
      },
      {
        source: "/admin/regions/:id/delete",
        destination: "/panel/admin/regions?region=:id",
        permanent: true,
      },
      {
        source: "/admin/regions/:pageType",
        destination: "/panel/admin/regions?type=:pageType",
        permanent: true,
      },
      {
        source: "/admin/product-badges/create",
        destination: "/panel/admin/product-badges?mode=create",
        permanent: true,
      },
      {
        source: "/admin/product-badges/:id/edit",
        destination: "/panel/admin/product-badges?badge=:id",
        permanent: true,
      },
      {
        source: "/admin/product-badges/:id/delete",
        destination: "/panel/admin/product-badges?badge=:id",
        permanent: true,
      },
      {
        source: "/admin/product-badges/:id/content/create",
        destination: "/panel/admin/product-badges?badge=:id",
        permanent: true,
      },
      {
        source: "/admin/product-badges/:badge/content/:content/edit",
        destination: "/panel/admin/product-badges?badge=:badge",
        permanent: true,
      },
      {
        source: "/admin/product-badges/:badge/content/:content/delete",
        destination: "/panel/admin/product-badges?badge=:badge",
        permanent: true,
      },
      {
        source: "/admin/settings",
        destination: "/panel/admin/configuration",
        permanent: true,
      },
      {
        source: "/admin/settings/general",
        destination: "/panel/admin/configuration",
        permanent: true,
      },
      {
        source: "/admin/settings/personalization",
        destination: "/panel/admin/configuration",
        permanent: true,
      },
      {
        source: "/admin/themes",
        destination: "/panel/admin/configuration",
        permanent: true,
      },
      {
        source: "/blog/categories/:category",
        destination: "/blog?category=:category",
        permanent: true,
      },
      {
        source: "/research/:publicId/cite.:format(bib|ris|json)",
        destination: "/research/:publicId/citations/:format",
        permanent: true,
      },
    ];
  },
  async rewrites() {
    return {
      beforeFiles: [],
      afterFiles: [],
      fallback: [
        {
          source: "/:path*",
          destination: `${legacyOrigin}/:path*`,
        },
      ],
    };
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "X-Frame-Options", value: "DENY" },
          {
            key: "Permissions-Policy",
            value: "camera=(), microphone=(), geolocation=()",
          },
        ],
      },
    ];
  },
};

export default nextConfig;
