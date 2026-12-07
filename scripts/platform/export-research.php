<?php

declare(strict_types=1);

use Illuminate\Contracts\Console\Kernel;
use Illuminate\Support\Facades\DB;

if (PHP_SAPI !== 'cli') {
    fwrite(STDERR, "This exporter can only run from the command line.\n");
    exit(2);
}

require dirname(__DIR__, 2) . '/vendor/autoload.php';

$app = require dirname(__DIR__, 2) . '/bootstrap/app.php';
$app->make(Kernel::class)->bootstrap();

$outputPath = $argv[1] ?? dirname(__DIR__, 2) . '/storage/app/migration/research-v1.json';
$outputPath = str_replace(['/', '\\'], DIRECTORY_SEPARATOR, $outputPath);

$tables = [
    'research_subjects',
    'research_subject_translations',
    'research_records',
    'research_record_translations',
    'research_record_subjects',
    'research_keywords',
    'research_contributors',
    'research_affiliations',
    'research_identifiers',
    'research_versions',
    'research_files',
    'research_relations',
    'research_references',
    'research_editorial_decisions',
    'research_metric_events',
    'research_metric_aggregates',
    'research_saved_searches',
    'research_recordables',
    'research_skill',
];

$data = [];
foreach ($tables as $table) {
    $data[$table] = DB::table($table)
        ->orderBy('id')
        ->get()
        ->map(static fn (object $row): array => (array) $row)
        ->all();
}

$researchRecordIds = collect($data['research_records'])
    ->pluck('id')
    ->map(static fn ($id): int => (int) $id)
    ->values();

$data['research_comments'] = $researchRecordIds->isEmpty()
    ? []
    : DB::table('professional_comments')
        ->where('commentable_type', 'App\\Models\\ResearchRecord')
        ->whereIn('commentable_id', $researchRecordIds)
        ->orderBy('id')
        ->get()
        ->map(static function (object $row): array {
            $values = (array) $row;
            $values['research_record_id'] = (int) $values['commentable_id'];
            unset($values['commentable_type'], $values['commentable_id']);

            return $values;
        })
        ->all();

$researchCommentIds = collect($data['research_comments'])
    ->pluck('id')
    ->map(static fn ($id): int => (int) $id)
    ->values();

$data['research_reactions'] = $researchRecordIds->isEmpty()
    ? []
    : DB::table('professional_reactions')
        ->where(static function ($query) use ($researchRecordIds, $researchCommentIds): void {
            $query->where(static function ($recordQuery) use ($researchRecordIds): void {
                $recordQuery
                    ->where('reactable_type', 'App\\Models\\ResearchRecord')
                    ->whereIn('reactable_id', $researchRecordIds);
            });
            if ($researchCommentIds->isNotEmpty()) {
                $query->orWhere(static function ($commentQuery) use ($researchCommentIds): void {
                    $commentQuery
                        ->where('reactable_type', 'App\\Models\\ProfessionalComment')
                        ->whereIn('reactable_id', $researchCommentIds);
                });
            }
        })
        ->orderBy('id')
        ->get()
        ->map(static function (object $row): array {
            $values = (array) $row;
            $isRecord = $values['reactable_type'] === 'App\\Models\\ResearchRecord';
            $values['research_record_id'] = $isRecord ? (int) $values['reactable_id'] : null;
            $values['research_comment_id'] = $isRecord ? null : (int) $values['reactable_id'];
            unset($values['reactable_type'], $values['reactable_id']);

            return $values;
        })
        ->all();

$data['research_bookmarks'] = $researchRecordIds->isEmpty()
    ? []
    : DB::table('professional_bookmarks')
        ->where('bookmarkable_type', 'App\\Models\\ResearchRecord')
        ->whereIn('bookmarkable_id', $researchRecordIds)
        ->orderBy('id')
        ->get()
        ->map(static function (object $row): array {
            $values = (array) $row;
            $values['research_record_id'] = (int) $values['bookmarkable_id'];
            unset($values['bookmarkable_type'], $values['bookmarkable_id']);

            return $values;
        })
        ->all();

$data['research_reports'] = $researchRecordIds->isEmpty()
    ? []
    : DB::table('professional_reports')
        ->where('reportable_type', 'App\\Models\\ResearchRecord')
        ->whereIn('reportable_id', $researchRecordIds)
        ->orderBy('id')
        ->get()
        ->map(static function (object $row): array {
            $values = (array) $row;
            $values['research_record_id'] = (int) $values['reportable_id'];
            unset($values['reportable_type'], $values['reportable_id']);

            return $values;
        })
        ->all();

$userIds = collect($data['research_records'])->pluck('owner_id')
    ->merge(collect($data['research_contributors'])->pluck('user_id'))
    ->merge(collect($data['research_versions'])->pluck('created_by'))
    ->merge(collect($data['research_editorial_decisions'])->pluck('actor_id'))
    ->merge(collect($data['research_metric_events'])->pluck('user_id'))
    ->merge(collect($data['research_saved_searches'])->pluck('user_id'))
    ->merge(collect($data['research_comments'])->pluck('user_id'))
    ->merge(collect($data['research_reactions'])->pluck('user_id'))
    ->merge(collect($data['research_bookmarks'])->pluck('user_id'))
    ->merge(collect($data['research_reports'])->pluck('reporter_id'))
    ->merge(collect($data['research_reports'])->pluck('moderator_id'))
    ->filter(static fn ($id): bool => $id !== null)
    ->map(static fn ($id): int => (int) $id)
    ->unique()
    ->values();

// Only the non-sensitive identity projection required by the Research domain
// is exported. Passwords, contact details and identity documents are excluded.
$data['users'] = $userIds->isEmpty()
    ? []
    : DB::table('users')
        ->whereIn('id', $userIds)
        ->orderBy('id')
        ->get(['id', 'full_name', 'status', 'created_at', 'updated_at', 'deleted_at'])
        ->map(static fn (object $row): array => (array) $row)
        ->all();

$counts = [];
foreach ($data as $table => $rows) {
    $counts[$table] = count($rows);
}

$snapshot = [
    'schema_version' => 2,
    'source' => 'laravel-mysql',
    'generated_at' => gmdate(DATE_ATOM),
    'counts' => $counts,
    'data' => $data,
];

$directory = dirname($outputPath);
if (!is_dir($directory) && !mkdir($directory, 0700, true) && !is_dir($directory)) {
    throw new RuntimeException("Unable to create export directory: {$directory}");
}

$temporaryPath = $outputPath . '.tmp';
$json = json_encode(
    $snapshot,
    JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_THROW_ON_ERROR
);

if (file_put_contents($temporaryPath, $json . PHP_EOL, LOCK_EX) === false) {
    throw new RuntimeException("Unable to write temporary snapshot: {$temporaryPath}");
}

if (!rename($temporaryPath, $outputPath)) {
    @unlink($temporaryPath);
    throw new RuntimeException("Unable to publish snapshot: {$outputPath}");
}

@chmod($outputPath, 0600);

fwrite(STDOUT, json_encode([
    'output' => realpath($outputPath) ?: $outputPath,
    'sha256' => hash_file('sha256', $outputPath),
    'counts' => $counts,
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . PHP_EOL);
