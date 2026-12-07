@php
    $shellUser = auth()->user();
    $currentPath = '/'.trim(request()->path(), '/');
    if ($currentPath === '/.') $currentPath = '/';
@endphp
<aside class="public-discovery-left" aria-label="{{ trans('discovery.more_navigation') }}">
    <div class="public-discovery-left__scroll">
        @auth
            <a href="{{ $shellUser->professionalProfile ? '/portfolio/'.$shellUser->professionalProfile->slug : $shellUser->getProfileUrl() }}" class="public-discovery-identity">
                <x-user-avatar :user="$shellUser" :size="44" />
                <span><strong>{{ $shellUser->full_name }}</strong><small>{{ $shellUser->professionalProfile?->professional_title ?: trans('public.profile') }}</small></span>
            </a>
        @else
            <div class="public-discovery-login-card">
                <x-iconsax-lin-profile-circle width="28px" height="28px" />
                <p>{{ trans('discovery.discovery_subtitle') }}</p>
                <div class="d-flex gap-8">
                    <a href="/login" data-no-shell class="btn btn-primary btn-sm flex-grow-1">{{ trans('discovery.login') }}</a>
                    <a href="/register" data-no-shell class="btn btn-outline-primary btn-sm flex-grow-1">{{ trans('discovery.register') }}</a>
                </div>
            </div>
        @endauth

        @foreach($publicDiscoveryShell['menuGroups'] as $group)
            <div class="public-discovery-menu-group">
                <div class="public-discovery-menu-group__title">{{ $group['title'] }}</div>
                @foreach($group['items'] as $item)
                    @php
                        $itemPath = $item['url'];
                        $itemActive = $itemPath === '/' ? request()->path() === '/' : ($currentPath === $itemPath || str_starts_with($currentPath, rtrim($itemPath, '/').'/'));
                    @endphp
                    <a href="{{ $item['url'] }}" class="public-discovery-menu-item {{ $itemActive ? 'is-active' : '' }}" data-shell-nav data-shell-module="{{ $item['module'] }}" @if($item['noShell']) data-no-shell @endif>
                        <span class="public-discovery-menu-item__icon">@svg('iconsax-lin-'.$item['icon'], ['width' => '21px', 'height' => '21px'])</span>
                        <span>{{ $item['title'] }}</span>
                    </a>
                @endforeach
            </div>
        @endforeach

        <div class="public-discovery-left__legal">
            <span>© {{ date('Y') }} {{ $generalSettings['site_name'] ?? 'LMS' }} · {{ trans('auth_access.all_rights_reserved') }}</span>
        </div>
    </div>
</aside>
