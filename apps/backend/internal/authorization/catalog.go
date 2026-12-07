// Package authorization turns the API contract into an explicit, reviewable
// authorization matrix. The matrix is deliberately independent from the UI:
// Go remains the authority for sessions, permissions and resource ownership.
package authorization

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

type Access string

const (
	AccessPublic        Access = "public"
	AccessAnonymous     Access = "anonymous_challenge"
	AccessSession       Access = "session"
	AccessVerified      Access = "verified_session"
	AccessPermission    Access = "permission"
	AccessAdministrator Access = "administrator"
	AccessResource      Access = "resource_policy"
	AccessSignedWebhook Access = "signed_webhook"
)

// Policy is the effective server-side policy for one HTTP operation.
// Permission and ResourceGuard can be combined: the caller must then satisfy
// both the imported Laravel permission and the resource-level invariant.
type Policy struct {
	Method        string `json:"method"`
	Path          string `json:"path"`
	OperationID   string `json:"operation_id"`
	Access        Access `json:"access"`
	Session       bool   `json:"session"`
	Verified      bool   `json:"verified_contact"`
	CSRF          bool   `json:"csrf"`
	Administrator bool   `json:"administrator"`
	Permission    string `json:"permission,omitempty"`
	ResourceGuard string `json:"resource_guard,omitempty"`
}

type openAPIDocument struct {
	Paths map[string]map[string]openAPIOperation `json:"paths"`
}

type openAPIOperation struct {
	OperationID string                `json:"operationId"`
	Security    []map[string][]string `json:"security"`
}

var httpMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true,
}

// FromOpenAPI expands the compact policy rules below to a complete
// route-by-route matrix and verifies that OpenAPI advertises the same cookie
// and CSRF requirements. A new operation therefore fails the audit until its
// access policy is classified.
func FromOpenAPI(reader io.Reader) ([]Policy, error) {
	var document openAPIDocument
	decoder := json.NewDecoder(reader)
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("decode OpenAPI authorization contract: %w", err)
	}
	if len(document.Paths) == 0 {
		return nil, errors.New("OpenAPI contract contains no paths")
	}

	policies := make([]Policy, 0, len(document.Paths))
	for path, pathItem := range document.Paths {
		if !strings.HasPrefix(path, "/api/v3/") {
			continue
		}
		for method, operation := range pathItem {
			method = strings.ToLower(method)
			if !httpMethods[method] {
				continue
			}
			policy, err := classify(strings.ToUpper(method), path, operation.OperationID)
			if err != nil {
				return nil, err
			}
			if err := validateAdvertisedSecurity(policy, operation.Security); err != nil {
				return nil, err
			}
			policies = append(policies, policy)
		}
	}
	sort.Slice(policies, func(i, j int) bool {
		if policies[i].Path == policies[j].Path {
			return policies[i].Method < policies[j].Method
		}
		return policies[i].Path < policies[j].Path
	})
	return policies, nil
}

func classify(method, path, operationID string) (Policy, error) {
	policy := Policy{Method: method, Path: path, OperationID: operationID}
	if strings.TrimSpace(operationID) == "" {
		return Policy{}, fmt.Errorf("authorization policy %s %s has no operationId", method, path)
	}

	if isAnonymousChallenge(path) {
		policy.Access = AccessAnonymous
		return policy, nil
	}
	if strings.HasPrefix(path, "/api/v3/webhooks/") {
		policy.Access = AccessSignedWebhook
		policy.ResourceGuard = "provider_signature_and_event_id"
		return policy, nil
	}
	if isPublic(path, method) {
		policy.Access = AccessPublic
		return policy, nil
	}

	policy.Session = true
	policy.CSRF = method != http.MethodGet
	policy.Verified = !strings.HasPrefix(path, "/api/v3/auth/")
	policy.Permission = routePermission(method, path)
	policy.Administrator = strings.HasPrefix(path, "/api/v3/admin/")
	policy.ResourceGuard = resourceGuard(path)

	switch {
	case policy.Administrator:
		policy.Access = AccessAdministrator
	case policy.Permission != "":
		policy.Access = AccessPermission
	case policy.ResourceGuard != "":
		policy.Access = AccessResource
	case policy.Verified:
		policy.Access = AccessVerified
	default:
		policy.Access = AccessSession
	}
	return policy, nil
}

func isAnonymousChallenge(path string) bool {
	switch path {
	case "/api/v3/auth/login", "/api/v3/auth/register", "/api/v3/auth/email/request",
		"/api/v3/auth/email/verify", "/api/v3/auth/password/forgot",
		"/api/v3/auth/password/reset", "/api/v3/auth/mfa/login":
		return true
	default:
		return false
	}
}

func isPublic(path, method string) bool {
	if path == "/api/v3/access/check" && method == http.MethodGet {
		return true
	}
	if path == "/api/v3/contact" && (method == http.MethodGet || method == http.MethodPost) {
		return true
	}
	if method != http.MethodGet {
		return false
	}
	for _, prefix := range []string{
		"/api/v3/configuration/public",
		"/api/v3/courses", "/api/v3/research", "/api/v3/projects",
		"/api/v3/bundles",
		"/api/v3/blog",
		"/api/v3/forums",
		"/api/v3/events",
		"/api/v3/meeting-packages",
		"/api/v3/startups", "/api/v3/profiles", "/api/v3/freelancers",
		"/api/v3/instructors", "/api/v3/organizations", "/api/v3/people/",
		"/api/v3/jobs", "/api/v3/products", "/api/v3/certificates/",
		"/api/v3/credentials/",
		"/api/v3/avatars/",
		"/api/v3/landings/",
		"/api/v3/regions/",
		"/api/v3/social/", "/api/v3/search",
	} {
		if strings.HasPrefix(path, prefix) {
			// Product file downloads are entitlement-protected, not catalogue reads.
			if strings.Contains(path, "/files/") && strings.HasSuffix(path, "/download") {
				return false
			}
			return true
		}
	}
	return false
}

func routePermission(method, path string) string {
	if permission, ok := exactPermissions[method+" "+path]; ok {
		return permission
	}
	switch {
	case strings.HasPrefix(path, "/api/v3/instructor/courses/") || path == "/api/v3/instructor/courses":
		if strings.Contains(path, "/report") {
			return ""
		}
		return "panel_webinars_create"
	case strings.HasPrefix(path, "/api/v3/me/conversations") || strings.HasPrefix(path, "/api/v3/me/messaging/"):
		return "panel_professional_messages"
	case strings.HasPrefix(path, "/api/v3/me/notifications"):
		return "panel_notifications_lists"
	case strings.HasPrefix(path, "/api/v3/me/meeting-bookings/reservations"):
		return "panel_meetings_my_reservation"
	case strings.HasPrefix(path, "/api/v3/me/meeting-bookings/requests"):
		return "panel_meetings_requests"
	case strings.HasPrefix(path, "/api/v3/me/meeting-package-sales/sold"):
		return "panel_meetings_settings"
	case strings.HasPrefix(path, "/api/v3/me/meeting-package-sales/purchased"):
		return "panel_meetings_my_reservation"
	case strings.HasPrefix(path, "/api/v3/me/meeting-packages"):
		return "panel_meetings_settings"
	case strings.HasPrefix(path, "/api/v3/me/meeting-settings"):
		return "panel_meetings_settings"
	case strings.HasPrefix(path, "/api/v3/me/impact/"):
		return "panel_professional_impact"
	case strings.HasPrefix(path, "/api/v3/me/network"):
		return "panel_professional_network"
	case strings.HasPrefix(path, "/api/v3/social/") && method != http.MethodGet:
		return "panel_professional_network"
	case strings.HasPrefix(path, "/api/v3/me/projects"):
		return "panel_professional_projects"
	case strings.HasPrefix(path, "/api/v3/me/startups/programs") || strings.Contains(path, "/mentorship-sessions"):
		return "panel_startups_incubation"
	case strings.HasPrefix(path, "/api/v3/me/startups") && method != http.MethodGet:
		return "panel_startups_manage"
	case path == "/api/v3/me/startups":
		return "panel_startups"
	case path == "/api/v3/me/freelance":
		return "panel_freelance"
	case strings.Contains(path, "/freelance/missions"):
		return "panel_freelance_missions"
	case strings.Contains(path, "/freelance/services"):
		return "panel_freelance_services"
	case strings.Contains(path, "/freelance/proposals"):
		return "panel_freelance_proposals"
	case strings.Contains(path, "/freelance/contracts"):
		return "panel_freelance_contracts"
	}
	return ""
}

var exactPermissions = map[string]string{
	"GET /api/v3/admin/accounts":                                                 "admin_users_list",
	"POST /api/v3/admin/accounts":                                                "admin_users_create",
	"GET /api/v3/admin/accounts/export":                                          "admin_users_export_excel",
	"GET /api/v3/admin/account-role-options":                                     "admin_users_edit",
	"GET /api/v3/admin/account-editing-options":                                  "admin_users_edit",
	"GET /api/v3/admin/account-provisioning-options":                             "admin_users_create",
	"GET /api/v3/admin/account-groups":                                           "admin_group_list",
	"GET /api/v3/admin/account-groups/member-options":                            "admin_group_list",
	"GET /api/v3/admin/account-groups/{identifier}":                              "admin_group_list",
	"POST /api/v3/admin/account-groups":                                          "admin_group_create",
	"PATCH /api/v3/admin/account-groups/{identifier}":                            "admin_group_edit",
	"PUT /api/v3/admin/account-groups/{identifier}/quotas":                       "admin_update_group_registration_package",
	"DELETE /api/v3/admin/account-groups/{identifier}":                           "admin_group_delete",
	"GET /api/v3/admin/login-sessions":                                           "admin_user_login_history",
	"GET /api/v3/admin/login-sessions/export":                                    "admin_user_login_history_export",
	"POST /api/v3/admin/login-sessions/{identifier}/revoke":                      "admin_user_login_history_end_session",
	"GET /api/v3/admin/account-deletion-requests":                                "admin_delete_account_requests",
	"POST /api/v3/admin/account-deletion-requests/{identifier}/decision":         "admin_delete_account_requests_confirm",
	"GET /api/v3/admin/ip-restrictions":                                          "admin_user_ip_restriction_lists",
	"POST /api/v3/admin/ip-restrictions":                                         "admin_user_ip_restriction_create",
	"PATCH /api/v3/admin/ip-restrictions/{identifier}":                           "admin_user_ip_restriction",
	"DELETE /api/v3/admin/ip-restrictions/{identifier}":                          "admin_user_ip_restriction_delete",
	"GET /api/v3/admin/accounts/{identifier}":                                    "admin_users_list",
	"GET /api/v3/admin/accounts/legacy/{legacyID}":                               "admin_users_list",
	"PATCH /api/v3/admin/accounts/{identifier}":                                  "admin_users_edit",
	"PATCH /api/v3/admin/accounts/{identifier}/profile":                          "admin_users_edit",
	"PATCH /api/v3/admin/accounts/{identifier}/suspension":                       "admin_users_edit",
	"POST /api/v3/admin/accounts/{identifier}/revoke-sessions":                   "admin_users_edit",
	"GET /api/v3/admin/roles":                                                    "admin_roles_list",
	"GET /api/v3/admin/role-permissions":                                         "admin_roles_list",
	"GET /api/v3/admin/roles/{identifier}":                                       "admin_roles_list",
	"POST /api/v3/admin/roles":                                                   "admin_roles_create",
	"PATCH /api/v3/admin/roles/{identifier}":                                     "admin_roles_edit",
	"DELETE /api/v3/admin/roles/{identifier}":                                    "admin_roles_delete",
	"GET /api/v3/admin/badges":                                                   "admin_users_badges",
	"GET /api/v3/admin/badges/{identifier}":                                      "admin_users_badges",
	"POST /api/v3/admin/badges":                                                  "admin_users_badges",
	"PATCH /api/v3/admin/badges/{identifier}":                                    "admin_users_badges_edit",
	"DELETE /api/v3/admin/badges/{identifier}":                                   "admin_users_badges_delete",
	"GET /api/v3/admin/account-badges/{accountID}":                               "admin_users_edit",
	"POST /api/v3/admin/account-badges/{accountID}":                              "admin_users_edit",
	"DELETE /api/v3/admin/account-badges/{accountID}/{awardID}":                  "admin_users_edit",
	"GET /api/v3/admin/product-badges":                                           "admin_product_badges_lists",
	"POST /api/v3/admin/product-badges":                                          "admin_product_badges_create",
	"GET /api/v3/admin/product-badges/content-options":                           "admin_product_badges_create",
	"GET /api/v3/admin/product-badges/{badgeID}":                                 "admin_product_badges_lists",
	"PATCH /api/v3/admin/product-badges/{badgeID}":                               "admin_product_badges_edit",
	"DELETE /api/v3/admin/product-badges/{badgeID}":                              "admin_product_badges_delete",
	"POST /api/v3/admin/product-badges/{badgeID}/contents":                       "admin_product_badges_create",
	"DELETE /api/v3/admin/product-badges/{badgeID}/contents/{contentID}":         "admin_product_badges_create",
	"GET /api/v3/admin/regions/countries":                                        "admin_regions_countries",
	"GET /api/v3/admin/regions/provinces":                                        "admin_regions_provinces",
	"GET /api/v3/admin/regions/cities":                                           "admin_regions_cities",
	"GET /api/v3/admin/regions/districts":                                        "admin_regions_districts",
	"GET /api/v3/admin/regions/{identifier}":                                     "admin_regions_edit",
	"POST /api/v3/admin/regions":                                                 "admin_regions_create",
	"PATCH /api/v3/admin/regions/{identifier}":                                   "admin_regions_edit",
	"DELETE /api/v3/admin/regions/{identifier}":                                  "admin_regions_delete",
	"GET /api/v3/admin/categories":                                               "admin_categories_list",
	"GET /api/v3/admin/categories/parent-options":                                "admin_categories_create",
	"GET /api/v3/admin/categories/{identifier}":                                  "admin_categories_edit",
	"POST /api/v3/admin/categories":                                              "admin_categories_create",
	"PATCH /api/v3/admin/categories/{identifier}":                                "admin_categories_edit",
	"DELETE /api/v3/admin/categories/{identifier}":                               "admin_categories_delete",
	"GET /api/v3/admin/course-filters":                                           "admin_filters_list",
	"GET /api/v3/admin/course-filters/category-options":                          "admin_filters_create",
	"GET /api/v3/admin/course-filters/{identifier}":                              "admin_filters_edit",
	"POST /api/v3/admin/course-filters":                                          "admin_filters_create",
	"PATCH /api/v3/admin/course-filters/{identifier}":                            "admin_filters_edit",
	"DELETE /api/v3/admin/course-filters/{identifier}":                           "admin_filters_delete",
	"GET /api/v3/admin/tags":                                                     "admin_tags_list",
	"GET /api/v3/admin/tags/{identifier}":                                        "admin_tags_edit",
	"POST /api/v3/admin/tags":                                                    "admin_tags_create",
	"PATCH /api/v3/admin/tags/{identifier}":                                      "admin_tags_edit",
	"DELETE /api/v3/admin/tags/{identifier}":                                     "admin_tags_delete",
	"GET /api/v3/admin/trending-categories":                                      "admin_trending_categories",
	"GET /api/v3/admin/trending-categories/category-options":                     "admin_trending_categories",
	"GET /api/v3/admin/trending-categories/{identifier}":                         "admin_edit_trending_categories",
	"POST /api/v3/admin/trending-categories":                                     "admin_create_trending_categories",
	"PATCH /api/v3/admin/trending-categories/{identifier}":                       "admin_edit_trending_categories",
	"DELETE /api/v3/admin/trending-categories/{identifier}":                      "admin_delete_trending_categories",
	"GET /api/v3/admin/store-categories":                                         "admin_store_categories_list",
	"GET /api/v3/admin/store-categories/parent-options":                          "admin_store_categories_create",
	"GET /api/v3/admin/store-categories/{identifier}":                            "admin_store_categories_edit",
	"POST /api/v3/admin/store-categories":                                        "admin_store_categories_create",
	"PATCH /api/v3/admin/store-categories/{identifier}":                          "admin_store_categories_edit",
	"DELETE /api/v3/admin/store-categories/{identifier}":                         "admin_store_categories_delete",
	"GET /api/v3/admin/store-highlights/featured":                                "admin_store_featured_categories",
	"GET /api/v3/admin/store-highlights/featured/category-options":               "admin_store_featured_categories",
	"GET /api/v3/admin/store-highlights/featured/{identifier}":                   "admin_store_featured_categories",
	"POST /api/v3/admin/store-highlights/featured":                               "admin_store_featured_categories",
	"PATCH /api/v3/admin/store-highlights/featured/{identifier}":                 "admin_store_featured_categories",
	"DELETE /api/v3/admin/store-highlights/featured/{identifier}":                "admin_store_featured_categories",
	"GET /api/v3/admin/store-highlights/top":                                     "admin_store_top_categories",
	"GET /api/v3/admin/store-highlights/top/category-options":                    "admin_store_top_categories",
	"GET /api/v3/admin/store-highlights/top/{identifier}":                        "admin_store_top_categories",
	"POST /api/v3/admin/store-highlights/top":                                    "admin_store_top_categories",
	"PATCH /api/v3/admin/store-highlights/top/{identifier}":                      "admin_store_top_categories",
	"DELETE /api/v3/admin/store-highlights/top/{identifier}":                     "admin_store_top_categories",
	"GET /api/v3/admin/store-filters":                                            "admin_store_filters_list",
	"GET /api/v3/admin/store-filters/category-options":                           "admin_store_filters_create",
	"GET /api/v3/admin/store-filters/{identifier}":                               "admin_store_filters_edit",
	"POST /api/v3/admin/store-filters":                                           "admin_store_filters_create",
	"PATCH /api/v3/admin/store-filters/{identifier}":                             "admin_store_filters_edit",
	"DELETE /api/v3/admin/store-filters/{identifier}":                            "admin_store_filters_delete",
	"GET /api/v3/admin/store-specifications":                                     "admin_store_specifications",
	"GET /api/v3/admin/store-specifications/category-options":                    "admin_store_specifications_create",
	"GET /api/v3/admin/store-specifications/{identifier}":                        "admin_store_specifications_edit",
	"POST /api/v3/admin/store-specifications":                                    "admin_store_specifications_create",
	"PATCH /api/v3/admin/store-specifications/{identifier}":                      "admin_store_specifications_edit",
	"DELETE /api/v3/admin/store-specifications/{identifier}":                     "admin_store_specifications_delete",
	"GET /api/v3/admin/store-reviews":                                            "admin_store_products_reviews",
	"GET /api/v3/admin/store-reviews/{identifier}":                               "admin_store_products_reviews_detail_show",
	"PATCH /api/v3/admin/store-reviews/{identifier}/status":                      "admin_store_products_reviews_status_toggle",
	"DELETE /api/v3/admin/store-reviews/{identifier}":                            "admin_store_products_reviews_delete",
	"GET /api/v3/admin/store-sellers":                                            "admin_store_products_sellers",
	"GET /api/v3/admin/store-sellers/filter-options":                             "admin_store_products_sellers",
	"GET /api/v3/admin/job-categories": "admin_jobs_categories",
	"GET /api/v3/admin/job-categories/options": "admin_jobs_categories",
	"GET /api/v3/admin/job-categories/{identifier}": "admin_jobs_categories",
	"POST /api/v3/admin/job-categories": "admin_jobs_categories",
	"PATCH /api/v3/admin/job-categories/{identifier}": "admin_jobs_categories",
	"DELETE /api/v3/admin/job-categories/{identifier}": "admin_jobs_categories",
	"GET /api/v3/admin/job-employment-types": "admin_jobs_employment_types",
	"GET /api/v3/admin/job-employment-types/{identifier}": "admin_jobs_employment_types",
	"POST /api/v3/admin/job-employment-types": "admin_jobs_employment_types",
	"PATCH /api/v3/admin/job-employment-types/{identifier}": "admin_jobs_employment_types",
	"DELETE /api/v3/admin/job-employment-types/{identifier}": "admin_jobs_employment_types",
	"GET /api/v3/admin/job-experience-levels": "admin_jobs_experience_levels",
	"GET /api/v3/admin/job-experience-levels/{identifier}": "admin_jobs_experience_levels",
	"POST /api/v3/admin/job-experience-levels": "admin_jobs_experience_levels",
	"PATCH /api/v3/admin/job-experience-levels/{identifier}": "admin_jobs_experience_levels",
	"DELETE /api/v3/admin/job-experience-levels/{identifier}": "admin_jobs_experience_levels",
	"GET /api/v3/admin/store-settings": "admin_store_settings",
	"PATCH /api/v3/admin/store-settings": "admin_store_settings",
	"GET /api/v3/admin/store-settings/featured-products": "admin_store_featured_products",
	"PUT /api/v3/admin/store-settings/featured-products": "admin_store_featured_products",
	"GET /api/v3/admin/store-discounts": "admin_store_discounts",
	"GET /api/v3/admin/store-discounts/product-options": "admin_store_discounts_create",
	"GET /api/v3/admin/store-discounts/{identifier}": "admin_store_discounts_edit",
	"POST /api/v3/admin/store-discounts": "admin_store_discounts_create",
	"PATCH /api/v3/admin/store-discounts/{identifier}": "admin_store_discounts_edit",
	"DELETE /api/v3/admin/store-discounts/{identifier}": "admin_store_discounts_delete",
	"GET /api/v3/admin/store-products": "admin_store_products",
	"GET /api/v3/admin/store-products/in-house": "admin_store_in_house_products",
	"GET /api/v3/admin/store-products/export": "admin_store_export_products",
	"GET /api/v3/admin/store-products/form-options": "admin_store_new_product",
	"GET /api/v3/admin/store-products/category-filters/{category}": "admin_store_edit_product",
	"GET /api/v3/admin/store-products/category-specifications/{category}": "admin_store_edit_product",
	"GET /api/v3/admin/store-products/{identifier}": "admin_store_edit_product",
	"POST /api/v3/admin/store-products": "admin_store_new_product",
	"PATCH /api/v3/admin/store-products/{identifier}": "admin_store_edit_product",
	"PATCH /api/v3/admin/store-products/{identifier}/status": "admin_store_edit_product",
	"DELETE /api/v3/admin/store-products/{identifier}": "admin_store_delete_product",
	"POST /api/v3/admin/store-products/{identifier}/faqs": "admin_store_edit_product",
	"PATCH /api/v3/admin/store-products/{identifier}/faqs/{faq}": "admin_store_edit_product",
	"DELETE /api/v3/admin/store-products/{identifier}/faqs/{faq}": "admin_store_edit_product",
	"DELETE /api/v3/admin/store-products/{identifier}/files/{file}": "admin_store_edit_product",
	"GET /api/v3/admin/store-orders": "admin_store_products_orders",
	"GET /api/v3/admin/store-orders/in-house": "admin_store_in_house_orders",
	"GET /api/v3/admin/store-orders/export": "admin_store_products_orders_export",
	"GET /api/v3/admin/store-orders/{identifier}": "admin_store_products_orders",
	"GET /api/v3/admin/store-orders/{identifier}/invoice": "admin_store_products_orders_invoice",
	"PATCH /api/v3/admin/store-orders/{identifier}/tracking-code": "admin_store_products_orders_tracking_code",
	"POST /api/v3/admin/store-orders/{identifier}/refund": "admin_store_products_orders_refund",
	"GET /api/v3/admin/configuration/public":                                     "admin_settings_general",
	"PATCH /api/v3/admin/configuration/public":                                   "admin_settings_general",
	"GET /api/v3/admin/contact-messages":                                         "admin_contacts_lists",
	"GET /api/v3/admin/contact-messages/{identifier}":                            "admin_contacts_lists",
	"POST /api/v3/admin/contact-messages/{identifier}/reply":                     "admin_contacts_reply",
	"DELETE /api/v3/admin/contact-messages/{identifier}":                         "admin_contacts_delete",
	"GET /api/v3/admin/instructor-applications":                                  "admin_become_instructors_list",
	"GET /api/v3/admin/instructor-applications/{applicationID}":                  "admin_become_instructors_list",
	"GET /api/v3/admin/instructor-applications/{applicationID}/files/{fileID}":   "admin_become_instructors_list",
	"POST /api/v3/admin/instructor-applications/{applicationID}/accept":          "admin_users_edit",
	"POST /api/v3/admin/instructor-applications/{applicationID}/request-changes": "admin_become_instructors_reject",
	"POST /api/v3/admin/instructor-applications/{applicationID}/reject":          "admin_become_instructors_reject",
	"GET /api/v3/me/research":                                                    "panel_research",
	"POST /api/v3/me/research":                                                   "panel_research_create",
	"GET /api/v3/me/research/options":                                            "panel_research_manage",
	"GET /api/v3/me/research/{identifier}/editor":                                "panel_research_manage",
	"PATCH /api/v3/me/research/{identifier}/editor":                              "panel_research_create",
	"POST /api/v3/me/research/{identifier}/submit":                               "panel_research_create",
	"POST /api/v3/me/research/{identifier}/files":                                "panel_research_create",
	"DELETE /api/v3/me/research/{identifier}/files/{fileId}":                     "panel_research_create",
	"GET /api/v3/admin/research/moderation":                                      "admin_research_moderation",
	"POST /api/v3/admin/research/{identifier}/moderate":                          "admin_research_moderation",
	"GET /api/v3/admin/research/reports":                                         "admin_research_moderation",
	"POST /api/v3/admin/research/reports/{reportId}/decide":                      "admin_research_moderation",
	"GET /api/v3/me/events":                                                      "panel_events_lists",
	"POST /api/v3/me/events":                                                     "panel_events_create",
	"GET /api/v3/me/events/options":                                              "panel_events_create",
	"GET /api/v3/me/events/{identifier}/editor":                                  "panel_events_create",
	"PATCH /api/v3/me/events/{identifier}/editor":                                "panel_events_create",
	"POST /api/v3/me/events/{identifier}/submit":                                 "panel_events_create",
	"GET /api/v3/admin/events/moderation":                                        "admin_events_lists",
	"POST /api/v3/admin/events/{identifier}/moderate":                            "admin_events_create",
	"GET /api/v3/admin/enrollments":                                              "admin_enrollment",
	"GET /api/v3/admin/enrollments/options":                                      "admin_enrollment",
	"POST /api/v3/admin/enrollments":                                             "admin_enrollment_add_student_to_items",
	"POST /api/v3/admin/enrollments/{identifier}/revoke":                         "admin_enrollment_block_access",
	"POST /api/v3/admin/enrollments/{identifier}/restore":                        "admin_enrollment_enable_access",
	"PATCH /api/v3/admin/enrollments/{identifier}/access":                        "admin_enrollment",
	"GET /api/v3/admin/offline-payment-accounts":                                 "admin_settings_financial",
	"POST /api/v3/admin/offline-payment-accounts":                                "admin_settings_financial",
	"GET /api/v3/admin/discount-codes":                                           "admin_discount_codes_list",
	"POST /api/v3/admin/discount-codes":                                          "admin_discount_codes_create",
	"PATCH /api/v3/admin/discount-codes/{identifier}":                            "admin_discount_codes_edit",
	"GET /api/v3/admin/offline-payments":                                         "admin_offline_payments_list",
	"POST /api/v3/admin/offline-payments/{identifier}/approve":                   "admin_offline_payments_approved",
	"POST /api/v3/admin/offline-payments/{identifier}/reject":                    "admin_offline_payments_reject",
	"POST /api/v3/admin/offline-payments/{identifier}/refund":                    "admin_sales_refund",
	"GET /api/v3/admin/financial/transactions":                                   "admin_sales_list",
	"GET /api/v3/admin/payment-reconciliations":                                  "admin_sales_list",
	"POST /api/v3/admin/payment-reconciliations":                                 "admin_sales_list",
	"GET /api/v3/admin/payment-reconciliations/{identifier}":                     "admin_sales_list",
	"GET /api/v3/me/payouts/summary":                                             "panel_financial_payout",
	"GET /api/v3/me/payouts":                                                     "panel_financial_payout",
	"POST /api/v3/me/payouts":                                                    "panel_financial_payout",
	"GET /api/v3/admin/payouts":                                                  "admin_payouts_list",
	"POST /api/v3/admin/payouts/{identifier}/complete":                           "admin_payouts_payout",
	"POST /api/v3/admin/payouts/{identifier}/reject":                             "admin_payouts_reject",
	"GET /api/v3/admin/tax-rules":                                                "admin_settings_financial",
	"POST /api/v3/admin/tax-rules":                                               "admin_settings_financial",
	"PATCH /api/v3/admin/tax-rules/{identifier}":                                 "admin_settings_financial",
	"GET /api/v3/admin/tax-summary":                                              "admin_sales_list",
	"GET /api/v3/admin/operations/health":                                        "admin_general_dashboard_show",
	"GET /api/v3/admin/products/moderation":                                      "admin_store_products",
	"POST /api/v3/admin/products/{identifier}/moderate":                          "admin_store_products",
	"GET /api/v3/me/products":                                                    "panel_products_lists",
	"POST /api/v3/me/products":                                                   "panel_products_create",
	"PUT /api/v3/me/products/{identifier}":                                       "panel_products_create",
	"POST /api/v3/me/products/{identifier}/submit":                               "panel_products_create",
	"GET /api/v3/me/products/{identifier}/files":                                 "panel_products_create",
	"POST /api/v3/me/products/{identifier}/files":                                "panel_products_create",
	"PATCH /api/v3/me/products/{identifier}/files/{file}":                        "panel_products_create",
	"DELETE /api/v3/me/products/{identifier}/files/{file}":                       "panel_products_create",
	"GET /api/v3/me/professional/dashboard":                                      "panel_professional",
	"GET /api/v3/me/professional/profile":                                        "panel_professional_portfolio",
	"PUT /api/v3/me/professional/profile":                                        "panel_professional_portfolio",
	"POST /api/v3/me/professional/skills":                                        "panel_professional_skills",
	"PUT /api/v3/me/professional/skills/{skill}/visibility":                      "panel_professional_skills",
}

func resourceGuard(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v3/auth/"):
		return "authenticated_account"
	case strings.HasPrefix(path, "/api/v3/admin/"):
		return "administrator_role"
	case strings.HasPrefix(path, "/api/v3/learning/") || strings.HasPrefix(path, "/api/v3/assignments/"):
		return "course_enrollment_or_author"
	case strings.HasPrefix(path, "/api/v3/courses/"):
		return "course_visibility_and_enrollment_eligibility"
	case strings.HasPrefix(path, "/api/v3/instructor/"):
		return "course_author_or_administrator"
	case strings.HasPrefix(path, "/api/v3/instructors/") && strings.HasSuffix(path, "/meeting-bookings"):
		return "meeting_booking_reservation_eligibility"
	case strings.HasPrefix(path, "/api/v3/research/"):
		return "research_visibility_and_interaction"
	case strings.HasPrefix(path, "/api/v3/recruiter/"):
		return "job_recruiter_or_administrator"
	case strings.Contains(path, "/job-applications") || strings.Contains(path, "/jobs/"):
		return "application_owner_or_recruiter"
	case strings.Contains(path, "/conversations") || strings.Contains(path, "/messaging/"):
		return "conversation_participant"
	case strings.HasPrefix(path, "/api/v3/me/notifications"):
		return "notification_recipient"
	case strings.HasPrefix(path, "/api/v3/me/meeting-bookings/"):
		return "meeting_booking_participant_or_instructor"
	case strings.HasPrefix(path, "/api/v3/me/meeting-package-sales/"):
		return "meeting_package_seller_or_buyer"
	case strings.HasPrefix(path, "/api/v3/me/meeting-packages"):
		return "meeting_package_owner"
	case strings.HasPrefix(path, "/api/v3/me/meeting-settings"):
		return "meeting_settings_owner"
	case strings.HasPrefix(path, "/api/v3/me/instructor-application"):
		return "instructor_application_owner_and_transition"
	case strings.HasPrefix(path, "/api/v3/meeting-packages/") && strings.HasSuffix(path, "/acquire"):
		return "meeting_package_acquisition_eligibility"
	case strings.HasPrefix(path, "/api/v3/me/impact/"):
		return "impact_goal_owner"
	case strings.HasPrefix(path, "/api/v3/me/network"):
		return "professional_relationship_participant"
	case strings.Contains(path, "/freelance/"):
		return "freelance_resource_party"
	case strings.Contains(path, "/startups"):
		return "startup_member_or_invitee"
	case strings.Contains(path, "/products"):
		return "product_owner_or_entitled_buyer"
	case strings.Contains(path, "/orders") || strings.Contains(path, "/purchases") || strings.Contains(path, "/fulfillments"):
		return "commerce_account_owner"
	case strings.HasPrefix(path, "/api/v3/me/event-tickets"):
		return "event_ticket_owner"
	case strings.HasPrefix(path, "/api/v3/me/events/"):
		return "event_organizer_or_administrator"
	case strings.HasPrefix(path, "/api/v3/me/research/"):
		return "research_record_owner_or_administrator"
	case strings.Contains(path, "/cart") || strings.Contains(path, "/checkout"):
		return "account_cart"
	case strings.Contains(path, "/social/"):
		return "social_visibility_and_ownership"
	case strings.HasPrefix(path, "/api/v3/forums"):
		return "forum_visibility_and_interaction"
	case strings.HasPrefix(path, "/api/v3/events"):
		return "event_visibility_and_interaction"
	case strings.HasPrefix(path, "/api/v3/me/"):
		return "authenticated_account_owner"
	default:
		return ""
	}
}

func validateAdvertisedSecurity(policy Policy, security []map[string][]string) error {
	hasSession, hasCSRF := false, false
	for _, requirement := range security {
		if _, ok := requirement["sessionCookie"]; ok {
			hasSession = true
		}
		if _, ok := requirement["csrfHeader"]; ok {
			hasCSRF = true
		}
	}
	if policy.Session != hasSession {
		return fmt.Errorf("%s %s: OpenAPI session security=%t, policy=%t", policy.Method, policy.Path, hasSession, policy.Session)
	}
	if policy.CSRF != hasCSRF {
		return fmt.Errorf("%s %s: OpenAPI CSRF security=%t, policy=%t", policy.Method, policy.Path, hasCSRF, policy.CSRF)
	}
	if policy.Administrator && policy.Permission == "" {
		return fmt.Errorf("%s %s: administrator operation has no imported permission", policy.Method, policy.Path)
	}
	return nil
}
