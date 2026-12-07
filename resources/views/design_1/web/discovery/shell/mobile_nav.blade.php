<nav class="public-discovery-mobile-nav" aria-label="{{ trans('discovery.more_navigation') }}">
    @foreach($publicDiscoveryShell['mobileItems'] as $item)
        <a href="{{ $item['url'] }}" class="{{ $publicDiscoveryShell['module'] === $item['module'] ? 'is-active' : '' }}" data-shell-nav data-shell-module="{{ $item['module'] }}" @if($item['noShell']) data-no-shell @endif>
            @svg('iconsax-lin-'.$item['icon'], ['width' => '22px', 'height' => '22px'])
            <span>{{ $item['title'] }}</span>
        </a>
    @endforeach
</nav>

<div id="publicDiscoveryDrawer" class="public-discovery-drawer" aria-hidden="true">
    <button type="button" class="public-discovery-drawer__backdrop" data-shell-drawer-close tabindex="-1" aria-label="{{ trans('discovery.close_menu') }}"></button>
    <aside class="public-discovery-drawer__panel" role="dialog" aria-modal="true" aria-label="{{ trans('discovery.more_navigation') }}">
        <div class="public-discovery-drawer__header">
            <strong>{{ $generalSettings['site_name'] ?? 'LMS' }}</strong>
            <button type="button" class="public-discovery-icon-btn" data-shell-drawer-close aria-label="{{ trans('discovery.close_menu') }}"><x-iconsax-lin-close-circle width="24px" height="24px" /></button>
        </div>
        <div class="public-discovery-drawer__body">
            @foreach($publicDiscoveryShell['menuGroups'] as $group)
                <div class="public-discovery-menu-group">
                    <div class="public-discovery-menu-group__title">{{ $group['title'] }}</div>
                    @foreach($group['items'] as $item)
                        <a href="{{ $item['url'] }}" class="public-discovery-menu-item" data-shell-nav data-shell-module="{{ $item['module'] }}" @if($item['noShell']) data-no-shell @endif>
                            <span class="public-discovery-menu-item__icon">@svg('iconsax-lin-'.$item['icon'], ['width' => '21px', 'height' => '21px'])</span><span>{{ $item['title'] }}</span>
                        </a>
                    @endforeach
                </div>
            @endforeach
            <div class="public-discovery-left__legal">
                <span>© {{ date('Y') }} {{ $generalSettings['site_name'] ?? 'LMS' }} · {{ trans('auth_access.all_rights_reserved') }}</span>
            </div>
        </div>
    </aside>
</div>
