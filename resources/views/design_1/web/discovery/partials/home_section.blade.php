@php
    $sectionUrls = [
        'continue' => '/panel/courses/purchases',
        'featured' => '/classes',
        'jobs' => '/jobs',
        'research' => '/research',
        'ecosystem' => '/ecosystem',
        'community' => '/blog',
    ];
@endphp
<section class="public-discovery-section">
    <div class="public-discovery-section__header">
        <h2>@svg('iconsax-lin-'.$section['icon'], ['width' => '22px', 'height' => '22px'])<span>{{ $section['title'] }}</span></h2>
        <a href="{{ $sectionUrls[$section['key']] ?? '/' }}" @if($section['key'] === 'continue') data-no-shell @endif>{{ trans('discovery.view_all') }} <x-iconsax-lin-arrow-right-3 width="16px" height="16px" /></a>
    </div>
    <div class="public-discovery-section__grid">
        @foreach($section['items'] as $item)
            <article class="public-discovery-content-card bg-white rounded-20">
                <a href="{{ $item['url'] }}" class="public-discovery-content-card__media">
                    @if(!empty($item['image']))
                        <img src="{{ $item['image'] }}" alt="" loading="lazy">
                    @else
                        @svg('iconsax-lin-'.$item['icon'], ['width' => '36px', 'height' => '36px'])
                    @endif
                    <span>{{ trans('discovery.'.$item['type']) }}</span>
                </a>
                <div class="public-discovery-content-card__body">
                    <h3><a href="{{ $item['url'] }}">{{ $item['title'] }}</a></h3>
                    @if(!empty($item['description']))<x-expandable-text :text="$item['description']" content-class="font-12 text-gray-500" />@endif
                    <a href="{{ $item['url'] }}" class="public-discovery-content-card__open" aria-label="{{ $item['title'] }}"><x-iconsax-lin-arrow-right-3 width="18px" height="18px" /></a>
                </div>
            </article>
        @endforeach
    </div>
</section>
