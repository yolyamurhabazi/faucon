# Professional Ecosystem - Implementation and Operations

## Status

The first production-oriented version of the professional ecosystem is installed on top of the existing Laravel LMS. It preserves the existing Blade layouts, panel/admin authorization, translations, settings, jobs, certificates, resumes, notifications, finance tables and theme system.

The implementation is progressive. Every functional area is controlled by a feature flag. Marketplace payments are intentionally disabled until an approved provider with marketplace/escrow capabilities is configured.

## Delivered modules

- Central bilingual skill catalog, skill relations, polymorphic skill links, user skills, evidences and endorsements.
- Automatic evidence updates from course progress, passed quizzes, passed assignments and certificates.
- Public professional portfolio with permanent UUID, editable slug, consent-aware analytics, QR redirect, Open Graph metadata, print view and PDF export.
- Explainable job matching with configurable weights, missing skills and recommended learning courses.
- Job application pipeline, private recruiter notes, pipeline history, recruiter collaborators and interviews.
- Professional projects, feed, reactions, nested comments, bookmarks, reposts, reports and moderation queue.
- Reciprocal connections, polymorphic follows, blocking and messaging enforcement.
- Polymorphic conversations for direct, group and contextual discussions.
- Freelance missions, proposals, services/packages, versioned contracts and milestones.
- Payment ledger, provider coverage matrix and idempotent webhook registry. Real fund operations are gated.
- Startups, members/roles, invitations, milestones, projects, jobs, incubation programs, applications and mentorship data model.
- Verification badges, reputation dimensions, professional audit log and moderation actions.
- Public and authenticated `/api/v2` endpoints using the existing JWT/API-key middleware.

## Feature flags

Stored in the existing `features` setting:

- `professional_portfolio`
- `professional_skills`
- `professional_jobs_matching`
- `professional_network`
- `professional_projects`
- `professional_messaging`
- `freelance_marketplace`
- `freelance_payments`
- `startup_ecosystem`
- `startup_incubation`

All flags are enabled by the professional seeder except `freelance_payments`.

Payment activation is rejected unless at least one active `payment_provider_coverages` row has `marketplace_capable = 1`. A provider integration must verify signed webhooks and use the `payment_webhook_events` unique `(provider, event_id)` identity before changing a ledger state.

## Main URLs

Public:

- `/portfolio/{slug}`
- `/portfolio/{slug}/print`
- `/portfolio/{slug}/pdf`
- `/qr/{publicId}`
- `/qr/{publicId}/image.svg`
- `/jobs`
- `/api/v2/*`

Authenticated panel:

- `/panel/professional`
- `/panel/professional/portfolio`
- `/panel/professional/projects`
- `/panel/professional/feed`
- `/panel/professional/messages`
- `/panel/freelance`
- `/panel/startups`

Administration:

- `/{admin-prefix}/professional`

## API v2

Public catalog routes require the existing `x-api-key` header:

- `GET /api/v2/skills`
- `GET /api/v2/profiles`
- `GET /api/v2/freelancers`
- `GET /api/v2/profiles/{publicId}`
- `GET /api/v2/jobs`
- `GET /api/v2/projects`
- `GET /api/v2/projects/{publicId}`
- `GET /api/v2/posts`
- `GET /api/v2/freelance/missions`
- `GET /api/v2/freelance/services`
- `GET /api/v2/startups`
- `GET /api/v2/startups/{publicId}`

The public website also exposes `/ecosystem`, `/startups`, `/projects`, `/freelancers` and `/portfolios`. Directory filters use shareable GET parameters, server pagination (12 cards), and the same shared visibility query service as API v2. The two desktop headers and mobile drawer build their Ecosystem entries from feature flags and FR/EN translations.

Authenticated routes additionally require the existing JWT bearer token:

- `GET /api/v2/me/skills`
- `PUT /api/v2/me/profile`
- `GET /api/v2/matches`
- `POST /api/v2/projects`
- `POST /api/v2/posts`
- `POST /api/v2/jobs/{slug}/applications`
- `POST /api/v2/freelance/missions/{publicId}/proposals`
- `GET /api/v2/conversations`
- `GET|POST /api/v2/conversations/{publicId}/messages`
- `GET /api/v2/payments`
- `POST /api/v2/payments/{contractPublicId}/intent`
- `GET /api/v2/payouts`
- `POST /api/v2/disputes/{contractPublicId}`

Public profile serializers expose only professional public fields. Email, mobile, identity documents and private files are not serialized.

## Installation and data

From `C:\laragon\www\lms`:

```powershell
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan migrate --force
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan db:seed --class=ProfessionalEcosystemSeeder
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan db:seed --class=ProfessionalDemoDataSeeder
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan optimize:clear
```

Demo accounts:

- Learner: `user@gmail.com` / `123456`
- Teacher: `teacher@gmail.com` / `123456`
- Administrator: `admin@gmail.com` / `123456`

Demo portfolio: `/portfolio/learner-demo-portfolio`.

The local API key is stored in `mobile_app_general_settings`. Do not commit or reuse a development key in production; change it in administration and distribute it only to trusted clients.

## Tests and QA

Run all tests:

```powershell
C:\laragon\bin\php\php-8.3.30-Win32-vs16-x64\php.exe artisan test
```

The suite covers LMS non-regression plus portfolio/QR/PDF, API privacy, explainable matching, currencies with 0/2/3 decimal places, atomic proposal acceptance, payment gating, blocking, and quiz/assignment evidence.

The demo PDF generated for visual QA is `output/pdf/learner-demo-portfolio.pdf`. It was rendered with Poppler and inspected at A4 size.

The final integrity migration also enforces one contract per published mission at database level, in addition to transactional row locking in the contract service. Directory indexes are defined in `2026_08_14_010000_add_professional_directory_indexes.php` and are reversible.

## Before production payment activation

The following work requires the selected payment provider and target-country compliance rules; it cannot be safely completed generically in source code:

1. Select a marketplace-capable licensed provider for each country/currency/method.
2. Implement a provider adapter that creates connected accounts, authorization/capture/refund/payout instructions and verifies webhook signatures.
3. Insert only verified providers in `payment_provider_coverages` with `marketplace_capable = 1`.
4. Configure KYC/KYB, sanctions screening, tax invoices, payout schedules, reserve rules and dispute deadlines per country.
5. Run provider sandbox tests for duplicate webhooks, concurrent milestone decisions, partial refunds, chargebacks and failed payouts.
6. Enable `freelance_payments` only after those checks.

The application never treats a browser redirect or a manually edited balance as proof that funds are available.

## Recommended next engineering increments

- Configure Laravel queue workers, object storage/CDN, antivirus scanning and Broadcasting provider for production.
- Add a search adapter (Meilisearch/OpenSearch/Scout) for asynchronous indexing and semantic recall.
- Add provider-specific marketplace payment adapters after vendor selection.
- Expand admin pages for cohort calendars, mentorship outcomes, accounting exports and country coverage.
- Add load tests for feed, search, messaging and webhook throughput against the production topology.
