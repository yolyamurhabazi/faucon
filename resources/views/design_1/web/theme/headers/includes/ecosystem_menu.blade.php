@php($ecosystemMenuItems = app(\App\Services\Professional\ProfessionalDirectoryService::class)->menuItems())

@if(!empty($ecosystemMenuItems))
    <div class="theme-header-{{ $headerNumber }}__dropdown position-relative">
        <a href="/ecosystem" class="d-flex align-items-center gap-4 text-dark">
            <x-iconsax-lin-category-2 class="icons text-primary" width="18px" height="18px"/>
            <span>{{ trans('ecosystem.ecosystem') }}</span>
            <x-iconsax-lin-arrow-down class="icons text-gray-500" width="14px" height="14px"/>
        </a>
        <div class="header-{{ $headerNumber }}-dropdown-menu py-8 mx-w-260">
            @foreach($ecosystemMenuItems as $item)
                <a href="{{ $item['url'] }}" class="header-{{ $headerNumber }}-dropdown-menu__item d-flex align-items-center px-16 py-10 {{ request()->is(ltrim($item['url'], '/').'*') ? 'active' : '' }}">
                    @svg("iconsax-lin-{$item['icon']}", ['width' => '20px', 'height' => '20px', 'class' => 'icons text-gray-500'])
                    <span class="ml-10 text-dark">{{ $item['title'] }}</span>
                </a>
            @endforeach
        </div>
    </div>
@endif
