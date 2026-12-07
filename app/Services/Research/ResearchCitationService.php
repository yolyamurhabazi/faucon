<?php

namespace App\Services\Research;

use App\Models\ResearchRecord;
use Illuminate\Support\Str;

class ResearchCitationService
{
    public function render(ResearchRecord $record, string $format): array
    {
        $record->loadMissing(['translations', 'contributors', 'identifiers']);
        $authors = $record->contributors->where('role', 'author')->pluck('display_name')->filter()->values();
        $doi = optional($record->identifiers->firstWhere('scheme', 'doi'))->value;
        $year = optional($record->publication_date)->year ?: optional($record->published_at)->year;

        if ($format === 'bib') {
            $type = in_array($record->type, ['book', 'book_chapter'], true) ? 'book' : 'article';
            $key = Str::slug(($authors->first() ?: 'research') . '-' . $year . '-' . $record->public_id, '');
            $body = '@' . $type . '{' . $key . ",\n  title = {" . $record->title . "},\n  author = {" . $authors->implode(' and ') . "},\n  year = {" . $year . "},\n  url = {" . $record->canonical_url . '}';
            if ($doi) $body .= ",\n  doi = {" . $doi . '}';
            $body .= "\n}\n";
            return ['body' => $body, 'mime' => 'application/x-bibtex', 'extension' => 'bib'];
        }
        if ($format === 'ris') {
            $type = match ($record->type) { 'book' => 'BOOK', 'thesis' => 'THES', 'report' => 'RPRT', default => 'JOUR' };
            $lines = ["TY  - {$type}", 'TI  - ' . $record->title];
            foreach ($authors as $author) $lines[] = 'AU  - ' . $author;
            $lines[] = 'PY  - ' . $year;
            if ($record->journal_title) $lines[] = 'JO  - ' . $record->journal_title;
            if ($doi) $lines[] = 'DO  - ' . $doi;
            $lines[] = 'UR  - ' . $record->canonical_url;
            $lines[] = 'ER  - ';
            return ['body' => implode("\r\n", $lines), 'mime' => 'application/x-research-info-systems', 'extension' => 'ris'];
        }

        return ['body' => json_encode([
            'id' => $record->canonical_url,
            'type' => $this->cslType($record->type),
            'title' => $record->title,
            'abstract' => $record->abstract,
            'author' => $record->contributors->where('role', 'author')->map(fn ($item) => ['given' => $item->given_name, 'family' => $item->family_name, 'literal' => $item->display_name])->values(),
            'issued' => ['date-parts' => [[$year]]],
            'DOI' => $doi,
            'URL' => $record->canonical_url,
            'language' => $record->language,
        ], JSON_PRETTY_PRINT | JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES), 'mime' => 'application/vnd.citationstyles.csl+json', 'extension' => 'json'];
    }

    private function cslType(string $type): string
    {
        return match ($type) {
            'book' => 'book', 'book_chapter' => 'chapter', 'thesis' => 'thesis', 'conference_paper' => 'paper-conference',
            'report' => 'report', 'dataset' => 'dataset', default => 'article-journal',
        };
    }
}
