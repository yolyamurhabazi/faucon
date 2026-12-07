import type { NextRequest } from "next/server";

const apiBaseUrl = (process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081").replace(/\/$/, "");
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const safeRegionIdentifier = /^(?:[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
const safeCategoryIdentifier = /^(?:-?[1-9][0-9]{0,18}|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$/i;
const safeFilterIdentifier = safeCategoryIdentifier;
const safeTagIdentifier = safeCategoryIdentifier;
const safeTrendingCategoryIdentifier = safeCategoryIdentifier;
const safeStoreCategoryIdentifier = safeCategoryIdentifier;
const safeStoreHighlightIdentifier = safeCategoryIdentifier;
const safeStoreReviewIdentifier = safeCategoryIdentifier;
const safeStoreSellerIdentifier = safeCategoryIdentifier;
const safeStoreDiscountIdentifier = safeCategoryIdentifier;
const safeStoreProductIdentifier = safeCategoryIdentifier;
const safeJobCategoryIdentifier = safeCategoryIdentifier;
// Les deux referentiels d'offres partagent la meme forme de requete : le
// prefixe est le seul parametre, et aucun autre nom n'est accepte.
const jobReferentials = new Set(["job-employment-types", "job-experience-levels"]);
const storeOrderStatuses = new Set(["", "active", "refunded"]);
const storeOrderDeliveries = new Set(["", "available", "pending", "processing", "shipped", "delivered", "refunded", "cancelled"]);
const storeOrderSorts = new Set(["", "sold_at_asc", "sold_at_desc", "amount_asc", "amount_desc"]);
const storeProductSorts = new Set(["", "created_at_asc", "created_at_desc", "updated_at_asc", "updated_at_desc", "price_asc", "price_desc", "sales_asc", "sales_desc", "income_asc", "income_desc", "inventory_asc", "inventory_desc"]);
const storeProductStatuses = new Set(["", "active", "pending", "draft", "inactive"]);
const storeDiscountSorts = new Set(["", "percent_asc", "percent_desc", "created_at_asc", "created_at_desc", "expire_at_asc", "expire_at_desc"]);
const storePlacements = new Set(["featured", "top"]);
const statuses = new Set(["", "active", "completed", "expired", "revoked"]);
const sources = new Set(["", "purchase", "free", "manual", "gift", "bundle", "subscription", "installment"]);
const offlinePaymentStatuses = new Set(["", "submitted", "approved", "rejected", "refunded"]);
const taxClasses = new Set(["", "course", "bundle", "event_ticket", "digital_product", "physical_product"]);
const badgeTypes = new Set(["", "register_date", "course_count", "course_rate", "sale_count", "support_rate", "product_sale_count", "make_topic", "send_post_in_topic", "instructor_blog", "jobs_count"]);
const productBadgeContentTypes = new Set(["course", "bundle", "product", "blog_article", "upcoming_course", "event"]);
const regionKinds = new Set(["countries", "provinces", "cities", "districts"]);
interface RouteContext { params: Promise<{ path: string[] }>; }

export async function GET(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "configuration" && path[1] === "public") return proxy(request, "GET", "/api/v3/admin/configuration/public");
  if (path.length === 1 && path[0] === "accounts") {
    const input = request.nextUrl.searchParams;
    const search = (input.get("search") ?? "").trim(), status = input.get("status") ?? "", role = input.get("role") ?? "", verification = input.get("verification") ?? "", access = input.get("access") ?? "", suspension = input.get("suspension") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "active", "pending", "inactive"]).has(status) || (role !== "" && !/^[a-z][a-z0-9_]{2,63}$/.test(role)) || !new Set(["", "verified", "unverified"]).has(verification) || !new Set(["", "allowed", "blocked"]).has(access) || !new Set(["", "none", "scheduled", "active", "expired"]).has(suspension) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/accounts?${new URLSearchParams({ search, status, role, verification, access, suspension, page, per_page: "20" })}`);
  }
  if (path.length === 2 && path[0] === "accounts" && path[1] === "export") {
    const input = request.nextUrl.searchParams;
    const search = (input.get("search") ?? "").trim(), status = input.get("status") ?? "", role = input.get("role") ?? "", verification = input.get("verification") ?? "", access = input.get("access") ?? "", suspension = input.get("suspension") ?? "";
    if (search.length > 160 || !new Set(["", "active", "pending", "inactive"]).has(status) || (role !== "" && !/^[a-z][a-z0-9_]{2,63}$/.test(role)) || !new Set(["", "verified", "unverified"]).has(verification) || !new Set(["", "allowed", "blocked"]).has(access) || !new Set(["", "none", "scheduled", "active", "expired"]).has(suspension)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/accounts/export?${new URLSearchParams({ search, status, role, verification, access, suspension })}`);
  }
  if (path.length === 3 && path[0] === "accounts" && path[1] === "legacy" && /^[1-9][0-9]{0,18}$/.test(path[2])) return proxy(request, "GET", `/api/v3/admin/accounts/legacy/${path[2]}`);
  if (path.length === 3 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "badges") return proxy(request, "GET", `/api/v3/admin/account-badges/${path[1]}?locale=fr`);
  if (path.length === 2 && path[0] === "accounts" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/accounts/${path[1]}`);
  if (path.length === 1 && path[0] === "account-role-options") return proxy(request, "GET", "/api/v3/admin/account-role-options");
  if (path.length === 1 && path[0] === "account-editing-options") return proxy(request, "GET", "/api/v3/admin/account-editing-options");
  if (path.length === 1 && path[0] === "account-provisioning-options") return proxy(request, "GET", "/api/v3/admin/account-provisioning-options");
  if (path.length === 1 && path[0] === "account-groups") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), status = input.get("status") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "active", "inactive"]).has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/account-groups?${new URLSearchParams({ search, status, page, per_page: "12" })}`);
  }
  if (path.length === 2 && path[0] === "account-groups" && path[1] === "member-options") {
    const search = (request.nextUrl.searchParams.get("search") ?? "").trim();
    if (search.length > 160) return invalid();
    return proxy(request, "GET", `/api/v3/admin/account-groups/member-options?${new URLSearchParams({ search })}`);
  }
  if (path.length === 2 && path[0] === "account-groups" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/account-groups/${path[1]}`);
  if (path.length === 1 && path[0] === "login-sessions") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), source = input.get("source") ?? "", status = input.get("status") ?? "", from = input.get("from") ?? "", to = input.get("to") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "native", "legacy"]).has(source) || !new Set(["", "active", "revoked", "expired", "archived"]).has(status) || !validOptionalDate(from) || !validOptionalDate(to) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/login-sessions?${new URLSearchParams({ search, source, status, from, to, page, per_page: "20" })}`);
  }
  if (path.length === 2 && path[0] === "login-sessions" && path[1] === "export") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), source = input.get("source") ?? "", status = input.get("status") ?? "", from = input.get("from") ?? "", to = input.get("to") ?? "";
    if (search.length > 160 || !new Set(["", "native", "legacy"]).has(source) || !new Set(["", "active", "revoked", "expired", "archived"]).has(status) || !validOptionalDate(from) || !validOptionalDate(to)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/login-sessions/export?${new URLSearchParams({ search, source, status, from, to })}`);
  }
  if (path.length === 1 && path[0] === "account-deletion-requests") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), status = input.get("status") ?? "", from = input.get("from") ?? "", to = input.get("to") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "pending", "approved", "rejected", "canceled"]).has(status) || !validOptionalDate(from) || !validOptionalDate(to) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/account-deletion-requests?${new URLSearchParams({ search, status, from, to, page, per_page: "12" })}`);
  }
  if (path.length === 1 && path[0] === "instructor-applications") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), status = input.get("status") ?? "", role = input.get("role") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "draft", "pending", "pending_pay_package", "changes_requested", "accepted", "rejected", "withdrawn"]).has(status) || !new Set(["", "teacher", "organization"]).has(role) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/instructor-applications?${new URLSearchParams({ search, status, role, page, per_page: "12" })}`);
  }
  if (path.length === 2 && path[0] === "instructor-applications" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/instructor-applications/${path[1]}`);
  if (path.length === 4 && path[0] === "instructor-applications" && safeUUID.test(path[1]) && path[2] === "files" && safeUUID.test(path[3])) return proxy(request, "GET", `/api/v3/admin/instructor-applications/${path[1]}/files/${path[3]}`);
  if (path.length === 1 && path[0] === "ip-restrictions") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), type = input.get("type") ?? "", status = input.get("status") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "full_ip", "ip_range", "country"]).has(type) || !new Set(["", "active", "inactive"]).has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/ip-restrictions?${new URLSearchParams({ search, type, status, page, per_page: "12" })}`);
  }
  if (path.length === 1 && path[0] === "roles") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/roles?${new URLSearchParams({ search, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 1 && path[0] === "role-permissions") {
    const audience = request.nextUrl.searchParams.get("audience") ?? "";
    if (!new Set(["", "admin", "panel"]).has(audience)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/role-permissions?${new URLSearchParams({ audience })}`);
  }
  if (path.length === 2 && path[0] === "roles" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/roles/${path[1]}?locale=fr`);
  if (path.length === 1 && path[0] === "badges") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), type = input.get("type") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !badgeTypes.has(type) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/badges?${new URLSearchParams({ search, type, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "badges" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/badges/${path[1]}?locale=fr`);
  if (path.length === 1 && path[0] === "product-badges") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), enabled = input.get("enabled") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || !new Set(["", "true", "false"]).has(enabled) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/product-badges?${new URLSearchParams({ search, enabled, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "product-badges" && path[1] === "content-options") {
    const type = request.nextUrl.searchParams.get("type") ?? "", search = (request.nextUrl.searchParams.get("search") ?? "").trim();
    if (!productBadgeContentTypes.has(type) || search.length > 160) return invalid();
    return proxy(request, "GET", `/api/v3/admin/product-badges/content-options?${new URLSearchParams({ type, search, locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "product-badges" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/product-badges/${path[1]}?locale=fr`);
  if (path.length === 2 && path[0] === "regions" && regionKinds.has(path[1])) {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/regions/${path[1]}?${new URLSearchParams({ search, page, per_page: "12" })}`);
  }
  if (path.length === 2 && path[0] === "regions" && safeRegionIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/regions/${path[1]}`);
  if (path.length === 1 && path[0] === "categories") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), enabled = input.get("enabled") ?? "", page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || !new Set(["", "true", "false"]).has(enabled) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/categories?${new URLSearchParams({ search, enabled, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "categories" && path[1] === "parent-options") return proxy(request, "GET", "/api/v3/admin/categories/parent-options?locale=fr");
  if (path.length === 2 && path[0] === "categories" && safeCategoryIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/categories/${path[1]}?locale=fr`);
  if (path.length === 1 && path[0] === "course-filters") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), category = (input.get("category") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || (category !== "" && !safeFilterIdentifier.test(category)) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/course-filters?${new URLSearchParams({ search, category, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 1 && path[0] === "store-filters") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), category = (input.get("category") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || (category !== "" && !safeFilterIdentifier.test(category)) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-filters?${new URLSearchParams({ search, category, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 1 && path[0] === "store-specifications") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), category = (input.get("category") ?? "").trim(), page = input.get("page") ?? "1", inputType = (input.get("input_type") ?? "").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || (category !== "" && !safeFilterIdentifier.test(category)) || !/^[1-9][0-9]{0,5}$/.test(page) || !["", "textarea", "multi_value"].includes(inputType)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-specifications?${new URLSearchParams({ search, category, page, per_page: "12", locale: "fr", ...(inputType ? { input_type: inputType } : {}) })}`);
  }
  if (path.length === 2 && path[0] === "course-filters" && path[1] === "category-options") return proxy(request, "GET", "/api/v3/admin/course-filters/category-options?locale=fr");
  if (path.length === 2 && path[0] === "store-filters" && path[1] === "category-options") return proxy(request, "GET", "/api/v3/admin/store-filters/category-options?locale=fr");
  if (path.length === 2 && path[0] === "store-specifications" && path[1] === "category-options") return proxy(request, "GET", "/api/v3/admin/store-specifications/category-options?locale=fr");
  if (path.length === 2 && path[0] === "course-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/course-filters/${path[1]}?locale=fr`);
  if (path.length === 2 && path[0] === "store-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-filters/${path[1]}?locale=fr`);
  if (path.length === 2 && path[0] === "store-specifications" && safeFilterIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-specifications/${path[1]}?locale=fr`);
  if (path.length === 1 && path[0] === "store-reviews") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const status = (input.get("status") ?? "").trim(), product = (input.get("product") ?? "").trim();
    const from = (input.get("from") ?? "").trim(), to = (input.get("to") ?? "").trim();
    const validDate = (value: string) => value === "" || /^\d{4}-\d{2}-\d{2}$/.test(value);
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page) || !["", "pending", "active"].includes(status) || (product !== "" && !safeStoreReviewIdentifier.test(product)) || !validDate(from) || !validDate(to)) return invalid();
    const query = new URLSearchParams({ search, page, per_page: "12" });
    if (status) query.set("status", status);
    if (product) query.set("product", product);
    if (from) query.set("from", from);
    if (to) query.set("to", to);
    return proxy(request, "GET", `/api/v3/admin/store-reviews?${query}`);
  }
  if (path.length === 2 && path[0] === "store-reviews" && safeStoreReviewIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-reviews/${path[1]}`);
  if (path.length === 1 && path[0] === "store-sellers") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const role = (input.get("role") ?? "").trim(), group = (input.get("group") ?? "").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page) || (role !== "" && !/^[a-z][a-z0-9_]{1,63}$/.test(role)) || (group !== "" && !safeStoreSellerIdentifier.test(group))) return invalid();
    const query = new URLSearchParams({ search, page, per_page: "12" });
    if (role) query.set("role", role);
    if (group) query.set("group", group);
    return proxy(request, "GET", `/api/v3/admin/store-sellers?${query}`);
  }
  if (path.length === 2 && path[0] === "store-sellers" && path[1] === "filter-options") return proxy(request, "GET", "/api/v3/admin/store-sellers/filter-options");
  if (path.length === 1 && path[0] === "store-discounts") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const status = (input.get("status") ?? "").trim(), product = (input.get("product") ?? "").trim(), sort = (input.get("sort") ?? "").trim();
    const from = (input.get("from") ?? "").trim(), to = (input.get("to") ?? "").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page) || !["", "active", "inactive"].includes(status)
      || (product !== "" && !safeStoreDiscountIdentifier.test(product)) || !storeDiscountSorts.has(sort)
      || !validOptionalDate(from) || !validOptionalDate(to)) return invalid();
    const query = new URLSearchParams({ search, page, per_page: "10" });
    for (const [key, value] of [["status", status], ["product", product], ["sort", sort], ["from", from], ["to", to]] as const) {
      if (value) query.set(key, value);
    }
    return proxy(request, "GET", `/api/v3/admin/store-discounts?${query}`);
  }
  if ((path.length === 1 && path[0] === "store-products")
    || (path.length === 2 && path[0] === "store-products" && (path[1] === "in-house" || path[1] === "export"))) {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const category = (input.get("category") ?? "").trim(), status = (input.get("status") ?? "").trim();
    const creator = (input.get("creator") ?? "").trim(), sort = (input.get("sort") ?? "").trim();
    const discounted = (input.get("discounted") ?? "").trim(), inHouse = (input.get("in_house") ?? "").trim();
    const locale = (input.get("locale") ?? "fr").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)
      || (category !== "" && !safeStoreProductIdentifier.test(category)) || !storeProductStatuses.has(status)
      || (creator !== "" && !safeUUID.test(creator)) || !storeProductSorts.has(sort)
      || !["", "1"].includes(discounted) || !["", "1"].includes(inHouse)
      || !/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    const query = new URLSearchParams({ search, page, per_page: "10", locale });
    for (const [key, value] of [["category", category], ["status", status], ["creator", creator], ["sort", sort], ["discounted", discounted], ["in_house", inHouse]] as const) {
      if (value) query.set(key, value);
    }
    const suffix = path.length === 2 ? `/${path[1]}` : "";
    return proxy(request, "GET", `/api/v3/admin/store-products${suffix}?${query}`);
  }
  if (path.length === 1 && jobReferentials.has(path[0])) {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const locale = (input.get("locale") ?? "fr").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)
      || !/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/${path[0]}?${new URLSearchParams({ search, page, per_page: "10", locale })}`);
  }
  if (path.length === 2 && jobReferentials.has(path[0]) && safeJobCategoryIdentifier.test(path[1])) {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/${path[0]}/${path[1]}?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 1 && path[0] === "job-categories") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const locale = (input.get("locale") ?? "fr").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)
      || !/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/job-categories?${new URLSearchParams({ search, page, per_page: "10", locale })}`);
  }
  if (path.length === 2 && path[0] === "job-categories" && path[1] === "options") {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/job-categories/options?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 2 && path[0] === "job-categories" && safeJobCategoryIdentifier.test(path[1])) {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/job-categories/${path[1]}?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 1 && path[0] === "store-settings") return proxy(request, "GET", "/api/v3/admin/store-settings");
  if (path.length === 2 && path[0] === "store-settings" && path[1] === "featured-products") {
    const search = (request.nextUrl.searchParams.get("search") ?? "").trim();
    if (search.length > 160) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-settings/featured-products?${new URLSearchParams({ search })}`);
  }
  if ((path.length === 1 && path[0] === "store-orders")
    || (path.length === 2 && path[0] === "store-orders" && (path[1] === "in-house" || path[1] === "export"))) {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    const status = (input.get("status") ?? "").trim(), delivery = (input.get("delivery") ?? "").trim();
    const seller = (input.get("seller") ?? "").trim(), sort = (input.get("sort") ?? "").trim();
    const from = (input.get("from") ?? "").trim(), to = (input.get("to") ?? "").trim();
    const inHouse = (input.get("in_house") ?? "").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)
      || !storeOrderStatuses.has(status) || !storeOrderDeliveries.has(delivery) || !storeOrderSorts.has(sort)
      || (seller !== "" && !safeUUID.test(seller)) || !validOptionalDate(from) || !validOptionalDate(to)
      || !["", "1"].includes(inHouse)) return invalid();
    const query = new URLSearchParams({ search, page, per_page: "10" });
    for (const [key, value] of [["status", status], ["delivery", delivery], ["seller", seller], ["sort", sort], ["from", from], ["to", to], ["in_house", inHouse]] as const) {
      if (value) query.set(key, value);
    }
    const suffix = path.length === 2 ? `/${path[1]}` : "";
    return proxy(request, "GET", `/api/v3/admin/store-orders${suffix}?${query}`);
  }
  if (path.length === 3 && path[0] === "store-orders" && safeUUID.test(path[1]) && path[2] === "invoice") return proxy(request, "GET", `/api/v3/admin/store-orders/${path[1]}/invoice`);
  if (path.length === 2 && path[0] === "store-orders" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-orders/${path[1]}`);
  if (path.length === 2 && path[0] === "store-products" && path[1] === "form-options") {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-products/form-options?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 3 && path[0] === "store-products" && (path[1] === "category-filters" || path[1] === "category-specifications") && safeStoreProductIdentifier.test(path[2])) {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-products/${path[1]}/${path[2]}?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 2 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1])) {
    const locale = (request.nextUrl.searchParams.get("locale") ?? "fr").trim();
    if (!/^[a-z]{2,3}(-[a-z0-9]{2,8})*$/.test(locale)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-products/${path[1]}?${new URLSearchParams({ locale })}`);
  }
  if (path.length === 2 && path[0] === "store-discounts" && path[1] === "product-options") {
    const search = (request.nextUrl.searchParams.get("search") ?? "").trim();
    if (search.length > 160) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-discounts/product-options?${new URLSearchParams({ search })}`);
  }
  if (path.length === 2 && path[0] === "store-discounts" && safeStoreDiscountIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-discounts/${path[1]}`);
  if (path.length === 1 && path[0] === "tags") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/tags?${new URLSearchParams({ search, page, per_page: "12" })}`);
  }
  if (path.length === 2 && path[0] === "tags" && safeTagIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/tags/${path[1]}`);
  if (path.length === 1 && path[0] === "trending-categories") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/trending-categories?${new URLSearchParams({ search, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "trending-categories" && path[1] === "category-options") return proxy(request, "GET", "/api/v3/admin/trending-categories/category-options?locale=fr");
  if (path.length === 2 && path[0] === "trending-categories" && safeTrendingCategoryIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/trending-categories/${path[1]}?locale=fr`);
  if (path.length === 1 && path[0] === "store-categories") {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1", enabled = (input.get("enabled") ?? "").trim();
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page) || !["", "true", "false", "1", "0"].includes(enabled)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-categories?${new URLSearchParams({ search, page, per_page: "12", locale: "fr", ...(enabled ? { enabled } : {}) })}`);
  }
  if (path.length === 2 && path[0] === "store-categories" && path[1] === "parent-options") return proxy(request, "GET", "/api/v3/admin/store-categories/parent-options?locale=fr");
  if (path.length === 2 && path[0] === "store-categories" && safeStoreCategoryIdentifier.test(path[1])) return proxy(request, "GET", `/api/v3/admin/store-categories/${path[1]}?locale=fr`);
  if (path.length === 2 && path[0] === "store-highlights" && storePlacements.has(path[1])) {
    const input = request.nextUrl.searchParams, search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/store-highlights/${path[1]}?${new URLSearchParams({ search, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 3 && path[0] === "store-highlights" && storePlacements.has(path[1]) && path[2] === "category-options") return proxy(request, "GET", `/api/v3/admin/store-highlights/${path[1]}/category-options?locale=fr`);
  if (path.length === 3 && path[0] === "store-highlights" && storePlacements.has(path[1]) && safeStoreHighlightIdentifier.test(path[2])) return proxy(request, "GET", `/api/v3/admin/store-highlights/${path[1]}/${path[2]}?locale=fr`);
  if (path.length === 2 && path[0] === "operations" && path[1] === "health") return proxy(request, "GET", "/api/v3/admin/operations/health");
  if (path.length === 1 && path[0] === "enrollments") {
    const input = request.nextUrl.searchParams;
    const status = input.get("status") ?? "", source = input.get("source") ?? "", search = (input.get("search") ?? "").trim(), course = (input.get("course") ?? "").trim(), page = input.get("page") ?? "1";
    if (!statuses.has(status) || !sources.has(source) || search.length > 255 || course.length > 128 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    const query = new URLSearchParams({ status, source, search, course, page, per_page: "12", locale: "fr" });
    return proxy(request, "GET", `/api/v3/admin/enrollments?${query}`);
  }
  if (path.length === 2 && path[0] === "enrollments" && path[1] === "options") {
    const kind = request.nextUrl.searchParams.get("kind") ?? "", search = (request.nextUrl.searchParams.get("search") ?? "").trim();
    if (!new Set(["accounts", "courses"]).has(kind) || search.length > 255) return invalid();
    return proxy(request, "GET", `/api/v3/admin/enrollments/options?${new URLSearchParams({ kind, search, locale: "fr" })}`);
  }
  if (path.length === 1 && path[0] === "offline-payment-accounts") return proxy(request, "GET", "/api/v3/admin/offline-payment-accounts?locale=fr");
  if (path.length === 2 && path[0] === "products" && path[1] === "moderation") {
    const input = request.nextUrl.searchParams;
    const search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (search.length > 200 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/products/moderation?${new URLSearchParams({ search, page, per_page: "12", locale: "fr" })}`);
  }
  if (path.length === 1 && path[0] === "discount-codes") {
    const input = request.nextUrl.searchParams;
    const status = input.get("status") ?? "", search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (!new Set(["", "active", "inactive"]).has(status) || search.length > 160 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/discount-codes?${new URLSearchParams({ status, search, page })}`);
  }
  if (path.length === 1 && path[0] === "offline-payments") {
    const input = request.nextUrl.searchParams;
    const status = input.get("status") ?? "", search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (!offlinePaymentStatuses.has(status) || search.length > 255 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/offline-payments?${new URLSearchParams({ status, search, page, locale: "fr" })}`);
  }
  if (path.length === 2 && path[0] === "financial" && path[1] === "transactions") {
    const input = request.nextUrl.searchParams;
    const currency = (input.get("currency") ?? "").toUpperCase(), eventType = input.get("event_type") ?? "", search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if ((currency && !/^[A-Z]{3}$/.test(currency)) || !new Set(["", "payment_captured", "refund_completed", "payout_completed"]).has(eventType) || search.length > 128 || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/financial/transactions?${new URLSearchParams({ currency, event_type: eventType, search, page })}`);
  }
  if (path.length === 1 && path[0] === "payment-reconciliations") {
    const input = request.nextUrl.searchParams;
    const provider = (input.get("provider") ?? "").trim().toLowerCase(), status = input.get("status") ?? "", page = input.get("page") ?? "1";
    if ((provider && !/^[a-z0-9][a-z0-9_-]{0,63}$/.test(provider)) || !new Set(["", "balanced", "review_required"]).has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/payment-reconciliations?${new URLSearchParams({ provider, status, page })}`);
  }
  if (path.length === 2 && path[0] === "payment-reconciliations" && safeUUID.test(path[1])) return proxy(request, "GET", `/api/v3/admin/payment-reconciliations/${path[1]}`);
  if (path.length === 1 && path[0] === "payouts") {
    const input = request.nextUrl.searchParams;
    const status = input.get("status") ?? "", currency = (input.get("currency") ?? "").toUpperCase(), search = (input.get("search") ?? "").trim(), page = input.get("page") ?? "1";
    if (!new Set(["", "requested", "completed", "rejected"]).has(status) || (currency && !/^[A-Z]{3}$/.test(currency)) || search.length > 160 || /[\r\n\0]/.test(search) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/payouts?${new URLSearchParams({ status, currency, search, page })}`);
  }
  if (path.length === 1 && path[0] === "tax-rules") {
    const input = request.nextUrl.searchParams;
    const country = (input.get("country") ?? "").toUpperCase(), taxClass = input.get("tax_class") ?? "", status = input.get("status") ?? "", page = input.get("page") ?? "1";
    if ((country && !/^[A-Z]{2}$/.test(country)) || !taxClasses.has(taxClass) || !new Set(["", "active", "inactive"]).has(status) || !/^[1-9][0-9]{0,5}$/.test(page)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/tax-rules?${new URLSearchParams({ country, tax_class: taxClass, status, page })}`);
  }
  if (path.length === 1 && path[0] === "tax-summary") {
    const input = request.nextUrl.searchParams;
    const currency = (input.get("currency") ?? "").toUpperCase(), start = input.get("start") ?? "", end = input.get("end") ?? "";
    if (!/^[A-Z]{3}$/.test(currency) || !validDateTime(start) || !validDateTime(end)) return invalid();
    return proxy(request, "GET", `/api/v3/admin/tax-summary?${new URLSearchParams({ currency, start, end })}`);
  }
  return notFound();
}

export async function POST(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 3 && path[0] === "store-orders" && safeUUID.test(path[1]) && path[2] === "refund") return proxy(request, "POST", `/api/v3/admin/store-orders/${path[1]}/refund`, 4_096);
  if (path.length === 1 && path[0] === "job-categories") return proxy(request, "POST", "/api/v3/admin/job-categories", 131_072);
  if (path.length === 1 && jobReferentials.has(path[0])) return proxy(request, "POST", `/api/v3/admin/${path[0]}`, 8_192);
  if (path.length === 1 && path[0] === "store-products") return proxy(request, "POST", "/api/v3/admin/store-products", 262_144);
  if (path.length === 3 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1]) && path[2] === "faqs") return proxy(request, "POST", `/api/v3/admin/store-products/${path[1]}/faqs`, 65_536);
  if (path.length === 1 && path[0] === "store-discounts") return proxy(request, "POST", "/api/v3/admin/store-discounts", 8_192);
  if (path.length === 1 && path[0] === "accounts") return proxy(request, "POST", "/api/v3/admin/accounts", 32_768);
  if (path.length === 3 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "revoke-sessions") return proxy(request, "POST", `/api/v3/admin/accounts/${path[1]}/revoke-sessions`, 1_024);
  if (path.length === 3 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "badges") return proxy(request, "POST", `/api/v3/admin/account-badges/${path[1]}`, 2_048);
  if (path.length === 1 && path[0] === "roles") return proxy(request, "POST", "/api/v3/admin/roles", 131_072);
  if (path.length === 1 && path[0] === "badges") return proxy(request, "POST", "/api/v3/admin/badges", 32_768);
  if (path.length === 1 && path[0] === "product-badges") return proxy(request, "POST", "/api/v3/admin/product-badges", 16_384);
  if (path.length === 1 && path[0] === "regions") return proxy(request, "POST", "/api/v3/admin/regions", 16_384);
  if (path.length === 1 && path[0] === "categories") return proxy(request, "POST", "/api/v3/admin/categories", 65_536);
  if (path.length === 1 && path[0] === "course-filters") return proxy(request, "POST", "/api/v3/admin/course-filters", 65_536);
  if (path.length === 1 && path[0] === "store-filters") return proxy(request, "POST", "/api/v3/admin/store-filters", 65_536);
  if (path.length === 1 && path[0] === "store-specifications") return proxy(request, "POST", "/api/v3/admin/store-specifications", 65_536);
  if (path.length === 1 && path[0] === "tags") return proxy(request, "POST", "/api/v3/admin/tags", 4_096);
  if (path.length === 1 && path[0] === "trending-categories") return proxy(request, "POST", "/api/v3/admin/trending-categories?locale=fr", 4_096);
  if (path.length === 1 && path[0] === "store-categories") return proxy(request, "POST", "/api/v3/admin/store-categories?locale=fr", 65_536);
  if (path.length === 2 && path[0] === "store-highlights" && storePlacements.has(path[1])) return proxy(request, "POST", `/api/v3/admin/store-highlights/${path[1]}?locale=fr`, 8_192);
  if (path.length === 3 && path[0] === "product-badges" && safeUUID.test(path[1]) && path[2] === "contents") return proxy(request, "POST", `/api/v3/admin/product-badges/${path[1]}/contents`, 4_096);
  if (path.length === 1 && path[0] === "account-groups") return proxy(request, "POST", "/api/v3/admin/account-groups", 65_536);
  if (path.length === 3 && path[0] === "login-sessions" && safeUUID.test(path[1]) && path[2] === "revoke") return proxy(request, "POST", `/api/v3/admin/login-sessions/${path[1]}/revoke`, 1_024);
  if (path.length === 3 && path[0] === "account-deletion-requests" && safeUUID.test(path[1]) && path[2] === "decision") return proxy(request, "POST", `/api/v3/admin/account-deletion-requests/${path[1]}/decision`, 4_096);
  if (path.length === 3 && path[0] === "instructor-applications" && safeUUID.test(path[1]) && new Set(["accept", "request-changes", "reject"]).has(path[2])) return proxy(request, "POST", `/api/v3/admin/instructor-applications/${path[1]}/${path[2]}`, 8_192);
  if (path.length === 1 && path[0] === "ip-restrictions") return proxy(request, "POST", "/api/v3/admin/ip-restrictions", 8_192);
  if (path.length === 1 && path[0] === "enrollments") return proxy(request, "POST", "/api/v3/admin/enrollments", 16_384);
  if (path.length === 3 && path[0] === "enrollments" && safeUUID.test(path[1]) && new Set(["revoke", "restore"]).has(path[2])) return proxy(request, "POST", `/api/v3/admin/enrollments/${path[1]}/${path[2]}`, 16_384);
  if (path.length === 1 && path[0] === "offline-payment-accounts") return proxy(request, "POST", "/api/v3/admin/offline-payment-accounts", 24_576);
  if (path.length === 1 && path[0] === "discount-codes") return proxy(request, "POST", "/api/v3/admin/discount-codes", 32_768);
  if (path.length === 3 && path[0] === "products" && safeUUID.test(path[1]) && path[2] === "moderate") return proxy(request, "POST", `/api/v3/admin/products/${path[1]}/moderate`, 8_192);
  if (path.length === 3 && path[0] === "offline-payments" && safeUUID.test(path[1]) && new Set(["approve", "reject", "refund"]).has(path[2])) return proxy(request, "POST", `/api/v3/admin/offline-payments/${path[1]}/${path[2]}`, 8_192);
  if (path.length === 1 && path[0] === "payment-reconciliations") return proxy(request, "POST", "/api/v3/admin/payment-reconciliations", 524_288);
  if (path.length === 3 && path[0] === "payouts" && safeUUID.test(path[1]) && new Set(["complete", "reject"]).has(path[2])) return proxy(request, "POST", `/api/v3/admin/payouts/${path[1]}/${path[2]}`, 8_192);
  if (path.length === 1 && path[0] === "tax-rules") return proxy(request, "POST", "/api/v3/admin/tax-rules", 12_288);
  return notFound();
}

export async function PATCH(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "job-categories" && safeJobCategoryIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/job-categories/${path[1]}`, 131_072);
  if (path.length === 2 && jobReferentials.has(path[0]) && safeJobCategoryIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/${path[0]}/${path[1]}`, 8_192);
  if (path.length === 1 && path[0] === "store-settings") return proxy(request, "PATCH", "/api/v3/admin/store-settings", 8_192);
  if (path.length === 3 && path[0] === "store-orders" && safeUUID.test(path[1]) && path[2] === "tracking-code") return proxy(request, "PATCH", `/api/v3/admin/store-orders/${path[1]}/tracking-code`, 4_096);
  if (path.length === 2 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/store-products/${path[1]}`, 1_048_576);
  if (path.length === 3 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1]) && path[2] === "status") return proxy(request, "PATCH", `/api/v3/admin/store-products/${path[1]}/status`, 8_192);
  if (path.length === 4 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1]) && path[2] === "faqs" && safeStoreProductIdentifier.test(path[3])) return proxy(request, "PATCH", `/api/v3/admin/store-products/${path[1]}/faqs/${path[3]}`, 65_536);
  if (path.length === 2 && path[0] === "store-discounts" && safeStoreDiscountIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/store-discounts/${path[1]}`, 8_192);
  if (path.length === 2 && path[0] === "configuration" && path[1] === "public") return proxy(request, "PATCH", "/api/v3/admin/configuration/public", 262_144);
  if (path.length === 3 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "profile") return proxy(request, "PATCH", `/api/v3/admin/accounts/${path[1]}/profile`, 32_768);
  if (path.length === 3 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "suspension") return proxy(request, "PATCH", `/api/v3/admin/accounts/${path[1]}/suspension`, 8_192);
  if (path.length === 2 && path[0] === "accounts" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/accounts/${path[1]}`, 16_384);
  if (path.length === 2 && path[0] === "roles" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/roles/${path[1]}`, 131_072);
  if (path.length === 2 && path[0] === "badges" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/badges/${path[1]}`, 32_768);
  if (path.length === 2 && path[0] === "product-badges" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/product-badges/${path[1]}`, 16_384);
  if (path.length === 2 && path[0] === "regions" && safeRegionIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/regions/${path[1]}`, 16_384);
  if (path.length === 2 && path[0] === "categories" && safeCategoryIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/categories/${path[1]}`, 65_536);
  if (path.length === 2 && path[0] === "course-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/course-filters/${path[1]}`, 65_536);
  if (path.length === 2 && path[0] === "store-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/store-filters/${path[1]}`, 65_536);
  if (path.length === 2 && path[0] === "store-specifications" && safeFilterIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/store-specifications/${path[1]}`, 65_536);
  if (path.length === 3 && path[0] === "store-reviews" && safeStoreReviewIdentifier.test(path[1]) && path[2] === "status") return proxy(request, "PATCH", `/api/v3/admin/store-reviews/${path[1]}/status`, 2_048);
  if (path.length === 2 && path[0] === "tags" && safeTagIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/tags/${path[1]}`, 4_096);
  if (path.length === 2 && path[0] === "trending-categories" && safeTrendingCategoryIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/trending-categories/${path[1]}?locale=fr`, 4_096);
  if (path.length === 2 && path[0] === "store-categories" && safeStoreCategoryIdentifier.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/store-categories/${path[1]}?locale=fr`, 65_536);
  if (path.length === 3 && path[0] === "store-highlights" && storePlacements.has(path[1]) && safeStoreHighlightIdentifier.test(path[2])) return proxy(request, "PATCH", `/api/v3/admin/store-highlights/${path[1]}/${path[2]}?locale=fr`, 8_192);
  if (path.length === 2 && path[0] === "account-groups" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/account-groups/${path[1]}`, 65_536);
  if (path.length === 2 && path[0] === "ip-restrictions" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/ip-restrictions/${path[1]}`, 8_192);
  if (path.length === 3 && path[0] === "enrollments" && safeUUID.test(path[1]) && path[2] === "access") return proxy(request, "PATCH", `/api/v3/admin/enrollments/${path[1]}/access`, 16_384);
  if (path.length === 2 && path[0] === "discount-codes" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/discount-codes/${path[1]}`, 32_768);
  if (path.length === 2 && path[0] === "tax-rules" && safeUUID.test(path[1])) return proxy(request, "PATCH", `/api/v3/admin/tax-rules/${path[1]}`, 12_288);
  return notFound();
}

export async function PUT(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "store-settings" && path[1] === "featured-products") return proxy(request, "PUT", "/api/v3/admin/store-settings/featured-products", 16_384);
  if (path.length === 3 && path[0] === "account-groups" && safeUUID.test(path[1]) && path[2] === "quotas") return proxy(request, "PUT", `/api/v3/admin/account-groups/${path[1]}/quotas`, 16_384);
  return notFound();
}

export async function DELETE(request: NextRequest, context: RouteContext) {
  const path = (await context.params).path;
  if (path.length === 2 && path[0] === "job-categories" && safeJobCategoryIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/job-categories/${path[1]}`, 2_048);
  if (path.length === 2 && jobReferentials.has(path[0]) && safeJobCategoryIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/${path[0]}/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-products/${path[1]}`, 2_048);
  if (path.length === 4 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1]) && path[2] === "faqs" && safeStoreProductIdentifier.test(path[3])) return proxy(request, "DELETE", `/api/v3/admin/store-products/${path[1]}/faqs/${path[3]}`, 1_024);
  if (path.length === 4 && path[0] === "store-products" && safeStoreProductIdentifier.test(path[1]) && path[2] === "files" && safeStoreProductIdentifier.test(path[3])) return proxy(request, "DELETE", `/api/v3/admin/store-products/${path[1]}/files/${path[3]}`, 1_024);
  if (path.length === 2 && path[0] === "store-discounts" && safeStoreDiscountIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-discounts/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "roles" && safeUUID.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/roles/${path[1]}`, 2_048);
  if (path.length === 4 && path[0] === "accounts" && safeUUID.test(path[1]) && path[2] === "badges" && safeUUID.test(path[3])) return proxy(request, "DELETE", `/api/v3/admin/account-badges/${path[1]}/${path[3]}`, 1_024);
  if (path.length === 2 && path[0] === "badges" && safeUUID.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/badges/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "product-badges" && safeUUID.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/product-badges/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "regions" && safeRegionIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/regions/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "categories" && safeCategoryIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/categories/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "course-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/course-filters/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "store-filters" && safeFilterIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-filters/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "store-specifications" && safeFilterIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-specifications/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "store-reviews" && safeStoreReviewIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-reviews/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "tags" && safeTagIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/tags/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "trending-categories" && safeTrendingCategoryIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/trending-categories/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "store-categories" && safeStoreCategoryIdentifier.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/store-categories/${path[1]}`, 2_048);
  if (path.length === 3 && path[0] === "store-highlights" && storePlacements.has(path[1]) && safeStoreHighlightIdentifier.test(path[2])) return proxy(request, "DELETE", `/api/v3/admin/store-highlights/${path[1]}/${path[2]}`, 2_048);
  if (path.length === 4 && path[0] === "product-badges" && safeUUID.test(path[1]) && path[2] === "contents" && safeUUID.test(path[3])) return proxy(request, "DELETE", `/api/v3/admin/product-badges/${path[1]}/contents/${path[3]}`, 1_024);
  if (path.length === 2 && path[0] === "account-groups" && safeUUID.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/account-groups/${path[1]}`, 2_048);
  if (path.length === 2 && path[0] === "ip-restrictions" && safeUUID.test(path[1])) return proxy(request, "DELETE", `/api/v3/admin/ip-restrictions/${path[1]}`, 2_048);
  return notFound();
}

async function proxy(request: NextRequest, method: "GET" | "POST" | "PATCH" | "PUT" | "DELETE", upstreamPath: string, maximumBytes = 8_192) {
  const length = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(length) && length > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const rawBody = method === "GET" ? "" : await request.text();
  if (rawBody && new TextEncoder().encode(rawBody).byteLength > maximumBytes) return Response.json({ success: false, error: { code: "payload_too_large", message: "The request is too large." } }, { status: 413 });
  const headers = new Headers({ Accept: "application/json", "Accept-Language": request.headers.get("accept-language") ?? "fr" });
  const cookie = request.headers.get("cookie"), csrf = request.headers.get("x-csrf-token"), key = request.headers.get("idempotency-key");
  if (cookie) headers.set("Cookie", cookie);
  if (csrf) headers.set("X-CSRF-Token", csrf);
  if (key && safeUUID.test(key)) headers.set("Idempotency-Key", key);
  if (rawBody) headers.set("Content-Type", "application/json");
  const forwardedFor = process.env.LMS_FORWARD_CLIENT_IP === "true" ? request.headers.get("x-forwarded-for") : null;
  if (forwardedFor) headers.set("X-Forwarded-For", forwardedFor);
  try {
    const upstream = await fetch(`${apiBaseUrl}${upstreamPath}`, { method, body: rawBody || undefined, headers, cache: "no-store", signal: AbortSignal.timeout(15_000) });
    const responseHeaders = new Headers({ "Cache-Control": "private, no-store", "Content-Type": upstream.headers.get("content-type") ?? "application/json; charset=utf-8" });
    const disposition = upstream.headers.get("content-disposition");
    if (disposition) responseHeaders.set("Content-Disposition", disposition);
    return new Response(await upstream.arrayBuffer(), { status: upstream.status, headers: responseHeaders });
  } catch {
    return Response.json({ success: false, error: { code: "service_unavailable", message: "Administration is temporarily unavailable." } }, { status: 503, headers: { "Cache-Control": "no-store", "Retry-After": "5" } });
  }
}

function invalid() { return Response.json({ success: false, error: { code: "validation_failed", message: "Invalid enrollment administration request." } }, { status: 422, headers: { "Cache-Control": "no-store" } }); }
function notFound() { return Response.json({ success: false, error: { code: "not_found", message: "Administrator route not found." } }, { status: 404, headers: { "Cache-Control": "no-store" } }); }
function validDateTime(value: string) { const parsed = Date.parse(value); return value.length <= 40 && Number.isFinite(parsed); }
function validOptionalDate(value: string) { return value === "" || /^\d{4}-\d{2}-\d{2}$/.test(value); }
