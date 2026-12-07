@props([
    'text' => '',
    'expanded' => false,
    'contentClass' => '',
])

@php($contentId = 'expandable-text-'.\Illuminate\Support\Str::lower(\Illuminate\Support\Str::random(10)))

<div class="ui-expandable-text {{ $expanded ? 'is-expanded is-static' : '' }}" @if(!$expanded) data-expandable-text @endif>
    <div id="{{ $contentId }}" class="ui-expandable-text__content {{ $contentClass }}">{{ $text }}</div>
    @if(!$expanded)
        <button type="button" class="js-expandable-text-toggle ui-expandable-text__toggle btn-transparent text-primary font-12 font-weight-bold d-none" aria-expanded="false" aria-controls="{{ $contentId }}" data-expandable-toggle data-more-label="{{ trans('ui.show_more') }}" data-less-label="{{ trans('ui.show_less') }}">{{ trans('ui.show_more') }}</button>
    @endif
</div>
