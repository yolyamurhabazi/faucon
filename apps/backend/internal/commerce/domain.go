package commerce

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound                   = errors.New("commerce resource not found")
	ErrCourseUnavailable          = errors.New("course is unavailable for purchase")
	ErrCourseFree                 = errors.New("free course cannot be added to cart")
	ErrCourseOwner                = errors.New("course owner cannot purchase course")
	ErrCourseAlreadyOwned         = errors.New("course is already accessible")
	ErrCourseCapacity             = errors.New("course capacity reached")
	ErrCoursePrerequisite         = errors.New("required course prerequisite missing")
	ErrBundleUnavailable          = errors.New("bundle is unavailable for purchase")
	ErrBundleFree                 = errors.New("free bundle cannot be added to cart")
	ErrBundleOwner                = errors.New("bundle owner cannot purchase bundle")
	ErrBundleAlreadyOwned         = errors.New("bundle is already accessible")
	ErrBundleEmpty                = errors.New("bundle has no public courses")
	ErrProductUnavailable         = errors.New("product is unavailable for purchase")
	ErrProductFree                = errors.New("free product cannot be added to cart")
	ErrProductOwner               = errors.New("product owner cannot purchase product")
	ErrProductAlreadyOwned        = errors.New("virtual product is already accessible")
	ErrProductInventory           = errors.New("product inventory is insufficient")
	ErrProductQuantity            = errors.New("product quantity is invalid")
	ErrEventUnavailable           = errors.New("event ticket is unavailable for purchase")
	ErrEventOwner                 = errors.New("event owner cannot purchase an event ticket")
	ErrEventCapacity              = errors.New("event ticket capacity reached")
	ErrEventPurchaseLimit         = errors.New("event ticket purchase limit reached")
	ErrEventQuantity              = errors.New("event ticket quantity is invalid")
	ErrEventOrganizer             = errors.New("event organizer access is required")
	ErrEventTicketToken           = errors.New("event ticket QR proof is invalid")
	ErrEventTicketState           = errors.New("event ticket cannot be checked in")
	ErrEventTicketChecked         = errors.New("event ticket is already checked in")
	ErrTicketProtection           = errors.New("event ticket QR protection is unavailable")
	ErrMeetingPackageUnavailable  = errors.New("meeting package is unavailable for purchase")
	ErrMeetingPackageFree         = errors.New("free meeting package cannot be added to cart")
	ErrMeetingPackagePaid         = errors.New("paid meeting package cannot be acquired for free")
	ErrMeetingPackageOwner        = errors.New("meeting package owner cannot purchase their package")
	ErrMeetingPackageAlreadyOwned = errors.New("meeting package is already accessible")
	ErrMeetingBookingUnavailable  = errors.New("meeting booking is unavailable for checkout")
	ErrShippingAddress            = errors.New("shipping address is required or invalid")
	ErrShippingProtection         = errors.New("shipping address encryption is unavailable")
	ErrCartLimit                  = errors.New("cart item limit reached")
	ErrCheckoutEmpty              = errors.New("cart is empty")
	ErrCheckoutCurrency           = errors.New("cart has no items in requested currency")
	ErrIdempotencyConflict        = errors.New("idempotency key conflict")
	ErrPaymentUnavailable         = errors.New("payment method unavailable")
	ErrPaymentState               = errors.New("payment state conflict")
	ErrPaymentReference           = errors.New("payment reference already used")
	ErrRefundReference            = errors.New("refund reference already used")
	ErrCouponInvalid              = errors.New("discount code is invalid")
	ErrCouponExpired              = errors.New("discount code is expired")
	ErrCouponExhausted            = errors.New("discount code usage limit reached")
	ErrCouponIneligible           = errors.New("discount code is not eligible")
	ErrCouponMinimum              = errors.New("discount code minimum order not reached")
	ErrCouponFirstPurchase        = errors.New("discount code requires a first purchase")
	ErrCouponCodeConflict         = errors.New("discount code already exists")
	ErrCouponUsageLimit           = errors.New("discount code usage limit is below current reservations")
	ErrPaymentSignature           = errors.New("payment webhook signature is invalid")
	ErrReconciliationReference    = errors.New("payment reconciliation reference already exists")
	ErrPayoutBalance              = errors.New("seller payout balance is insufficient")
	ErrPayoutState                = errors.New("seller payout state conflict")
	ErrPayoutReference            = errors.New("seller payout provider reference already exists")
	ErrTaxRuleConflict            = errors.New("tax rule period overlaps an active rule")
	ErrTaxLocation                = errors.New("tax location is invalid or inconsistent")
	ErrTaxDocumentState           = errors.New("tax document cannot be issued for this order")
)

type CourseSummary struct {
	PublicID   string `json:"public_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Thumbnail  string `json:"thumbnail,omitempty"`
	Teacher    string `json:"teacher"`
	CoursePath string `json:"course_path"`
}

type ProductSummary struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Thumbnail   string `json:"thumbnail,omitempty"`
	Seller      string `json:"seller"`
	ProductType string `json:"product_type"`
	ProductPath string `json:"product_path"`
}

type BundleSummary struct {
	PublicID    string `json:"public_id"`
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Thumbnail   string `json:"thumbnail,omitempty"`
	Teacher     string `json:"teacher"`
	CourseCount int    `json:"course_count"`
	BundlePath  string `json:"bundle_path"`
}

type EventTicketSummary struct {
	PublicID   string `json:"public_id"`
	EventID    string `json:"event_id"`
	EventSlug  string `json:"event_slug"`
	Title      string `json:"title"`
	EventTitle string `json:"event_title"`
	Thumbnail  string `json:"thumbnail,omitempty"`
	Organizer  string `json:"organizer"`
	EventPath  string `json:"event_path"`
}

type MeetingPackageSummary struct {
	PublicID               string `json:"public_id"`
	Title                  string `json:"title"`
	Icon                   string `json:"icon,omitempty"`
	Creator                string `json:"creator"`
	SessionCount           int    `json:"session_count"`
	SessionDurationMinutes int    `json:"session_duration_minutes"`
	PackagePath            string `json:"package_path"`
}

type MeetingBookingSummary struct {
	PublicID           string `json:"public_id"`
	Instructor         string `json:"instructor"`
	InstructorUsername string `json:"instructor_username,omitempty"`
	InstructorAvatar   string `json:"instructor_avatar,omitempty"`
	BookingDate        string `json:"booking_date"`
	TimeLabel          string `json:"time_label"`
	MeetingType        string `json:"meeting_type"`
	ParticipantCount   int    `json:"participant_count"`
	DurationMinutes    int    `json:"duration_minutes"`
	MeetingPath        string `json:"meeting_path"`
}

type CartItem struct {
	PublicID       string                 `json:"public_id"`
	Kind           string                 `json:"kind"`
	Course         *CourseSummary         `json:"course,omitempty"`
	Product        *ProductSummary        `json:"product,omitempty"`
	Bundle         *BundleSummary         `json:"bundle,omitempty"`
	EventTicket    *EventTicketSummary    `json:"event_ticket,omitempty"`
	MeetingPackage *MeetingPackageSummary `json:"meeting_package,omitempty"`
	MeetingBooking *MeetingBookingSummary `json:"meeting_booking,omitempty"`
	Quantity       int                    `json:"quantity"`
	UnitPriceMinor int64                  `json:"unit_price_minor"`
	TotalMinor     int64                  `json:"total_minor"`
	Currency       string                 `json:"currency"`
	AddedAt        time.Time              `json:"added_at"`
	Available      bool                   `json:"available"`
}

type CartTotal struct {
	Kind          string `json:"kind"`
	Currency      string `json:"currency"`
	SubtotalMinor int64  `json:"subtotal_minor"`
}

type Cart struct {
	Items     []CartItem  `json:"items"`
	Totals    []CartTotal `json:"totals"`
	ItemCount int         `json:"item_count"`
}

type CartMutationResult struct {
	Cart         Cart   `json:"cart"`
	ItemPublicID string `json:"item_public_id"`
	Created      bool   `json:"created,omitempty"`
	Updated      bool   `json:"updated,omitempty"`
	Removed      bool   `json:"removed,omitempty"`
}

type MeetingPackageAcquisition struct {
	SalePublicID string `json:"sale_public_id"`
	SessionsURL  string `json:"sessions_url"`
	ExpiresAt    string `json:"expires_at"`
	Reused       bool   `json:"reused"`
}

type CheckoutInput struct {
	Currency        string                `json:"currency"`
	CouponCode      string                `json:"coupon_code,omitempty"`
	ItemKind        string                `json:"item_kind,omitempty"`
	TaxCountry      string                `json:"tax_country,omitempty"`
	ShippingAddress *ShippingAddressInput `json:"shipping_address,omitempty"`
}

type ShippingAddressInput struct {
	Recipient    string `json:"recipient"`
	Phone        string `json:"phone"`
	AddressLine1 string `json:"address_line_1"`
	AddressLine2 string `json:"address_line_2,omitempty"`
	City         string `json:"city"`
	Region       string `json:"region,omitempty"`
	PostalCode   string `json:"postal_code,omitempty"`
	CountryCode  string `json:"country_code"`
}

type CouponPreview struct {
	PublicID          string `json:"public_id"`
	Code              string `json:"code"`
	Title             string `json:"title"`
	Currency          string `json:"currency"`
	SubtotalMinor     int64  `json:"subtotal_minor"`
	DiscountMinor     int64  `json:"discount_minor"`
	TotalMinor        int64  `json:"total_minor"`
	EligibleItemCount int    `json:"eligible_item_count"`
	ExpiresAt         string `json:"expires_at"`
}

type DiscountCodeAdmin struct {
	PublicID          string   `json:"public_id"`
	Title             string   `json:"title"`
	Code              string   `json:"code"`
	Status            string   `json:"status"`
	DiscountType      string   `json:"discount_type"`
	Source            string   `json:"source"`
	UserScope         string   `json:"user_scope"`
	Currency          string   `json:"currency"`
	Percent           *int     `json:"percent,omitempty"`
	AmountMinor       *int64   `json:"amount_minor,omitempty"`
	MaxAmountMinor    *int64   `json:"max_amount_minor,omitempty"`
	MinimumOrderMinor int64    `json:"minimum_order_minor"`
	UsageLimit        int      `json:"usage_limit"`
	UsedCount         int      `json:"used_count"`
	ReservedCount     int      `json:"reserved_count"`
	FirstPurchaseOnly bool     `json:"first_purchase_only"`
	Private           bool     `json:"private"`
	CourseIDs         []string `json:"course_ids"`
	AccountIDs        []string `json:"account_ids"`
	StartsAt          string   `json:"starts_at"`
	ExpiresAt         string   `json:"expires_at"`
	CreatedAt         string   `json:"created_at"`
}

type DiscountCodeAdminInput struct {
	Title             string   `json:"title"`
	Code              string   `json:"code"`
	Status            string   `json:"status"`
	DiscountType      string   `json:"discount_type"`
	Source            string   `json:"source"`
	UserScope         string   `json:"user_scope"`
	Currency          string   `json:"currency"`
	Percent           *int     `json:"percent,omitempty"`
	AmountMinor       *int64   `json:"amount_minor,omitempty"`
	MaxAmountMinor    *int64   `json:"max_amount_minor,omitempty"`
	MinimumOrderMinor int64    `json:"minimum_order_minor"`
	UsageLimit        int      `json:"usage_limit"`
	FirstPurchaseOnly bool     `json:"first_purchase_only"`
	Private           bool     `json:"private"`
	CourseIDs         []string `json:"course_ids"`
	AccountIDs        []string `json:"account_ids"`
	StartsAt          string   `json:"starts_at"`
	ExpiresAt         string   `json:"expires_at"`
}

type DiscountCodeAdminQuery struct {
	Status, Search string
	Page, PerPage  int
}

type DiscountCodeAdminPage struct {
	Items []DiscountCodeAdmin `json:"items"`
	Page  int                 `json:"current_page"`
	Pages int                 `json:"last_page"`
	Total int                 `json:"total"`
}

type OrderItem struct {
	PublicID           string `json:"public_id"`
	Kind               string `json:"kind"`
	CoursePublicID     string `json:"course_public_id"`
	CourseSlug         string `json:"course_slug"`
	ProductPublicID    string `json:"product_public_id,omitempty"`
	ProductSlug        string `json:"product_slug,omitempty"`
	ProductType        string `json:"product_type,omitempty"`
	BundlePublicID     string `json:"bundle_public_id,omitempty"`
	BundleSlug         string `json:"bundle_slug,omitempty"`
	EventTicketID      string `json:"event_ticket_id,omitempty"`
	EventID            string `json:"event_id,omitempty"`
	EventSlug          string `json:"event_slug,omitempty"`
	MeetingPackageID   string `json:"meeting_package_id,omitempty"`
	MeetingBookingID   string `json:"meeting_booking_id,omitempty"`
	Title              string `json:"title"`
	Quantity           int    `json:"quantity"`
	UnitPriceMinor     int64  `json:"unit_price_minor"`
	SubtotalMinor      int64  `json:"subtotal_minor"`
	DiscountMinor      int64  `json:"discount_minor"`
	TaxMinor           int64  `json:"tax_minor"`
	TaxCountry         string `json:"tax_country,omitempty"`
	TaxName            string `json:"tax_name,omitempty"`
	TaxRateBasisPoints int    `json:"tax_rate_basis_points"`
	TaxBaseMinor       int64  `json:"tax_base_minor"`
	ShippingMinor      int64  `json:"shipping_minor"`
	TotalMinor         int64  `json:"total_minor"`
}

type PaymentMethod struct {
	Provider       string            `json:"provider"`
	AccountID      string            `json:"account_id"`
	Label          string            `json:"label"`
	Instructions   string            `json:"instructions,omitempty"`
	Logo           string            `json:"logo,omitempty"`
	Currency       string            `json:"currency,omitempty"`
	AccountDetails map[string]string `json:"account_details"`
}

type OfflinePaymentRequest struct {
	PublicID                 string `json:"public_id"`
	OrderID                  string `json:"order_id"`
	OrderReference           string `json:"order_reference"`
	PayerID                  string `json:"payer_id"`
	PayerName                string `json:"payer_name"`
	PaymentAccountID         string `json:"payment_account_id"`
	PaymentAccount           string `json:"payment_account"`
	ReferenceNumber          string `json:"reference_number"`
	PaidAt                   string `json:"paid_at"`
	Status                   string `json:"status"`
	AmountMinor              int64  `json:"amount_minor"`
	Currency                 string `json:"currency"`
	AttachmentReady          bool   `json:"attachment_ready"`
	RejectionReason          string `json:"rejection_reason,omitempty"`
	SubmittedAt              string `json:"submitted_at"`
	ReviewedAt               string `json:"reviewed_at,omitempty"`
	ContainsProducts         bool   `json:"contains_products"`
	ContainsPhysicalProducts bool   `json:"contains_physical_products"`
}

type OfflinePaymentAccount struct {
	PublicID       string            `json:"public_id"`
	Title          string            `json:"title"`
	Instructions   string            `json:"instructions,omitempty"`
	Logo           string            `json:"logo,omitempty"`
	Currency       string            `json:"currency,omitempty"`
	AccountDetails map[string]string `json:"account_details"`
	Status         string            `json:"status"`
}

type OfflinePaymentSubmit struct {
	PaymentAccountID string `json:"payment_account_id"`
	ReferenceNumber  string `json:"reference_number"`
	PaidAt           string `json:"paid_at"`
	AttachmentPath   string `json:"attachment_path,omitempty"`
}

type OfflinePaymentAccountCreate struct {
	Locale         string            `json:"locale"`
	Title          string            `json:"title"`
	Instructions   string            `json:"instructions"`
	Logo           string            `json:"logo"`
	Currency       string            `json:"currency"`
	AccountDetails map[string]string `json:"account_details"`
}

type OfflinePaymentReview struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type OfflineRefundCreate struct {
	ReferenceNumber string `json:"reference_number"`
	Reason          string `json:"reason"`
	RefundedAt      string `json:"refunded_at"`
	RestockProducts bool   `json:"restock_products"`
}

type Refund struct {
	PublicID         string `json:"public_id"`
	OrderID          string `json:"order_id"`
	OrderReference   string `json:"order_reference"`
	PaymentID        string `json:"payment_id"`
	ReferenceNumber  string `json:"reference_number"`
	Reason           string `json:"reason"`
	AmountMinor      int64  `json:"amount_minor"`
	Currency         string `json:"currency"`
	Status           string `json:"status"`
	RefundedAt       string `json:"refunded_at"`
	TransactionID    string `json:"transaction_id"`
	OriginalLedgerID string `json:"original_transaction_id"`
}

type OnlinePaymentInitiation struct {
	AttemptID         string `json:"attempt_id"`
	OrderID           string `json:"order_id"`
	Provider          string `json:"provider"`
	ProviderReference string `json:"provider_reference"`
	Status            string `json:"status"`
	CheckoutURL       string `json:"checkout_url"`
	ExpiresAt         string `json:"expires_at"`
}

type OnlinePaymentAvailability struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider,omitempty"`
}

type OnlinePaymentEvent struct {
	ProviderEventID   string `json:"provider_event_id"`
	ProviderReference string `json:"provider_reference"`
	EventType         string `json:"event_type"`
	AmountMinor       int64  `json:"amount_minor"`
	Currency          string `json:"currency"`
}

type OnlinePaymentEventResult struct {
	AttemptID string `json:"attempt_id"`
	OrderID   string `json:"order_id"`
	Status    string `json:"status"`
	Reused    bool   `json:"reused"`
}

type Purchase struct {
	PublicID            string `json:"public_id"`
	OrderID             string `json:"order_id,omitempty"`
	OrderReference      string `json:"order_reference,omitempty"`
	TaxDocumentReady    bool   `json:"tax_document_ready"`
	Status              string `json:"status"`
	Currency            string `json:"currency"`
	AmountMinor         int64  `json:"amount_minor"`
	DiscountMinor       int64  `json:"discount_minor"`
	TaxMinor            int64  `json:"tax_minor"`
	ShippingMinor       int64  `json:"shipping_minor"`
	TotalMinor          int64  `json:"total_minor"`
	SellerName          string `json:"seller_name"`
	ItemKind            string `json:"item_kind"`
	CourseID            string `json:"course_id"`
	CourseSlug          string `json:"course_slug"`
	CourseTitle         string `json:"course_title"`
	ProductID           string `json:"product_id,omitempty"`
	ProductSlug         string `json:"product_slug,omitempty"`
	ProductTitle        string `json:"product_title,omitempty"`
	ProductType         string `json:"product_type,omitempty"`
	BundleID            string `json:"bundle_id,omitempty"`
	BundleSlug          string `json:"bundle_slug,omitempty"`
	BundleTitle         string `json:"bundle_title,omitempty"`
	EventTicketID       string `json:"event_ticket_id,omitempty"`
	EventTicketTitle    string `json:"event_ticket_title,omitempty"`
	EventID             string `json:"event_id,omitempty"`
	EventSlug           string `json:"event_slug,omitempty"`
	EventTitle          string `json:"event_title,omitempty"`
	MeetingPackageID    string `json:"meeting_package_id,omitempty"`
	MeetingPackageTitle string `json:"meeting_package_title,omitempty"`
	MeetingBookingID    string `json:"meeting_booking_id,omitempty"`
	MeetingBookingTitle string `json:"meeting_booking_title,omitempty"`
	FulfillmentStatus   string `json:"fulfillment_status,omitempty"`
	PaymentMethod       string `json:"payment_method"`
	SoldAt              string `json:"sold_at"`
	RefundedAt          string `json:"refunded_at,omitempty"`
}

type PurchaseQuery struct {
	AccountID, Status, Locale string
	Page, PerPage             int
}

type PurchasePage struct {
	Items []Purchase `json:"items"`
	Page  int        `json:"current_page"`
	Pages int        `json:"last_page"`
	Total int        `json:"total"`
}

type ProductFulfillment struct {
	PublicID        string                `json:"public_id"`
	OrderID         string                `json:"order_id"`
	OrderReference  string                `json:"order_reference"`
	ProductID       string                `json:"product_id"`
	ProductSlug     string                `json:"product_slug"`
	ProductTitle    string                `json:"product_title"`
	BuyerName       string                `json:"buyer_name"`
	Status          string                `json:"status"`
	Quantity        int                   `json:"quantity"`
	ShippingAddress *ShippingAddressInput `json:"shipping_address,omitempty"`
	CreatedAt       string                `json:"created_at"`
	UpdatedAt       string                `json:"updated_at"`
	ShippedAt       string                `json:"shipped_at,omitempty"`
	DeliveredAt     string                `json:"delivered_at,omitempty"`
}

type ProductFulfillmentQuery struct {
	SellerID, Status, Locale string
	Page, PerPage            int
}

type ProductFulfillmentPage struct {
	Items []ProductFulfillment `json:"items"`
	Page  int                  `json:"current_page"`
	Pages int                  `json:"last_page"`
	Total int                  `json:"total"`
}

type LedgerEntry struct {
	PublicID    string `json:"public_id"`
	Purpose     string `json:"purpose"`
	OwnerName   string `json:"owner_name,omitempty"`
	Side        string `json:"side"`
	AmountMinor int64  `json:"amount_minor"`
	Memo        string `json:"memo,omitempty"`
}

type FinancialTransaction struct {
	PublicID       string        `json:"public_id"`
	SourceType     string        `json:"source_type"`
	SourceID       string        `json:"source_id"`
	OrderReference string        `json:"order_reference,omitempty"`
	EventType      string        `json:"event_type"`
	Status         string        `json:"status"`
	Currency       string        `json:"currency"`
	AmountMinor    int64         `json:"amount_minor"`
	EffectiveAt    string        `json:"effective_at"`
	PostedAt       string        `json:"posted_at"`
	ReversalOf     string        `json:"reversal_of,omitempty"`
	Entries        []LedgerEntry `json:"entries"`
}

type FinancialTransactionQuery struct {
	Currency, EventType, Search string
	Page, PerPage               int
}

type FinancialTransactionPage struct {
	Items []FinancialTransaction `json:"items"`
	Page  int                    `json:"current_page"`
	Pages int                    `json:"last_page"`
	Total int                    `json:"total"`
}

type PaymentStatementRecord struct {
	ProviderReference string `json:"provider_reference"`
	Status            string `json:"status"`
	AmountMinor       int64  `json:"amount_minor"`
	Currency          string `json:"currency"`
}

type PaymentReconciliationInput struct {
	Provider           string                   `json:"provider"`
	StatementReference string                   `json:"statement_reference"`
	PeriodStart        string                   `json:"period_start"`
	PeriodEnd          string                   `json:"period_end"`
	Currency           string                   `json:"currency"`
	Records            []PaymentStatementRecord `json:"records"`
}

type PaymentReconciliationLine struct {
	PublicID             string `json:"public_id"`
	ProviderReference    string `json:"provider_reference"`
	Source               string `json:"source"`
	Result               string `json:"result"`
	StatementStatus      string `json:"statement_status,omitempty"`
	InternalStatus       string `json:"internal_status,omitempty"`
	StatementAmountMinor *int64 `json:"statement_amount_minor,omitempty"`
	InternalAmountMinor  *int64 `json:"internal_amount_minor,omitempty"`
	Currency             string `json:"currency"`
	PaymentAttemptID     string `json:"payment_attempt_id,omitempty"`
	OrderID              string `json:"order_id,omitempty"`
}

type PaymentReconciliation struct {
	PublicID            string                      `json:"public_id"`
	Provider            string                      `json:"provider"`
	StatementReference  string                      `json:"statement_reference"`
	PeriodStart         string                      `json:"period_start"`
	PeriodEnd           string                      `json:"period_end"`
	Currency            string                      `json:"currency"`
	Status              string                      `json:"status"`
	StatementCount      int                         `json:"statement_count"`
	InternalCount       int                         `json:"internal_count"`
	MatchedCount        int                         `json:"matched_count"`
	DiscrepancyCount    int                         `json:"discrepancy_count"`
	StatementTotalMinor int64                       `json:"statement_total_minor"`
	InternalTotalMinor  int64                       `json:"internal_total_minor"`
	CreatedAt           string                      `json:"created_at"`
	Lines               []PaymentReconciliationLine `json:"lines,omitempty"`
}

type PaymentReconciliationQuery struct {
	Provider, Status string
	Page, PerPage    int
}

type PaymentReconciliationPage struct {
	Items []PaymentReconciliation `json:"items"`
	Page  int                     `json:"current_page"`
	Pages int                     `json:"last_page"`
	Total int                     `json:"total"`
}

type OfflinePaymentQuery struct {
	Status, Search, Locale string
	Page, PerPage          int
}

type OfflinePaymentPage struct {
	Items []OfflinePaymentRequest `json:"items"`
	Page  int                     `json:"current_page"`
	Pages int                     `json:"last_page"`
	Total int                     `json:"total"`
}

type Order struct {
	PublicID                  string                 `json:"public_id"`
	Reference                 string                 `json:"reference"`
	Status                    string                 `json:"status"`
	Currency                  string                 `json:"currency"`
	SubtotalMinor             int64                  `json:"subtotal_minor"`
	DiscountMinor             int64                  `json:"discount_minor"`
	TaxMinor                  int64                  `json:"tax_minor"`
	TaxCountry                string                 `json:"tax_country,omitempty"`
	TaxEvidenceSource         string                 `json:"tax_evidence_source,omitempty"`
	ShippingMinor             int64                  `json:"shipping_minor"`
	TotalMinor                int64                  `json:"total_minor"`
	CouponCode                string                 `json:"coupon_code,omitempty"`
	ExpiresAt                 time.Time              `json:"expires_at"`
	CreatedAt                 time.Time              `json:"created_at"`
	Items                     []OrderItem            `json:"items"`
	PaymentMethods            []PaymentMethod        `json:"payment_methods"`
	OfflinePayment            *OfflinePaymentRequest `json:"offline_payment,omitempty"`
	CanPay                    bool                   `json:"can_pay"`
	ShippingAddressConfigured bool                   `json:"shipping_address_configured"`
	CheckoutPath              string                 `json:"checkout_path"`
}

type CheckoutResult struct {
	Order  Order `json:"order"`
	Reused bool  `json:"reused"`
}

type EventPass struct {
	PublicID        string  `json:"public_id"`
	Code            string  `json:"code"`
	Status          string  `json:"status"`
	TicketTitle     string  `json:"ticket_title"`
	EventID         string  `json:"event_id"`
	EventSlug       string  `json:"event_slug"`
	EventTitle      string  `json:"event_title"`
	EventType       string  `json:"event_type"`
	Thumbnail       string  `json:"thumbnail,omitempty"`
	Location        string  `json:"location,omitempty"`
	Timezone        string  `json:"timezone"`
	StartsAt        *string `json:"starts_at,omitempty"`
	EndsAt          *string `json:"ends_at,omitempty"`
	PaidAmountMinor int64   `json:"paid_amount_minor"`
	Currency        string  `json:"currency"`
	PaidAt          string  `json:"paid_at"`
	CheckedIn       bool    `json:"checked_in"`
	CheckedInAt     *string `json:"checked_in_at,omitempty"`
	QRValue         string  `json:"qr_value"`
	EventPath       string  `json:"event_path"`
}

type EventPassQuery struct {
	AccountID, Status, Locale string
	Page, PerPage             int
}

type EventPassPage struct {
	Items []EventPass `json:"items"`
	Page  int         `json:"current_page"`
	Pages int         `json:"last_page"`
	Total int         `json:"total"`
}

type EventAttendee struct {
	TicketPublicID string  `json:"ticket_public_id"`
	Code           string  `json:"code"`
	Status         string  `json:"status"`
	BuyerName      string  `json:"buyer_name"`
	TicketTitle    string  `json:"ticket_title"`
	PaidAt         string  `json:"paid_at"`
	CheckedIn      bool    `json:"checked_in"`
	CheckedInAt    *string `json:"checked_in_at,omitempty"`
}

type EventAttendeeQuery struct {
	ActorID, EventIdentifier, Status, Search, Locale string
	AllowAdministrator                               bool
	Page, PerPage                                    int
}

type EventAttendeePage struct {
	EventID    string          `json:"event_id"`
	EventSlug  string          `json:"event_slug"`
	EventTitle string          `json:"event_title"`
	Items      []EventAttendee `json:"items"`
	Page       int             `json:"current_page"`
	Pages      int             `json:"last_page"`
	Total      int             `json:"total"`
}

type EventCheckInCommand struct {
	ActorID, EventIdentifier, TicketPublicID, Token, RequestID string
	AllowAdministrator                                         bool
}

type EventCheckInResult struct {
	Ticket  EventAttendee `json:"ticket"`
	EventID string        `json:"event_id"`
	Reused  bool          `json:"reused,omitempty"`
}

type PayoutRequestInput struct {
	AmountMinor      int64  `json:"amount_minor"`
	Currency         string `json:"currency"`
	DestinationLabel string `json:"destination_label"`
}

type PayoutDecision struct {
	Action            string `json:"action"`
	Provider          string `json:"provider,omitempty"`
	ProviderReference string `json:"provider_reference,omitempty"`
	CompletedAt       string `json:"completed_at,omitempty"`
	Reason            string `json:"reason,omitempty"`
}

type Payout struct {
	PublicID               string `json:"public_id"`
	SellerID               string `json:"seller_id"`
	SellerName             string `json:"seller_name"`
	Status                 string `json:"status"`
	Currency               string `json:"currency"`
	AmountMinor            int64  `json:"amount_minor"`
	DestinationLabel       string `json:"destination_label"`
	Provider               string `json:"provider,omitempty"`
	ProviderReferenceLast4 string `json:"provider_reference_last4,omitempty"`
	RejectionReason        string `json:"rejection_reason,omitempty"`
	RequestedAt            string `json:"requested_at"`
	ReviewedAt             string `json:"reviewed_at,omitempty"`
	CompletedAt            string `json:"completed_at,omitempty"`
	RejectedAt             string `json:"rejected_at,omitempty"`
	TransactionID          string `json:"transaction_id,omitempty"`
}

type PayoutSummary struct {
	Currency           string `json:"currency"`
	LedgerBalanceMinor int64  `json:"ledger_balance_minor"`
	PendingMinor       int64  `json:"pending_minor"`
	AvailableMinor     int64  `json:"available_minor"`
	CompletedMinor     int64  `json:"completed_minor"`
}

type PayoutQuery struct {
	SellerID, Status, Currency, Search string
	Page, PerPage                      int
}

type PayoutPage struct {
	Items []Payout `json:"items"`
	Page  int      `json:"current_page"`
	Pages int      `json:"last_page"`
	Total int      `json:"total"`
}

type TaxRule struct {
	PublicID        string `json:"public_id"`
	CountryCode     string `json:"country_code"`
	TaxClass        string `json:"tax_class"`
	Name            string `json:"name"`
	RateBasisPoints int    `json:"rate_basis_points"`
	Status          string `json:"status"`
	ValidFrom       string `json:"valid_from"`
	ValidUntil      string `json:"valid_until,omitempty"`
	CreatedAt       string `json:"created_at"`
}

type TaxRuleInput struct {
	CountryCode     string `json:"country_code"`
	TaxClass        string `json:"tax_class"`
	Name            string `json:"name"`
	RateBasisPoints int    `json:"rate_basis_points"`
	Status          string `json:"status"`
	ValidFrom       string `json:"valid_from"`
	ValidUntil      string `json:"valid_until,omitempty"`
}

type TaxRuleQuery struct {
	CountryCode, TaxClass, Status string
	Page, PerPage                 int
}

type TaxRulePage struct {
	Items []TaxRule `json:"items"`
	Page  int       `json:"current_page"`
	Pages int       `json:"last_page"`
	Total int       `json:"total"`
}

type TaxDocumentLine struct {
	PublicID        string `json:"public_id"`
	Description     string `json:"description"`
	Quantity        int    `json:"quantity"`
	SubtotalMinor   int64  `json:"subtotal_minor"`
	DiscountMinor   int64  `json:"discount_minor"`
	TaxBaseMinor    int64  `json:"tax_base_minor"`
	TaxMinor        int64  `json:"tax_minor"`
	ShippingMinor   int64  `json:"shipping_minor"`
	TotalMinor      int64  `json:"total_minor"`
	TaxName         string `json:"tax_name,omitempty"`
	RateBasisPoints int    `json:"rate_basis_points"`
}

type TaxDocument struct {
	PublicID       string            `json:"public_id"`
	DocumentNumber string            `json:"document_number"`
	DocumentType   string            `json:"document_type"`
	OrderID        string            `json:"order_id"`
	OrderReference string            `json:"order_reference"`
	Status         string            `json:"status"`
	Currency       string            `json:"currency"`
	SubtotalMinor  int64             `json:"subtotal_minor"`
	DiscountMinor  int64             `json:"discount_minor"`
	TaxMinor       int64             `json:"tax_minor"`
	ShippingMinor  int64             `json:"shipping_minor"`
	TotalMinor     int64             `json:"total_minor"`
	TaxCountry     string            `json:"tax_country,omitempty"`
	Issuer         map[string]string `json:"issuer"`
	Buyer          map[string]string `json:"buyer"`
	ContentSHA256  string            `json:"content_sha256"`
	IssuedAt       string            `json:"issued_at"`
	Lines          []TaxDocumentLine `json:"lines"`
}

type TaxSummary struct {
	Currency         string `json:"currency"`
	PeriodStart      string `json:"period_start"`
	PeriodEnd        string `json:"period_end"`
	ReceiptCount     int    `json:"receipt_count"`
	CreditCount      int    `json:"credit_count"`
	NetSubtotalMinor int64  `json:"net_subtotal_minor"`
	NetTaxMinor      int64  `json:"net_tax_minor"`
	NetTotalMinor    int64  `json:"net_total_minor"`
}

type Repository interface {
	GetCart(context.Context, string, string) (Cart, error)
	AddCourse(context.Context, string, string, string, string) (CartMutationResult, error)
	AddBundle(context.Context, string, string, string, string) (CartMutationResult, error)
	AddProduct(context.Context, string, string, int, string, string) (CartMutationResult, error)
	AddEventTicket(context.Context, string, string, int, string, string) (CartMutationResult, error)
	AddMeetingPackage(context.Context, string, string, string, string) (CartMutationResult, error)
	AcquireMeetingPackage(context.Context, string, string, string, string) (MeetingPackageAcquisition, error)
	UpdateItemQuantity(context.Context, string, string, int, string, string) (CartMutationResult, error)
	RemoveItem(context.Context, string, string, string, string) (CartMutationResult, error)
	CreateOrder(context.Context, string, string, CheckoutInput, string) (CheckoutResult, error)
	ValidateCoupon(context.Context, string, CheckoutInput, string) (CouponPreview, error)
	ListDiscountCodes(context.Context, DiscountCodeAdminQuery) (DiscountCodeAdminPage, error)
	CreateDiscountCode(context.Context, string, string, DiscountCodeAdminInput) (DiscountCodeAdmin, error)
	UpdateDiscountCode(context.Context, string, string, string, DiscountCodeAdminInput) (DiscountCodeAdmin, error)
	GetOrder(context.Context, string, string, string) (Order, error)
	SubmitOfflinePayment(context.Context, string, string, string, OfflinePaymentSubmit, string) (Order, error)
	ListOfflinePaymentAccounts(context.Context, string) ([]OfflinePaymentAccount, error)
	CreateOfflinePaymentAccount(context.Context, string, string, OfflinePaymentAccountCreate) (OfflinePaymentAccount, error)
	ListOfflinePayments(context.Context, OfflinePaymentQuery) (OfflinePaymentPage, error)
	ReviewOfflinePayment(context.Context, string, string, string, OfflinePaymentReview) (OfflinePaymentRequest, error)
	RefundOfflinePayment(context.Context, string, string, string, OfflineRefundCreate) (Refund, error)
	ListPurchases(context.Context, PurchaseQuery) (PurchasePage, error)
	ListEventPasses(context.Context, EventPassQuery) (EventPassPage, error)
	GetEventPass(context.Context, string, string, string) (EventPass, error)
	ListEventAttendees(context.Context, EventAttendeeQuery) (EventAttendeePage, error)
	CheckInEventTicket(context.Context, EventCheckInCommand) (EventCheckInResult, error)
	ListProductFulfillments(context.Context, ProductFulfillmentQuery) (ProductFulfillmentPage, error)
	UpdateProductFulfillment(context.Context, string, string, string, string, string) (ProductFulfillment, error)
	ListFinancialTransactions(context.Context, FinancialTransactionQuery) (FinancialTransactionPage, error)
	CreatePaymentReconciliation(context.Context, string, string, PaymentReconciliationInput) (PaymentReconciliation, error)
	ListPaymentReconciliations(context.Context, PaymentReconciliationQuery) (PaymentReconciliationPage, error)
	GetPaymentReconciliation(context.Context, string) (PaymentReconciliation, error)
	GetPayoutSummary(context.Context, string, string) (PayoutSummary, error)
	CreatePayout(context.Context, string, string, PayoutRequestInput) (Payout, error)
	ListPayouts(context.Context, PayoutQuery) (PayoutPage, error)
	ReviewPayout(context.Context, string, string, string, PayoutDecision) (Payout, error)
	ListTaxRules(context.Context, TaxRuleQuery) (TaxRulePage, error)
	CreateTaxRule(context.Context, string, string, TaxRuleInput) (TaxRule, error)
	UpdateTaxRule(context.Context, string, string, string, TaxRuleInput) (TaxRule, error)
	GetTaxDocuments(context.Context, string, string) ([]TaxDocument, error)
	GetTaxSummary(context.Context, string, string, string) (TaxSummary, error)
}
