@php
    $catalogSearchValue = trim((string) ($value ?? request('search', '')));
    $catalogSearchAction = $action ?? request()->url();
    $catalogSearchPlaceholder = $placeholder ?? trans('discovery.catalog_search_placeholder');
    $catalogSearchResults = $resultCount ?? null;
@endphp

<form action="{{ $catalogSearchAction }}" method="get" class="public-catalog-search" role="search" aria-label="{{ trans('discovery.catalog_search') }}">
    <div class="public-catalog-search__field">
        <x-iconsax-lin-search-normal width="22px" height="22px" aria-hidden="true" />
        <input
            id="{{ $inputId ?? 'catalogSearch' }}"
            type="search"
            name="search"
            aria-label="{{ trans('discovery.catalog_search') }}"
            value="{{ $catalogSearchValue }}"
            maxlength="200"
            autocomplete="off"
            class="form-control"
            placeholder="{{ $catalogSearchPlaceholder }}"
        >
    </div>

    <button
        type="submit"
        class="btn btn-primary public-catalog-search__submit"
        aria-label="{{ trans('discovery.catalog_search') }}"
    >
        <x-iconsax-lin-search-normal width="19px" height="19px" aria-hidden="true" />
    </button>

    @if($catalogSearchValue !== '')
        <a href="{{ $catalogSearchAction }}" class="btn btn-outline-primary public-catalog-search__clear" aria-label="{{ trans('discovery.clear_search') }}">
            <x-iconsax-lin-close-circle width="19px" height="19px" aria-hidden="true" />
            <span>{{ trans('discovery.clear_search') }}</span>
        </a>
    @endif

    @if($catalogSearchResults !== null)
        <div class="public-catalog-search__count" aria-live="polite">
            <strong>{{ number_format((int) $catalogSearchResults) }}</strong>
            <span>{{ trans_choice('discovery.catalog_results', (int) $catalogSearchResults) }}</span>
        </div>
    @endif
</form>
