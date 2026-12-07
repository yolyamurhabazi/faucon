<?php

namespace App\Http\Controllers\Web\Concerns;

use Illuminate\Http\Request;

trait UsesSingleCatalogSearch
{
    protected function prepareSingleCatalogSearch(Request $request): string
    {
        $request->validate([
            'search' => ['nullable', 'string', 'max:200'],
            'page' => ['nullable', 'integer', 'min:1'],
        ]);

        $search = trim((string) $request->query('search', ''));
        $cleanQuery = [];

        if ($search !== '') {
            $cleanQuery['search'] = $search;
        }

        if ($request->filled('page')) {
            $cleanQuery['page'] = max(1, (int) $request->query('page'));
        }

        $request->query->replace($cleanQuery);

        return $search;
    }

    protected function catalogSearchPattern(string $search): string
    {
        return '%' . str_replace(['\\', '%', '_'], ['\\\\', '\\%', '\\_'], $search) . '%';
    }
}
