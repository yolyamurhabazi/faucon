<?php

namespace App\Services\Research\Contracts;

use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

interface ResearchSearchEngine
{
    public function query(Request $request, ?int $viewerId = null): Builder;
    public function facets(?int $viewerId = null): array;
}
