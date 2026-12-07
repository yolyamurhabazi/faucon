@php($railBlocks = app(\App\Services\Discovery\PublicDiscoveryContextService::class)->rail($publicDiscoveryShell['module'], auth()->user()))
<div class="public-discovery-right__scroll">
    <div class="public-discovery-right__toolbar">
        <span>{{ trans('discovery.recommendations') }}</span>
        <button type="button" class="public-discovery-icon-btn" data-shell-right-toggle data-show-label="{{ trans('discovery.show_recommendations') }}" data-hide-label="{{ trans('discovery.hide_recommendations') }}" aria-label="{{ trans('discovery.hide_recommendations') }}" aria-controls="publicDiscoveryRight" aria-expanded="true">
            <x-iconsax-lin-close-circle width="19px" height="19px" />
        </button>
    </div>
    @forelse($railBlocks as $block)
        <section class="public-discovery-rail-block">
            <h2>@svg('iconsax-lin-'.$block['icon'], ['width' => '20px', 'height' => '20px']) <span>{{ $block['title'] }}</span></h2>
            <div class="public-discovery-rail-block__items">
                @foreach($block['items'] as $item)
                    <a href="{{ $item['url'] }}" class="public-discovery-rail-item">
                        <span class="public-discovery-rail-item__media">
                            @if(!empty($item['image']))
                                <img src="{{ $item['image'] }}" alt="" loading="lazy">
                            @else
                                @svg('iconsax-lin-'.$item['icon'], ['width' => '22px', 'height' => '22px'])
                            @endif
                        </span>
                        <span class="public-discovery-rail-item__body"><strong>{{ $item['title'] }}</strong>@if(!empty($item['meta']))<small>{{ $item['meta'] }}</small>@endif</span>
                        <x-iconsax-lin-arrow-right-3 width="16px" height="16px" class="public-discovery-rail-item__arrow" />
                    </a>
                @endforeach
            </div>
        </section>
    @empty
        <section class="public-discovery-rail-block">
            <h2><x-iconsax-lin-magic-star width="20px" height="20px" /><span>{{ trans('discovery.recommendations') }}</span></h2>
            <p class="font-13 text-gray-500 mb-0">{{ trans('discovery.no_context_items') }}</p>
        </section>
    @endforelse
</div>
