<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This catalogue can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';
$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$root = dirname(__DIR__, 2);
$jsonPath = $argv[1] ?? $root . '/docs/migration-v3/data-catalog.mysql.json';
$markdownPath = $argv[2] ?? $root . '/docs/migration-v3/DATA-CATALOG.md';
$exactCounts = in_array('--exact-counts', $argv, true);
$database = DB::connection()->getDatabaseName();

$tableRows = DB::select(<<<'SQL'
SELECT TABLE_NAME, ENGINE, TABLE_COLLATION, TABLE_ROWS, DATA_LENGTH, INDEX_LENGTH,
       CREATE_TIME, UPDATE_TIME, TABLE_COMMENT
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = ? AND TABLE_TYPE = 'BASE TABLE'
ORDER BY TABLE_NAME
SQL, [$database]);

$columns = collect(DB::select(<<<'SQL'
SELECT TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION, COLUMN_DEFAULT, IS_NULLABLE,
       DATA_TYPE, COLUMN_TYPE, CHARACTER_SET_NAME, COLLATION_NAME, COLUMN_KEY,
       EXTRA, COLUMN_COMMENT
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME, ORDINAL_POSITION
SQL, [$database]))->groupBy('TABLE_NAME');

$foreignKeys = collect(DB::select(<<<'SQL'
SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, k.COLUMN_NAME,
       k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME,
       r.UPDATE_RULE, r.DELETE_RULE
FROM information_schema.KEY_COLUMN_USAGE k
JOIN information_schema.REFERENTIAL_CONSTRAINTS r
  ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
 AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
 AND r.TABLE_NAME = k.TABLE_NAME
WHERE k.TABLE_SCHEMA = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
ORDER BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION
SQL, [$database]))->groupBy('TABLE_NAME');

$indexes = collect(DB::select(<<<'SQL'
SELECT TABLE_NAME, INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX, COLUMN_NAME, INDEX_TYPE
FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = ?
ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX
SQL, [$database]))->groupBy('TABLE_NAME');

$catalogue = [];
foreach ($tableRows as $tableRow) {
    $table = (string) $tableRow->TABLE_NAME;
    $tableColumns = collect($columns->get($table, []));
    $tableForeignKeys = collect($foreignKeys->get($table, []));
    $tableIndexes = collect($indexes->get($table, []));
    [$domain, $disposition, $rationale, $wave] = classifyTable($table);
    $risks = detectRisks($table, $tableColumns);

    $rowCount = (int) ($tableRow->TABLE_ROWS ?? 0);
    if ($exactCounts) {
        $escaped = str_replace('`', '``', $table);
        $rowCount = (int) DB::scalar("SELECT COUNT(*) FROM `{$escaped}`");
    }

    $catalogue[] = [
        'table' => $table,
        'domain' => $domain,
        'disposition' => $disposition,
        'migration_wave' => $wave,
        'target_schema' => targetSchema($domain),
        'key_strategy' => match ($disposition) {
            'migrated' => 'preserve_public_uuid_and_legacy_map',
            'rebuild' => 'regenerate',
            'archive' => 'preserve_legacy_key',
            default => 'legacy_key_to_uuid_map',
        },
        'rationale' => $rationale,
        'row_count' => $rowCount,
        'row_count_kind' => $exactCounts ? 'exact' : 'estimated',
        'engine' => $tableRow->ENGINE,
        'collation' => $tableRow->TABLE_COLLATION,
        'data_bytes' => (int) ($tableRow->DATA_LENGTH ?? 0),
        'index_bytes' => (int) ($tableRow->INDEX_LENGTH ?? 0),
        'comment' => $tableRow->TABLE_COMMENT ?: null,
        'risks' => $risks,
        'depends_on' => $tableForeignKeys
            ->pluck('REFERENCED_TABLE_NAME')
            ->filter()
            ->unique()
            ->sort()
            ->values()
            ->all(),
        'columns' => $tableColumns->map(static fn (object $column): array => [
            'name' => $column->COLUMN_NAME,
            'position' => (int) $column->ORDINAL_POSITION,
            'data_type' => $column->DATA_TYPE,
            'column_type' => $column->COLUMN_TYPE,
            'nullable' => $column->IS_NULLABLE === 'YES',
            'default' => $column->COLUMN_DEFAULT,
            'key' => $column->COLUMN_KEY ?: null,
            'extra' => $column->EXTRA ?: null,
            'character_set' => $column->CHARACTER_SET_NAME,
            'collation' => $column->COLLATION_NAME,
            'comment' => $column->COLUMN_COMMENT ?: null,
        ])->all(),
        'foreign_keys' => $tableForeignKeys->map(static fn (object $key): array => [
            'name' => $key->CONSTRAINT_NAME,
            'column' => $key->COLUMN_NAME,
            'references_table' => $key->REFERENCED_TABLE_NAME,
            'references_column' => $key->REFERENCED_COLUMN_NAME,
            'update_rule' => $key->UPDATE_RULE,
            'delete_rule' => $key->DELETE_RULE,
        ])->all(),
        'indexes' => $tableIndexes
            ->groupBy('INDEX_NAME')
            ->map(static fn ($parts, string $name): array => [
                'name' => $name,
                'unique' => (int) $parts->first()->NON_UNIQUE === 0,
                'type' => $parts->first()->INDEX_TYPE,
                'columns' => $parts->pluck('COLUMN_NAME')->filter()->values()->all(),
            ])->values()->all(),
    ];
}

$payload = [
    'schema_version' => 1,
    'source' => 'laravel-mysql',
    'database' => $database,
    'generated_at' => gmdate(DATE_ATOM),
    'exact_counts' => $exactCounts,
    'table_count' => count($catalogue),
    'conventions' => [
        'timestamps' => 'Convert source timestamps to UTC timestamptz; preserve the original timezone only when explicitly stored.',
        'booleans' => 'Convert MySQL tinyint(1) to PostgreSQL boolean after validating values are limited to 0, 1 or null.',
        'json' => 'Parse and validate JSON before loading into jsonb; quarantine malformed payloads.',
        'money' => 'Convert monetary values to integer minor units with an explicit ISO 4217 currency and decimal exponent.',
        'public_identifiers' => 'Preserve valid public UUIDs; generate UUIDv7 for target resources without a public identifier.',
        'legacy_identifiers' => 'Retain legacy bigint identifiers in mapping columns or mapping tables; never expose them in API v3.',
        'text' => 'Normalize to UTF-8 without lossy replacement and report invalid byte sequences.',
        'deltas' => 'Capture changes asynchronously and replay idempotently; application-level dual writes are forbidden.',
    ],
    'tables' => $catalogue,
];

writeAtomically($jsonPath, json_encode(
    $payload,
    JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR
) . PHP_EOL);
writeAtomically($markdownPath, renderMarkdown($payload));

fwrite(STDOUT, json_encode([
    'json' => realpath($jsonPath) ?: $jsonPath,
    'markdown' => realpath($markdownPath) ?: $markdownPath,
    'sha256' => hash_file('sha256', $jsonPath),
    'tables' => count($catalogue),
    'exact_counts' => $exactCounts,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);

function classifyTable(string $table): array
{
    if (in_array($table, ['migrations', 'failed_jobs', 'password_resets', 'users_cookie_security', 'user_firebase_sessions', 'professional_idempotency_keys'], true)) {
        return ['platform', 'rebuild', 'État technique recréé par la plateforme cible.', 0];
    }
    if (in_array($table, ['visits_logs', 'user_login_histories', 'newsletters_history', 'abandoned_cart_rule_histories', 'agora_history'], true)) {
        return ['archive', 'archive', 'Historique conservé en lecture seule selon la politique de rétention.', 8];
    }
    if (str_starts_with($table, 'research_')) {
        return ['research', 'migrated', 'Déjà couvert par la tranche verticale G2.', 1];
    }

    $rules = [
        ['identity', '/^(users?|roles?|permissions?|sections|verifications|email_preferences|delete_account_requests|ip_restrictions|groups?|group_users|become_instructors|user_)/', 2],
        ['professional', '/^(professional_|portfolio_|skill|startup|incubation_|mentorship_|impact_|job_|jobs$|freelance_|project_)/', 3],
        ['lms', '/^(webinars?|course_|quizzes?|quiz_|certificates?|certificate_|badges?|badge_|text_lessons?|text_lesson_|sessions?|session_|meetings?|meeting_|reserve_meetings|prerequisites|files$|file_translations|upcoming_course|time_spent_on_courses|waitlists)/', 4],
        ['commerce', '/^(accounting|sales?$|sales_log|orders?|order_|cart|abandoned_cart_|currencies|payment_|marketplace_payment_ledger|offline_|payouts|payu_|payku_|jazzcash_|installment|selected_installment|discount|cashback_|products?$|product_|bundles?$|bundle_|affiliates?|gifts|purchases|rewards|subscribe|special_offers|registration_packages|user_commissions|user_banks|user_bank_)/', 5],
        ['community', '/^(blog|forums?|forum_|comments|comments_reports|follows|favorites|public_chat_|supports?|support_|contacts|newsletters?|notifications?|notification_|events?|event_|testimonials?|testimonial_)/', 6],
        ['content', '/^(categories|category_|tags|pages|page_|faqs|faq_|forms?|form_|landing|home_|floating_|advertising_|promotion|purchase_notification|publication_email_|content_delete_|ai_|trend_categories|related_)/', 6],
        ['platform', '/^(bulk_imports)/', 7],
        ['configuration', '/^(settings|setting_|themes?|theme_|regions|specific_locations|filter|feature_|ticket|noticeboards?|noticeboard_)/', 7],
    ];
    foreach ($rules as [$domain, $pattern, $wave]) {
        if (preg_match($pattern, $table) === 1) {
            return [$domain, 'transform', 'Donnée métier conservée avec mapping explicite vers le nouveau domaine.', $wave];
        }
    }

    return ['cross-domain', 'review', 'Propriétaire métier à confirmer avant création du mapping.', 8];
}

function detectRisks(string $table, $columns): array
{
    $names = $columns->pluck('COLUMN_NAME')->map(static fn ($name): string => strtolower((string) $name));
    $types = $columns->pluck('DATA_TYPE')->map(static fn ($type): string => strtolower((string) $type));
    $risks = [];
    if (!$columns->contains(static fn (object $column): bool => $column->COLUMN_KEY === 'PRI')) {
        $risks[] = 'no_primary_key';
    }
    if ($names->contains(static fn (string $name): bool => preg_match('/password|token|secret|otp|api_key|cookie/', $name) === 1)) {
        $risks[] = 'authentication_secret';
    }
    if ($names->contains(static fn (string $name): bool => preg_match('/email|phone|mobile|address|birth|gender|identity|passport|national|ip$/', $name) === 1)) {
        $risks[] = 'personal_data';
    }
    if (preg_match('/payment|accounting|sales|payout|bank|order|transaction|ledger|commission/', $table) === 1
        || $names->contains(static fn (string $name): bool => preg_match('/amount|price|balance|iban|swift|card|currency|tax/', $name) === 1)) {
        $risks[] = 'financial';
    }
    if ($types->intersect(['json', 'longblob', 'mediumblob', 'blob', 'binary', 'varbinary'])->isNotEmpty()) {
        $risks[] = 'complex_payload';
    }
    $hasMorphType = $names->contains(static fn (string $name): bool => str_ends_with($name, '_type'));
    $hasMorphID = $names->contains(static fn (string $name): bool => str_ends_with($name, '_id'));
    if ($hasMorphType && $hasMorphID) {
        $risks[] = 'polymorphic_relation';
    }
    if ($names->contains('deleted_at')) {
        $risks[] = 'soft_deletes';
    }

    return array_values(array_unique($risks));
}

function targetSchema(string $domain): string
{
    return match ($domain) {
        'identity' => 'identity',
        'professional' => 'professional',
        'lms' => 'learning',
        'commerce' => 'commerce',
        'community', 'content' => 'content',
        'research' => 'research',
        'archive' => 'archive',
        default => 'platform',
    };
}

function renderMarkdown(array $payload): string
{
    $tables = collect($payload['tables']);
    $lines = [
        '# Catalogue de migration MySQL → PostgreSQL',
        '',
        '> Rapport généré automatiquement. Une décision « review » doit être arbitrée avant migration ; aucune table n’est supprimée automatiquement.',
        '',
        '- Généré le : `' . $payload['generated_at'] . '`',
        '- Base source : `' . $payload['database'] . '`',
        '- Tables : **' . $payload['table_count'] . '**',
        '- Comptages : **' . ($payload['exact_counts'] ? 'exacts' : 'estimés par MySQL') . '**',
        '',
        '## Répartition par décision',
        '',
        '| Décision | Tables | Lignes |',
        '|---|---:|---:|',
    ];
    foreach ($tables->groupBy('disposition')->sortKeys() as $disposition => $items) {
        $lines[] = sprintf('| `%s` | %d | %d |', $disposition, $items->count(), $items->sum('row_count'));
    }
    $lines = array_merge($lines, ['', '## Répartition par domaine', '', '| Domaine | Tables | Vague | Lignes |', '|---|---:|---:|---:|']);
    foreach ($tables->groupBy('domain')->sortKeys() as $domain => $items) {
        $lines[] = sprintf('| `%s` | %d | %d | %d |', $domain, $items->count(), $items->min('migration_wave'), $items->sum('row_count'));
    }
    $review = $tables->where('disposition', 'review')->sortByDesc('row_count');
    $lines = array_merge($lines, ['', '## Arbitrages requis', '']);
    if ($review->isEmpty()) {
        $lines[] = 'Aucune table non classée.';
    } else {
        $lines[] = '| Table | Lignes | Risques | Dépendances |';
        $lines[] = '|---|---:|---|---|';
        foreach ($review as $item) {
            $lines[] = sprintf('| `%s` | %d | %s | %s |', $item['table'], $item['row_count'], implode(', ', $item['risks']), implode(', ', $item['depends_on']));
        }
    }
    $lines = array_merge($lines, ['', '## Tables à risque élevé', '', '| Table | Domaine | Décision | Lignes | Risques |', '|---|---|---|---:|---|']);
    $highRisk = $tables->filter(static fn (array $item): bool => count(array_intersect($item['risks'], ['authentication_secret', 'personal_data', 'financial'])) > 0)
        ->sortBy([['migration_wave', 'asc'], ['row_count', 'desc']]);
    foreach ($highRisk as $item) {
        $lines[] = sprintf('| `%s` | `%s` | `%s` | %d | %s |', $item['table'], $item['domain'], $item['disposition'], $item['row_count'], implode(', ', $item['risks']));
    }
    $lines[] = '';
    $lines[] = 'Le détail complet des colonnes, index et clés étrangères est dans [`data-catalog.mysql.json`](./data-catalog.mysql.json).';

    return implode(PHP_EOL, $lines) . PHP_EOL;
}

function writeAtomically(string $path, string $contents): void
{
    $directory = dirname($path);
    if (!is_dir($directory) && !mkdir($directory, 0700, true) && !is_dir($directory)) {
        throw new RuntimeException("Unable to create {$directory}");
    }
    $temporary = $path . '.tmp';
    if (file_put_contents($temporary, $contents, LOCK_EX) === false || !rename($temporary, $path)) {
        @unlink($temporary);
        throw new RuntimeException("Unable to write {$path}");
    }
}
