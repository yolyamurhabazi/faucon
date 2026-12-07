@php
    $discoveryIcon = match($block['type']) {
        'jobs' => 'iconsax-lin-briefcase',
        'startups' => 'iconsax-lin-building-4',
        'projects' => 'iconsax-lin-folder-open',
        'research' => 'iconsax-lin-archive-book',
        default => 'iconsax-lin-document',
    };
@endphp

<aside class="social-discovery-block bg-white rounded-16 mb-16 overflow-hidden" data-discovery-block="{{ $block['type'] }}">
    <div class="social-discovery-heading d-flex align-items-start justify-content-between p-16">
        <div class="d-flex align-items-start min-width-0">
            <span class="social-discovery-icon d-flex-center text-primary">@svg($discoveryIcon, ['width' => '22px', 'height' => '22px'])</span>
            <div class="ml-10 min-width-0">
                <h3 class="font-15 font-weight-bold text-dark mb-0">{{ $block['title'] }}</h3>
                <p class="font-11 text-gray-500 mt-3 mb-0">{{ $block['hint'] }}</p>
            </div>
        </div>
        <span class="social-discovery-badge">{{ trans('social.for_you') }}</span>
    </div>

    <div class="social-discovery-items px-12 pb-8">
        @foreach($block['items'] as $item)
            <a href="{{ $item['url'] }}" class="social-discovery-item d-flex align-items-center rounded-12 p-10">
                <span class="social-discovery-item-icon d-flex-center">@svg($discoveryIcon, ['width' => '18px', 'height' => '18px'])</span>
                <span class="ml-10 min-width-0 flex-grow-1">
                    <strong class="d-block font-13 text-dark text-truncate">{{ $item['title'] }}</strong>
                    @if(!empty($item['summary']))<span class="d-block font-11 text-gray-500 text-truncate mt-2">{{ $item['summary'] }}</span>@endif
                    @if(!empty($item['meta']))<span class="d-block font-10 text-primary mt-3">{{ $item['meta'] }}</span>@endif
                </span>
                @svg('iconsax-lin-arrow-right-1', ['width' => '17px', 'height' => '17px', 'class' => 'text-gray-400 ml-8'])
            </a>
        @endforeach
    </div>

    <a href="{{ $block['url'] }}" class="social-discovery-cta d-flex-center border-top-gray-200 py-11 font-12 font-weight-500 text-primary">
        {{ trans('social.see_all') }}
        @svg('iconsax-lin-arrow-right-1', ['width' => '16px', 'height' => '16px', 'class' => 'ml-5'])
    </a>
</aside>
