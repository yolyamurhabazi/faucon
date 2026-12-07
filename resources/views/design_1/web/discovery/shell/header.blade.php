@php($shellUser = auth()->user())
<header class="public-discovery-header" data-shell-header>
    <div class="public-discovery-header__inner">
        <div class="public-discovery-header__brand">
            <button type="button" class="public-discovery-icon-btn d-lg-none" data-shell-drawer-open aria-label="{{ trans('discovery.open_menu') }}" aria-controls="publicDiscoveryDrawer" aria-expanded="false">
                <x-iconsax-lin-menu-1 width="24px" height="24px" />
            </button>
            <a href="/" class="public-discovery-header__logo" aria-label="{{ $generalSettings['site_name'] ?? trans('discovery.home') }}">
                @if(!empty($generalSettings['brand_mark']) || !empty($generalSettings['logo']))
                    <img src="{{ $generalSettings['brand_mark'] ?? $generalSettings['logo'] }}" alt="{{ $generalSettings['site_name'] ?? 'LMS' }}">
                @else
                    <span>{{ mb_substr($generalSettings['site_name'] ?? 'LMS', 0, 1) }}</span>
                @endif
            </a>
            <form action="{{ $publicDiscoveryShell['search']['action'] }}" method="get" class="public-discovery-search" role="search" data-shell-search>
                <x-iconsax-lin-search-normal width="20px" height="20px" class="public-discovery-search__icon" />
                <input type="search" name="search" value="{{ $publicDiscoveryShell['search']['value'] }}" placeholder="{{ $publicDiscoveryShell['search']['placeholder'] }}" aria-label="{{ $publicDiscoveryShell['search']['label'] }}" maxlength="200" autocomplete="off" data-shell-search-input>
            </form>
        </div>

        <nav class="public-discovery-header__nav" aria-label="{{ trans('discovery.more_navigation') }}">
            @foreach($publicDiscoveryShell['topItems'] as $item)
                <a href="{{ $item['url'] }}" class="public-discovery-header__nav-item {{ $publicDiscoveryShell['module'] === $item['module'] ? 'is-active' : '' }}" data-shell-nav data-shell-module="{{ $item['module'] }}" aria-label="{{ $item['title'] }}" title="{{ $item['title'] }}">
                    @svg('iconsax-lin-'.$item['icon'], ['width' => '25px', 'height' => '25px'])
                    <span>{{ $item['title'] }}</span>
                </a>
            @endforeach
        </nav>

        <div class="public-discovery-header__actions">
            <button type="button" class="public-discovery-icon-btn theme-color-toggle js-theme-color-toggle {{ $userThemeColorMode === 'dark' ? 'dark-mode' : '' }}" data-dark-label="{{ trans('discovery.enable_dark_mode') }}" data-light-label="{{ trans('discovery.enable_light_mode') }}" aria-label="{{ $userThemeColorMode === 'dark' ? trans('discovery.enable_light_mode') : trans('discovery.enable_dark_mode') }}" aria-pressed="{{ $userThemeColorMode === 'dark' ? 'true' : 'false' }}">
                <x-iconsax-lin-sun-1 width="21px" height="21px" class="icons light-icon" />
                <x-iconsax-lin-moon width="21px" height="21px" class="icons dark-icon" />
            </button>
            <button type="button" class="public-discovery-icon-btn d-none d-xl-flex" data-shell-right-toggle data-show-label="{{ trans('discovery.show_recommendations') }}" data-hide-label="{{ trans('discovery.hide_recommendations') }}" aria-label="{{ trans('discovery.hide_recommendations') }}" aria-controls="publicDiscoveryRight" aria-expanded="true">
                <x-iconsax-lin-sidebar-right width="22px" height="22px" />
            </button>
            @auth
                @if(!empty(getFeaturesSettings('professional_messaging')))
                    <a href="/panel/professional/messages" data-no-shell data-messenger-launcher class="public-discovery-icon-btn d-none d-sm-flex" aria-label="{{ trans('discovery.messages') }}" title="{{ trans('discovery.messages') }}" aria-controls="react-messenger-overlay" aria-expanded="false">
                        <x-iconsax-lin-messages width="22px" height="22px" />
                        <span class="public-discovery-icon-btn__badge" data-messenger-unread hidden>0</span>
                    </a>
                @endif
                <div class="public-discovery-notifications d-none d-sm-block" data-shell-notifications>
                    <button type="button" class="public-discovery-icon-btn" data-shell-notifications-toggle aria-label="{{ trans('discovery.notifications') }}" title="{{ trans('discovery.notifications') }}" aria-controls="publicDiscoveryNotifications" aria-expanded="false">
                        <x-iconsax-lin-notification width="22px" height="22px" />
                        @if(!empty($unReadNotifications) && count($unReadNotifications))<span class="public-discovery-icon-btn__badge">{{ min(count($unReadNotifications), 99) }}</span>@endif
                    </button>
                    <section id="publicDiscoveryNotifications" class="public-discovery-notifications__panel" data-shell-notifications-panel aria-label="{{ trans('discovery.notifications') }}" hidden>
                        <header><strong>{{ trans('discovery.notifications') }}</strong><a href="/panel/notifications" data-no-shell>{{ trans('discovery.view_all_notifications') }}</a></header>
                        @if(!empty($unReadNotifications) && count($unReadNotifications))
                            <div class="public-discovery-notifications__list">
                                @foreach($unReadNotifications->take(5) as $notification)
                                    <a href="/panel/notifications?notification={{ $notification->id }}" data-no-shell>
                                        <span class="public-discovery-notifications__icon"><x-iconsax-lin-notification width="18px" height="18px" /></span>
                                        <span><strong>{{ $notification->title }}</strong><small>{{ dateTimeFormat($notification->created_at, 'j M Y | H:i') }}</small></span>
                                    </a>
                                @endforeach
                            </div>
                        @else
                            <p class="public-discovery-notifications__empty">{{ trans('discovery.no_notifications') }}</p>
                        @endif
                    </section>
                </div>
            @endauth
            <a href="/products" class="public-discovery-icon-btn d-none d-sm-flex {{ $publicDiscoveryShell['module'] === 'store' ? 'is-active' : '' }}" data-shell-nav data-shell-module="store" aria-label="{{ trans('discovery.store') }}" title="{{ trans('discovery.store') }}">
                <x-iconsax-lin-shopping-bag width="22px" height="22px" />
            </a>
            @auth
                <a href="{{ $shellUser->isAdmin() ? getAdminPanelUrl('/') : '/panel' }}" data-no-shell class="public-discovery-header__profile" aria-label="{{ trans('discovery.dashboard') }}" title="{{ $shellUser->full_name }}">
                    <img src="{{ $shellUser->getAvatar(40) }}" alt="{{ $shellUser->full_name }}">
                </a>
            @else
                <a href="/login" data-no-shell class="btn btn-primary btn-sm d-none d-sm-inline-flex">{{ trans('discovery.login') }}</a>
            @endauth
        </div>
    </div>
</header>
